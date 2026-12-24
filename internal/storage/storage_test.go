// SPDX-License-Identifier: GPL-3.0-only

package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// secrets is a keyring in memory. err makes every operation fail.
type secrets struct {
	entries map[string][]byte
	err     error
}

func (s *secrets) Get(_ context.Context, name string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	if v, ok := s.entries[name]; ok {
		return v, nil
	}
	return nil, keyring.ErrNotFound
}

func (s *secrets) Set(_ context.Context, name, _ string, value []byte) error {
	if s.err == nil {
		s.entries[name] = value
	}
	return s.err
}

func setup(t *testing.T) (paths.Paths, *secrets) {
	dir := t.TempDir()
	return paths.Paths{State: filepath.Join(dir, "state"), Cache: filepath.Join(dir, "cache dir?#%41")}, &secrets{entries: map[string][]byte{}}
}

func mustOpen(t *testing.T, p paths.Paths, k Secrets) *Storage {
	t.Helper()
	s, err := Open(t.Context(), p, k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestDataSurvivesAndIsEncrypted(t *testing.T) {
	p, k := setup(t)
	s := mustOpen(t, p, k)
	word := testkit.Marker("subject")
	if err := s.setFact(t.Context(), "test", word); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cache.Exec(`INSERT INTO facts VALUES ('test', ?)`, strings.Repeat(word, 1000)); err != nil {
		t.Fatal(err)
	}
	// Also while the files are open, with their logs beside them.
	testkit.NoMarkersIn(t, p.State)
	testkit.NoMarkersIn(t, p.Cache)
	for _, path := range []string{stateFile(p), cacheFile(p), cacheFile(p) + "-wal"} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("SQLite format")) || bytes.Contains(b, []byte("CREATE TABLE")) {
			t.Errorf("%s isn't encrypted", path)
		}
	}
	for _, dir := range []string{p.State, p.Cache} {
		if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %o", dir, info.Mode().Perm())
		}
	}
	s.Close()

	s = mustOpen(t, p, k)
	if got, err := s.fact(t.Context(), "test"); err != nil || got != word {
		t.Errorf("got %q, %v", got, err)
	}
	if lost, err := s.DataLost(t.Context()); lost || err != nil {
		t.Errorf("data lost: %v, %v", lost, err)
	}
}

func TestNothingIsWrittenWithoutTheKeyring(t *testing.T) {
	for _, reason := range []error{keyring.ErrLocked, keyring.ErrMissing, context.DeadlineExceeded} {
		p, k := setup(t)
		k.err = reason
		if _, err := Open(t.Context(), p, k); !errors.Is(err, reason) {
			t.Errorf("got %v, want %v", err, reason)
		}
		for _, dir := range []string{p.State, p.Cache} {
			if _, err := os.Stat(dir); err == nil {
				t.Errorf("%v: %s was created", reason, dir)
			}
		}
	}
}

func TestLostKey(t *testing.T) {
	for name, lose := range map[string]func(*secrets){
		"gone":    func(k *secrets) { clear(k.entries) },
		"broken":  func(k *secrets) { k.entries[keyName] = []byte("nonsense") },
		"another": func(k *secrets) { k.entries[keyName] = []byte(strings.Repeat("ab", keySize)) },
	} {
		t.Run(name, func(t *testing.T) {
			p, k := setup(t)
			s := mustOpen(t, p, k)
			s.setFact(t.Context(), "test", "old")
			s.Close()
			before, err := os.ReadFile(stateFile(p))
			if err != nil {
				t.Fatal(err)
			}

			lose(k)
			s = mustOpen(t, p, k)
			if got, _ := s.fact(t.Context(), "test"); got != "" {
				t.Errorf("the old data is still there: %q", got)
			}
			if lost, err := s.DataLost(t.Context()); !lost || err != nil {
				t.Errorf("data lost: %v, %v", lost, err)
			}
			for _, path := range []string{stateFile(p), cacheFile(p)} {
				aside, _ := filepath.Glob(escapeGlob(path) + ".unreadable-*")
				if len(aside) != 1 {
					t.Errorf("%s: set aside as %v", path, aside)
				} else if path == stateFile(p) {
					if after, _ := os.ReadFile(aside[0]); !bytes.Equal(before, after) {
						t.Error("the file set aside was changed")
					}
				}
			}
			s.Close()
			s = mustOpen(t, p, k)
			if lost, _ := s.DataLost(t.Context()); !lost {
				t.Error("the loss was forgotten after a restart")
			}
		})
	}
}

func escapeGlob(path string) string {
	return strings.NewReplacer("?", `\?`, "*", `\*`, "[", `\[`).Replace(path)
}

func TestNewerFileIsLeftAlone(t *testing.T) {
	for _, file := range []func(paths.Paths) string{stateFile, cacheFile} {
		p, k := setup(t)
		s := mustOpen(t, p, k)
		s.State.Exec(`PRAGMA user_version=1000`)
		s.Cache.Exec(`PRAGMA user_version=1000`)
		s.Close()
		before, _ := os.ReadFile(file(p))
		if _, err := Open(t.Context(), p, k); !errors.Is(err, ErrNewer) {
			t.Errorf("got %v", err)
		}
		if after, _ := os.ReadFile(file(p)); !bytes.Equal(before, after) {
			t.Errorf("%s was changed", file(p))
		}
	}
}

func TestUpgradeIsAllOrNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	key := make([]byte, keySize)
	first := schema{steps: []string{`CREATE TABLE a (x)`}}
	db, err := openFile(t.Context(), path, key, first)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	broken := schema{steps: append(first.steps, `CREATE TABLE b (x)`, `nonsense`)}
	if _, err := openFile(t.Context(), path, key, broken); err == nil {
		t.Fatal("a broken upgrade went through")
	}
	good := schema{steps: append(first.steps, `CREATE TABLE b (x)`)}
	db, err = openFile(t.Context(), path, key, good)
	if err != nil {
		t.Fatalf("the broken upgrade left something behind: %v", err)
	}
	db.Close()
}
