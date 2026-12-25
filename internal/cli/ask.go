// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/text"
)

// terminal returns the terminal that the user types in, or nil for a script.
func (e *env) terminal() *os.File {
	if f, ok := e.in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return f
	}
	return nil
}

// askFor asks for one setting. In a script only secrets are read, from standard
// input. Everything else has to be an argument, so that nothing is guessed.
func (e *env) askFor(f protocol.FormField) (string, error) {
	if e.terminal() == nil && !f.Secret {
		switch {
		case f.Value != "":
			return "", wrongUse("%s is missing. Pigeon suggests %s=%s", f.Label, f.Name, f.Value)
		case f.Optional:
			return "", nil
		}
		return "", wrongUse("%s is missing. Add %s=...", f.Label, f.Name)
	}
	if f.Secret {
		return e.readSecret(f.Label + ": ")
	}
	if e.terminal() != nil {
		label := f.Label
		if f.Hint != "" {
			label += " (" + f.Hint + ")"
		}
		if f.Optional {
			label += ", may stay empty"
		}
		if f.Value != "" {
			label += " [" + text.Line(f.Value) + "]"
		}
		fmt.Fprint(e.err, label+": ")
	}
	value, err := e.readLine()
	if err != nil {
		return "", err
	}
	if value == "" {
		value = f.Value
	}
	return value, nil
}

// readSecret shows a label and reads a line. In a terminal the typing isn't
// shown, from before the label appears.
func (e *env) readSecret(label string) (string, error) {
	t := e.terminal()
	if t == nil {
		return e.readLine()
	}
	fd := int(t.Fd())
	before, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", err
	}
	silent := *before
	silent.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &silent); err != nil {
		return "", err
	}
	restore := func() {
		unix.IoctlSetTermios(fd, unix.TCSETS, before)
		fmt.Fprintln(e.err)
	}
	defer restore()
	// Ctrl+C must not leave the terminal silent.
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)
	go func() {
		<-interrupted
		restore()
		os.Exit(exitFailed)
	}()
	fmt.Fprint(e.err, label)
	return e.readLine()
}

func (e *env) readLine() (string, error) {
	// Byte by byte, because the next question reads on from here.
	var line []byte
	b := make([]byte, 1)
	for {
		_, err := io.ReadFull(e.in, b)
		if errors.Is(err, io.EOF) && len(line) > 0 {
			break
		}
		if err != nil {
			return "", errors.New("the input ended too early")
		}
		if b[0] == '\n' {
			break
		}
		line = append(line, b[0])
	}
	return strings.TrimSuffix(string(line), "\r"), nil
}

// ask puts a question from the daemon to the user. In a script only --yes counts
// as an answer.
func (e *env) ask(q protocol.Confirm, yes bool) bool {
	e.problem("%s", q.Text)
	if yes {
		return true
	}
	if e.terminal() == nil {
		e.problem("Add --yes to say: %s", q.Yes)
		return false
	}
	fmt.Fprintf(e.err, "%s? [y/N] ", q.Yes)
	line, err := e.readLine()
	line = strings.ToLower(strings.TrimSpace(line))
	return err == nil && (line == "y" || line == "yes")
}
