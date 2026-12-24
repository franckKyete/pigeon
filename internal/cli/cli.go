// SPDX-License-Identifier: GPL-3.0-only

// Package cli is the pigeon command.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unicode"

	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/version"
)

// Exit codes, for scripts.
const (
	exitDone       = 0
	exitFailed     = 1
	exitWrongUse   = 2
	exitNotRunning = 3
	exitNeedsYou   = 4
)

const updateHint = "Restart pigeon to finish the update"

// env is what a command works with.
type env struct {
	in       io.Reader
	out, err io.Writer
}

// problem prints to the error output. The text may come from a server.
func (e *env) problem(format string, a ...any) {
	for line := range strings.Lines(fmt.Sprintf(format, a...)) {
		fmt.Fprintln(e.err, plain(line))
	}
}

// command is one word after "pigeon".
type command struct {
	name  string
	usage string // its arguments
	about string
	run   func(e *env, args []string) error
}

func commands() []command {
	return []command{
		accountCommand,
		statusCommand,
		configCommand,
	}
}

// coded is an error with its own exit code. An empty text was already explained.
type coded struct {
	code int
	text string
}

func (c *coded) Error() string { return c.text }

func wrongUse(format string, a ...any) error {
	return &coded{exitWrongUse, fmt.Sprintf(format, a...)}
}

// Run carries out one command and returns the exit code.
func Run(args []string, in io.Reader, out, errOut io.Writer) int {
	e := &env{in, out, errOut}
	if len(args) == 0 {
		printUsage(errOut)
		return exitWrongUse
	}
	switch args[0] {
	case "help", "-h", "--help":
		printUsage(out)
		return exitDone
	case "--version":
		fmt.Fprintln(out, "pigeon", version.String())
		return exitDone
	}
	for _, c := range commands() {
		if c.name == args[0] {
			return e.exitCode(c.run(e, args[1:]))
		}
	}
	e.problem("Pigeon has no command %q. Try pigeon help", args[0])
	return exitWrongUse
}

func (e *env) exitCode(err error) int {
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return exitDone
	}
	if err.Error() != "" {
		e.problem("%s", err)
	}
	var p *protocol.Error
	if errors.As(err, &p) && p.Server != "" {
		e.problem("The server says: %s", p.Server)
	}
	var c *coded
	if errors.As(err, &c) {
		return c.code
	}
	if p != nil && (p.Kind == protocol.Locked || p.Kind == protocol.SignIn) || errors.Is(err, protocol.ErrDeclined) {
		return exitNeedsYou
	}
	return exitFailed
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	for _, c := range commands() {
		fmt.Fprintf(w, "  pigeon %-34s %s\n", strings.TrimSpace(c.name+" "+c.usage), c.about)
	}
	fmt.Fprintln(w, "\nExit codes: 0 done, 1 failed, 2 wrong use, 3 not running, 4 needs you")
}

// parseFlags reads options and returns the other arguments. Options may stand
// before or after them.
func (e *env) parseFlags(c string, args []string, define func(*flag.FlagSet)) ([]string, error) {
	f := flag.NewFlagSet("pigeon "+c, flag.ContinueOnError)
	f.SetOutput(e.err)
	define(f)
	var rest []string
	for {
		if err := f.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, &coded{code: exitWrongUse} // flag has explained it
		}
		if f.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, f.Arg(0))
		args = f.Args()[1:]
	}
}

// plain makes a text from outside safe to print: no control characters, which
// could change the terminal.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// notRunning explains why the daemon can't be reached.
type notRunning struct{ crashed bool }

func (n notRunning) Error() string {
	if n.crashed {
		return "Pigeon isn't running. It stopped unexpectedly: journalctl --user -u pigeond"
	}
	return "Pigeon isn't running"
}

// dial connects to the daemon, whatever its version is.
func dial() (*protocol.Client, error) {
	p, err := paths.FromEnv()
	if err != nil {
		return nil, err
	}
	c, err := protocol.Dial(p.Socket(), version.String())
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, notRunning{}
	case errors.Is(err, syscall.ECONNREFUSED):
		// A daemon that stops normally removes its socket.
		return nil, notRunning{crashed: true}
	}
	return c, err
}

// connect is dial for every command that needs a daemon of the same version.
func connect() (*protocol.Client, error) {
	c, err := dial()
	var n notRunning
	if errors.As(err, &n) {
		return nil, &coded{exitNotRunning, n.Error()}
	}
	if err != nil {
		return nil, err
	}
	if c.Daemon.Version != version.String() {
		c.Close()
		return nil, &coded{exitNeedsYou, updateHint}
	}
	if c.Daemon.Error != nil {
		c.Close()
		return nil, c.Daemon.Error
	}
	return c, nil
}
