// SPDX-License-Identifier: GPL-3.0-only

// Package marks remembers which messages are new: those that arrived and haven't
// been dealt with since. The number on the tray icon is how many there are.
//
// The marks are worked out from what the cache has stored, never from an event,
// so a crash at any moment neither loses nor repeats one.
package marks

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/storage"
)

// tryAgain is how long to wait after the marks couldn't be stored, such as while
// the disk is full.
const tryAgain = 10 * time.Second

// Marks is the stored marks of all accounts.
type Marks struct {
	// Changed is sent after marks were added or removed.
	Changed signal.Signal

	state *sql.DB
	cache *cache.Cache
	mu    sync.Mutex // one change at a time
}

// New uses open data.
func New(store *storage.Storage, c *cache.Cache) *Marks { return &Marks{state: store.State, cache: c} }

// Run follows the cache until ctx ends.
func (m *Marks) Run(ctx context.Context) {
	changed, stop := signal.Listen(&m.cache.Changed)
	defer stop()
	for {
		var again <-chan time.Time
		if err := m.change(ctx, false); err != nil && ctx.Err() == nil {
			logs.Warn("marking new messages failed", logs.Err(err))
			again = clock.After(tryAgain)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-again:
		}
	}
}

// Count is how many messages are new.
func (m *Marks) Count(ctx context.Context) (n int, err error) {
	err = m.state.QueryRowContext(ctx, `SELECT count(*) FROM marks JOIN accounts a ON a.id = account WHERE a.ready = 1`).Scan(&n)
	return n, err
}

// Clear removes all marks, because the user has looked.
func (m *Marks) Clear(ctx context.Context) error { return m.change(ctx, true) }

// change brings the marks up to date with the cache, and then removes them all if
// clear is set.
func (m *Marks) change(ctx context.Context, clear bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, err := m.state.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var since cache.Point
	err = tx.QueryRowContext(ctx, `SELECT cache, number FROM marked`).Scan(&since.Cache, &since.Number)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	marked, err := list(ctx, tx)
	if err != nil {
		return err
	}
	news, err := m.cache.News(ctx, since, marked)
	if err != nil {
		return err
	}
	if news.Now == since && len(news.Over) == 0 && !(clear && len(marked) > 0) {
		return nil
	}
	for _, r := range news.Fresh {
		// The account may just have been removed.
		if _, err := tx.ExecContext(ctx, `INSERT INTO marks SELECT id, ? FROM accounts WHERE id = ? ON CONFLICT DO NOTHING`, r.Message, r.Account); err != nil {
			return err
		}
	}
	for _, r := range news.Over {
		if _, err := tx.ExecContext(ctx, `DELETE FROM marks WHERE account = ? AND message = ?`, r.Account, r.Message); err != nil {
			return err
		}
	}
	if clear {
		if _, err := tx.ExecContext(ctx, `DELETE FROM marks`); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO marked VALUES (1, ?, ?)
		ON CONFLICT DO UPDATE SET cache = excluded.cache, number = excluded.number`, news.Now.Cache, news.Now.Number); err != nil {
		return err
	}
	crashstep.At(crashstep.MarksHalf)
	if err := tx.Commit(); err != nil {
		return err
	}
	m.Changed.Send()
	return nil
}

func list(ctx context.Context, tx *sql.Tx) ([]cache.Ref, error) {
	rows, err := tx.QueryContext(ctx, `SELECT account, message FROM marks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []cache.Ref
	for rows.Next() {
		var r cache.Ref
		if err := rows.Scan(&r.Account, &r.Message); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, rows.Err()
}
