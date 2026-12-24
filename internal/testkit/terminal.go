// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Answer is what a test types when a text appears.
type Answer struct{ When, Type string }

// PigeonInTerminal runs the pigeon command in a pretend terminal, typing each
// answer once its text appears. It returns everything that was on the screen.
func (c *Computer) PigeonInTerminal(answers []Answer, args ...string) (screen string, code int) {
	c.t.Helper()
	ours, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		c.t.Fatal(err)
	}
	defer ours.Close()
	n, err := unix.IoctlGetInt(int(ours.Fd()), unix.TIOCGPTN)
	if err == nil {
		err = unix.IoctlSetPointerInt(int(ours.Fd()), unix.TIOCSPTLCK, 0)
	}
	if err != nil {
		c.t.Fatal(err)
	}
	theirs, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(c.Programs, "pigeon"), args...)
	cmd.Env = c.env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs, theirs, theirs
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	theirs.Close()

	var all bytes.Buffer
	seen := 0
	b := make([]byte, 4096)
	for {
		n, err := ours.Read(b)
		all.Write(b[:n])
		if len(answers) > 0 {
			if at := strings.Index(all.String()[seen:], answers[0].When); at >= 0 {
				seen += at + len(answers[0].When)
				ours.WriteString(answers[0].Type + "\n")
				answers = answers[1:]
			}
		}
		if err != nil { // the last program using the terminal has ended
			break
		}
	}
	cmd.Wait()
	if len(answers) > 0 {
		c.t.Errorf("%q never appeared on the screen:\n%s", answers[0].When, all.String())
	}
	return all.String(), cmd.ProcessState.ExitCode()
}
