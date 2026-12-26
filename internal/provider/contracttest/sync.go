// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func (s Service) sync(t *testing.T) {
	for name, test := range map[string]func(*testing.T, string, *testkit.Mailbox){
		"changes":       s.changes,
		"conversations": s.conversations,
		"copies":        s.copies,
		"age":           s.age,
		"folders":       s.foldersFound,
		"renumbered":    s.renumbered,
		"strange mail":  s.strange,
		"many":          s.many,
		"same ID":       s.sameID,
		"folder gone":   s.folderGone,
		"texts":         s.texts,
		"folder pages":  s.folderPages,
		"completing":    s.completing,
		"spam":          s.spamJoinsNothing,
		"search":        s.searching,
	} {
		t.Run(name, func(t *testing.T) {
			user := testUser(t.Name())
			test(t, user, s.Dovecot.Mailbox(t, user))
		})
	}
}

func (s Service) sent() string {
	if s.SentFolder != "" {
		return s.SentFolder
	}
	return "Sent"
}

// testUser makes a user name out of the name of a test.
func testUser(name string) string {
	return strings.NewReplacer("/", ".", "_", "", " ", "").Replace(name)
}

func (s Service) changes(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Create("Other")
	unread, read := box.Put("INBOX", testkit.Mail{}), box.Put("INBOX", testkit.Mail{Read: true})
	box.Put("Other", testkit.Mail{})
	s.catchUp(t, c, box, user)
	if len(c.arrived) != 0 {
		t.Errorf("the first sync announced %v", c.arrived)
	}
	if n, _ := c.count(); n != 2 {
		t.Errorf("%d messages are stored", n)
	}
	m, _ := c.find(unread)
	if !strings.Contains(m.Subject, testkit.Marker("subject")) || m.From.Address != testkit.Marker("friend")+"@else.example" ||
		len(m.To) != 1 || time.Since(m.Sent) > time.Hour {
		t.Errorf("a message was read as %+v", m)
	}
	if state := box.State("INBOX"); state[unread] || !state[read] {
		t.Error("fetching marked an email as read")
	}

	// While pigeon isn't running, all of this happens on another device.
	fresh, freshRead := box.Put("INBOX", testkit.Mail{}), box.Put("INBOX", testkit.Mail{Read: true})
	box.SetRead("INBOX", unread, true)
	box.SetRead("INBOX", read, false)
	s.catchUp(t, c, box, user)
	slices.Sort(c.arrived)
	if want := slices.Sorted(slices.Values([]string{fresh, freshRead})); !slices.Equal(c.arrived, want) {
		t.Errorf("arrived %v, want %v", c.arrived, want)
	}

	box.Delete("INBOX", unread)
	box.Move("INBOX", read, "Other")
	s.catchUp(t, c, box, user)
	if len(c.inbox()) != 2 {
		t.Errorf("the inbox has %v", c.inbox())
	}
	box.Move("Other", read, "INBOX")
	s.catchUp(t, c, box, user)

	// A batch that couldn't be stored comes again.
	last := box.Put("INBOX", testkit.Mail{})
	s.interrupted(t, &stopping{core: c}, user)
	s.catchUp(t, c, box, user)
	if _, ok := c.find(last); !ok {
		t.Error("a batch that couldn't be stored is lost")
	}

	// Nothing has changed, so nothing is stored.
	s.run(t, c, user, "the position is up to date", func() bool { return true })
	before := string(c.position)
	s.run(t, c, user, "one more round", func() bool { return true })
	if string(c.position) != before {
		t.Errorf("the position changed without a change:\n%s\n%s", before, c.position)
	}
}

