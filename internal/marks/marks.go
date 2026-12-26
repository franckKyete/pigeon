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
	"maps"
	"slices"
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

	// While the panel is open nothing is marked. It still shows as new what was
	// marked when it opened, and what came since.
	open  func() bool
	shown map[cache.Ref]bool // nil while the panel is closed
}

// New uses open data. open says whether the panel is on screen.
func New(store *storage.Storage, c *cache.Cache, open func() bool) *Marks {
	return &Marks{state: store.State, cache: c, open: open}
}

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

// Mark is one new message.
type Mark struct {
	cache.Ref
	Told bool // a popup has shown it
}

// List returns all marks, after bringing them up to date with the cache.
func (m *Marks) List(ctx context.Context) ([]Mark, error) {
	if err := m.change(ctx, false); err != nil {
		return nil, err
	}
	return list(ctx, m.state, `SELECT account, message, told FROM marks JOIN accounts a ON a.id = account WHERE a.ready = 1`)
}

// Tell notes that a popup has shown some of them.
func (m *Marks) Tell(ctx context.Context, some []cache.Ref) error {
	if len(some) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, err := m.state.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range some {
		if _, err := tx.ExecContext(ctx, `UPDATE marks SET told = 1 WHERE account = ? AND message = ?`, r.Account, r.Message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Sync brings the marks up to date, such as after the panel opened or closed.
func (m *Marks) Sync(ctx context.Context) error { return m.change(ctx, false) }

// Fresh returns what the panel shows as new: what is marked, and while it is
// open also what it has seen since it opened.
func (m *Marks) Fresh(ctx context.Context) ([]cache.Ref, error) {
	marks, err := m.List(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	all := slices.Collect(maps.Keys(m.shown))
	for _, one := range marks {
		if !m.shown[one.Ref] {
			all = append(all, one.Ref)
		}
	}
	return all, nil
}

// Clear removes all marks, because the user has looked.
func (m *Marks) Clear(ctx context.Context) error { return m.change(ctx, true) }

// change brings the marks up to date with the cache, and then removes them all if
// clear is set or the panel is open.
func (m *Marks) change(ctx context.Context, clear bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	open := m.open()
	// Whether the panel opened or closed since the last time.
	turned := open != (m.shown != nil)
	clear = clear || open
	if !open {
		m.shown = nil
	}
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
	all, err := list(ctx, tx, `SELECT account, message, told FROM marks`)
	if err != nil {
		return err
	}
	marked := make([]cache.Ref, len(all))
	for i, one := range all {
		marked[i] = one.Ref
	}
	news, err := m.cache.News(ctx, since, marked)
	if err != nil {
		return err
	}
	if news.Now == since && len(news.Over) == 0 && !(clear && len(marked) > 0) {
		m.look(open, nil)
		if turned {
			m.Changed.Send()
		}
		return nil
	}
	for _, r := range news.Fresh {
		// The account may just have been removed.
		if _, err := tx.ExecContext(ctx, `INSERT INTO marks (account, message) SELECT id, ? FROM accounts WHERE id = ? ON CONFLICT DO NOTHING`, r.Message, r.Account); err != nil {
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
	m.look(open, append(marked, news.Fresh...))
	m.Changed.Send()
	return nil
}

// look notes what the open panel has seen.
func (m *Marks) look(open bool, more []cache.Ref) {
	if !open {
		return
	}
	if m.shown == nil {
		m.shown = map[cache.Ref]bool{}
	}
	for _, r := range more {
		m.shown[r] = true
	}
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func list(ctx context.Context, q querier, query string) ([]Mark, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Mark
	for rows.Next() {
		var one Mark
		if err := rows.Scan(&one.Account, &one.Message, &one.Told); err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}
