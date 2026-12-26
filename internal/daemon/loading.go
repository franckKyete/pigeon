// SPDX-License-Identifier: GPL-3.0-only

// What a view asks the servers for while it is open: older mail of a folder or of
// a conversation. It ends when the view is left.

package daemon

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

// firstRows is how many rows a view starts with. One that asks for more goes
// on where it was, and one that asks for no more than this starts again.
const firstRows = 50

// The second connection can fail while the account stays online, and then
// nothing says when to try again. So it is tried after a while, less and less
// often.
const (
	retryFirst   = 5 * time.Second
	retryLongest = time.Minute
)

// later is when to try again after err, and nil if waiting wouldn't help.
func later(err error, wait *time.Duration) <-chan time.Time {
	if !errors.Is(err, provider.ErrOffline) {
		return nil
	}
	now := *wait
	*wait = min(2*now, retryLongest)
	return clock.After(now)
}

// loading is what one view is being given. The zero value is ready to use.
type loading struct {
	// Changed is sent when the note does.
	Changed signal.Signal

	mu     sync.Mutex
	busy   bool
	failed error
}

func (l *loading) set(busy bool, err error) {
	l.mu.Lock()
	l.busy, l.failed = busy, err
	l.mu.Unlock()
	l.Changed.Send()
}

// note says what is missing, in words for the user. offline and working are the
// words for those two.
func (l *loading) note(online bool, offline, working, failed string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case !online || errors.Is(l.failed, provider.ErrOffline):
		return offline
	case l.failed != nil:
		return failed
	case l.busy:
		return working
	}
	return ""
}

// paging is how far a folder has been read from its server.
type paging struct {
	// turn is held while a page is fetched, so that one is fetched at a time. mu
	// is for the fields, and never held while anyone waits for a server.
	turn    sync.Mutex
	mu      sync.Mutex
	next    provider.Cursor
	covered int // messages of the pages so far
	started bool
	done    bool // there is nothing older on the server
}

type folderKey struct {
	account accounts.ID
	folder  provider.FolderID
}

// folders remembers how far each folder has been read.
type folders struct {
	mu     sync.Mutex
	paging map[folderKey]*paging
}

// of returns the state of a folder, a new one if fresh is set.
func (f *folders) of(k folderKey, fresh bool) *paging {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.paging == nil {
		f.paging = map[folderKey]*paging{}
	}
	if fresh || f.paging[k] == nil {
		f.paging[k] = &paging{}
	}
	return f.paging[k]
}

func (p *paging) more() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.done
}

// source is where the pages of one folder come from.
type source struct {
	open func(context.Context, provider.Cursor) (next provider.Cursor, err error)
	// count is how many rows are stored.
	count func(context.Context) (int, error)
}

// folderSource reads a folder of an account from its server into the cache.
func folderSource(o *opened, filter cache.Filter) source {
	filter.Limit, filter.Skip = filter.Skip+filter.Limit, 0
	return source{
		open: func(ctx context.Context, page provider.Cursor) (provider.Cursor, error) {
			return o.engine.OpenFolder(ctx, accounts.ID(filter.Account), filter.Folder, page)
		},
		count: func(ctx context.Context) (int, error) {
			list, _, err := o.cache.List(ctx, filter)
			return len(list), err
		},
	}
}

// loadFolder fetches pages of a folder until it has enough for a view of rows
// rows, or ctx ends. After a failure it waits until retry says that something
// has changed, or for a while if the server couldn't be reached.
func loadFolder(ctx context.Context, from source, l *loading, p *paging, rows int, retry <-chan struct{}) {
	wait := retryFirst
	for ctx.Err() == nil {
		more, err := p.page(ctx, from, l, rows)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			logs.Step(ctx, "loading a folder waits", logs.Err(err))
			l.set(false, err)
			select {
			case <-ctx.Done():
			case <-retry:
			case <-later(err, &wait):
			}
		case !more:
			l.set(false, nil)
			return
		default:
			wait = retryFirst
		}
	}
}

// page fetches one page if the view needs it. more says that it did.
func (p *paging) page(ctx context.Context, from source, l *loading, rows int) (more bool, err error) {
	p.turn.Lock()
	defer p.turn.Unlock()
	// Only a holder of turn writes the fields, so they can be read as they are.
	if p.started {
		stored, err := from.count(ctx)
		if err != nil || p.done || p.covered >= rows && stored >= rows {
			return false, err
		}
	}
	l.set(true, nil)
	next, err := from.open(ctx, p.next)
	if err != nil {
		return false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next, p.started, p.done = next, true, next == ""
	p.covered += firstRows
	return true, nil
}

// complete fetches the older messages of a conversation.
func complete(ctx context.Context, o *opened, l *loading, conversation int64) {
	status, stop := signal.Listen(&o.engine.Changed)
	defer stop()
	completing(ctx, l, status, func(ctx context.Context) error {
		account, key, err := o.cache.Key(ctx, conversation)
		if err != nil {
			return err
		}
		return o.engine.Complete(ctx, accounts.ID(account), key)
	})
}

// completing does fetch until it works or can't, or ctx ends.
func completing(ctx context.Context, l *loading, status <-chan struct{}, fetch func(context.Context) error) {
	wait := retryFirst
	for ctx.Err() == nil {
		l.set(true, nil)
		err := fetch(ctx)
		if ctx.Err() != nil {
			return
		}
		l.set(false, err)
		// Once more when the server can be reached again.
		if !errors.Is(err, provider.ErrOffline) {
			return
		}
		select {
		case <-ctx.Done():
		case <-status:
		case <-later(err, &wait):
		}
	}
}