func (s Service) conversations(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Create(s.sent())
	subject := testkit.Marker("same")
	first := box.Put("INBOX", testkit.Mail{Subject: subject})
	other := box.Put("INBOX", testkit.Mail{Subject: subject})
	reply := box.Put(s.sent(), testkit.Mail{Subject: "Re: " + subject, References: []string{first}, From: box.Address})
	renamed := box.Put("INBOX", testkit.Mail{Subject: testkit.Marker("renamed"), References: []string{first, reply}})
	// Its parent never arrived, only the parent's parent did.
	gap := box.Put("INBOX", testkit.Mail{References: []string{renamed, "missing@else.example"}})
	s.run(t, c, user, "all are there", func() bool { n, _ := c.count(); return n == 5 })
	key := c.conversation(first)
	together := []string{reply, renamed, gap}
	if s.OwnThreads {
		together = together[:1] // about another subject, the server may think differently
	}
	for _, id := range together {
		if c.conversation(id) != key {
			t.Errorf("%s isn't in the conversation it belongs to", id)
		}
	}
	if c.conversation(other) == key {
		t.Error("the same subject joined two conversations")
	}

	if s.OwnThreads {
		return
	}
	// Two conversations turn out to be one, also after a restart.
	joining := box.Put("INBOX", testkit.Mail{References: []string{other, gap}})
	s.run(t, c, user, "the joining message is there", func() bool { _, ok := c.find(joining); return ok })
	key = c.conversation(joining)
	for _, id := range []string{first, other, reply, renamed, gap} {
		if c.conversation(id) != key {
			t.Errorf("%s wasn't joined", id)
		}
	}
}

func (s Service) copies(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Create(s.sent())
	id := box.Put("INBOX", testkit.Mail{})
	box.Copy("INBOX", id, s.sent())
	box.Copy("INBOX", id, "INBOX")
	s.run(t, c, user, "all copies are found", func() bool { m, _ := c.find(id); return len(m.Places) == 3 })
	if n, _ := c.count(); n != 1 {
		t.Errorf("one email counts as %d", n)
	}
	box.Delete("INBOX", id)
	s.catchUp(t, c, box, user)
	if m, ok := c.find(id); !ok || m.InInbox || len(m.Places) != 1 {
		t.Errorf("after deleting it from the inbox: %+v", m)
	}
}

// Different emails can have the same Message-ID.
func (s Service) sameID(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	id := box.Put("INBOX", testkit.Mail{})
	box.Put("INBOX", testkit.Mail{ID: id, From: testkit.Marker("stranger") + " <s@else.example>"})
	s.run(t, c, user, "both are there", func() bool { n, _ := c.count(); return n == 2 })
}

func (s Service) folderGone(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Create(s.sent())
	inInbox, sent := box.Put("INBOX", testkit.Mail{}), box.Put(s.sent(), testkit.Mail{})
	s.run(t, c, user, "both are there", func() bool { n, _ := c.count(); return n == 2 })
	box.Remove(s.sent())
	box.Create("Archive")
	s.run(t, c, user, "the other one is dropped", func() bool { _, ok := c.find(sent); return !ok })
	if _, ok := c.find(inInbox); !ok {
		t.Error("the inbox lost its email")
	}
	if len(c.folders) != 2 {
		t.Errorf("the core knows the folders %v", c.folders)
	}
}

func (s Service) age(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Create(s.sent())
	old := time.Now().AddDate(0, 0, -200)
	inInbox := box.Put("INBOX", testkit.Mail{Date: old})
	box.Put(s.sent(), testkit.Mail{Date: old})
	recent := box.Put(s.sent(), testkit.Mail{})
	s.run(t, c, user, "both folders are there", func() bool { _, ok := c.find(recent); return ok })
	_, a := c.find(inInbox)
	_, b := c.find(recent)
	if n, _ := c.count(); n != 2 || !a || !b {
		t.Errorf("%d messages are stored", n)
	}
	// Time goes by.
	c.mu.Lock()
	c.since = time.Now().AddDate(0, 0, 2)
	c.mu.Unlock()
	s.run(t, c, user, "the old sent message is dropped", func() bool { _, ok := c.find(recent); return !ok })
	if _, ok := c.find(inInbox); !ok {
		t.Error("a message in the inbox was dropped for its age")
	}
}

