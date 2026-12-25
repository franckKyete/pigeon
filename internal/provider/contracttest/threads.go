// SPDX-License-Identifier: GPL-3.0-only

package contracttest

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// Threads tests a provider whose servers have conversations of their own.
func Threads(t *testing.T, s Service, g *testkit.Gmail) {
	id := func(name string) string { return testkit.Marker(testUser(t.Name()+name)) + "@mail.example" }
	start := func(t *testing.T, user string, c *core) (account provider.Account, stop func()) {
		t.Helper()
		account, err := s.Provider.Open(t.Context(), s.Settings(user))
		if err != nil {
			t.Fatal(err)
		}
		c.mu.Lock()
		from := c.position
		c.mu.Unlock()
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			account.Sync(ctx, from, c)
		}()
		return account, func() { cancel(); <-ended }
	}

	t.Run("regrouped", func(t *testing.T) {
		user := testUser(t.Name())
		c, box := newCore(t), s.Dovecot.Mailbox(t, user)
		box.Create(s.sent())
		// By their headers, a and b belong together, and c and d don't.
		g.SameThread(id("b"), "")
		g.SameThread(id("d"), id("c"))
		box.Put("INBOX", testkit.Mail{ID: id("a")})
		box.Put("INBOX", testkit.Mail{ID: id("b"), References: []string{id("a")}})
		box.Put("INBOX", testkit.Mail{ID: id("c")})
		box.Put(s.sent(), testkit.Mail{ID: id("d")})
		right := func() bool {
			a, b := c.conversation(id("a")), c.conversation(id("b"))
			return a != "" && b != "" && a != b && c.conversation(id("c")) == c.conversation(id("d"))
		}
		_, stop := start(t, user, c)
		testkit.Eventually(t, "the server's conversations are used", right)
		before := maps.Clone(c.keys())
		// A new message is there at once, and may still move.
		g.SameThread(id("e"), id("c"))
		box.Put("INBOX", testkit.Mail{ID: id("e"), References: []string{id("a")}})
		testkit.Eventually(t, "a new message moved", func() bool { return c.conversation(id("e")) == c.conversation(id("c")) })
		// One that ties two conversations together by its headers joins nothing.
		g.SameThread(id("f"), id("b"))
		box.Put("INBOX", testkit.Mail{ID: id("f"), References: []string{id("a"), id("b"), id("c")}})
		testkit.Eventually(t, "another one is sorted", func() bool { return c.conversation(id("f")) == c.conversation(id("b")) })
		stop()
		_, asked := g.Second()

		// After a restart nothing moves, and nothing is asked again.
		s.run(t, c, user, "one more round", right)
		for m, key := range before {
			if now := c.conversation(m); now != key {
				t.Errorf("the conversation of %s changed its key from %q to %q", m, key, now)
			}
		}
		if _, again := g.Second(); again != asked {
			t.Error("known threads were asked for again")
		}
	})

	t.Run("without the second connection", func(t *testing.T) {
		user := testUser(t.Name())
		c, box := newCore(t), s.Dovecot.Mailbox(t, user)
		g.NoSecond(true)
		_, stop := start(t, user, c)
		defer stop()
		g.SameThread(id("x"), id("w"))
		w, x := box.Put("INBOX", testkit.Mail{ID: id("w")}), box.Put("INBOX", testkit.Mail{ID: id("x")})
		there := func() bool { _, a := c.find(w); _, b := c.find(x); return a && b }
		testkit.Eventually(t, "mail arrives", there)
		c.mu.Lock()
		if c.status != provider.Online {
			t.Errorf("the status is %v", c.status)
		}
		c.mu.Unlock()
		if c.conversation(w) == c.conversation(x) {
			t.Fatal("something was sorted without the server")
		}
		g.NoSecond(false)
		testkit.Eventually(t, "it recovers by itself", func() bool { return c.conversation(w) == c.conversation(x) })
	})

	t.Run("woken", func(t *testing.T) {
		user := testUser(t.Name())
		c, box := newCore(t), s.Dovecot.Mailbox(t, user)
		box.Put("INBOX", testkit.Mail{})
		tries := s.Dovecot.SignInTries()
		account, stop := start(t, user, c)
		defer stop()
		// The mailbox signs in too, but did so before.
		testkit.Eventually(t, "both are connected", func() bool { return s.Dovecot.SignInTries() == tries+2 })
		time.Sleep(50 * time.Millisecond)
		account.Wake()
		testkit.Eventually(t, "both connect again", func() bool { return s.Dovecot.SignInTries() == tries+4 })
	})

	t.Run("refused", func(t *testing.T) {
		user := testUser(t.Name())
		c := newCore(t)
		g.Refuse(testkit.GmailTooMany)
		_, stop := start(t, user, c)
		testkit.Eventually(t, "it tries again", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.err != nil })
		c.mu.Lock()
		if c.status != provider.Offline {
			t.Errorf("too many connections give the status %v", c.status)
		}
		c.mu.Unlock()
		g.Refuse(testkit.GmailNoAppPassword)
		testkit.Eventually(t, "it stops", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.status == provider.SignInRefused })
		stop()
		g.Refuse("")
	})
}

// StopsOnEither tests that a refusal on either of two connections stops the
// account, and that nothing starts it again.
func StopsOnEither(t *testing.T, s Service, g *testkit.Gmail) {
	for name, lose := range map[string]func(provider.Account, *testkit.Mailbox){
		// It is noticed when the connection is needed.
		"the second one": func(_ provider.Account, box *testkit.Mailbox) { g.NoSecond(true); box.Put("INBOX", testkit.Mail{}) },
		"both":           func(a provider.Account, _ *testkit.Mailbox) { a.Wake() },
	} {
		t.Run(name, func(t *testing.T) {
			user := testUser(t.Name())
			box := s.Dovecot.Mailbox(t, user)
			box.Put("INBOX", testkit.Mail{})
			account, err := s.Provider.Open(t.Context(), s.Settings(user))
			if err != nil {
				t.Fatal(err)
			}
			c := newCore(t)
			ended := make(chan error, 1)
			go func() { ended <- account.Sync(t.Context(), nil, c) }()
			testkit.Eventually(t, "both connections are there", func() bool { open, _ := g.Second(); return open == 1 })
			before := g.Refused()
			g.Refuse(testkit.GmailNoAppPassword)
			defer g.Refuse("")
			lose(account, box)
			defer g.NoSecond(false)
			select {
			case err = <-ended:
			case <-time.After(20 * time.Second):
				t.Fatal("it goes on")
			}
			if !errors.Is(err, provider.ErrSignIn) || c.status != provider.SignInRefused {
				t.Errorf("ended with %v, status %v", err, c.status)
			}
			account.Wake()
			time.Sleep(300 * time.Millisecond)
			if n := g.Refused() - before; n != 1 {
				t.Errorf("the password was sent %d times", n)
			}
		})
	}
}

func (c *core) keys() map[string]provider.ConversationKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	all := map[string]provider.ConversationKey{}
	for _, m := range c.messages {
		all[m.Global] = m.Conversation
	}
	return all
}
