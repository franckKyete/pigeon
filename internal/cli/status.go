// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/text"
	"github.com/franckKyete/pigeon/internal/version"
)

var statusCommand = command{
	name:  "status",
	usage: "[--json] [--trace 10m]",
	about: "Shows versions and problems",
	run:   runStatus,
}

// statusJSON is what scripts get. A daemon of another version isn't asked, so
// then only its version is known.
type statusJSON struct {
	Running bool             `json:"running"`
	Reason  string           `json:"reason,omitempty"` // why it isn't running, if known
	Command string           `json:"command_version"`
	Version string           `json:"daemon_version,omitempty"`
	Restart bool             `json:"restart_needed"`
	Daemon  *protocol.Status `json:"daemon,omitempty"`
}

func runStatus(e *env, args []string) error {
	var asJSON bool
	var trace time.Duration
	rest, err := e.parseFlags("status", args, func(f *flag.FlagSet) {
		f.BoolVar(&asJSON, "json", false, "print JSON for scripts")
		f.DurationVar(&trace, "trace", 0, "log every step for this long, without any mail")
	})
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return wrongUse("pigeon status takes no arguments")
	}
	if trace != 0 && asJSON {
		return wrongUse("--trace and --json don't go together")
	}
	if trace != 0 {
		return e.startTrace(trace)
	}

	s := statusJSON{Command: version.String()}
	err = s.ask()
	var stopped notRunning
	if errors.As(err, &stopped) {
		if stopped.crashed {
			s.Reason = "crashed"
		}
		err = &coded{exitNotRunning, stopped.Error()}
	} else if err != nil {
		return err
	}
	if asJSON {
		b, jsonErr := json.MarshalIndent(s, "", "  ")
		if jsonErr != nil {
			return jsonErr
		}
		fmt.Fprintln(e.out, string(b))
	} else if s.Running {
		s.print(e)
	}
	if err != nil {
		return err
	}
	return s.outcome()
}

func (e *env) startTrace(d time.Duration) error {
	if d < time.Minute || d%time.Minute != 0 {
		return wrongUse("A trace lasts whole minutes, such as 10m")
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	var t protocol.Trace
	if err := c.Ask("trace", protocol.TraceFields{Minutes: int(d.Minutes())}, &t); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "Logging every step until %s: journalctl --user -u pigeond -f\n", time.UnixMilli(t.Until).Format("15:04"))
	return nil
}

// ask fills in what the daemon says.
func (s *statusJSON) ask() error {
	c, err := dial()
	if err != nil {
		return err
	}
	defer c.Close()
	s.Running = true
	s.Version = c.Daemon.Version
	s.Restart = s.Version != s.Command
	if s.Restart {
		return nil // it may answer in another way
	}
	if c.Daemon.Error != nil {
		return c.Daemon.Error
	}
	s.Daemon = &protocol.Status{}
	return c.Ask("status", nil, s.Daemon)
}

func (s *statusJSON) print(e *env) {
	fmt.Fprintf(e.out, "Pigeon is running, version %s\n", s.Version)
	if s.Restart {
		fmt.Fprintf(e.out, "This command has version %s\n", s.Command)
		return
	}
	for _, a := range s.Daemon.Accounts {
		fmt.Fprintf(e.out, "%s (%s): %s\n", text.Line(a.Name), a.ID, text.Line(a.Text))
		if a.Server != "" {
			fmt.Fprintf(e.out, "  The server says: %s\n", text.Line(a.Server))
		}
		if a.NeedsYou {
			fmt.Fprintf(e.out, "  To go on: pigeon account set %s password\n", forShell(a))
		}
	}
	if p := s.Daemon.Panel; p != nil {
		qt := ""
		if p.Qt != "" {
			qt = ", Qt " + p.Qt
		}
		fmt.Fprintf(e.out, "Panel: Quickshell %s%s\n", text.Line(p.Quickshell), text.Line(qt))
	}
	if s.Daemon.Silence.Text != "" {
		fmt.Fprintf(e.out, "Popups wait: %s\n", s.Daemon.Silence.Text)
	}
	for _, p := range s.Daemon.Problems {
		fmt.Fprintln(e.out, text.Line(p.Text))
	}
}

// outcome turns what was found into the exit code.
func (s *statusJSON) outcome() error {
	if s.Restart {
		return &coded{exitNeedsYou, updateHint}
	}
	for _, a := range s.Daemon.Accounts {
		if a.NeedsYou {
			return &coded{code: exitNeedsYou}
		}
	}
	for _, p := range s.Daemon.Problems {
		if p.NeedsYou {
			return &coded{code: exitNeedsYou}
		}
	}
	return nil
}

// inShell matches names that a shell takes as they are.
var inShell = regexp.MustCompile(`^[A-Za-z0-9@._+][A-Za-z0-9@._+-]*$`)

// forShell is how to name an account in a command that the user can copy.
func forShell(a protocol.AccountState) string {
	if inShell.MatchString(a.Name) {
		return a.Name
	}
	return a.ID
}
