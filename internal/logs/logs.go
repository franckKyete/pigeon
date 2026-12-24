// SPDX-License-Identifier: GPL-3.0-only

// Package logs writes pigeon's log. Its types make it hard to log something
// that belongs to the user: texts have to be written in the source code, and
// everything else is a number, a duration or the kind of an error.
package logs

import (
	"context"
	"io"
	"log"
	"log/slog"
	"os"
	"sync/atomic"
	"time"
)

// constant can only be filled by a text written in the source, because other
// packages can't name the type to convert a variable to it.
type constant string

// Attr is one detail of a log line.
type Attr struct{ a slog.Attr }

// Kind names a kind of thing, such as a kind of request.
func Kind(kind constant) Attr { return Attr{slog.String("kind", string(kind))} }

// Count is how many of something there are.
func Count(what constant, n int) Attr { return Attr{slog.Int(string(what), n)} }

// Took is how long something took.
func Took(d time.Duration) Attr {
	return Attr{slog.String("took", d.Round(time.Millisecond).String())}
}

// Version is the version of one of our programs.
func Version(v string) Attr { return Attr{slog.String("version", printable(v))} }

// Err is the kind of an error, never its text, because error texts quote
// addresses, file names and server replies.
func Err(err error) Attr { return Attr{slog.String("error", KindOf(err))} }

// Info logs an ordinary event.
func Info(event constant, attrs ...Attr) { write(slog.LevelInfo, event, attrs) }

// Warn logs a problem.
func Warn(event constant, attrs ...Attr) { write(slog.LevelWarn, event, attrs) }

var logger atomic.Pointer[slog.Logger]

func init() { To(os.Stderr) }

// To sends the log somewhere. The journal adds the time itself.
func To(w io.Writer) {
	logger.Store(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})))
}

// CatchLibraries replaces what libraries write to Go's standard log, which may
// quote anything, by the fact that they wrote.
func CatchLibraries() {
	log.SetFlags(0)
	log.SetOutput(libraryOutput{})
}

type libraryOutput struct{}

func (libraryOutput) Write(p []byte) (int, error) {
	Warn("a library reported something", Count("bytes", len(p)))
	return len(p), nil
}

func write(level slog.Level, event constant, attrs []Attr) {
	list := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		list[i] = a.a
	}
	logger.Load().LogAttrs(context.Background(), level, string(event), list...)
}

// printable keeps a version short and harmless, as another program sent it.
func printable(s string) string {
	b := []byte(s)
	if len(b) > 40 {
		b = b[:40]
	}
	for i, c := range b {
		if c != '.' && c != '-' && c != '+' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			b[i] = '?'
		}
	}
	return string(b)
}
