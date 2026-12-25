// SPDX-License-Identifier: GPL-3.0-only

package gmail

import (
	"errors"
	"io"
	"maps"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestFolderNames(t *testing.T) {
	for name, want := range map[string]string{
		"INBOX":            `"INBOX"`,
		"[Gmail]/All Mail": `"[Gmail]/All Mail"`,
		"R&D":              `"R&-D"`,
		`a"b\c`:            `"a\"b\\c"`,
		"Entwürfe":         `"Entw&APw-rfe"`,
		"日本語":              `"&ZeVnLIqe-"`,
		"😀/a\r\nb":         `"&2D3eAA-/a&AA0ACg-b"`,
	} {
		if got := quote(encode(name)); got != want {
			t.Errorf("%q gives %s, want %s", name, got, want)
		}
	}
}

// Whatever a server says, the client gives an answer or an error.
func TestStrangeAnswers(t *testing.T) {
	const examine, fetch = "* OK [UIDVALIDITY 7] fine\r\ng1 OK [READ-ONLY] done\r\n", "g2 OK done\r\n"
	for name, c := range map[string]struct {
		says string
		want map[imap.UID]uint64
		err  error
	}{
		"in any order":       {examine + "* 1 FETCH (X-GM-THRID 12 UID 1)\r\n* 2 FETCH (UID 2 FLAGS (\\Seen) X-GM-THRID 18446744073709551615)\r\n" + fetch, map[imap.UID]uint64{1: 12, 2: 1<<64 - 1}, nil},
		"not asked for":      {examine + "* 9 EXISTS\r\n* 1 FETCH (FLAGS (\\Seen))\r\n* 3 FETCH (X-GM-THRID 12 UID 3)\r\n" + fetch, map[imap.UID]uint64{}, nil},
		"in a literal":       {examine + "* 1 FETCH (X {31}\r\n X-GM-THRID 5 UID 1)\r\ng2 OK no \r\n)\r\n" + fetch, map[imap.UID]uint64{}, nil},
		"some unreadable":    {examine + "* 1 FETCH (X-GM-THRID 12 UID 1)\r\ng2 NO Some messages could not be FETCHed (Failure)\r\n", map[imap.UID]uint64{1: 12}, nil},
		"numbered anew":      {"* OK [UIDVALIDITY 8] fine\r\ng1 OK done\r\n", nil, nil},
		"the folder is gone": {"g1 NO [NONEXISTENT] " + testkit.Marker("folder") + "\r\n", nil, nil},
		"too large":          {examine + "* 1 FETCH (X-GM-THRID 99999999999999999999 UID 1)\r\n", nil, errStrange},
		"a huge literal":     {examine + "* 1 FETCH (X {99999999999}\r\n", nil, errStrange},
		"an endless line":    {examine + strings.Repeat("x", maxAnswer+5000), nil, errStrange},
		"goodbye":            {examine + "* BYE see you\r\n", nil, io.EOF},
		"nothing":            {examine, nil, io.EOF},
		"another status":     {"g1 MAYBE\r\n", nil, errStrange},
	} {
		t.Run(name, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			ours, err := net.Dial("tcp", l.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer ours.Close()
			theirs, err := l.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer theirs.Close()
			go func() {
				io.WriteString(theirs, "* OK hello\r\n+ \r\ng1 OK welcome\r\n")
				io.WriteString(theirs, strings.NewReplacer("g1 ", "g2 ", "g2 ", "g3 ").Replace(c.says))
				theirs.(*net.TCPConn).CloseWrite()
			}()
			client, err := signIn(ours, "user", "password")
			if err != nil {
				t.Fatal(err)
			}
			got, err := client.Of("a", 7, []imap.UID{1, 2})
			if !errors.Is(err, c.err) || err == nil && !maps.Equal(got, c.want) {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
}
