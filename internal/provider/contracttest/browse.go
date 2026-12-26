// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// aged is a date past the age limit.
func aged(days int) time.Time { return time.Now().AddDate(0, 0, -200-days) }

// role returns the folder that a running account has found for a purpose.
func (a syncing) role(t *testing.T, role provider.Role) provider.FolderID {
	t.Helper()
	var found provider.FolderID
	testkit.Eventually(t, "folders are known", func() bool {
		a.core.mu.Lock()
		defer a.core.mu.Unlock()
		for _, f := range a.core.folders {
			if f.Role == role {
				found = f.ID
			}
		}
		return found != ""
	})
	return found
}

// online waits until the account can be asked for things.
func (a syncing) online(t *testing.T) {
	t.Helper()
	testkit.Eventually(t, "it is online", func() bool { _, rounds := a.core.count(); return rounds > 0 })
}

func (s Service) folderPages(t *testing.T, user string, box *testkit.Mailbox) {
	box.Create("Projects")
	var ids []string
	for i := range 120 {
		ids = append(ids, box.Put("Projects", testkit.Mail{Date: aged(120 - i)}))
	}
	before := box.State("Projects")
	a := s.start(t, s.Settings(user))
	if _, err := a.OpenFolder(t.Context(), "Projects", ""); !errors.Is(err, provider.ErrOffline) && err != nil {
		t.Errorf("before it is online: %v", err)
	}
	a.online(t)

	var got []string
	pages := 0
	for cursor := provider.Cursor(""); pages == 0 || cursor != ""; pages++ {
		page, err := a.OpenFolder(t.Context(), "Projects", cursor)
		if err != nil {
			t.Fatal(err)
		}
		if pages == 0 && (len(page.Messages) != 50 || page.Next == "") {
			t.Fatalf("the first page has %d messages, next %q", len(page.Messages), page.Next)
		}
		for _, m := range page.Messages {
			got = append(got, m.Global)
			// It is stored by the time the page is returned.
			if _, ok := a.core.find(m.Global); !ok {
				t.Fatalf("%s isn't stored", m.Global)
			}
		}
		cursor = page.Next
	}
	slices.Sort(got)
	slices.Sort(ids)
	if pages != 3 || !slices.Equal(got, ids) {
		t.Errorf("%d pages with %d messages", pages, len(got))
	}
	if len(a.core.arrived) != 0 {
		t.Errorf("old mail was announced: %v", a.core.arrived)
	}
	if state := box.State("Projects"); !maps.Equal(state, before) {
		t.Error("fetching marked mail as read")
	}

	// Opening it again shows what has happened there meanwhile.
	newest := ids[0]
	for id := range before {
		newest = id
		break
	}
	box.Delete("Projects", newest)
	box.SetRead("Projects", ids[1], true)
	if _, err := a.OpenFolder(t.Context(), "Projects", ""); err != nil {
		t.Fatal(err)
	}
	// On Gmail it stays in All Mail, if that was looked at. Here it wasn't.
	if _, ok := a.core.find(newest); ok {
		t.Error("a deleted message is still there")
	}

	left, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.OpenFolder(left, "Projects", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("after leaving: %v", err)
	}
	var f *provider.Failure
	if _, err := a.OpenFolder(t.Context(), "No such folder", ""); !errors.As(err, &f) {
		t.Errorf("a folder that doesn't exist: %v", err)
	}
}

func (s Service) completing(t *testing.T, user string, box *testkit.Mailbox) {
	archive, trash, spam := "Ablage", "Trash", "Junk"
	if s.Marked != nil {
		archive, trash, spam = s.Marked[provider.Archive], s.Marked[provider.Trash], s.Marked[provider.Spam]
	}
	box.Create(s.sent())
	box.Create("Projects")
	box.Create(archive)
	box.Create(trash)
	box.Create(spam)
	// About one subject, so that a server with threads of its own agrees.
	subject := testkit.Marker("long")
	old := func(folder string, days int, references ...string) string {
		return box.Put(folder, testkit.Mail{Subject: subject, Date: aged(days), References: references, Read: true})
	}
	// A stranger can write anything into the list of what a message follows.
	strange := `a" NOT "b\@else.example`
	root := old("Projects", 9)
	mine := old(s.sent(), 8, strange, "café@else.example", root)
	filed := old(archive, 7, root, mine)
	// It only names what it answers.
	answered := box.Put("Projects", testkit.Mail{Subject: subject, Date: aged(6), Header: "In-Reply-To: <" + filed + ">\r\n", Read: true})
	binned := old(trash, 5, root)
	junk := old(spam, 4, root)
	last := box.Put("INBOX", testkit.Mail{Subject: subject, References: []string{root, mine}})

	a := s.start(t, s.Settings(user))
	a.online(t)
	a.id(t, last)
	key := a.core.conversation(last)
	found, err := a.Complete(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range found {
		got = append(got, m.Global)
	}
	for _, id := range []string{root, mine, filed, answered} {
		if !slices.Contains(got, id) {
			t.Errorf("%s wasn't found among %v", id, got)
		}
		m, ok := a.core.find(id)
		if !ok || !s.OwnThreads && m.Conversation != a.core.conversation(last) {
			t.Errorf("%s isn't stored in the conversation: %+v", id, m)
		}
	}
	for _, id := range []string{binned, junk} {
		if _, ok := a.core.find(id); ok {
			t.Errorf("%s from Trash or Spam was fetched", id)
		}
	}
	if len(a.core.arrived) != 0 {
		t.Errorf("old mail was announced: %v", a.core.arrived)
	}
	if n, _ := a.core.count(); n != 5 {
		t.Errorf("%d messages are stored", n)
	}

	// What was asked for stays when its folder is looked at again, also when it is
	// older than what is kept otherwise.
	later := box.Put(s.sent(), testkit.Mail{Subject: fmt.Sprintf("%s later", subject)})
	a.Wake()
	a.id(t, later)
	if _, ok := a.core.find(mine); !ok {
		t.Error("an old sent message was dropped at the next check")
	}
}

// Spam that names two conversations doesn't tie them together.
func (s Service) spamJoinsNothing(t *testing.T, user string, box *testkit.Mailbox) {
	spam := "Junk"
	if s.Marked != nil {
		spam = s.Marked[provider.Spam]
	}
	box.Create(spam)
	one := box.Put("INBOX", testkit.Mail{Subject: testkit.Marker("one")})
	two := box.Put("INBOX", testkit.Mail{Subject: testkit.Marker("two")})
	junk := box.Put(spam, testkit.Mail{References: []string{one, two}})
	a := s.start(t, s.Settings(user))
	a.online(t)
	a.id(t, two)
	if _, err := a.OpenFolder(t.Context(), provider.FolderID(spam), ""); err != nil {
		t.Fatal(err)
	}
	a.id(t, junk)
	if a.core.conversation(one) == a.core.conversation(two) {
		t.Error("spam joined two conversations")
	}
}
