// SPDX-License-Identifier: GPL-3.0-only

package logs

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"
)

// Go starts a goroutine whose crash is logged without the text of the panic.
func Go(f func()) {
	go func() {
		defer Crash()
		f()
	}()
}

// Crash is deferred at the top of a goroutine. It logs the kind of the panic
// and where it happened, and ends the program. Go's own message would quote the
// panic's text, which can contain mail.
func Crash() {
	r := recover()
	if r == nil {
		return
	}
	kind := fmt.Sprintf("%T", r)
	if err, ok := r.(error); ok {
		kind = KindOf(err)
	}
	logger.Load().LogAttrs(context.Background(), slog.LevelError, "crashed", slog.String("error", kind))
	os.Stderr.WriteString(withoutPanicText(string(debug.Stack())))
	os.Exit(2)
}

// withoutPanicText drops the line of a stack trace that repeats the panic value.
func withoutPanicText(stack string) string {
	lines := strings.Split(stack, "\n")
	kept := lines[:0]
	for _, l := range lines {
		if !strings.HasPrefix(l, "panic(") {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}
