// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bytes"
	"errors"
	"net"
	"strconv"

	"github.com/franckKyete/pigeon/internal/logs"
)

// The library reads a message's structure by calling itself for every level, and
// keeps each answer in memory. A stack that overflows ends the whole daemon, so
// what a server sends is bounded before the library reads it. Mail has a few
// dozen levels at most.
const (
	maxNesting = 500
	maxAnswer  = 32 << 20 // of one answer, without its literals
	maxLiteral = 64 << 20 // far above what is asked for
)

var errTooMuch = logs.Known(errors.New("a server's answer is nested too deeply or too long"))

// bounded ends a connection on which an answer goes beyond the limits above.
type bounded struct {
	net.Conn

	depth, size    int
	quoted, escape bool
	literal        int64  // bytes of a literal that are still to come
	start          []byte // of the line, which says whether it is only words
	brace          []byte // of a literal's length, from the { on
	err            error
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	n, err := b.Conn.Read(p)
	for i := 0; i < n; i++ {
		if b.literal > 0 {
			skip := int(min(b.literal, int64(n-i)))
			b.literal -= int64(skip)
			i += skip - 1
			continue
		}
		if !b.take(p[i]) {
			b.err = errTooMuch
			if p, ok := b.Conn.(*patient); ok {
				p.giveUp() // what follows is not the connection's fault
			}
			b.Conn.Close()
			return i, b.err
		}
	}
	return n, err
}

// take reads one byte outside of literals.
func (b *bounded) take(c byte) bool {
	if b.size++; b.size > maxAnswer {
		return false
	}
	if len(b.start) < 32 {
		b.start = append(b.start, c)
	}
	if c == '\n' {
		length, ok := bytes.CutSuffix(b.brace, []byte("}\r"))
		b.brace, b.start = b.brace[:0], b.start[:0]
		b.quoted, b.escape = false, false
		if ok && len(length) > 0 {
			size, err := strconv.ParseInt(string(length[1:]), 10, 64)
			if err != nil || size > maxLiteral {
				return false
			}
			b.literal = size
			return true // the answer goes on after it
		}
		b.depth, b.size = 0, 0
		return true
	}
	if b.quoted {
		switch {
		case b.escape:
			b.escape = false
		case c == '\\':
			b.escape = true
		case c == '"':
			b.quoted = false
		}
		return true
	}
	switch {
	case c == '{':
		// In the words of a server a brace announces nothing.
		if !onlyWords(b.start) {
			b.brace = append(b.brace[:0], c)
		}
		return true
	case len(b.brace) > 0 && len(b.brace) < 24 && (c >= '0' && c <= '9' || c == '}' || c == '\r'):
		b.brace = append(b.brace, c)
		return true
	}
	b.brace = b.brace[:0]
	switch c {
	case '"':
		b.quoted = true
	case '(':
		b.depth++
		return b.depth <= maxNesting
	case ')':
		b.depth--
	}
	return true
}

// onlyWords says whether a line is a status or a continuation, which end in text
// for people.
func onlyWords(start []byte) bool {
	if len(start) > 0 && start[0] == '+' {
		return true
	}
	fields := bytes.Fields(start)
	if len(fields) < 2 {
		return false
	}
	switch string(bytes.ToUpper(fields[1])) {
	case "OK", "NO", "BAD", "BYE", "PREAUTH":
		return true
	}
	return false
}
