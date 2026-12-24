// SPDX-License-Identifier: GPL-3.0-only

package accounts

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"sync"
	"testing"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/storage"
)

// memory is a keyring that forgets everything at the end.
type memory struct {
	mu      sync.Mutex
	entries map[string]string
	locked  bool
}

func (k *memory) use(f func()) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.locked {
		return keyring.ErrLocked
	}
	f()
	return nil
}

func (k *memory) Get(_ context.Context, name string) (value []byte, err error) {
	found := false
	err = k.use(func() {
		var v string
		v, found = k.entries[name]
		value = []byte(v)
	})
	if err == nil && !found {
		err = keyring.ErrNotFound
	}
	return value, err
}

func (k *memory) Set(_ context.Context, name, _ string, value []byte) error {
	return k.use(func() { k.entries[name] = string(value) })
}

func (k *memory) Delete(_ context.Context, name string) error {
	return k.use(func() { delete(k.entries, name) })
}

// pretend is a provider whose check does what a test wants.
type pretend struct {
	provider.Provider
	check func(provider.Settings) error
}

func (*pretend) Name() string      { return "pretend" }
func (*pretend) Secrets() []string { return []string{"password"} }
func (p *pretend) Check(_ context.Context, s provider.Settings) (string, error) {
	if p.check != nil {
		return "pretend", p.check(s)
	}
	return "pretend", nil
}

func setup(t *testing.T) (*Manager, *memory, *pretend) {
	t.Helper()
	k := &memory{entries: map[string]string{}}
	dir := t.TempDir()
	store, err := storage.Open(t.Context(), paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache")}, k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	clear(k.entries) // the database key isn't of interest here
	p := &pretend{}
	m, err := New(t.Context(), store, k, []provider.Provider{p}, func(context.Context, ID) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return m, k, p
}

func no(string, string) error { return errors.New("no") }

func add(t *testing.T, m *Manager, name string) Account {
	t.Helper()
	a, err := m.Add(t.Context(), provider.Settings{"name": name, "address": name + "@a.example", "password": "secret of " + name}, no)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSetWhileSomethingElseChanges(t *testing.T) {
	m, k, p := setup(t)
	ctx := t.Context()
	a, b := add(t, m, "a"), add(t, m, "b")
	during := func(f func()) {
		p.check = func(provider.Settings) error {
			p.check = nil
			f()
			return nil
		}
	}

	during(func() { m.Set(ctx, a.ID, provider.Settings{"name": "renamed"}, no) })
	if _, err := m.Set(ctx, a.ID, provider.Settings{"server": "x"}, no); !errors.Is(err, ErrChanged) {
		t.Errorf("renamed meanwhile: %v", err)
	}
	if now, _ := m.Get(ctx, a.ID); now.Name() != "renamed" || now.Revision != 0 {
		t.Errorf("the other change is lost: %v", now)
	}

	during(func() { m.Set(ctx, a.ID, provider.Settings{"password": "newer"}, no) })
	if _, err := m.Set(ctx, a.ID, provider.Settings{"server": "x"}, no); err != nil {
		t.Error(err)
	}
	if full, _ := m.WithSecrets(ctx, a); full["password"] != "newer" {
		t.Errorf("the password is %q", full["password"])
	}

	during(func() { m.Set(ctx, a.ID, provider.Settings{"name": "same"}, no) })
	if _, err := m.Set(ctx, b.ID, provider.Settings{"name": "same", "server": "x"}, no); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("two accounts with one name: %v", err)
	}

	during(func() { m.Remove(ctx, a.ID) })
	if _, err := m.Set(ctx, a.ID, provider.Settings{"password": "left behind"}, no); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed meanwhile: %v", err)
	}
	if len(k.entries) != 1 {
		t.Errorf("entries in the keyring: %v", k.entries)
	}
}

func TestThereIsAlwaysAMainAccount(t *testing.T) {
	m, _, _ := setup(t)
	ctx := t.Context()
	add(t, m, "kept")
	for range 30 {
		a := add(t, m, "a")
		var both sync.WaitGroup
		both.Go(func() { m.SetMain(ctx, a.ID) })
		both.Go(func() { m.Remove(ctx, a.ID) })
		both.Wait()
		if list, err := m.List(ctx); err != nil || len(list) != 1 || !list[0].Main {
			t.Fatalf("%+v, %v", list, err)
		}
	}
}

func TestLockedKeyringChangesNothing(t *testing.T) {
	m, k, _ := setup(t)
	ctx := t.Context()
	a := add(t, m, "a")
	k.locked = true
	if err := m.Remove(ctx, a.ID); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("got %v", err)
	}
	if _, err := m.Add(ctx, provider.Settings{"name": "b", "address": "b@a.example", "password": "x"}, no); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("got %v", err)
	}
	if list, _ := m.List(ctx); len(list) != 1 {
		t.Errorf("%+v", list)
	}
	k.locked = false
	if err := m.Remove(ctx, a.ID); err != nil || len(k.entries) != 0 {
		t.Errorf("%v, entries in the keyring: %v", err, k.entries)
	}
}

func TestOnlyAnAnswerAccepts(t *testing.T) {
	m, _, p := setup(t)
	ctx := t.Context()
	s := provider.Settings{"name": "a", "address": "a@a.example", "password": "x"}
	p.check = func(s provider.Settings) error {
		if s["accepted_x"] != "yes" {
			return &provider.NeedsYes{Question: "Sure?", Accept: provider.Settings{"accepted_x": "yes"}}
		}
		return nil
	}
	skipping := maps.Clone(s)
	skipping["accepted_x"] = "yes"
	if _, err := m.Add(ctx, skipping, no); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("a client accepted by itself: %v", err)
	}
	if err := m.Check(ctx, skipping, no); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("a client accepted by itself: %v", err)
	}
	if _, err := m.Add(ctx, s, no); err == nil {
		t.Error("added after a no")
	}
	a, err := m.Add(ctx, s, func(string, string) error { return nil })
	if err != nil || a.Settings["accepted_x"] != "yes" {
		t.Fatalf("%+v, %v", a, err)
	}
	if _, err := m.Set(ctx, a.ID, provider.Settings{"accepted_x": "other"}, no); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("a client accepted by itself: %v", err)
	}
	if _, err := m.Set(ctx, a.ID, provider.Settings{"server": "y"}, no); err != nil {
		t.Errorf("the yes was forgotten: %v", err)
	}
}
