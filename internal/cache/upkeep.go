// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/signal"
)

// The search index needs work that is too long to hold up anything else: mail
// that was stored before there was an index has to get into it, and what was
// removed has to leave its file. Both are done in small transactions, and go on
// after a restart where they stopped.
const (
	// unfilledFact is the number below which messages may be missing from the
	// index. It is gone once none is.
	unfilledFact = "search unfilled"
	// removedFact says that the index still holds words of removed mail: "1" as
	// the triggers set it, "2" while they are being merged away.
	removedFact = "search removed"

	// filledAtOnce is how many messages one transaction puts into the index, and
	// mergedAtOnce how many pages of the index one step writes anew.
	filledAtOnce = 200
	mergedAtOnce = 500
	// betweenSteps leaves the database to others. One that waits to write tries
	// again every tenth of a second at most.
	betweenSteps = 100 * time.Millisecond
	// mergeEvery is how long after a merge the next one waits. Each writes the
	// whole index anew, about twice the size of the stored texts, and removing a
	// few messages must not cost that every time.
	mergeEvery = 6 * time.Hour
)

// Upkeep does the work on the search index as there is some, until ctx ends.
func (c *Cache) Upkeep(ctx context.Context) {
	changed, stop := signal.Listen(&c.Changed, &c.Texts)
	defer stop()
	for {
		more, err := c.upkeepStep(ctx)
		if err != nil && ctx.Err() == nil {
			logs.Warn("the search index waits for its upkeep", logs.Err(err))
		}
		if more && err == nil {
			if clock.Sleep(ctx, betweenSteps) != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-clock.After(time.Hour): // a merge that had to wait
		}
	}
}

// upkeepStep does one transaction of the work. more says that there may be more.
func (c *Cache) upkeepStep(ctx context.Context) (more bool, err error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var below int64
	switch err := tx.QueryRowContext(ctx, `SELECT value FROM facts WHERE name = ?`, unfilledFact).Scan(&below); {
	case err == nil:
		if err := fill(ctx, tx, below); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		c.Texts.Send() // a search that is open finds more now
		return true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}
	var state string
	err = tx.QueryRowContext(ctx, `SELECT value FROM facts WHERE name = ?`, removedFact).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if state == "1" && !c.merged.IsZero() && clock.Now().Sub(c.merged) < mergeEvery {
		return false, nil
	}
	more, err = merge(ctx, tx, state)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if !more {
		c.merged = clock.Now()
	}
	return more, nil
}

// fill puts the newest messages below a number into the index, but those that
// the triggers have put there.
func fill(ctx context.Context, tx *sql.Tx, below int64) error {
	var n int
	var lowest sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT count(*), min(number) FROM
		(SELECT number FROM messages WHERE number < ? ORDER BY number DESC LIMIT ?)`, below, filledAtOnce).Scan(&n, &lowest); err != nil {
		return err
	}
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO search (rowid, subject, sender, recipients, body)
			SELECT * FROM searched WHERE number IN (SELECT number FROM messages
				WHERE number >= ? AND number < ? AND number NOT IN (SELECT id FROM search_docsize))`, lowest.Int64, below); err != nil {
			return err
		}
	}
	if n < filledAtOnce {
		_, err := tx.ExecContext(ctx, `DELETE FROM facts WHERE name = ?`, unfilledFact)
		return err
	}
	return setFact(ctx, tx, unfilledFact, lowest.Int64)
}

// merge does a step of merging all of the index into one, which is what drops
// the words of removed mail. SQLite says how: the first step is asked for with
// a negative number, and one that changes less than two rows had nothing to do.
func merge(ctx context.Context, tx *sql.Tx, state string) (more bool, err error) {
	const step = `INSERT INTO search (search, rank) VALUES ('merge', ?)`
	if state == "1" {
		if _, err := tx.ExecContext(ctx, step, -mergedAtOnce); err != nil {
			return false, err
		}
		return true, setFact(ctx, tx, removedFact, 2)
	}
	var before, after int64
	const changes = `SELECT total_changes()`
	if err := tx.QueryRowContext(ctx, changes).Scan(&before); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, step, mergedAtOnce); err != nil {
		return false, err
	}
	if err := tx.QueryRowContext(ctx, changes).Scan(&after); err != nil {
		return false, err
	}
	if after-before >= 2 {
		return true, nil
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM facts WHERE name = ?`, removedFact)
	return false, err
}

// startOver empties the index and has it filled again. After an account is
// removed this is far quicker than merging: a merge step is bounded by what it
// writes, and one that finds nearly everything removed reads the whole index,
// longer than others can wait to write.
func startOver(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO search (search) VALUES ('delete-all')`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM facts WHERE name IN (?, ?)`, removedFact, unfilledFact); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO facts SELECT ?, max(number) + 1 FROM messages HAVING count(*) > 0`, unfilledFact)
	return err
}

// Filling says that mail stored before is still on its way into the index.
func (c *Cache) Filling(ctx context.Context) (bool, error) {
	var filling bool
	err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM facts WHERE name = ?)`, unfilledFact).Scan(&filling)
	return filling, err
}
