// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// searchAll fetches every page of a search, and returns the Message-IDs that it
// found, sorted.
func (a syncing) searchAll(t *testing.T, q provider.Query) (found []string, pages []provider.Page) {
	t.Helper()
	for cursor := provider.Cursor(""); len(pages) == 0 || cursor != ""; {
		page, err := a.Search(t.Context(), q, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range page.Messages {
			found = append(found, m.Global)
			// It is stored by the time the page is returned.
			if _, ok := a.core.find(m.Global); !ok {
				t.Errorf("%s isn't stored", m.Global)
			}
		}
		pages = append(pages, page)
		cursor = page.Next
		if len(pages) > 20 {
			t.Fatal("the search doesn't end")
		}
	}
	slices.Sort(found)
	return found, pages
}

// searchable waits until a search can be run: a server's own search has a
// connection of its own.
func (a syncing) searchable(t *testing.T) {
	t.Helper()
	testkit.Eventually(t, "it can be searched", func() bool {
		_, err := a.Search(t.Context(), provider.Query{Words: testkit.Marker("nowhere")}, "")
		return err == nil
	})
}

func (s Service) searching(t *testing.T, user string, box *testkit.Mailbox) {
	archive, trash, spam, drafts := "Ablage", "Trash", "Junk", "Drafts"
	if s.Marked != nil {
		archive, trash, spam, drafts = s.Marked[provider.Archive], s.Marked[provider.Trash], s.Marked[provider.Spam], s.Marked[provider.Drafts]
	}
	for _, f := range []string{s.sent(), "Projects", archive, trash, spam, drafts} {
		box.Create(f)
	}
	word := testkit.Marker("zither")
	body := "about " + word
	old := func(folder string, days int) string {
		return box.Put(folder, testkit.Mail{Date: aged(days), Body: body, Read: true})
	}
	want := []string{
		box.Put("INBOX", testkit.Mail{Subject: word + " news", Header: "Cc: " + testkit.Marker("carla") + "@else.example\r\n"}),
		old(s.sent(), 3),
		old(archive, 4),
	}
	// More than a page in one folder.
	for i := range 60 {
		want = append(want, old("Projects", 10+i))
	}
	old(trash, 5)
	old(spam, 6)
	box.PutRaw(drafts, fmt.Sprintf("Message-ID: <draft.%s@mail.example>\r\nSubject: %s\r\n\r\n%s\r\n", word, word, body),
		&imap.AppendOptions{Flags: []imap.Flag{imap.FlagDraft}})
	box.Put("INBOX", testkit.Mail{})
	slices.Sort(want)

	a := s.start(t, s.Settings(user))
	a.online(t)
	a.searchable(t)
	got, pages := a.searchAll(t, provider.Query{Words: word})
	if !slices.Equal(got, want) {
		t.Errorf("found %d, want %d: %v", len(got), len(want), got)
	}
	// Older is set from the page after which only older matches follow.
	first := slices.IndexFunc(pages, func(p provider.Page) bool { return p.Older })
	if first < 0 || first == len(pages)-1 || len(pages[len(pages)-1].Messages) == 0 {
		t.Errorf("%d pages, older from %d", len(pages), first)
	}
	if len(a.core.arrived) > 1 {
		t.Errorf("what a search found was announced: %v", a.core.arrived)
	}

	for name, one := range map[string]struct {
		query provider.Query
		want  int
	}{
		"subject": {provider.Query{Subject: word}, 1},
		"to":      {provider.Query{To: testkit.Marker("carla")}, 1},
		"unread":  {provider.Query{Words: word, UnreadOnly: true}, 1},
		"after":   {provider.Query{Words: word, After: time.Now().AddDate(0, 0, -30)}, 1},
		"before":  {provider.Query{Words: word, Before: aged(40)}, 29},
		"from":    {provider.Query{From: testkit.Marker("nobody"), Words: word}, 0},
		"nothing": {provider.Query{From: "&"}, 0},
	} {
		if got, _ := a.searchAll(t, one.query); len(got) != one.want {
			t.Errorf("%s: found %d, want %d", name, len(got), one.want)
		}
	}

	// Words with accents are never sent: the read-only guard would refuse them
	// and end the connection with that.
	signIns := s.Dovecot.SignInTries()
	for _, q := range []provider.Query{{Words: "café"}, {Subject: "Grüße"}} {
		if _, err := a.Search(t.Context(), q, ""); !errors.Is(err, provider.ErrCannotRun) {
			t.Errorf("%+v: %v", q, err)
		}
	}
	if got, _ := a.searchAll(t, provider.Query{Subject: word}); len(got) != 1 {
		t.Errorf("after words with accents: %v", got)
	}
	// The pretend Gmail signs in by itself, so only others can be counted.
	if n := s.Dovecot.SignInTries(); !s.OwnThreads && n != signIns {
		t.Errorf("signed in %d more times", n-signIns)
	}

	// A filter that only some servers know.
	only := provider.Query{Words: word, Extra: []string{"-about"}}
	if s.OwnThreads {
		// Only the one whose text is another.
		if got, _ := a.searchAll(t, only); len(got) != 1 {
			t.Errorf("with a filter of its own: %v", got)
		}
		// What the server refuses is said, and nothing breaks with it.
		var failure *provider.Failure
		_, err := a.Search(t.Context(), provider.Query{Extra: []string{"is:nonsense"}}, "")
		if errors.Is(err, provider.ErrOffline) || !errors.As(err, &failure) || failure.Server == "" {
			t.Errorf("a search that the server refuses: %v", err)
		}
		if got, _ := a.searchAll(t, only); len(got) != 1 {
			t.Errorf("after a refused search: %v", got)
		}
	} else if _, err := a.Search(t.Context(), only, ""); !errors.Is(err, provider.ErrCannotRun) {
		t.Errorf("a filter that the server doesn't know: %v", err)
	}
}

// SearchWithoutSecond searches while the connection that a server's own search
// runs on can't be had: it counts as offline, and works again afterwards.
func SearchWithoutSecond(t *testing.T, s Service, g *testkit.Gmail) {
	user := testUser(t.Name())
	id := s.Dovecot.Mailbox(t, user).Put("INBOX", testkit.Mail{Subject: testkit.Marker("kite")})
	a := s.start(t, s.Settings(user))
	a.online(t)
	a.searchable(t)
	g.NoSecond(true)
	defer g.NoSecond(false)
	q := provider.Query{Subject: testkit.Marker("kite")}
	for range 2 { // the one that loses the connection, and one without it
		if _, err := a.Search(t.Context(), q, ""); !errors.Is(err, provider.ErrOffline) {
			t.Fatalf("without the connection: %v", err)
		}
	}
	g.NoSecond(false)
	a.searchable(t)
	if got, _ := a.searchAll(t, q); !slices.Equal(got, []string{id}) {
		t.Errorf("found %v", got)
	}
}
