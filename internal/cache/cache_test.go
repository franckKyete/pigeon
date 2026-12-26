// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"context"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/storage"
)

type secrets map[string][]byte

func (s secrets) Get(_ context.Context, name string) ([]byte, error) {
	if v, ok := s[name]; ok {
		return v, nil
	}
	return nil, keyring.ErrNotFound
}

func (s secrets) Set(_ context.Context, name, _ string, value []byte) error {
	s[name] = value
	return nil
}

const (
	me   = "me@a.example"
	acct = 1
)

func open(t testing.TB) *Cache {
	t.Helper()
	dir := t.TempDir()
	s, err := storage.Open(t.Context(), paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache")}, secrets{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := New(s.Cache)
	begin(t, c, acct)
	return c
}

func begin(t testing.TB, c *Cache, account int64) provider.Position {
	t.Helper()
	p, err := c.Begin(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func apply(t *testing.T, c *Cache, b provider.Batch) {
	t.Helper()
	if _, err := c.Apply(t.Context(), acct, me, b); err != nil {
		t.Fatal(err)
	}
}

// message is one in the inbox, sent at a minute of a made-up day.
func message(id, conversation string, minute int, change ...func(*provider.Message)) provider.Message {
	m := provider.Message{
		ID: provider.MessageID(id), Global: id + "@a.example", Conversation: provider.ConversationKey(conversation), InInbox: true,
		Places: []provider.Place{{Folder: "INBOX", Ref: id}}, From: provider.Person{Name: "Ann", Address: "ann@b.example"},
		Subject: "about " + id, Sent: time.UnixMilli(int64(minute) * 60_000),
	}
	for _, f := range change {
		f(&m)
	}
	return m
}

func list(t *testing.T, c *Cache, f Filter) []Conversation {
	t.Helper()
	if f.Limit == 0 {
		f.Limit = 100
	}
	all, _, err := c.List(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func subjects(all []Conversation) (s []string) {
	for _, c := range all {
		s = append(s, c.Subject)
	}
	return s
}

func TestList(t *testing.T) {
	c := open(t)
	begin(t, c, 2)
	read := func(m *provider.Message) { m.Read = true }
	own := func(m *provider.Message) {
		m.From, m.InInbox, m.Places[0].Folder = provider.Person{Name: "Me", Address: "ME@a.example"}, false, "Sent"
	}
	bob := func(m *provider.Message) { m.From = provider.Person{Address: "bob@b.example"} }
	apply(t, c, provider.Batch{Messages: []provider.Message{
		message("a1", "a", 1), message("a2", "a", 5, own), message("a3", "a", 6, bob, read), message("a4", "a", 7, read),
		message("b1", "b", 9, read), message("c1", "c", 3), message("d1", "d", 20, own),
	}})
	if _, err := c.Apply(t.Context(), 2, "", provider.Batch{Messages: []provider.Message{message("a1", "a", 8)}}); err != nil {
		t.Fatal(err)
	}
	all := list(t, c, Filter{})
	if got := subjects(all); !slices.Equal(got, []string{"about b1", "about a1", "about a4", "about c1"}) {
		t.Fatalf("listed %v", got)
	}
	want := []Sender{{Name: "Ann"}, {Name: "Me", Own: true}, {Name: "bob@b.example"}}
	if a := all[2]; !reflect.DeepEqual(a.Senders, want) || !a.Unread || a.Newest != 7*60_000 || a.Account != acct {
		t.Errorf("%+v", a)
	}
	if got := subjects(list(t, c, Filter{Unread: true, Account: acct})); !slices.Equal(got, []string{"about a4", "about c1"}) {
		t.Errorf("unread: %v", got)
	}
	some, more, err := c.List(t.Context(), Filter{Limit: 2})
	if len(some) != 2 || !more || err != nil {
		t.Errorf("%d, %v, %v", len(some), more, err)
	}
}

func TestTextsAreCleaned(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("a", "a", 1, func(m *provider.Message) {
		m.Subject = " one\r\n\ttwo\x1b[31m\u202e\u200bthree "
		m.From.Name = "\x00A\u009bnn"
	})}})
	got := list(t, c, Filter{})[0]
	if got.Subject != "one two[31mthree" || got.Senders[0].Name != "Ann" {
		t.Errorf("%q from %q", got.Subject, got.Senders[0].Name)
	}
}

func TestRegrouping(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("a", "x", 1), message("b", "x", 2), message("c", "y", 3)}})
	before := list(t, c, Filter{})
	y, x := before[0].ID, before[1].ID

	update := func(id, key string) provider.Update {
		return provider.Update{ID: provider.MessageID(id), Conversation: provider.ConversationKey(key), InInbox: true, Places: []provider.Place{{Folder: "INBOX", Ref: id}}}
	}
	// The whole conversation gets another key: it stays the same one.
	apply(t, c, provider.Batch{Updates: []provider.Update{update("a", "new"), update("b", "new")}})
	if now := list(t, c, Filter{}); len(now) != 2 || now[1].ID != x {
		t.Errorf("%+v", now)
	}
	// One message leaves.
	apply(t, c, provider.Batch{Updates: []provider.Update{update("a", "alone")}})
	if now := list(t, c, Filter{}); len(now) != 3 || now[1].ID != x || now[2].ID == x {
		t.Errorf("%+v", now)
	}
	// Everything joins an existing one.
	apply(t, c, provider.Batch{Updates: []provider.Update{update("a", "y"), update("b", "y")}})
	if now := list(t, c, Filter{}); len(now) != 1 || now[0].ID != y {
		t.Errorf("%+v", now)
	}
}

