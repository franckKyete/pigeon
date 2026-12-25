// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/storage"
	"github.com/franckKyete/pigeon/internal/testkit"
)

type memory struct {
	mu      sync.Mutex
	entries map[string][]byte
}

func (k *memory) Get(_ context.Context, name string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v, ok := k.entries[name]; ok {
		return v, nil
	}
	return nil, keyring.ErrNotFound
}

func (k *memory) Set(_ context.Context, name, _ string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.entries[name] = value
	return nil
}

func (k *memory) Delete(_ context.Context, name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.entries, name)
	return nil
}

// pretend is a provider whose accounts do what a test wants. Each start of a sync
// is noted with its password.
type pretend struct {
	provider.Provider
	sync func(ctx context.Context, password string, sink provider.Sink) error
	body func(provider.MessageID) (provider.Body, error)

	mu     sync.Mutex
	starts []string
}

func (*pretend) Name() string                                             { return "pretend" }
func (*pretend) Secrets() []string                                        { return []string{"password"} }
func (*pretend) Check(context.Context, provider.Settings) (string, error) { return "pretend", nil }
func (p *pretend) Open(_ context.Context, s provider.Settings) (provider.Account, error) {
	return &pretendAccount{p: p, password: s["password"]}, nil
}

func (p *pretend) started() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.starts)
}

type pretendAccount struct {
	provider.Account
	p        *pretend
	password string
}

func (a *pretendAccount) Sync(ctx context.Context, _ provider.Position, sink provider.Sink) error {
	a.p.mu.Lock()
	a.p.starts = append(a.p.starts, a.password)
	a.p.mu.Unlock()
	return a.p.sync(ctx, a.password, sink)
}

func (a *pretendAccount) Body(_ context.Context, m provider.MessageID) (provider.Body, error) {
	if a.p.body == nil {
		return provider.Body{}, provider.ErrNotSupported
	}
	return a.p.body(m)
}

func start(t *testing.T, p *pretend) (*Engine, accounts.Account) {
	t.Helper()
	dir := t.TempDir()
	k := &memory{entries: map[string][]byte{}}
	store, err := storage.Open(t.Context(), paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache")}, k)
	if err != nil {
		t.Fatal(err)
	}
	c := cache.New(store.Cache)
	m, err := accounts.New(t.Context(), store, k, []provider.Provider{p}, func(ctx context.Context, id accounts.ID) error { return c.Forget(ctx, int64(id)) })
	if err != nil {
		t.Fatal(err)
	}
	a, err := m.Add(t.Context(), provider.Settings{"name": "a", "address": "a@a.example", "password": "one"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := New(m, c, func() time.Duration { return time.Hour }, func() int64 { return 1 << 30 })
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { e.Run(ctx); close(ended) }()
	t.Cleanup(func() { stop(); <-ended; store.Close() })
	return e, a
}

func (e *Engine) status(id accounts.ID) provider.Status { return e.States()[id].Status }

func one(id string) provider.Batch {
	return provider.Batch{Messages: []provider.Message{{ID: provider.MessageID(id), Conversation: "c", InInbox: true}}}
}

func TestChangedAccountStartsAgain(t *testing.T) {
	refused := &provider.Failure{Err: provider.ErrSignIn, Text: "no"}
	p := &pretend{sync: func(ctx context.Context, password string, sink provider.Sink) error {
		if password == "one" {
			sink.Status(provider.SignInRefused, refused)
			return refused
		}
		sink.Status(provider.Online, nil)
		<-ctx.Done()
		return ctx.Err()
	}}
	e, a := start(t, p)
	testkit.Eventually(t, "the refusal is known", func() bool { return e.status(a.ID) == provider.SignInRefused })
	if _, err := e.accounts.Set(t.Context(), a.ID, provider.Settings{"name": "renamed"}, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := p.started(); n != 1 {
		t.Errorf("started %d times, though only the name has changed", n)
	}
	if _, err := e.accounts.Set(t.Context(), a.ID, provider.Settings{"password": "two"}, nil); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, "the new password works", func() bool { return e.status(a.ID) == provider.Online })
	if p.starts[1] != "two" {
		t.Errorf("started with %v", p.starts)
	}
}

func TestQuestionStopsTheAccount(t *testing.T) {
	question := &provider.NeedsYes{Question: "Sure?"}
	p := &pretend{sync: func(_ context.Context, _ string, sink provider.Sink) error {
		sink.Status(provider.Unsafe, question)
		return question
	}}
	e, a := start(t, p)
	testkit.Eventually(t, "it has stopped", func() bool { return e.status(a.ID) == provider.Unsafe })
	time.Sleep(50 * time.Millisecond)
	if s := e.States()[a.ID]; s.Status != provider.Unsafe || s.Err != question || p.started() != 1 {
		t.Errorf("%+v after %d starts", s, p.started())
	}
}

func TestRemovedWhileStoring(t *testing.T) {
	storing, removed := make(chan struct{}), make(chan struct{})
	late := make(chan error, 1)
	p := &pretend{sync: func(ctx context.Context, _ string, sink provider.Sink) error {
		if err := sink.Apply(ctx, one("a")); err != nil {
			return err
		}
		close(storing)
		<-removed
		late <- sink.Apply(context.WithoutCancel(ctx), one("b"))
		<-ctx.Done()
		return ctx.Err()
	}}
	e, a := start(t, p)
	<-storing
	if err := e.accounts.Remove(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	close(removed)
	if err := <-late; !errors.Is(err, cache.ErrGone) {
		t.Errorf("a late batch: %v", err)
	}
	testkit.Eventually(t, "the account is gone", func() bool { return len(e.States()) == 0 })
	if all, err := e.cache.Accounts(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("the cache still has %v, %v", all, err)
	}
}

func TestStorageErrorIsShown(t *testing.T) {
	broken := errors.New("the disk is full")
	p := &pretend{sync: func(_ context.Context, _ string, sink provider.Sink) error {
		sink.Status(provider.Online, nil)
		return broken
	}}
	e, a := start(t, p)
	testkit.Eventually(t, "it isn't called connected", func() bool {
		s := e.States()[a.ID]
		return s.Status == provider.Offline && errors.Is(s.Err, broken)
	})
}

// Between waking up and noticing it, what is known of the mail is already old.
func TestCatchesUpFromTheFirstMoment(t *testing.T) {
	e := New(nil, nil, nil, nil)
	e.listed = true
	if e.CatchingUp() {
		t.Error("it catches up without a reason")
	}
	clock.PretendSleep(time.Hour)
	if !e.CatchingUp() {
		t.Error("a sleep isn't seen before Wake")
	}
	e.Wake()
	if e.CatchingUp() {
		t.Error("it still catches up, though no account is behind")
	}
}
