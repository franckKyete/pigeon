// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/franckKyete/pigeon/internal/protocol"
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
		case strings.HasSuffix(f.Hint, "May stay empty"):
			return "", nil
		}
		return "", wrongUse("%s is missing. Add %s=...", f.Label, f.Name)
	}
	if e.terminal() != nil {
		label := f.Label
		if f.Hint != "" {
			label += " (" + f.Hint + ")"
		}
		if f.Value != "" {
			label += " [" + plain(f.Value) + "]"
		}
		fmt.Fprint(e.err, label+": ")
	}
	value, err := e.readLine(f.Secret)
	if err != nil {
		return "", err
	}
	if value == "" {
		value = f.Value
	}
	return value, nil
}

func (e *env) readLine(secret bool) (string, error) {
	if t := e.terminal(); t != nil && secret {
		b, err := term.ReadPassword(int(t.Fd()))
		fmt.Fprintln(e.err)
		return string(b), err
	}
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
	line, err := e.readLine(false)
	line = strings.ToLower(strings.TrimSpace(line))
	return err == nil && (line == "y" || line == "yes")
}