func TestChangesAndRemovals(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("a", "a", 1), message("b", "b", 2)}, Position: provider.Position("1")})
	apply(t, c, provider.Batch{
		Updates: []provider.Update{{ID: "a", Conversation: "a", InInbox: true, Read: true}, {ID: "unknown", Conversation: "u"}},
		Removed: []provider.MessageID{"b", "never there"}, Position: provider.Position("2"),
	})
	if now := list(t, c, Filter{}); len(now) != 1 || now[0].Unread {
		t.Errorf("%+v", now)
	}
	if p := begin(t, c, acct); string(p) != "2" {
		t.Errorf("position %s", p)
	}
	apply(t, c, provider.Batch{Updates: []provider.Update{{ID: "a", Conversation: "a", Places: []provider.Place{{Folder: "Sent", Ref: "1"}}}}})
	if now := list(t, c, Filter{}); len(now) != 0 {
		t.Errorf("not in the inbox any more: %+v", now)
	}
}

func TestArrivals(t *testing.T) {
	c := open(t)
	arrived := func(b provider.Batch) int {
		t.Helper()
		n, err := c.Apply(t.Context(), acct, me, b)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	one := func(m provider.Message) provider.Batch { return provider.Batch{Messages: []provider.Message{m}} }
	first := one(message("a", "a", 1))
	first.Initial = true
	elsewhere := message("c", "c", 3)
	elsewhere.InInbox = false
	for _, step := range []struct {
		what string
		b    provider.Batch
		want int
	}{
		{"the first sync", first, 0},
		{"a new one", one(message("b", "b", 2)), 1},
		{"in another folder", one(elsewhere), 0},
		{"leaves", provider.Batch{Removed: []provider.MessageID{"a", "b"}}, 0},
		{"comes back", provider.Batch{Messages: []provider.Message{message("a", "a", 1), message("b", "b", 2)}}, 0},
		{"moves into the inbox", provider.Batch{Updates: []provider.Update{{ID: "c", Conversation: "c", InInbox: true}}}, 1},
		{"changes", provider.Batch{Updates: []provider.Update{{ID: "c", Conversation: "c", InInbox: true, Read: true}}}, 0},
	} {
		if n := arrived(step.b); n != step.want {
			t.Errorf("%s: %d arrived, want %d", step.what, n, step.want)
		}
	}
}

func TestStoredComesBack(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("a", "k", 1, func(m *provider.Message) {
		m.References = []string{"x", "y"}
		m.Places = []provider.Place{{Folder: "INBOX", Ref: "1"}, {Folder: "Sent", Ref: "7 read"}}
	})}})
	got, err := c.Stored(t.Context(), acct)
	want := []provider.Stored{{ID: "a", Global: "a@a.example", Conversation: "k", References: []string{"x", "y"},
		Places: []provider.Place{{Folder: "INBOX", Ref: "1"}, {Folder: "Sent", Ref: "7 read"}}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestForget(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("a", "a", 1)}, Folders: []provider.Folder{{ID: "INBOX", Name: "Inbox", Role: provider.Inbox}}})
	if err := c.Forget(t.Context(), acct); err != nil {
		t.Fatal(err)
	}
	// A batch that comes too late must not bring anything back.
	if _, err := c.Apply(t.Context(), acct, me, provider.Batch{Messages: []provider.Message{message("b", "b", 1)}}); !errors.Is(err, ErrGone) {
		t.Errorf("got %v", err)
	}
	for _, table := range []string{"accounts", "folders", "conversations", "messages", "places", "arrivals"} {
		var n int
		if err := c.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d rows are left in %s, %v", n, table, err)
		}
	}
}

func TestInboxListUsesItsIndex(t *testing.T) {
	c := open(t)
	rows, err := c.db.Query(`EXPLAIN QUERY PLAN SELECT id FROM conversations WHERE inbox > 0 ORDER BY newest DESC, id DESC LIMIT 50`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a, b, n int
		var plan string
		rows.Scan(&a, &b, &n, &plan)
		if plan != "SCAN conversations USING COVERING INDEX inbox_list" {
			t.Errorf("plan: %s", plan)
		}
	}
}
