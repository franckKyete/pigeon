// SPDX-License-Identifier: GPL-3.0-only

package storage

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// secrets is a keyring in memory. err makes every operation fail.
type secrets struct {
	entries map[string][]byte
	err     error
	missing error // instead of ErrNotFound
}

func (s *secrets) Get(_ context.Context, name string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	if v, ok := s.entries[name]; ok {
		return v, nil
	}
	return nil, cmp.Or(s.missing, keyring.ErrNotFound)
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
				aside, _ := filepath.Glob(escapeGlob(path) + ".unreadable-*[0-9]")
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

// crashed returns the folders as a crash leaves them: with a log that isn't in
// the file yet.
func crashed(t *testing.T, change func(*Storage)) (paths.Paths, *secrets) {
	t.Helper()
	p, k := setup(t)
	s := mustOpen(t, p, k)
	change(s)
	copied := paths.Paths{State: p.State + " copy", Cache: p.Cache + " copy"}
	for from, to := range map[string]string{p.State: copied.State, p.Cache: copied.Cache} {
		if err := os.CopyFS(to, os.DirFS(from)); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if info, err := os.Stat(stateFile(copied) + "-wal"); err != nil || info.Size() == 0 {
		t.Fatalf("there is no log, so this test proves nothing: %v", err)
	}
	return copied, k
}

func TestLostKeyAfterACrash(t *testing.T) {
	p, k := crashed(t, func(s *Storage) { s.setFact(t.Context(), "test", "old") })
	right := k.entries[keyName]
	k.entries[keyName] = []byte(strings.Repeat("ab", keySize))
	mustOpen(t, p, k).Close()

	// With the right key, the files set aside still have everything.
	aside, _ := filepath.Glob(escapeGlob(stateFile(p)) + ".unreadable-*[0-9]")
	if len(aside) != 1 {
		t.Fatalf("set aside as %v", aside)
	}
	key, _ := hex.DecodeString(string(right))
	db, err := openFile(t.Context(), aside[0], key, stateSchema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got, err := (&Storage{State: db}).fact(t.Context(), "test"); err != nil || got != "old" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestNewerFileIsLeftAloneAfterACrash(t *testing.T) {
	p, k := crashed(t, func(s *Storage) { s.State.Exec(`PRAGMA user_version=1000`) })
	read := func() (all [][]byte) {
		for _, part := range []string{"", "-wal"} {
			b, err := os.ReadFile(stateFile(p) + part)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, b)
		}
		return all
	}
	before := read()
	if _, err := Open(t.Context(), p, k); !errors.Is(err, ErrNewer) {
		t.Errorf("got %v", err)
	}
	if after := read(); !slices.EqualFunc(before, after, bytes.Equal) {
		t.Error("the file or its log was changed")
	}
}

// If a part of the keyring is locked, the key could be in there.
func TestKeyInALockedPart(t *testing.T) {
	p, k := setup(t)
	k.missing = errors.Join(keyring.ErrNotFound, keyring.ErrPartLocked)
	s := mustOpen(t, p, k) // nothing to lose yet
	s.Close()
	clear(k.entries)
	if _, err := Open(t.Context(), p, k); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("got %v", err)
	}
	if len(k.entries) != 0 {
		t.Error("a new key was made")
	}
}

func TestForgetLoss(t *testing.T) {
	p, k := setup(t)
	mustOpen(t, p, k).Close()
	for range 2 {
		clear(k.entries)
		s := mustOpen(t, p, k)
		for _, want := range []bool{true, false} {
			if lost, err := s.DataLost(t.Context()); lost != want || err != nil {
				t.Errorf("data lost: %v, %v, want %v", lost, err, want)
			}
			if err := s.ForgetLoss(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		s.Close()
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

// Mail that was in the inbox before pigeon counted arrivals isn't new.
func TestOldInboxIsNotNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	key := make([]byte, keySize)
	old := cacheSchema
	old.steps = slices.Clone(old.steps[:slices.IndexFunc(old.steps, func(s string) bool { return strings.Contains(s, "TABLE arrivals") })])
	db, err := openFile(t.Context(), path, key, old)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts (id, position) VALUES (1, x'')`,
		`INSERT INTO conversations (id, account, key) VALUES (1, 1, 'c')`,
		`INSERT INTO messages (account, id, global, conversation, inbox, own, read, draft, sent, sender_name, sender_address, subject, details)
			VALUES (1, 'in', '', 1, 1, 0, 0, 0, 0, '', '', '', ''), (1, 'out', '', 1, 0, 0, 0, 0, 0, '', '', '', '')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	if db, err = openFile(t.Context(), path, key, cacheSchema); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var all, fresh int
	if err := db.QueryRow(`SELECT count(*), sum(new) FROM arrivals`).Scan(&all, &fresh); err != nil || all != 1 || fresh != 0 {
		t.Errorf("%d arrivals, %d of them new, %v", all, fresh, err)
	}
}

// Before arrivals had numbers, nobody counted them, so they are over.
func TestOldArrivalsAreOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	key := make([]byte, keySize)
	db, err := openFile(t.Context(), path, key, schema{steps: cacheSchema.steps[:3]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts VALUES (1, x''); INSERT INTO arrivals VALUES (1, 'a', 0), (1, 'b', 1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = openFile(t.Context(), path, key, cacheSchema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var all, isNew, over int
	if err := db.QueryRow(`SELECT count(*), sum(new), sum(over) FROM arrivals`).Scan(&all, &isNew, &over); err != nil || all != 2 || isNew != 1 || over != 2 {
		t.Errorf("%d arrivals, %d new, %d over, %v", all, isNew, over, err)
	}
}

// Mail that was stored before there was a search index gets into it after the
// file has opened, a little at a time, and goes on where it stopped.
func TestOldMailGetsIntoTheSearch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	key := make([]byte, keySize)
	old := cacheSchema
	old.steps = old.steps[:slices.IndexFunc(old.steps, func(s string) bool { return strings.Contains(s, "TABLE search") })]
	db, err := openFile(t.Context(), path, key, old)
	if err != nil {
		t.Fatal(err)
	}
	const messages = 450
	for _, q := range []string{
		`INSERT INTO accounts (id, position) VALUES (1, x'')`,
		`INSERT INTO conversations (id, account, key) VALUES (1, 1, 'c')`,
		`WITH RECURSIVE n(i) AS (VALUES (1) UNION ALL SELECT i + 1 FROM n WHERE i < ` + strconv.Itoa(messages) + `)
			INSERT INTO messages (number, account, id, global, conversation, inbox, own, read, draft, sent, sender_name, sender_address, subject, details)
			SELECT i, 1, i, '', 1, 1, 0, 0, 0, 0, '', '', 'walk', '{}' FROM n`,
		`INSERT INTO texts SELECT number, 1, 5, 0, 'boots', '{}' FROM messages`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	indexed := func(db *sql.DB) (n int) {
		if err := db.QueryRow(`SELECT count(*) FROM search WHERE search MATCH 'walk AND boots'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// upkeep runs until enough is indexed, and ends.
	upkeep := func(db *sql.DB, enough int) {
		c := cache.New(db)
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			c.Upkeep(ctx)
		}()
		testkit.Eventually(t, "mail is indexed", func() bool {
			filling, err := c.Filling(ctx)
			return err == nil && (indexed(db) >= enough && (enough < messages || !filling))
		})
		stop()
		<-ended
	}

	if db, err = openFile(t.Context(), path, key, cacheSchema); err != nil {
		t.Fatal(err)
	}
	if n := indexed(db); n != 0 {
		t.Errorf("opening indexed %d messages", n)
	}
	upkeep(db, 1)
	if n := indexed(db); n >= messages {
		t.Errorf("all %d messages were indexed in one go", n)
	}
	db.Close()

	if db, err = openFile(t.Context(), path, key, cacheSchema); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	upkeep(db, messages)
	var entries int
	if err := db.QueryRow(`SELECT count(*) FROM search_docsize`).Scan(&entries); err != nil || entries != messages {
		t.Errorf("%d entries for %d messages, %v", entries, messages, err)
	}
}
