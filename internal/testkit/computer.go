// SPDX-License-Identifier: GPL-3.0-only

// Package testkit has everything the tests need around pigeon: its own folders,
// a private desktop, servers and marker words.
package testkit

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/paths"
)

// Full skips a test that starts other programs when only the quick tests run.
func Full(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("not a quick test")
	}
}

// Computer is a made-up computer for one test: its own folders and its own
// D-Bus, so the real desktop is never touched. At the end of the test all its
// files and logs are searched for marker words.
type Computer struct {
	Paths    paths.Paths
	Dir      string
	Programs string // folder of pigeond and pigeon
	BusAddr  string
	Keyring  *Keyring

	t       testing.TB
	env     []string
	running *Daemon
}

// Running is the pigeond that was started last.
func (c *Computer) Running() *Daemon { return c.running }

// NewComputer sets one up.
func NewComputer(t testing.TB) *Computer {
	t.Helper()
	Full(t)
	// Sockets have short path limits, and t.TempDir can be long.
	dir, err := os.MkdirTemp("", "pigeon-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		NoMarkersIn(t, dir)
		os.RemoveAll(dir)
	})
	c := &Computer{t: t, Dir: dir, Programs: Build(t)}
	at := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	home, runtime, config, state, cache := at("home"), at("run"), at("config"), at("state"), at("cache")
	c.Paths = paths.Paths{
		Runtime: filepath.Join(runtime, "pigeon"),
		Config:  filepath.Join(config, "pigeon"),
		State:   filepath.Join(state, "pigeon"),
		Cache:   filepath.Join(cache, "pigeon"),
	}
	c.BusAddr = StartBus(t)
	c.Keyring = NewKeyring(t, c.BusAddr)
	c.env = []string{
		"PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8", "HOME=" + home, "TMPDIR=" + at("tmp"),
		"XDG_RUNTIME_DIR=" + runtime, "XDG_CONFIG_HOME=" + config, "XDG_STATE_HOME=" + state, "XDG_CACHE_HOME=" + cache,
		"DBUS_SESSION_BUS_ADDRESS=" + c.BusAddr, "DBUS_SYSTEM_BUS_ADDRESS=" + c.BusAddr,
	}
	return c
}

// RuntimeInMemory moves the runtime folder to where it is only kept in memory,
// as it is on a real computer. It applies to programs started from now on.
func (c *Computer) RuntimeInMemory() {
	c.t.Helper()
	dir, err := os.MkdirTemp("/dev/shm", "pigeon-")
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		NoMarkersIn(c.t, dir)
		os.RemoveAll(dir)
	})
	c.Paths.Runtime = filepath.Join(dir, "pigeon")
	c.Setenv("XDG_RUNTIME_DIR", dir)
}

// Setenv adds a variable for programs started from now on.
func (c *Computer) Setenv(name, value string) { c.env = append(c.env, name+"="+value) }

// Switch changes a variable until back is called.
func (c *Computer) Switch(name, value string) (back func()) {
	before := slices.Clone(c.env)
	c.Setenv(name, value)
	return func() { c.env = before }
}

// Result is how a run of the pigeon command ended.
type Result struct {
	Out, Err string
	Code     int
}

// Pigeon runs the pigeon command.
func (c *Computer) Pigeon(args ...string) Result {
	c.t.Helper()
	return c.PigeonWithInput("", args...)
}

// PigeonWithInput runs the pigeon command with a text on its standard input.
func (c *Computer) PigeonWithInput(input string, args ...string) Result {
	c.t.Helper()
	cmd := exec.Command(filepath.Join(c.Programs, "pigeon"), args...)
	cmd.Env = c.env
	cmd.Stdin = strings.NewReader(input)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			c.t.Fatal(err)
		}
	}
	return Result{out.String(), errOut.String(), cmd.ProcessState.ExitCode()}
}

// Daemon is a pigeond started by a test.
type Daemon struct {
	c    *Computer
	cmd  *exec.Cmd
	log  *syncBuffer
	done chan struct{}
}

// Launch starts pigeond without waiting for it to be ready.
func (c *Computer) Launch() *Daemon {
	c.t.Helper()
	return c.launch()
}

// LaunchCrashing starts a pigeond that ends itself at a step, once it has passed
// the step as often as after says.
func (c *Computer) LaunchCrashing(step crashstep.Step, after string) *Daemon {
	c.t.Helper()
	return c.launch(crashstep.Variable+"="+string(step), crashstep.CountVariable+"="+after)
}

func (c *Computer) launch(extra ...string) *Daemon {
	c.t.Helper()
	cmd := exec.Command(filepath.Join(c.Programs, "pigeond"))
	cmd.Env = append(slices.Clone(c.env), extra...)
	d := &Daemon{c: c, cmd: cmd, log: &syncBuffer{}, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = d.log, d.log
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	go func() {
		cmd.Wait()
		close(d.done)
	}()
	c.running = d
	c.t.Cleanup(func() {
		d.Kill()
		if HasMarker([]byte(d.Log())) {
			c.t.Errorf("a marker word is in the log:\n%s", d.Log())
		}
		if c.t.Failed() {
			c.t.Logf("log of pigeond:\n%s", d.Log())
		}
	})
	return d
}

// Start starts pigeond and waits until it answers.
func (c *Computer) Start() *Daemon {
	c.t.Helper()
	d := c.Launch()
	Eventually(c.t, "pigeond answers", func() bool {
		select {
		case <-d.done:
			c.t.Fatalf("pigeond stopped:\n%s", d.Log())
		default:
		}
		code := c.Pigeon("status").Code
		return code == 0 || code == 4
	})
	return d
}

// PID is the process number of pigeond.
func (d *Daemon) PID() int { return d.cmd.Process.Pid }

// Log is everything pigeond has written so far.
func (d *Daemon) Log() string { return d.log.String() }

// Kill ends pigeond like a crash.
func (d *Daemon) Kill() {
	d.cmd.Process.Kill()
	<-d.done
}

// Stop asks pigeond to stop and returns its exit code.
func (d *Daemon) Stop() int {
	d.c.t.Helper()
	d.cmd.Process.Signal(syscall.SIGTERM)
	return d.Wait()
}

// Wait returns the exit code once pigeond has ended by itself.
func (d *Daemon) Wait() int {
	d.c.t.Helper()
	select {
	case <-d.done:
	case <-time.After(20 * time.Second):
		d.c.t.Fatalf("pigeond didn't stop:\n%s", d.Log())
	}
	return d.cmd.ProcessState.ExitCode()
}

// Eventually waits up to 20 seconds for something to become true.
func Eventually(t testing.TB, what string, ok func() bool) {
	t.Helper()
	EventuallyWithin(t, 20*time.Second, what, ok)
}

// EventuallyWithin is the same with another limit.
func EventuallyWithin(t testing.TB, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(limit)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("waited too long until %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Pause is the time between two looks at something that a test waits for.
func Pause() { time.Sleep(20 * time.Millisecond) }
