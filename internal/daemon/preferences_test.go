// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/storage"
)

// secrets is a keyring in memory.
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

func TestLastGoodPreferences(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.toml")
	ring := secrets{}
	open := func() *storage.Storage {
		store, err := storage.Open(t.Context(), paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache")}, ring)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		return store
	}
	var p *preferences
	load := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		p.load(t.Context(), file)
	}
	want := func(days int, problems int) {
		t.Helper()
		got, _ := p.get()
		if got.MaxAge != time.Duration(days)*24*time.Hour {
			t.Errorf("max_age is %v, want %d days", got.MaxAge, days)
		}
		if n := len(p.problems()); n != problems {
			t.Errorf("there are %d problems, want %d", n, problems)
		}
	}

	// A good file counts before the storage opens, and is remembered then.
	p = newPreferences()
	load("storage.max_age = \"10d\"")
	want(10, 0)
	store := open()
	p.opened(t.Context(), store)
	load("nonsense")
	want(10, 1)
	store.Close()

	// After a restart with a broken file, the defaults only count until the
	// storage opens. Waiting programs are told.
	p = newPreferences()
	load("nonsense")
	want(90, 1)
	_, changed := p.get()
	store = open()
	p.opened(t.Context(), store)
	want(10, 1)
	select {
	case <-changed:
	default:
		t.Error("the change was not announced")
	}

	// A change that changes no value isn't announced, but is remembered.
	_, changed = p.get()
	load("# comment\nstorage.max_age = \"10d\"")
	want(10, 0)
	select {
	case <-changed:
		t.Error("a change was announced without one")
	default:
	}
	if saved, _ := store.LastPreferences(t.Context()); saved != "# comment\nstorage.max_age = \"10d\"" {
		t.Errorf("remembered %q", saved)
	}

	// A good file wins over the remembered one, and a removed file means defaults.
	store.Close()
	p = newPreferences()
	load("storage.max_age = \"20d\"")
	store = open()
	p.opened(t.Context(), store)
	want(20, 0)
	os.Remove(file)
	p.load(t.Context(), file)
	want(90, 0)
	store.Close()
	p = newPreferences()
	load("nonsense")
	store = open()
	p.opened(t.Context(), store)
	want(90, 1)

	// A dotfiles folder that is missing for a while changes nothing.
	p = newPreferences()
	load("storage.max_age = \"30d\"")
	p.opened(t.Context(), store)
	away := filepath.Join(dir, "pigeon")
	if err := os.Symlink("missing", away); err != nil {
		t.Fatal(err)
	}
	p.load(t.Context(), filepath.Join(away, "config.toml"))
	want(30, 1)
	if saved, _ := store.LastPreferences(t.Context()); saved != "storage.max_age = \"30d\"" {
		t.Errorf("remembered %q", saved)
	}

	// Reading the storage may fail once.
	failing, cancel := context.WithCancel(t.Context())
	cancel()
	p = newPreferences()
	load("nonsense")
	p.opened(failing, store)
	want(90, 1)
	load("nonsense")
	want(30, 1)
	// If it isn't known what the storage has, the next good text is written,
	// also an empty one.
	p = newPreferences()
	p.opened(failing, store)
	load("")
	p.known, p.saved = false, ""
	store.SetLastPreferences(t.Context(), "old = 1")
	p.save(t.Context())
	if saved, _ := store.LastPreferences(t.Context()); saved != "" {
		t.Errorf("remembered %q", saved)
	}

	// What another version accepted may be refused here. It is kept for the case
	// that this version comes back.
	store.SetLastPreferences(t.Context(), "future = 1")
	p = newPreferences()
	load("nonsense")
	p.opened(t.Context(), store)
	want(90, 1)
	if saved, _ := store.LastPreferences(t.Context()); saved != "future = 1" {
		t.Errorf("remembered %q", saved)
	}
	if got, _ := p.get(); !reflect.DeepEqual(got, prefs.Default()) {
		t.Errorf("got %+v", got)
	}
}
