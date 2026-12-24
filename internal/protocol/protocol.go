// SPDX-License-Identifier: GPL-3.0-only

// Package protocol is the format spoken on the local socket: one line of JSON
// per message. The daemon and the command share it.
package protocol

import (
	"encoding/json"
	"time"
)

// Format is the number of the format. Number 0 promises nothing.
const Format = 0

const (
	// MaxRequest is the longest line the daemon accepts.
	MaxRequest = 4 << 20
	// MaxReply is the longest line the daemon sends.
	MaxReply = 1 << 20
)

// Hello is the first line from both sides.
type Hello struct {
	Hello   *int   `json:"hello"`
	Version string `json:"version"`
	Access  string `json:"access,omitempty"` // from the daemon only
	Error   *Error `json:"error,omitempty"`  // from the daemon only
}

// NewHello introduces this program.
func NewHello(version string) Hello {
	format := Format
	return Hello{Hello: &format, Version: version}
}

// Reply answers one request.
type Reply struct {
	ID    int64           `json:"id"`
	OK    json.RawMessage `json:"ok,omitempty"`
	Error *Error          `json:"error,omitempty"`
	// Confirm is a question that the user has to answer first.
	Confirm *Confirm `json:"confirm,omitempty"`
}

// Confirm is a question. The same request again with its key means yes.
type Confirm struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	Yes  string `json:"yes"` // the words for the button
}

// Raw is a piece of JSON that was already written.
type Raw = json.RawMessage

// Watched is a line about something the client watches: first the whole state in
// All, then only what changed.
type Watched struct {
	Watch  int64    `json:"watch"`
	All    *[]Raw   `json:"all,omitempty"`
	Set    []Raw    `json:"set,omitempty"`
	Remove []string `json:"remove,omitempty"`
	More   bool     `json:"more,omitempty"`
}

// Kind tells programs what went wrong.
type Kind string

const (
	NotAllowed     Kind = "not_allowed"
	NotFound       Kind = "not_found"
	NotSupported   Kind = "not_supported"
	Changed        Kind = "changed"
	Offline        Kind = "offline"
	Locked         Kind = "locked"
	TooLarge       Kind = "too_large"
	BadRequest     Kind = "bad_request"
	UnknownRequest Kind = "unknown_request"
	SignIn         Kind = "sign_in" // the service refused the user name or the password
	Failed         Kind = "failed"
)

// Error is a problem, with a kind for programs and a text for people.
type Error struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
	// Server holds the words of a mail server, which can say anything.
	Server string `json:"server,omitempty"`
}

func (e *Error) Error() string { return e.Text }

// LogKind names the error in the log.
func (e *Error) LogKind() string { return string(e.Kind) }

// Millis is how times are sent: milliseconds since 1970.
func Millis(t time.Time) int64 { return t.UnixMilli() }
