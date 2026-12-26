// SPDX-License-Identifier: GPL-3.0-only

// Package fullclient hands one email over to the full client: aerc, or a command
// of the user's own. The message ID, the folder and the file names of an email
// are chosen by strangers, and aerc runs templates inside its commands, so only
// values that Safe accepts are ever put into one.
package fullclient

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/weak"
)

// Kind is what became of a hand-off.
type Kind string

const (
	Real      Kind = "real"       // the email itself is open
	Copy      Kind = "copy"       // a copy of it is open
	Unknown   Kind = "unknown"    // a command of the user's was started
	NotOpened Kind = "not_opened" // with a reason
)

// Result is the outcome of a hand-off.
type Result struct {
	Kind   Kind
	Reason string // for the user, when the email wasn't opened
}

// Email is the email to hand over. An empty value is one that it doesn't have.
type Email struct {
	MessageID string // without < and >
	Account   string // what the client calls the account
	Folder    string
	// Original returns the complete email. An error's text is shown to the user.
	Original func(context.Context) (io.ReadCloser, error)
}

// Settings are the preferences that a hand-off follows.
type Settings struct {
	Terminal []string // empty: xdg-terminal-exec
	Command  []string // empty: aerc
}

// client is one kind of full client.
type client interface {
	open(context.Context, Email) Result
}

// Handoff opens one email after the other.
type Handoff struct {
	// runtime is pigeon's private folder, and socket aerc's, beside it.
	runtime, socket string

	busy chan struct{}
	// silent is set once a started aerc had no socket, as with "disable-ipc".
	silent atomic.Bool

	// Shorter in tests.
	steps, answer, start, grace, delete time.Duration
	memoryBacked                        func(string) bool
}

// New uses pigeon's private folder, and removes what an earlier run left there.
func New(runtime string) *Handoff {
	h := &Handoff{
		runtime: runtime,
		socket:  filepath.Join(filepath.Dir(runtime), "aerc.sock"),
		busy:    make(chan struct{}, 1),
		steps:   clock.Real(10 * time.Second),
		answer:  clock.Real(2 * time.Second),
		start:   clock.Real(5 * time.Second),
		grace:   clock.Real(time.Second),
		delete:  clock.Real(time.Minute),

		memoryBacked: paths.MemoryBacked,
	}
	h.Clear()
	return h
}

// Clear removes every copy and answer.
func (h *Handoff) Clear() { os.RemoveAll(h.folder()) }

// folder holds the copies and aerc's answers.
func (h *Handoff) folder() string { return filepath.Join(h.runtime, "handoff") }

// Open hands the email over.
func (h *Handoff) Open(ctx context.Context, s Settings, e Email) Result {
	select {
	case h.busy <- struct{}{}:
		defer func() { <-h.busy }()
	default:
		return notOpened("Pigeon is still opening another email")
	}
	var c client = &aerc{h: h, terminal: s.Terminal}
	if len(s.Command) > 0 {
		c = &command{h: h, args: s.Command}
	}
	return c.open(ctx, e)
}

func notOpened(reason string) Result { return Result{NotOpened, reason} }

// Safe says whether a value may be put into a command: it can't be read as a
// template, as several arguments or as an option.
func Safe(v string) bool {
	if weak.Without(weak.PlainValues) {
		return v != ""
	}
	return v != "" && utf8.ValidString(v) && !strings.HasPrefix(v, "-") &&
		!strings.Contains(v, "{{") && !strings.Contains(v, "}}") &&
		!strings.ContainsAny(v, `"'`+"`"+`\`) &&
		!strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
}

// safeTab is Safe for ":ct", which reads a number as the place of a tab.
func safeTab(v string) bool {
	_, err := strconv.Atoi(v)
	return Safe(v) && err != nil
}
