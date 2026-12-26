// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// syncing is an account that syncs while a test asks it for things.
type syncing struct {
	provider.Account
	core *core
}

// start runs an account until the test ends.
func (s Service) start(t *testing.T, settings provider.Settings) syncing {
	t.Helper()
	account, err := s.Provider.Open(t.Context(), settings)
	if err != nil {
		t.Fatal(err)
	}
	c := newCore(t)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		account.Sync(ctx, nil, c)
		close(ended)
	}()
	t.Cleanup(func() {
		stop()
		<-ended
	})
	return syncing{account, c}
}

// id waits until a message is stored and returns its ID.
func (a syncing) id(t *testing.T, global string) provider.MessageID {
	t.Helper()
	// Without IDLE, new mail is only found every 30 seconds.
	testkit.EventuallyWithin(t, 45*time.Second, "the message is stored", func() bool { _, ok := a.core.find(global); return ok })
	m, _ := a.core.find(global)
	return m.ID
}

func (a syncing) body(t *testing.T, global string) provider.Body {
	t.Helper()
	body, err := a.Body(t.Context(), a.id(t, global))
	if err != nil {
		t.Fatalf("%s: %v", global, err)
	}
	return body
}

// put stores an email that has parts, and returns its Message-ID. rest is its
// header from Content-Type on, and everything after it.
func put(box *testkit.Mailbox, folder, name, rest string) string {
	id := testkit.Marker(name) + "@else.example"
	text := fmt.Sprintf("Message-ID: <%s>\r\nDate: Mon, 02 Mar 2026 10:00:00 +0000\r\nFrom: %s@else.example\r\nSubject: %s\r\nMIME-Version: 1.0\r\n%s",
		id, testkit.Marker("friend"), testkit.Marker(name), strings.ReplaceAll(rest, "\n", "\r\n"))
	box.PutRaw(folder, text, nil)
	return id
}

const picture = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// letter has everything a message can have.
const letter = `Content-Type: multipart/mixed; boundary=a

--a
Content-Type: multipart/alternative; boundary=b

--b
Content-Type: text/plain; charset=utf-8

plain version
--b
Content-Type: multipart/related; boundary=c

--c
Content-Type: text/html; charset=iso-8859-1
Content-Transfer-Encoding: quoted-printable

<p><b>Bold</b> caf=E9 <a href=3D"https://site.example/x">link</a></p><img s=
rc=3D"cid:dot@else.example" alt=3D"a dot">
--c
Content-Type: image/png
Content-Transfer-Encoding: base64
Content-ID: <dot@else.example>

` + picture + `
--c--
--b--
--a
Content-Type: text/plain; charset=utf-8

the footer of a list
--a
Content-Type: application/pdf
Content-Disposition: attachment; filename*0*=utf-8''caf%C3%A9%20; filename*1*=menu.pdf
Content-Transfer-Encoding: base64

JVBERi0xLjQK
--a
Content-Type: text/plain; name="=?iso-8859-1?Q?notes_=E9.txt?="
Content-Disposition: attachment

not part of the text
--a
Content-Type: message/rfc822

Subject: forwarded

not part of the text either
--a--
`

const invitation = `Content-Type: multipart/alternative; boundary=a

--a
Content-Type: text/plain; charset=utf-8
Content-Transfer-Encoding: base64

WW91IGFyZSBpbnZpdGVkIPCfjok=
--a
Content-Type: text/calendar; charset=utf-8; method=REQUEST

BEGIN:VCALENDAR
END:VCALENDAR
--a--
`

