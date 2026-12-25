// SPDX-License-Identifier: GPL-3.0-only

package marks

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/cache"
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

const me = "me@a.example"

// computer is pigeon's data and the accounts 1 and 2.
type computer struct {
	t     *testing.T
	p     paths.Paths
	key   secrets
	store *storage.Storage
	cache *cache.Cache
	marks *Marks

	panelOpen bool
}

func start(t *testing.T) *computer {
	t.Helper()
	dir := t.TempDir()
	c := &computer{t: t, p: paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache")}, key: secrets{}}
	c.open()
	t.Cleanup(func() { c.store.Close() })
	for id := range 2 {
		if _, err := c.store.State.Exec(`INSERT INTO accounts VALUES (?1, ?1, 'pretend', '{}', 1, 0)`, id+1); err != nil {
			t.Fatal(err)
		}
	}
	c.apply(1, provider.Batch{Initial: true})
	c.apply(2, provider.Batch{Initial: true})
	return c
}

func (c *computer) open() {
	c.t.Helper()
	store, err := storage.Open(c.t.Context(), c.p, c.key)
	if err != nil {
		c.t.Fatal(err)
	}
	c.store, c.cache = store, cache.New(store.Cache)
	c.marks = New(store, c.cache, func() bool { return c.panelOpen })
	for id := range 2 {
		if _, err := c.cache.Begin(c.t.Context(), int64(id+1)); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *computer) apply(account int64, b provider.Batch) {
	c.t.Helper()
	if _, err := c.cache.Apply(c.t.Context(), account, me, b); err != nil {
		c.t.Fatal(err)
	}
}

func (c *computer) want(what string, n int) {
	c.t.Helper()
	if err := c.marks.change(c.t.Context(), false); err != nil {
		c.t.Fatal(err)
	}
	c.wantStored(what, n)
}

func (c *computer) wantStored(what string, n int) {
	c.t.Helper()
	if got, err := c.marks.Count(c.t.Context()); got != n || err != nil {
		c.t.Errorf("%s: %d, want %d, %v", what, got, n, err)
	}
}

func arriving(ids ...string) (b provider.Batch) {
	for _, id := range ids {
		b.Messages = append(b.Messages, provider.Message{ID: provider.MessageID(id), Conversation: "c", InInbox: true,
			From: provider.Person{Address: "ann@b.example"}, Sent: time.UnixMilli(1)})
	}
	return b
}

func changing(id string, inInbox, read bool) provider.Batch {
	return provider.Batch{Updates: []provider.Update{{ID: provider.MessageID(id), Conversation: "c", InInbox: inInbox, Read: read}}}
}

func TestWhatCounts(t *testing.T) {
	c := start(t)
	but := func(id string, change func(*provider.Message)) provider.Batch {
		b := arriving(id)
		change(&b.Messages[0])
		return b
	}
	first := arriving("first")
	first.Initial = true
	for _, step := range []struct {
		what string
		b    provider.Batch
		want int
	}{
		{"the first sync", first, 0},
		{"an email", arriving("a"), 1},
		{"the same one again", arriving("a"), 1},
		{"one already read", but("read", func(m *provider.Message) { m.Read = true }), 1},
		{"it is marked unread", changing("read", true, false), 1},
		{"an own one", but("own", func(m *provider.Message) { m.From.Address = "ME@a.example" }), 1},
		{"a draft", but("draft", func(m *provider.Message) { m.Draft = true }), 1},
		{"in another folder", but("other", func(m *provider.Message) { m.InInbox = false }), 1},
		{"that one moves into the inbox", changing("other", true, false), 2},
		{"it is read", changing("other", true, true), 1},
		{"and marked unread", changing("other", true, false), 1},
		{"two more", arriving("b", "c"), 3},
		{"one moves away", changing("b", false, false), 2},
		{"and back", changing("b", true, false), 2},
		{"one is deleted", provider.Batch{Removed: []provider.MessageID{"c"}}, 1},
		{"and comes back", arriving("c"), 1},
		{"one of the first sync is marked unread", changing("first", true, false), 1},
	} {
		c.apply(1, step.b)
		c.want(step.what, step.want)
	}

	// Read and marked unread before anyone has counted.
	c.apply(1, arriving("d"))
	c.apply(1, changing("d", true, true))
	c.apply(1, changing("d", true, false))
	c.want("read at once", 1)

	c.apply(2, arriving("a"))
	c.want("another account", 2)
	if _, err := c.store.State.Exec(`DELETE FROM accounts WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	c.wantStored("an account is removed", 1)
	c.apply(1, arriving("late"))
	c.want("it stores something late", 1)
}

func TestClear(t *testing.T) {
	c := start(t)
	c.apply(1, arriving("a"))
	c.want("one", 1)
	c.apply(1, arriving("b")) // nobody has counted this one yet
	if err := c.marks.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.wantStored("cleared", 0)
	c.want("it stays so", 0)
	c.apply(1, arriving("c"))
	c.want("one more", 1)
}

func TestNewCache(t *testing.T) {
	c := start(t)
	c.apply(1, arriving("a", "b", "c", "d"))
	c.want("before", 4)
	c.store.Close()
	if err := os.RemoveAll(c.p.Cache); err != nil {
		t.Fatal(err)
	}
	c.open()
	c.want("an empty cache", 4)

	// Meanwhile b was read and c deleted elsewhere, and e has arrived.
	first := arriving("a", "b")
	first.Initial, first.Messages[1].Read = true, true
	c.apply(1, first)
	c.want("half of the first sync", 3)
	first = arriving("d", "e")
	first.Initial, first.Complete = true, true
	c.apply(1, first)
	c.want("the first sync", 2)
	// The new cache counts from the start again, so f has a lower number than the
	// last one that was marked.
	c.apply(1, arriving("f"))
	c.want("after it", 3)
}

// While the panel is open nothing is new, but it goes on showing what was.
func TestPanelOpen(t *testing.T) {
	c := start(t)
	fresh := func(what string, want ...string) {
		t.Helper()
		refs, err := c.marks.Fresh(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range refs {
			got = append(got, string(r.Message))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	c.apply(1, arriving("a"))
	c.want("closed", 1)
	fresh("closed", "a")
	c.panelOpen = true
	c.want("opening", 0)
	fresh("opening", "a")
	c.apply(1, arriving("b"))
	c.want("arriving while open", 0)
	fresh("arriving while open", "a", "b")
	c.apply(1, arriving("c"))
	c.panelOpen = false
	// It arrived while the panel was open, though nobody had looked yet.
	c.want("closing", 1)
	fresh("closing", "c")
}
