// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// FakePanel is the stand-in for Quickshell on a Computer.
type FakePanel struct {
	t      testing.TB
	folder string
}

// Start is one start of the stand-in.
type Start struct {
	PID  int
	Args []string
}

var fake = sync.OnceValues(func() (string, error) {
	dir, err := programs()
	if err != nil {
		return "", err
	}
	root, err := Root()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(dir, "fake")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", filepath.Join(folder, "quickshell"), "./internal/testkit/fakequickshell")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", &buildError{err, string(out)}
	}
	return folder, nil
})

type buildError struct {
	err error
	out string
}

func (b *buildError) Error() string { return b.err.Error() + "\n" + b.out }

// FakePanel gives the computer a Wayland session and a Quickshell that only does
// what the panel does on the socket. It applies to programs started from now on.
func (c *Computer) FakePanel() *FakePanel {
	c.t.Helper()
	Build(c.t)
	programs, err := fake()
	if err != nil {
		c.t.Fatal(err)
	}
	p := &FakePanel{c.t, filepath.Join(c.Dir, "panel")}
	if err := os.MkdirAll(p.folder, 0o700); err != nil {
		c.t.Fatal(err)
	}
	c.Setenv("PATH", programs+string(os.PathListSeparator)+os.Getenv("PATH"))
	c.Setenv("WAYLAND_DISPLAY", "none-in-tests")
	c.Setenv("FAKE_PANEL", p.folder)
	return p
}

// Install puts the stand-in into a folder, as installing Quickshell would.
func (p *FakePanel) Install(folder string) {
	p.t.Helper()
	program, err := fake()
	if err == nil {
		err = os.MkdirAll(folder, 0o700)
	}
	if err == nil {
		err = os.Symlink(filepath.Join(program, "quickshell"), filepath.Join(folder, "quickshell"))
	}
	if err != nil {
		p.t.Fatal(err)
	}
}

// Set steers the stand-in: "mode" is "crash", "silent", "read", "search" or
// empty, "query" is what it searches for, "version" and "qt" are what it says
// about itself.
func (p *FakePanel) Set(name, value string) {
	p.t.Helper()
	if err := os.WriteFile(filepath.Join(p.folder, name), []byte(value), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

// Notes are what has happened so far, one line each.
func (p *FakePanel) Notes() []string {
	b, _ := os.ReadFile(filepath.Join(p.folder, "notes"))
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// Count is how many notes start like this.
func (p *FakePanel) Count(start string) (n int) {
	for _, line := range p.Notes() {
		if strings.HasPrefix(line, start) {
			n++
		}
	}
	return n
}

// Starts are all the times it was started.
func (p *FakePanel) Starts() (all []Start) {
	for _, line := range p.Notes() {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "start" {
			pid, _ := strconv.Atoi(f[1])
			all = append(all, Start{pid, f[2:]})
		}
	}
	return all
}

// Wait waits for the n-th note that starts like this.
func (p *FakePanel) Wait(start string, n int) {
	p.t.Helper()
	Eventually(p.t, "the panel notes "+start+" "+strconv.Itoa(n)+" times", func() bool { return p.Count(start) >= n })
}

// Signal sends a signal to the newest one.
func (p *FakePanel) Signal(s syscall.Signal) {
	p.t.Helper()
	all := p.Starts()
	if len(all) == 0 {
		p.t.Fatal("there is no panel")
	}
	if err := syscall.Kill(all[len(all)-1].PID, s); err != nil {
		p.t.Fatal(err)
	}
}

// HandOver is the user asking for the newest conversation in the full client.
func (p *FakePanel) HandOver() { p.Signal(syscall.SIGUSR2) }

// Press is the user closing the panel with a key or a click.
func (p *FakePanel) Press() { p.Signal(syscall.SIGUSR1) }
