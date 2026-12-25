// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestGuard(t *testing.T) {
	for _, c := range []struct {
		lines string // the last command decides
		ok    bool
	}{
		{"a NOOP", true}, {"a CAPABILITY", true}, {"a EXAMINE INBOX (CONDSTORE)", true}, {"a LIST \"\" *", true}, {"a LOGOUT", true},
		{"a UID SEARCH RETURN (ALL) UNDELETED", true}, {"a uid fetch 1:* (FLAGS UID) (CHANGEDSINCE 7)", true}, {"a FETCH 1 (BODY.PEEK[HEADER.FIELDS (From)] BINARY.PEEK[1])", true},
		{"a FETCH 1 (RFC822.SIZE RFC822.HEADER BODYSTRUCTURE)", true}, {"a FETCH 1:5,7 FLAGS", true}, {"a LOGIN x y", true}, {"a IDLE\nDONE\nb NOOP", true},
		{"a AUTHENTICATE PLAIN AGFiYw==\nb NOOP", true}, {"a AUTHENTICATE PLAIN\nAGFiYw==\nb NOOP", true},
		{"a LOGIN {3}\nx y {3}\nabc\nb NOOP", true}, {"a LOGIN {3+}\nx y {3+}\nabc", true},

		{"a SELECT INBOX", false}, {"a STORE 1 +FLAGS (\\Seen)", false}, {"a UID STORE 1 FLAGS ()", false}, {"a store 1 FLAGS ()", false},
		{"a COPY 1 x", false}, {"a UID COPY 1 x", false}, {"a MOVE 1 x", false}, {"a UID MOVE 1 x", false}, {"a UID EXPUNGE 1", false}, {"a EXPUNGE", false},
		{"a CLOSE", false}, {"a APPEND x {3}", false}, {"a CREATE x", false}, {"a DELETE x", false}, {"a RENAME x y", false}, {"a SUBSCRIBE x", false},
		{"a SETMETADATA x", false}, {"a X-UNKNOWN", false}, {"a", false}, {"", false}, {"a UID", false}, {"a  STORE 1", false}, {" STORE 1 x", false},
		{"a FETCH 1 BODY[]", false}, {"a FETCH 1 (FLAGS BODY[TEXT])", false}, {"a UID FETCH 1 (body[])", false}, {"a FETCH 1 RFC822", false}, {"a FETCH 1 (RFC822.TEXT)", false}, {"a FETCH 1 (BINARY[1])", false},
		{"a IDLE\nb STORE 1 x", false}, {"a IDLE\nDONE\nb STORE 1 x", false}, {"a AUTHENTICATE PLAIN\nb STORE 1 x", false},
		{"a NOOP {42}\nb STORE 1 x", false}, {"a EXAMINE {5}\nINBOX", false}, {"a UID SEARCH HEADER x {3}", false}, {"a NOOP x\rb STORE 1 x", false}, {"a NOOP \x00", false},
		{"a FETCH 1 (FLAGS) BODY[]", false}, {"a FETCH 1 (BODY.PEEK[TEXT] BODY[TEXT])", false}, {"a FETCH 1 ALL", false},
		{"a LOGIN {3}\nx y z\nb STORE 1 x", false}, {"a NOOP\nb NOOP\nc EXPUNGE", false},
	} {
		for _, size := range []int{1, 3, 1000} { // however the library cuts it
			ours, server := net.Pipe()
			got := make(chan string)
			go func() {
				b, _ := io.ReadAll(server)
				got <- string(b)
			}()
			g := &guard{Conn: ours}
			text := strings.ReplaceAll(c.lines, "\n", "\r\n") + "\r\n"
			var err error
			for rest := text; rest != "" && err == nil; {
				n := min(size, len(rest))
				_, err = g.Write([]byte(rest[:n]))
				rest = rest[n:]
			}
			ours.Close()
			sent := <-got
			if c.ok && (err != nil || sent != text) {
				t.Errorf("%q: refused with %v, sent %q", c.lines, err, sent)
			}
			if !c.ok {
				last := c.lines[strings.LastIndex(c.lines, "\n")+1:]
				if !errors.Is(err, errReadOnly) || last != "" && strings.Contains(sent, last+"\r\n") {
					t.Errorf("%q: got %v, sent %q", c.lines, err, sent)
				}
				if _, err := g.Write([]byte("z NOOP\r\n")); !errors.Is(err, errReadOnly) {
					t.Errorf("%q: usable after a refusal", c.lines)
				}
			}
		}
	}
}

// What the guard lets through must never be a changing command, however it is
// written.
func FuzzGuard(f *testing.F) {
	f.Add("a LOGIN {3}\r\nabc STORE\r\nb NOOP\r\n")
	f.Fuzz(func(t *testing.T, text string) {
		ours, server := net.Pipe()
		done := make(chan struct{})
		go func() { io.Copy(io.Discard, server); close(done) }()
		g := &guard{Conn: ours}
		if _, err := g.Write([]byte(text)); err == nil && g.literal == 0 && len(g.line) == 0 && len(g.command) == 0 && g.answering == nil {
			if _, err := g.Write([]byte("z UID STORE 1 +FLAGS (\\Deleted)\r\n")); err == nil {
				t.Errorf("a changing command went through after %q", text)
			}
		}
		ours.Close()
		<-done
	})
}

// A deliberately wrong command, sent through the real library to a real server.
func TestGuardOnARealServer(t *testing.T) {
	cert := testkit.SelfSigned(t)
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	box := dovecot.Mailbox(t, "guard")
	id := box.Put("INBOX", testkit.Mail{})
	server, err := receiving.parse(dovecot.TLS)
	if err != nil {
		t.Fatal(err)
	}
	a := account{receiving: server, receivingAccepted: noEncryption(server), user: box.Address, password: testkit.Password}
	for name, wrong := range map[string]func(*imapclient.Client) error{
		"mark as read": func(c *imapclient.Client) error {
			return c.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
		},
		"open for writing": func(c *imapclient.Client) error { _, err := c.Select("INBOX", nil).Wait(); return err },
		"fetch the text": func(c *imapclient.Client) error {
			return c.Fetch(imap.UIDSetNum(1), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{{}}}).Close()
		},
		"expunge": func(c *imapclient.Client) error { return c.Expunge().Close() },
		"create":  func(c *imapclient.Client) error { return c.Create("new", nil).Wait() },
	} {
		s, err := openSession(t.Context(), a, newGate(), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.examine("INBOX"); err != nil {
			t.Fatal(err)
		}
		if err := s.conn.await(replyTime, func() error { return wrong(s.client) }); err == nil {
			t.Errorf("%s went through", name)
		}
		s.close()
	}
	// The client that tests an account is guarded as well.
	set := provider.Settings{
		provider.SettingAddress: box.Address, settingPassword: testkit.Password, settingReceiving: dovecot.TLS, settingReceivingAccepted: noEncryption(server),
		settingSending: testkit.StartSendingServer(t, &cert).TLS,
	}
	sender, _ := sending.parse(set[settingSending])
	set[settingSendingAccepted] = noEncryption(sender)
	err = check(t.Context(), set, Kind{}, func(c *imapclient.Client) error { return c.Create("new", nil).Wait() })
	if err == nil {
		t.Error("a changing command went through while testing an account")
	}
	if state := box.State("INBOX"); len(state) != 1 || state[id] {
		t.Errorf("the mailbox was changed: %v", state)
	}
	if n := len(box.Folders()); n != 1 {
		t.Errorf("there are %d folders", n)
	}
}