func (s Service) texts(t *testing.T, user string, box *testkit.Mailbox) {
	box.Create(s.sent())
	everything := put(box, "INBOX", "everything", letter)
	invited := put(box, "INBOX", "invited", invitation)
	empty := put(box, "INBOX", "empty", "Content-Type: text/plain\n\n")
	onlyFile := put(box, "INBOX", "file", "Content-Type: application/zip; name=a.zip\nContent-Transfer-Encoding: base64\n\nUEsFBgAAAAA=\n")
	mine := put(box, s.sent(), "mine", "Content-Type: text/plain; charset=utf-8\n\nwhat I wrote\n")
	before := map[string]map[string]bool{"INBOX": box.State("INBOX"), s.sent(): box.State(s.sent())}
	a := s.start(t, s.Settings(user))

	b := a.body(t, everything)
	for _, want := range []string{"Bold café link", "the footer of a list"} {
		if !strings.Contains(b.Text, want) {
			t.Errorf("%q is missing in %q", want, b.Text)
		}
	}
	if strings.Contains(b.Text, "not part") || strings.Contains(b.Text, "plain version") || b.Converter == 0 || b.Unreadable {
		t.Errorf("the text is %q", b.Text)
	}
	if len(b.Links) != 1 || b.Links[0].URL != "https://site.example/x" {
		t.Errorf("links: %+v", b.Links)
	}
	files := map[string]provider.Attachment{}
	for _, f := range b.Attachments {
		files[f.Name] = f
	}
	if len(b.Attachments) != 4 || files["café menu.pdf"].Type != "application/pdf" || files["notes é.txt"].Part == "" || !files[""].Inline && len(files) != 3 {
		t.Errorf("attachments: %+v", b.Attachments)
	}
	var shown []string
	for _, block := range b.Blocks {
		if block.Picture != nil && block.Picture.Part != "" {
			shown = append(shown, block.Picture.Part)
		}
	}
	if len(shown) != 1 {
		t.Errorf("the picture isn't shown: %+v", b.Blocks)
	}

	if b := a.body(t, invited); b.Text != "You are invited 🎉" || !strings.Contains(string(b.Calendar), "BEGIN:VCALENDAR") || len(b.Attachments) != 0 {
		t.Errorf("an invitation gives %+v", b)
	}
	if b := a.body(t, empty); b.Text != "" || len(b.Blocks) != 0 || b.Unreadable {
		t.Errorf("an empty email gives %+v", b)
	}
	if b := a.body(t, onlyFile); b.Text != "" || len(b.Attachments) != 1 || b.Attachments[0].Name != "a.zip" {
		t.Errorf("a file alone gives %+v", b)
	}
	if b := a.body(t, mine); b.Text != "what I wrote" {
		t.Errorf("sent mail gives %+v", b)
	}

	// A message that arrives while the folder is open on that connection.
	later := put(box, "INBOX", "later", "Content-Type: text/plain\n\nlater on\n")
	if b := a.body(t, later); b.Text != "later on" {
		t.Errorf("a later message gives %+v", b)
	}
	before["INBOX"][later] = false
	gone := a.id(t, empty)
	box.Delete("INBOX", empty)
	delete(before["INBOX"], empty)
	if b, err := a.Body(t.Context(), gone); err == nil {
		t.Errorf("a deleted message gives %+v", b)
	}
	if _, err := a.Body(t.Context(), "no such message"); err == nil {
		t.Error("an unknown message has a text")
	}

	// The complete message, for the full client. It stays unread as well.
	if !slices.Contains(a.Supports(), provider.FeatureOriginal) {
		t.Error("whole messages aren't declared as supported")
	}
	raw := original(t, a, a.id(t, everything))
	for _, want := range []string{"Message-ID: <" + everything + ">\r\n", "Content-Disposition: attachment", "--a--"} {
		if !strings.Contains(raw, want) {
			t.Errorf("%q is missing in the whole message:\n%s", want, raw)
		}
	}
	// One that is larger than what a text part may be comes whole.
	large := put(box, "INBOX", "large", "Content-Type: text/plain\n\n"+strings.Repeat(strings.Repeat("x", 70)+"\n", 240_000)+"the end\n")
	if raw := original(t, a, a.id(t, large)); !strings.Contains(raw, "the end") {
		t.Errorf("a large message ends early, after %d bytes", len(raw))
	}
	before["INBOX"][large] = false
	if _, err := a.Original(t.Context(), gone); err == nil {
		t.Error("a deleted message can be had")
	}

	for folder, want := range before {
		if state := box.State(folder); !maps.Equal(state, want) {
			t.Errorf("fetching changed %s: %v", folder, state)
		}
	}
}

func original(t *testing.T, a syncing, m provider.MessageID) string {
	t.Helper()
	r, err := a.Original(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// RefusedOnce tests that a password that stopped working is sent once, not once
// per connection, also when it is the connection for texts that finds out.
// refuse changes the password on the server, and tries says how often it was
// sent since.
func RefusedOnce(t *testing.T, s Service, user string, settings provider.Settings, refuse func(), tries func() int) {
	t.Helper()
	box := s.Dovecot.Mailbox(t, user)
	id := box.Put("INBOX", testkit.Mail{})
	a := s.start(t, settings)
	message := a.id(t, id)
	refuse()
	if _, err := a.Body(t.Context(), message); !errors.Is(err, provider.ErrSignIn) {
		t.Errorf("got %v", err)
	}
	testkit.Eventually(t, "the account stops", func() bool {
		a.core.mu.Lock()
		defer a.core.mu.Unlock()
		return a.core.status == provider.SignInRefused
	})
	a.Wake()
	if _, err := a.Body(t.Context(), message); err == nil {
		t.Error("a stopped account fetched a text")
	}
	testkit.Eventually(t, "the password was tried", func() bool { return tries() > 0 })
	if n := tries(); n != 1 {
		t.Errorf("the password was sent %d times", n)
	}
}

// TooMany tests that Gmail's limit on connections isn't taken for a wrong
// password when the connection for texts runs into it.
func TooMany(t *testing.T, s Service, g *testkit.Gmail) {
	t.Helper()
	box := g.Dovecot.Mailbox(t, "toomany")
	id := box.Put("INBOX", testkit.Mail{})
	a := s.start(t, s.Settings("toomany"))
	message := a.id(t, id)
	// Both connections that sync are open, so only the third one is refused.
	testkit.Eventually(t, "its thread is asked for", func() bool { open, _ := g.Second(); return open == 1 })
	g.Refuse(testkit.GmailTooMany)
	defer g.Refuse("")
	before := g.Refused()
	for range 3 {
		if _, err := a.Body(t.Context(), message); !errors.Is(err, provider.ErrOffline) || errors.Is(err, provider.ErrSignIn) {
			t.Errorf("got %v", err)
		}
	}
	// It doesn't try again at once.
	if n := g.Refused() - before; n != 1 {
		t.Errorf("%d tries", n)
	}
	a.core.mu.Lock()
	status := a.core.status
	a.core.mu.Unlock()
	if status != provider.Online {
		t.Errorf("the status is %v", status)
	}
	g.Refuse("")
	testkit.Eventually(t, "it works again", func() bool { _, err := a.Body(t.Context(), message); return err == nil })
}
