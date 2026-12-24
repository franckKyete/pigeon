// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/storage"
)

// lookAgain is how often pigeon looks whether the keyring is open by now.
const lookAgain = 2 * time.Second

// askAgain is how long pigeon leaves the user alone after a dismissed dialog.
const askAgain = 10 * time.Minute

// data is the storage, or the reason why it isn't open. The zero value is still
// opening.
type data struct {
	mu    sync.Mutex
	store *storage.Storage
	why   error
}

// ring is what data needs from the keyring.
type ring interface {
	storage.Secrets
	AskToUnlock(ctx context.Context) error
}

// open waits until the storage can be opened. It returns nil if ctx ends first.
func (d *data) open(ctx context.Context, p paths.Paths, k ring) *storage.Storage {
	asked := false
	for {
		store, err := storage.Open(ctx, p, k)
		if ctx.Err() != nil {
			if store != nil {
				store.Close()
			}
			return nil
		}
		if d.set(store, err) {
			if err == nil {
				logs.Info("the data is open")
				return store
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

// set remembers the outcome of a try, and says whether it is a new one.
func (d *data) set(store *storage.Storage, why error) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	changed := store != nil || d.why == nil || logs.KindOf(d.why) != logs.KindOf(why)
	d.store, d.why = store, why
	return changed
}

func (d *data) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.store == nil {
		return // it never opened
	}
	if err := d.store.Close(); err != nil {
		logs.Warn("closing the data failed", logs.Err(err))
	}
	d.store = nil
}

// get returns the open storage, or an answer for the client that explains why
// there is none.
func (d *data) get() (*storage.Storage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.store != nil {
		return d.store, nil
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
	store, why := d.store, d.why
	d.mu.Unlock()
	if store == nil {
		return []protocol.Problem{{Kind: "storage", Text: closedText(why), NeedsYou: why != nil}}, nil
	}
	lost, err := store.DataLost(ctx)
	if err != nil || !lost {
		return nil, err
	}
	return []protocol.Problem{{
		Kind:     "data_lost",
		Text:     "The key to pigeon's stored data was gone from your keyring. The old files were set aside, and pigeon started empty. Add your accounts again",
		NeedsYou: true,
	}}, nil
}