func (s Service) foldersFound(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	want := map[provider.Role]string{provider.Archive: "Ablage", provider.Trash: "Deleted Items"}
	if s.Marked != nil {
		want = maps.Clone(s.Marked)
	}
	for _, name := range want {
		box.Create(name)
	}
	box.Create("Archive") // the mark comes before the name
	want[provider.Inbox] = "Inbox"
	before := box.Folders()
	s.run(t, c, user, "folders are known", func() bool { return true })
	roles := map[provider.Role]string{}
	for _, f := range c.folders {
		if f.Role != "" {
			roles[f.Role] = f.Name
		}
	}
	if !maps.Equal(roles, want) {
		t.Errorf("found %v, want %v", roles, want)
	}
	if after := box.Folders(); !slices.Equal(before, after) {
		t.Errorf("the folders changed from %v to %v", before, after)
	}
}

func (s Service) renumbered(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	box.Put("INBOX", testkit.Mail{})
	box.Put("INBOX", testkit.Mail{Read: true})
	s.catchUp(t, c, box, user)
	before := maps.Clone(c.messages)
	box.Renumber()
	fresh := box.Put("INBOX", testkit.Mail{})
	s.run(t, c, user, "the new email is there", func() bool { return maps.Equal(c.inbox(), box.State("INBOX")) })
	if !slices.Equal(c.arrived, []string{fresh}) {
		t.Errorf("arrived %v, want only %v", c.arrived, fresh)
	}
	for id, m := range before {
		now := c.messages[id]
		if now.Global != m.Global || now.Places[0] == m.Places[0] {
			t.Errorf("%+v became %+v", m, now)
		}
	}
}

func (s Service) strange(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	for _, text := range []string{
		"\r\n", "no header at all\r\n", "Subject: =?utf-8?B?broken\r\nFrom: <<>>,,\r\nDate: yesterday\r\nMessage-ID: x\r\n\r\n",
		"Message-ID: <>\r\nReferences: <<<< > >\r\n\r\n", "Subject: " + strings.Repeat("x", 300_000) + "\r\n\r\n",
		"Subject: =?iso-8859-15?Q?" + testkit.Marker("caf") + "=E9?=\r\nFrom: =?utf-8?Q?=1B[31m?= <a@else.example>\r\n\r\n",
		"References: " + strings.Repeat("<"+testkit.Marker("ref")+"@else.example> ", 5000) + "\r\nMessage-ID: <" + testkit.Marker("refs") + ">\r\n\r\n",
		"Date: Fri, 01 Jan 2100 00:00:00 +0000\r\nMessage-ID: <" + testkit.Marker("future") + ">\r\n\r\n",
	} {
		box.PutRaw("INBOX", text, nil)
	}
	s.run(t, c, user, "all are there", func() bool { n, _ := c.count(); return n == 8 })
	found := false
	for _, m := range c.messages {
		found = found || m.Subject == testkit.Marker("caf")+"é"
		if m.Sent.After(time.Now().Add(time.Minute)) {
			t.Errorf("sent in the future: %v", m.Sent)
		}
	}
	if !found {
		t.Error("an old character set wasn't read")
	}
}

// More than fits into one batch, stopped in between.
func (s Service) many(t *testing.T, user string, box *testkit.Mailbox) {
	c := newCore(t)
	for i := range 450 {
		box.Put("INBOX", testkit.Mail{ID: fmt.Sprintf("%s.%d@many.example", testkit.Marker("id"), i)})
	}
	want := box.State("INBOX")
	stopAt := &stopping{core: c, after: 1}
	s.interrupted(t, stopAt, user)
	if n, _ := c.count(); n == 0 || n == 450 {
		t.Fatalf("%d messages after the interruption", n)
	}
	s.run(t, c, user, "the rest is there", func() bool { return maps.Equal(c.inbox(), want) })
	if len(c.arrived) != 0 {
		t.Errorf("the first sync announced %d messages", len(c.arrived))
	}
}
