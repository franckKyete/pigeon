// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/protocol"
)

var badgeCommand = command{
	name:  "badge",
	usage: "[--follow]",
	about: "Prints the number of new messages for Waybar",
	run:   runBadge,
}

// lookAgain is how often badge --follow looks whether pigeon runs by now.
const lookAgain = 2 * time.Second

// waybar is one line in the form that a custom module of Waybar reads.
type waybar struct {
	Text    string   `json:"text"` // empty hides the module
	Alt     string   `json:"alt"`  // chooses one of format-icons
	Tooltip string   `json:"tooltip"`
	Class   []string `json:"class"` // for the style
}

var stoppedLine = waybar{Alt: "stopped", Tooltip: "Pigeon isn't running", Class: []string{"stopped"}}.line()

func forWaybar(b protocol.Badge) waybar {
	w := waybar{Alt: "none", Tooltip: b.Tooltip, Class: []string{}}
	if b.Number > 0 {
		w.Text, w.Alt, w.Class = strconv.Itoa(b.Number), "new", append(w.Class, "new")
	}
	for _, s := range b.States {
		w.Alt, w.Class = s, append(w.Class, s)
	}
	return w
}

func (w waybar) line() string {
	b, _ := json.Marshal(w) // only texts
	return string(b)
}

func runBadge(e *env, args []string) error {
	var follow bool
	rest, err := e.parseFlags("badge", args, func(f *flag.FlagSet) {
		f.BoolVar(&follow, "follow", false, "print a line at every change, and wait while pigeon isn't running")
	})
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return wrongUse("pigeon badge takes no arguments")
	}
	if follow {
		ended := make(chan error, 1)
		go func() { ended <- e.followBadge() }()
		select {
		case err := <-ended:
			return err
		case <-readerGone(e.out):
			return nil
		}
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	var rows []protocol.Badge
	if _, err := c.Look("badge", nil, &rows); err != nil {
		return err
	}
	for _, b := range rows {
		fmt.Fprintln(e.out, forWaybar(b).line())
	}
	return nil
}

// followBadge prints until something is wrong that waiting doesn't solve. If
// pigeon was updated, that includes this command: the bar starts the new one.
func (e *env) followBadge() error {
	last := stoppedLine // a bar shows nothing by itself
	show := func(line string) error {
		if line == last {
			return nil
		}
		last = line
		_, err := fmt.Fprintln(e.out, line)
		return err
	}
	for {
		c, err := connect()
		if err == nil {
			err = c.Follow("badge", nil, func(row protocol.Raw) error {
				var b protocol.Badge
				if err := json.Unmarshal(row, &b); err != nil {
					return err
				}
				return show(forWaybar(b).line())
			})
			c.Close()
		}
		if !hasStopped(err) {
			return err
		}
		if err := show(stoppedLine); err != nil {
			return err
		}
		time.Sleep(lookAgain)
	}
}

// hasStopped says whether an error only means that pigeon doesn't run, or that
// it stopped while it was being asked.
func hasStopped(err error) bool {
	var c *coded
	return errors.As(err, &c) && c.code == exitNotRunning || errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

// readerGone is closed once nobody reads the output any more. Otherwise a bar
// that ended would leave this command behind until the next change.
func readerGone(out io.Writer) <-chan struct{} {
	gone := make(chan struct{})
	if f, ok := out.(*os.File); ok {
		go func() {
			// Without asking for anything, only the end of the reader is reported.
			fds := []unix.PollFd{{Fd: int32(f.Fd())}}
			for {
				_, err := unix.Poll(fds, -1)
				if err == nil {
					close(gone)
					return
				}
				if err != unix.EINTR {
					return // the next line will notice
				}
			}
		}()
	}
	return gone
}
