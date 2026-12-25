// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// core stands in for the core: it keeps what it is given, and checks that the
// provider follows the contract.
type core struct {
	t testing.TB

	mu       sync.Mutex
	messages map[provider.MessageID]provider.Message
	folders  []provider.Folder
	position provider.Position
	rounds   int // how often it was online: after signing in, and after each round
	arrived  []string
	status   provider.Status
	err      error
	since    time.Time
}

func newCore(t testing.TB) *core {
	return &core{t: t, messages: map[provider.MessageID]provider.Message{}, since: time.Now().AddDate(0, 0, -90)}
}

func (c *core) Apply(_ context.Context, b provider.Batch) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range b.Messages {
		if _, known := c.messages[m.ID]; known && !slices.Contains(b.Removed, m.ID) {
			c.t.Errorf("a known message came as a new one")
		}
		if m.Conversation == "" || len(m.Places) == 0 {
			c.t.Errorf("a message without a conversation or a place: %+v", m)
		}
		c.messages[m.ID] = m
		if !b.Initial && m.InInbox {
			c.arrived = append(c.arrived, m.Global)
		}
	}
	for _, u := range b.Updates {
		m, known := c.messages[u.ID]
		if !known {
			c.t.Errorf("an update for an unknown message")
		}
		m.Conversation, m.InInbox, m.Places, m.Read = u.Conversation, u.InInbox, u.Places, u.Read
		c.messages[u.ID] = m
	}
	for _, id := range b.Removed {
		if _, known := c.messages[id]; !known {
			c.t.Errorf("an unknown message was removed")
		}
		delete(c.messages, id)
	}
	if b.Folders != nil {
		c.folders = b.Folders
	}
	c.position = b.Position
	return nil
}

func (c *core) Status(s provider.Status, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status, c.err = s, err
	if s == provider.Online {
		c.rounds++
	}
}

func (c *core) Stored(context.Context) ([]provider.Stored, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var all []provider.Stored
	for _, m := range c.messages {
		all = append(all, provider.Stored{ID: m.ID, Global: m.Global, Conversation: m.Conversation, Places: m.Places, References: m.References})
	}
	return all, nil
}

func (c *core) Since() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.since
}

// inbox is what pigeon would show: Message-IDs, and whether they are read.
func (c *core) inbox() map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	all := map[string]bool{}
	for _, m := range c.messages {
		if m.InInbox {
			all[m.Global] = m.Read
		}
	}
	return all
}

func (c *core) find(global string) (provider.Message, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.messages {
		if m.Global == global {
			return m, true
		}
	}
	return provider.Message{}, false
}

func (c *core) conversation(global string) provider.ConversationKey {
	m, _ := c.find(global)
	return m.Conversation
}

func (c *core) count() (messages, rounds int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.messages), c.rounds
}

// run syncs until what is wanted is there, and stops then, like a pigeon that is
// started and stopped again.
func (s Service) run(t *testing.T, c *core, user, what string, done func() bool) {
	t.Helper()
	account, err := s.Provider.Open(t.Context(), s.Settings(user))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	c.mu.Lock()
	from := slices.Clone(c.position)
	c.rounds = 0
	c.mu.Unlock()
	go func() { ended <- account.Sync(ctx, from, c) }()
	testkit.Eventually(t, what, func() bool {
		_, rounds := c.count()
		return rounds > 1 && done()
	})
	stop()
	<-ended
}

// catchUp runs until the inbox is the same as on the server.
func (s Service) catchUp(t *testing.T, c *core, box *testkit.Mailbox, user string) {
	t.Helper()
	want := box.State("INBOX")
	s.run(t, c, user, "the inbox matches the server", func() bool { return maps.Equal(c.inbox(), want) })
}

// stopping is a core that goes away after some batches.
type stopping struct {
	*core
	after int
}

var errStopped = errors.New("stopped")

func (s *stopping) Apply(ctx context.Context, b provider.Batch) error {
	if s.after == 0 {
		return errStopped
	}
	s.after--
	return s.core.Apply(ctx, b)
}

func (s Service) interrupted(t *testing.T, c *stopping, user string) {
	t.Helper()
	account, err := s.Provider.Open(t.Context(), s.Settings(user))
	if err != nil {
		t.Fatal(err)
	}
	if err := account.Sync(t.Context(), c.position, c); !errors.Is(err, errStopped) {
		t.Fatalf("got %v", err)
	}
}
