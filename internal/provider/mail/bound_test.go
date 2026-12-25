// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
)

// answering is a server that answers every command with the same text, and a
// client of it as pigeon makes them.
func answering(t *testing.T, text func() string) *session {
	t.Helper()
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	go func() {
		defer theirs.Close()
		fmt.Fprint(theirs, "* OK [CAPABILITY IMAP4rev1] hello\r\n")
		for lines := bufio.NewScanner(theirs); lines.Scan(); {
			tag, command, _ := strings.Cut(lines.Text(), " ")
			answer := ""
			if strings.HasPrefix(command, "UID FETCH") {
				answer = text()
			}
			if _, err := fmt.Fprintf(theirs, "%s%s OK done\r\n", answer, tag); err != nil {
				return
			}
		}
	}()
	conn := &patient{Conn: ours}
	client, err := signInReceiving(conn, account{user: "u", password: "p"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &session{client: client, conn: conn, stop: func() bool { return true }}
}

// A structure of millions of levels would overflow the stack and end the daemon.
func TestDeeplyNestedStructure(t *testing.T) {
	const levels = 3_000_000
	text := "* 1 FETCH (UID 1 BODYSTRUCTURE " + strings.Repeat("(", levels) +
		`"TEXT" "PLAIN" NIL NIL NIL "7BIT" 1 1` + strings.Repeat(` "MIXED")`, levels) + ")\r\n"
	s := answering(t, func() string { return text })
	_, err := s.message(1, &imap.FetchOptions{BodyStructure: &imap.FetchItemBodyStructure{Extended: true}})
	if err == nil || s.conn.broken() {
		t.Errorf("got %v", err)
	}
}

// What looks like nesting in quotes, literals and a server's words is none, and
// hides none that follows.
func TestNestingThatIsNone(t *testing.T) {
	many := strings.Repeat("(", 2*maxNesting)
	text := fmt.Sprintf("* OK x {100000}\r\n* 1 FETCH (UID 1 BODY[HEADER.FIELDS (SUBJECT)] {%d}\r\n%s BODYSTRUCTURE (\"TEXT\" \"PLAIN\" (\"NAME\" \"\\\"%s\") NIL NIL \"7BIT\" 1 1))\r\n",
		len(many), many, many)
	s := answering(t, func() string { return text })
	r, err := s.message(1, &imap.FetchOptions{})
	if err != nil || r.structure == nil {
		t.Errorf("got %v", err)
	}
	// After the words that end in a brace.
	text = "* OK x {100000}\r\n* 1 FETCH (BODYSTRUCTURE " + many + "\r\n"
	if _, err := s.message(1, &imap.FetchOptions{}); err == nil || s.conn.broken() {
		t.Errorf("deep nesting gives %v", err)
	}
}

// A server that ignores how much was asked for doesn't fill the memory.
func TestMoreThanAskedFor(t *testing.T) {
	long := strings.Repeat("x", maxEncoded+1000)
	s := answering(t, func() string {
		return fmt.Sprintf("* 1 FETCH (UID 1 BODY[HEADER.FIELDS (SUBJECT)] \"\\r\\n\" BODY[1] {%d}\r\n%s)\r\n", len(long), long)
	})
	r, err := s.message(1, &imap.FetchOptions{})
	if err != nil || len(r.parts["1"]) != maxEncoded {
		t.Errorf("%d bytes are kept: %v", len(r.parts["1"]), err)
	}
}
