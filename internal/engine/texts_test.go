// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// Texts of the inbox are fetched by themselves, others when they are asked for.
func TestTexts(t *testing.T) {
	var fetched atomic.Int32
	var offline atomic.Bool
	version := atomic.Int32{}
	version.Store(blocks.Version)
	p := &pretend{sync: func(ctx context.Context, _ string, sink provider.Sink) error {
		testSent := clock.Now().Add(-time.Minute) // other tests move the clock
		err := sink.Apply(ctx, provider.Batch{
			Folders: []provider.Folder{{ID: "INBOX", Role: provider.Inbox}, {ID: "Other"}},
			Messages: []provider.Message{
				{ID: "new", Conversation: "a", InInbox: true, Places: []provider.Place{{Folder: "INBOX", Ref: "1"}}, Sent: testSent},
				{ID: "old", Conversation: "b", InInbox: true, Places: []provider.Place{{Folder: "INBOX", Ref: "2"}}, Sent: testSent.AddDate(-1, 0, 0)},
				{ID: "other", Conversation: "c", Places: []provider.Place{{Folder: "Other", Ref: "3"}}, Sent: testSent},
			},
			Complete: true,
		})
		if err != nil {
			return err
		}
		sink.Status(provider.Online, nil)
		<-ctx.Done()
		return ctx.Err()
	}}
	p.body = func(m provider.MessageID) (provider.Body, error) {
		if offline.Load() {
			return provider.Body{}, provider.ErrOffline
		}
		fetched.Add(1)
		return provider.Body{Text: "text of " + string(m), Converter: int(version.Load())}, nil
	}
	e, a := start(t, p)
	text := func(m provider.MessageID) string {
		t.Helper()
		body, err := e.Text(t.Context(), a.ID, m)
		if errors.Is(err, provider.ErrOffline) {
			return "offline"
		}
		if err != nil {
			t.Fatal(err)
		}
		return body.Text
	}
	stored := func(m provider.MessageID) bool {
		_, ok, _ := e.cache.Text(t.Context(), int64(a.ID), m)
		return ok
	}
	testkit.Eventually(t, "the new one is there", func() bool { return stored("new") })
	if n := fetched.Load(); n != 1 || stored("old") || stored("other") {
		t.Errorf("fetched %d, old or other mail by itself", n)
	}
	for _, m := range []provider.MessageID{"new", "old", "other", "old"} {
		if got := text(m); !strings.HasSuffix(got, string(m)) {
			t.Errorf("%s: %q", m, got)
		}
	}
	if n := fetched.Load(); n != 3 || !stored("old") || !stored("other") {
		t.Errorf("fetched %d times", n)
	}
	// Offline, what is stored can be read.
	offline.Store(true)
	if got := text("new"); got != "text of new" {
		t.Error(got)
	}
	if got := text("none"); got != "offline" {
		t.Error(got)
	}
}

// A connection for texts that fails for a moment doesn't hold them up for long.
func TestTextsAreTriedAgainSoon(t *testing.T) {
	var failing atomic.Pointer[time.Time] // since when
	p := &pretend{sync: func(ctx context.Context, _ string, sink provider.Sink) error {
		err := sink.Apply(ctx, provider.Batch{
			Folders:  []provider.Folder{{ID: "INBOX", Role: provider.Inbox}},
			Messages: []provider.Message{{ID: "new", Conversation: "a", InInbox: true, Places: []provider.Place{{Folder: "INBOX", Ref: "1"}}, Sent: clock.Now()}},
			Complete: true,
		})
		if err != nil {
			return err
		}
		sink.Status(provider.Online, nil)
		<-ctx.Done()
		return ctx.Err()
	}}
	p.body = func(provider.MessageID) (provider.Body, error) {
		now := time.Now()
		failing.CompareAndSwap(nil, &now)
		// Long enough for what was already on its way to ask again.
		if time.Since(*failing.Load()) < 500*time.Millisecond {
			return provider.Body{}, provider.ErrOffline
		}
		return provider.Body{Text: "words", Converter: blocks.Version}, nil
	}
	e, a := start(t, p)
	testkit.Eventually(t, "the text is there", func() bool {
		_, ok, _ := e.cache.Text(t.Context(), int64(a.ID), "new")
		return ok
	})
	// Well before anything else would have asked again.
	if took := time.Since(*failing.Load()); took > 10*time.Second {
		t.Errorf("it took %v", took)
	}
}
