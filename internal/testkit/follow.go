// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Following is a pigeon command that keeps running.
type Following struct {
	c      *Computer
	cmd    *exec.Cmd
	out    *syncBuffer
	err    *syncBuffer
	reader *os.File
	done   chan struct{}
}

// Follow starts the pigeon command without waiting for its end.
func (c *Computer) Follow(args ...string) *Following {
	c.t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		c.t.Fatal(err)
	}
	f := &Following{c: c, cmd: exec.Command(filepath.Join(c.Programs, "pigeon"), args...), out: &syncBuffer{}, err: &syncBuffer{}, reader: r, done: make(chan struct{})}
	f.cmd.Env, f.cmd.Stdout, f.cmd.Stderr = c.env, w, f.err
	if err := f.cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	w.Close()
	go io.Copy(f.out, r)
	go func() {
		f.cmd.Wait()
		close(f.done)
	}()
	c.t.Cleanup(func() {
		f.cmd.Process.Kill()
		<-f.done
		r.Close()
	})
	return f
}

// Lines is what it has printed so far. Problems is its error output.
func (f *Following) Lines() []string {
	text := f.out.String()
	return strings.Split(text, "\n")[:strings.Count(text, "\n")]
}

func (f *Following) Problems() string { return f.err.String() }

// StopReading closes the output, as a bar does that ends, and returns the exit
// code.
func (f *Following) StopReading() int {
	f.c.t.Helper()
	f.reader.Close()
	select {
	case <-f.done:
	case <-time.After(10 * time.Second):
		f.c.t.Fatal("the command goes on, though nobody reads its output")
	}
	return f.cmd.ProcessState.ExitCode()
}
