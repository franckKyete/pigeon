// SPDX-License-Identifier: GPL-3.0-only

// Package prefs reads the preferences, the one text file that only the user
// edits.
package prefs

import "time"

// Prefs are the settings in use. Each field belongs to one entry in the table of
// settings, or to a few that are alike.
type Prefs struct {
	// MaxAge is how long stored mail is kept.
	MaxAge time.Duration
	// MaxSize is how many bytes of stored text are kept at most.
	MaxSize int64
	// QuietHours has one span for each time.Weekday.
	QuietHours [7]Span
	// Terminal is the command that starts a terminal, for the full client. Empty
	// means xdg-terminal-exec.
	Terminal []string
	// Command is the user's own full client. Empty means aerc.
	Command []string
	// Keys are those of the panel.
	Keys Keys
}

// Span is a time of the day, in minutes after midnight, that belongs to the day
// it starts on. To can be 24 hours, and if it is smaller than From, the span ends
// on the next day. The zero value means never.
type Span struct{ From, To int }

// Default returns the settings of someone who has no file.
func Default() Prefs {
	var p Prefs
	if mistakes := p.read([]byte(Example())); len(mistakes) > 0 {
		panic("a default is wrong: " + mistakes[0].String())
	}
	return p
}
