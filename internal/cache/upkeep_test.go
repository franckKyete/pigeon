// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"strconv"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
)

// held is in how many blocks of the index's file a word is written.
func held(t *testing.T, c *Cache, word string) (n int) {
	t.Helper()
	if err := c.db.QueryRow(`SELECT count(*) FROM search_data WHERE instr(block, CAST(? AS BLOB)) > 0`, word).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// buried is a cache with 300 messages whose text has the word, saved in several
// batches, so that the index is in several parts.
func buried(t *testing.T, word string) *Cache {
	t.Helper()
	c := open(t)
	apply(t, c, provider.Batch{Folders: folders()})
	for first := 0; first < 300; first += 100 {
		var batch provider.Batch
		for i := first; i < first+100; i++ {
			id := strconv.Itoa(i)
			batch.Messages = append(batch.Messages, message(id, id, i+1, body(word+" and more")))
		}
		apply(t, c, batch)
	}
	return c
}

// upkeep does all the work there is now.
func upkeep(t *testing.T, c *Cache) {
	t.Helper()
	for range 1000 {
		more, err := c.upkeepStep(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the upkeep doesn't end")
}

// The words of removed mail leave the index's file, however it was removed.
func TestRemovedWordsLeaveTheFile(t *testing.T) {
	const word = "qqburied"
	for name, remove := range map[string]func(t *testing.T, c *Cache){
		"a batch": func(t *testing.T, c *Cache) {
			var all []provider.MessageID
			for i := range 300 {
				all = append(all, provider.MessageID(strconv.Itoa(i)))
			}
			apply(t, c, provider.Batch{Removed: all})
		},
		"texts past the limit": func(t *testing.T, c *Cache) {
			if err := c.Prune(t.Context(), Limits{Since: time.Unix(0, 0), Size: 1}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := buried(t, word)
			remove(t, c)
			if held(t, c, word) == 0 {
				t.Fatal("the word is gone before the upkeep, so this shows nothing")
			}
			upkeep(t, c)
			if n := held(t, c, word); n != 0 {
				t.Errorf("%d blocks still hold the word", n)
			}
		})
	}
}

// Removing an account takes its words from the file at once, and leaves the
// other accounts' mail to be found.
func TestForgettingEmptiesTheIndex(t *testing.T) {
	const word = "qqburied"
	c := buried(t, word)
	begin(t, c, 2)
	if _, err := c.Apply(t.Context(), 2, "other@mine.example", provider.Batch{Folders: folders(), Messages: []provider.Message{message("kept", "k", day, subject("Kept"), body("lasting words"))}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Forget(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if n := held(t, c, word); n != 0 {
		t.Errorf("%d blocks still hold the word", n)
	}
	upkeep(t, c)
	finds(t, c, "lasting", "Kept")
}

// A merge writes the whole index anew, so one doesn't follow another at once.
func TestMergesAreSpacedOut(t *testing.T) {
	const word = "qqburied"
	c := buried(t, word)
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"1"}})
	upkeep(t, c)
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"2"}})
	if more, err := c.upkeepStep(t.Context()); err != nil || more {
		t.Errorf("a second merge started: %v, %v", more, err)
	}
	c.merged = c.merged.Add(-mergeEvery)
	if more, err := c.upkeepStep(t.Context()); err != nil || !more {
		t.Errorf("no merge after the wait: %v, %v", more, err)
	}
}
