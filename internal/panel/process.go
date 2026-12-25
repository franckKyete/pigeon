// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/signal"
)

const (
	// program is looked for in PATH.
	program = "quickshell"
	// readyTime is how long a new process has to connect.
	readyTime = 10 * time.Second
	// stopTime is how long it may take to end when asked.
	stopTime = 2 * time.Second
	// pause is the time between an end and the next start.
	pause = 200 * time.Millisecond
)

// Config says where the panel's surroundings are.
type Config struct {
	Runtime string // pigeon's private folder, for the panel's files
	Socket  string
	Version string // of pigeon
}

// Run keeps the panel's process running until ctx ends.
func (p *Panel) Run(ctx context.Context, c Config) {
	// The system ends the panel if the thread that started it ends, so this one
	// stays with this goroutine.
	runtime.LockOSThread()

	env := environment(os.Environ(), c)
	var dir string
	for ctx.Err() == nil {
		path, err := exec.LookPath(program)
		var v Versions
		if err == nil {
			v = ask(ctx, path, env)
			p.noteVersions(v)
		}
		trouble := Fine
		switch {
		case !HasSession():
			trouble = NoSession
		case err != nil:
			trouble = Missing
		case older(v.Quickshell, Oldest):
			trouble = Old
		case dir == "":
			if dir, err = write(c.Runtime); err != nil {
				logs.Warn("the panel's files couldn't be written", logs.Err(err))
				trouble, dir = Unwritten, ""
			}
		}
		if ctx.Err() != nil {
			break
		}
		if trouble != Fine {
			p.cant(trouble)
			if !p.wait(ctx) {
				break
			}
			continue
		}
		p.found(v)
		if p.once(ctx, path, dir, env) {
			continue
		}
		if !p.wait(ctx) {
			break
		}
	}
	if dir != "" {
		os.RemoveAll(dir)
	}
}

// HasSession says whether there is a Wayland desktop.
func HasSession() bool { return os.Getenv("WAYLAND_DISPLAY") != "" }

// wait waits for the user to ask again. It returns false if ctx ends first.
func (p *Panel) wait(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-p.again:
		return true
	}
}

// once runs the process until it ends, and says whether to start another.
func (p *Panel) once(ctx context.Context, path, dir string, env []string) (again bool) {
	cmd := exec.Command(path, "-p", dir)
	cmd.Env = env
	// Its output isn't kept: it could quote mail.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	changed, stop := signal.Listen(&p.Changed)
	defer stop()

	// Locked until the number is known, so that the process can't connect before.
	p.mu.Lock()
	err := cmd.Start()
	if err == nil {
		p.pid, p.ready = cmd.Process.Pid, false
	}
	p.mu.Unlock()
	if err != nil {
		logs.Warn("the panel couldn't be started", logs.Err(err))
		return p.ended() && clock.Sleep(ctx, pause) == nil
	}
	exited := make(chan struct{})
	logs.Go(func() {
		defer close(exited)
		// This leaves the process to be collected, so its number stays its own
		// until pigeon has forgotten it.
		var info unix.Siginfo
		for errors.Is(unix.Waitid(unix.P_PID, cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil), unix.EINTR) {
		}
	})

	late := clock.After(readyTime)
	for running := true; running; {
		select {
		case <-exited:
			running = false
		case <-changed:
			p.mu.Lock()
			if p.ready {
				late = nil
			}
			p.mu.Unlock()
		case <-late:
			logs.Warn("the panel didn't connect in time")
			cmd.Process.Kill()
		case <-ctx.Done():
			cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-exited:
			case <-time.After(stopTime):
				cmd.Process.Kill()
				<-exited
			}
			running = false
		}
	}
	if ctx.Err() != nil {
		p.mu.Lock()
		p.pid, p.ready, p.onScreen = 0, false, false
		p.mu.Unlock()
		cmd.Wait()
		return false
	}
	again = p.ended()
	cmd.Wait()
	logs.Warn("the panel stopped", logs.Count("code", cmd.ProcessState.ExitCode()))
	return again && clock.Sleep(ctx, pause) == nil
}

// environment is what Quickshell is started with.
func environment(own []string, c Config) []string {
	set := []string{
		// A crash has to end the process, so that only pigeon starts it again, and
		// nothing keeps a report that can hold mail. A setting in the panel's files
		// would come too late.
		"QS_DISABLE_CRASH_HANDLER=1",
		"QS_DISABLE_FILE_WATCHER=1",
		"QS_NO_RELOAD_POPUP=1",
		"QT_QPA_PLATFORM=wayland",
		"PIGEON_SOCKET=" + c.Socket,
		"PIGEON_VERSION=" + c.Version,
	}
	// These would choose other files than pigeon's.
	drop := []string{"QS_CONFIG_PATH", "QS_CONFIG_NAME", "QS_MANIFEST"}
	for _, v := range set {
		name, _, _ := strings.Cut(v, "=")
		drop = append(drop, name)
	}
	env := slices.DeleteFunc(slices.Clone(own), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return slices.Contains(drop, name)
	})
	return append(env, set...)
}
