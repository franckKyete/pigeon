// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bytes"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/franckKyete/pigeon/internal/logs"
)

// errReadOnly means that some code tried to change the mailbox.
var errReadOnly = logs.Known(errors.New("command refused by the read-only guard"))

// guard sits on a connection, below the mail library and all of pigeon's code,
// and lets only commands through that can't change a mailbox. What it doesn't
// know, it refuses. The connection ends with the first refusal.
type guard struct {
	net.Conn

	mu      sync.Mutex
	line    []byte // the current line, until it is complete
	command []byte // all lines of the current command, without literals
	literal int64  // bytes of a literal that are still to come
	// answering is set when the next line belongs to a command that was already
	// let through.
	answering func(line string) bool
	broken    bool
}

// harmless commands may have any arguments.
var harmless = map[string]bool{
	"CAPABILITY": true, "NOOP": true, "ID": true, "ENABLE": true, "LOGIN": true, "LOGOUT": true,
	"EXAMINE": true, "UNSELECT": true, "LIST": true, "NAMESPACE": true, "STATUS": true, "SEARCH": true,
}

// maxLine is more than any command of pigeon needs.
const maxLine = 1 << 20

func (g *guard) Write(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.broken {
		return 0, errReadOnly
	}
	var pass []byte
	for rest := p; len(rest) > 0; {
		if g.literal > 0 {
			n := min(g.literal, int64(len(rest)))
			pass, rest = append(pass, rest[:n]...), rest[n:]
			g.literal -= n
			continue
		}
		end := bytes.IndexByte(rest, '\n') + 1
		if end == 0 {
			g.line, rest = append(g.line, rest...), nil
			if len(g.line) > maxLine {
				return 0, g.refuse()
			}
			continue
		}
		g.line, rest = append(g.line, rest[:end]...), rest[end:]
		if !g.allow() {
			return 0, g.refuse()
		}
		pass = append(pass, g.line...)
		g.line = nil
	}
	if len(pass) > 0 {
		if _, err := g.Conn.Write(pass); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (g *guard) refuse() error {
	g.broken = true
	g.Conn.Close()
	return errReadOnly
}

var literalEnd = regexp.MustCompile(`\{(\d+)\+?\}$`)

// allow judges a complete line. For a line that announces a literal, the command
// up to there is judged, and once more when the rest has come.
func (g *guard) allow() bool {
	line := strings.TrimRight(string(g.line), "\r\n")
	if g.answering != nil {
		ok := g.answering(line)
		g.answering = nil
		return ok
	}
	g.command = append(g.command, line...)
	complete := true
	if m := literalEnd.FindStringSubmatch(line); m != nil {
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return false
		}
		g.literal, complete = n, false
	}
	command := string(g.command)
	if complete {
		g.command = nil
	}
	return g.allowCommand(command, complete)
}

func (g *guard) allowCommand(command string, complete bool) bool {
	_, rest, ok := strings.Cut(command, " ") // the tag comes first
	name, arguments, _ := strings.Cut(rest, " ")
	name = strings.ToUpper(name)
	if name == "UID" {
		name, arguments, _ = strings.Cut(arguments, " ")
		name = strings.ToUpper(name)
		ok = ok && (name == "FETCH" || name == "SEARCH")
	}
	switch {
	case !ok:
		return false
	case harmless[name]:
		return true
	case name == "FETCH":
		return !marksRead(arguments)
	case name == "IDLE":
		g.answering = func(line string) bool { return strings.EqualFold(line, "DONE") }
		return complete
	case name == "AUTHENTICATE":
		if len(strings.Fields(arguments)) == 1 { // the password follows on a line of its own
			g.answering = isBase64
		}
		return complete
	}
	return false
}

// readsText matches the parts of a FETCH that mark a message as read. The same
// with PEEK doesn't.
var readsText = regexp.MustCompile(`(?i)(^|[ (])(BODY\[|BINARY\[|RFC822([ )]|$)|RFC822\.TEXT)`)

func marksRead(fetch string) bool { return readsText.MatchString(fetch) }

func isBase64(line string) bool {
	return line == "*" || strings.Trim(line, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=") == ""
}
