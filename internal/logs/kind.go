// SPDX-License-Identifier: GPL-3.0-only

package logs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"syscall"
)

// Kinder is an error that names its own kind. The name must be a fixed word.
type Kinder interface{ LogKind() string }

var known = []struct {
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
	var own Kinder
	if errors.As(err, &own) {
		return own.LogKind()
	}
	for _, k := range known {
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
	// The outer types say nothing, so name the innermost.
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}
