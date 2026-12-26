// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/engine"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/marks"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/silence"
	"github.com/franckKyete/pigeon/internal/storage"
)

// lookAgain is how often pigeon looks whether the keyring is open by now.
const lookAgain = 2 * time.Second

// askAgain is how long pigeon leaves the user alone after a dismissed dialog.
const askAgain = 10 * time.Minute

// data is the storage, or the reason why it isn't open. Without either it is
// still opening.
type data struct {
	// changed is sent when it opens, or when the reason changes.
	changed signal.Signal

	mu        sync.Mutex
	opened    *opened
	why       error
	panelOpen func() bool
	// The settings.
	maxAge     func() time.Duration
	maxSize    func() int64
	quietHours func() [7]prefs.Span
	// forgotten is told that an account and its mail are gone.
	forgotten func(accounts.ID)
}

// opened is what works once the storage is open.
type opened struct {
	store    *storage.Storage
	accounts *accounts.Manager
	cache    *cache.Cache
	engine   *engine.Engine
	marks    *marks.Marks
	silence  *silence.Silence
}

// ring is what data needs from the keyring.
type ring interface {
	accounts.Keyring
	AskToUnlock(ctx context.Context) error
}

// open waits until the storage can be opened. It returns nil if ctx ends first.
func (d *data) open(ctx context.Context, p paths.Paths, k ring) *opened {
	asked := false
	for {
		o, err := d.tryOpen(ctx, p, k)
		if ctx.Err() != nil {
			if o != nil {
				o.store.Close()
			}
			return nil
		}
		if d.set(o, err) {
			if err == nil {
				logs.Info("the data is open")
				return o
			}
			logs.Warn("the data can't be opened yet", logs.Err(err))
		}
		if errors.Is(err, keyring.ErrLocked) && !asked {
			// The keyring's own dialog, once. After that it is up to the user.
			asked = true
			logs.Go(func() { k.AskToUnlock(ctx) })
		}
		pause := lookAgain
		if errors.Is(err, keyring.ErrDismissed) {
			pause = askAgain // looking again would show the dialog again
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
	}
}

func (d *data) tryOpen(ctx context.Context, p paths.Paths, k ring) (*opened, error) {
	store, err := storage.Open(ctx, p, k)
	if err != nil {
		return nil, err
	}
	c := cache.New(store.Cache)
	m, err := accounts.New(ctx, store, k, providers, func(ctx context.Context, id accounts.ID) error {
		if err := c.Forget(ctx, int64(id)); err != nil {
			return err
		}
		d.forgotten(id)
		return nil
	})
	if err != nil {
		store.Close()
		return nil, err
	}
	quiet, err := silence.New(ctx, store, d.quietHours)
	if err != nil {
		store.Close()
		return nil, err
	}
	return &opened{store, m, c, engine.New(m, c, d.maxAge, d.maxSize), marks.New(store, c, d.panelOpen), quiet}, nil
}

// set remembers the outcome of a try, and says whether it is a new one.
func (d *data) set(o *opened, why error) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	changed := o != nil || d.why == nil || logs.KindOf(d.why) != logs.KindOf(why)
	d.opened, d.why = o, why
	if changed {
		d.changed.Send()
	}
	return changed
}

func (d *data) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.opened == nil {
		return // it never opened
	}
	if err := d.opened.store.Close(); err != nil {
		logs.Warn("closing the data failed", logs.Err(err))
	}
	d.opened = nil
}

// get returns the open data, or an answer for the client that explains why
// there is none.
func (d *data) get() (*opened, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.opened != nil {
		return d.opened, nil
	}
	return nil, &protocol.Error{Kind: protocol.Locked, Text: closedText(d.why)}
}

func closedText(why error) string {
	switch {
	case why == nil:
		return "Pigeon is still starting"
	case errors.Is(why, keyring.ErrLocked):
		return "Unlock your keyring. Pigeon goes on by itself afterwards"
	case errors.Is(why, keyring.ErrMissing):
		return "Unlock your keyring. None is running, so start one first, such as gnome-keyring"
	case errors.Is(why, keyring.ErrBroken):
		return "Unlock your keyring. It doesn't answer as it should (" + logs.KindOf(why) + ")"
	case errors.Is(why, storage.ErrNewer):
		return "A newer version of pigeon wrote the stored data. Nothing was changed. Install that version again"
	}
	return "Pigeon can't open its stored data (" + logs.KindOf(why) + ")"
}

// problems says what is wrong with the storage.
func (d *data) problems(ctx context.Context) ([]protocol.Problem, error) {
	d.mu.Lock()
	o, why := d.opened, d.why
	d.mu.Unlock()
	if o == nil {
		return []protocol.Problem{{Kind: "storage", Text: closedText(why), NeedsYou: why != nil}}, nil
	}
	lost, err := o.store.DataLost(ctx)
	if err != nil || !lost {
		return nil, err
	}
	return []protocol.Problem{{
		Kind:     "data_lost",
		Text:     "The key to pigeon's stored data was gone from your keyring. The old files were set aside, and pigeon started empty. Add your accounts again",
		NeedsYou: true,
	}}, nil
}
