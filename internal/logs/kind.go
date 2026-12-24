// SPDX-License-Identifier: GPL-3.0-only

package logs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"sync"
	"syscall"
)

// Kinder is an error that names its own kind. The name must be a fixed word.
type Kinder interface{ LogKind() string }

var (
	ownMu sync.RWMutex
	own   []error
)

// Known marks an error whose text was written in the source, so that the log may
// repeat it.
func Known(err error) error {
	ownMu.Lock()
	defer ownMu.Unlock()
	own = append(own, err)
	return err
}

func ownKind(err error) string {
	ownMu.RLock()
	defer ownMu.RUnlock()
	for _, k := range own {
		if errors.Is(err, k) {
			return k.Error()
		}
	}
	return ""
}

var library = []struct {
	err  error
	kind string
}{
	{context.Canceled, "cancelled"},
	{context.DeadlineExceeded, "timeout"},
	{io.EOF, "closed"},
	{io.ErrUnexpectedEOF, "closed early"},
	{net.ErrClosed, "closed here"},
}

// KindOf describes an error without its text.
func KindOf(err error) string {
	if err == nil {
		return "none"
	}
	var named Kinder
	if errors.As(err, &named) {
		return named.LogKind()
	}
	ours, cause := ownKind(err), libraryKind(err)
	switch {
	case ours != "" && cause != "":
		return ours + " (" + cause + ")"
	case ours != "":
		return ours
	case cause != "":
		return cause
	}
	// The outer types say nothing, so name the innermost.
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}

// libraryKind recognises common errors that aren't ours. It is empty for others.
func libraryKind(err error) string {
	for _, k := range library {
		if errors.Is(err, k.err) {
			return k.kind
		}
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return "name lookup"
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "timeout"
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "no such file"
	}
	var number syscall.Errno
	if errors.As(err, &number) {
		return fmt.Sprintf("errno %d", int(number))
	}
	return ""
}
