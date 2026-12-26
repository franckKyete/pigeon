// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

const (
	// textsAtOnce is how many messages are looked up at once. Each text is
	// fetched and stored by itself.
	textsAtOnce = 50
	// textsAgain is how long after a look there is another one, even if nothing
	// changed. The limits move on with time.
	textsAgain = time.Minute
	// textsSoon is how long after the server couldn't be reached for a text there
	// is another try. The provider itself spaces out its connections.
	textsSoon = 5 * time.Second
	// failedAgain is how long a text that couldn't be fetched is left alone.
	failedAgain = 10 * time.Minute
)

func (e *Engine) limits() cache.Limits {
	return cache.Limits{Since: clock.Now().Add(-e.maxAge()), Size: e.maxSize()}
}

// Text returns the text of a message: the stored one, or else one that is fetched
// now and stored. It returns provider.ErrOffline if it can't be fetched. A text
// made by an older converter is returned if there is no other.
func (e *Engine) Text(ctx context.Context, id accounts.ID, m provider.MessageID) (provider.Body, error) {
	stored, found, err := e.cache.Text(ctx, int64(id), m)
	if err != nil || found && (stored.Converter == 0 || stored.Converter == blocks.Version) {
		return stored, err
	}
	open := e.running(id)
	body, err := provider.Body{}, provider.ErrOffline
	if open != nil {
		body, err = open.Body(ctx, m)
	}
	switch {
	case err == nil:
		_, err = e.cache.PutText(ctx, int64(id), m, body, true, e.limits())
		return body, err
	case found:
		return stored, nil
	}
	return provider.Body{}, err
}

// Original returns the complete message, which is never stored. It returns
// provider.ErrOffline if it can't be fetched.
func (e *Engine) Original(ctx context.Context, id accounts.ID, m provider.MessageID) (io.ReadCloser, error) {
	e.mu.Lock()
	open := e.open[id]
	e.mu.Unlock()
	if open == nil {
		return nil, provider.ErrOffline
	}
	return open.Original(ctx, m)
}

// Attachment returns one part of a message, which is never stored in the cache.
// It returns provider.ErrOffline if it can't be fetched.
func (e *Engine) Attachment(ctx context.Context, id accounts.ID, m provider.MessageID, part string) (io.ReadCloser, error) {
	e.mu.Lock()
	open := e.open[id]
	e.mu.Unlock()
	if open == nil {
		return nil, provider.ErrOffline
	}
	return open.Attachment(ctx, m, part)
}

// fetchTexts downloads the texts that should be stored, the newest first, while
// the account is connected, until ctx ends.
func (e *Engine) fetchTexts(ctx context.Context, id accounts.ID, open provider.Account) {
	stored, stopStored := signal.Listen(&e.cache.Changed)
	defer stopStored()
	status, stopStatus := signal.Listen(&e.Changed)
	defer stopStatus()
	failed := map[provider.MessageID]bool{}
	forget := clock.After(failedAgain)
	for {
		more, err := e.fetchSome(ctx, id, open, failed)
		if errors.Is(err, provider.ErrNotSupported) || ctx.Err() != nil {
			return
		}
		if errors.Is(err, provider.ErrOffline) || errors.Is(err, provider.ErrSignIn) {
			logs.Step(ctx, "fetching texts waits", logs.Err(err))
		} else if err != nil {
			logs.Warn("fetching texts stopped for now", logs.Account(int64(id)), logs.Err(err))
		}
		if more && err == nil {
			continue
		}
		// The connection for texts can fail while the account stays online, and
		// nothing else would say when to try again.
		wait := textsAgain
		if errors.Is(err, provider.ErrOffline) {
			wait = textsSoon
		}
		select {
		case <-ctx.Done():
			return
		case <-stored:
		case <-status:
		case <-clock.After(wait):
		case <-forget:
			clear(failed)
			forget = clock.After(failedAgain)
		}
	}
}

// fetchSome prunes the stored texts and fetches some of the missing ones. more
// says that it found some.
func (e *Engine) fetchSome(ctx context.Context, id accounts.ID, open provider.Account, failed map[provider.MessageID]bool) (more bool, err error) {
	if err := e.cache.Prune(ctx, e.limits()); err != nil {
		return false, err
	}
	if e.States()[id].Status != provider.Online {
		return false, nil
	}
	wanted, err := e.cache.Wanted(ctx, int64(id), blocks.Version, e.limits(), failed, textsAtOnce)
	if err != nil {
		return false, err
	}
	for _, m := range wanted {
		body, err := open.Body(ctx, m)
		switch {
		case ctx.Err() != nil:
			return false, ctx.Err()
		case errors.Is(err, provider.ErrNotSupported), errors.Is(err, provider.ErrOffline), errors.Is(err, provider.ErrSignIn):
			return false, err
		case err != nil: // this one only, such as one that was just deleted
			logs.Step(ctx, "a text couldn't be fetched", logs.Err(err))
			failed[m] = true
			continue
		}
		full, err := e.cache.PutText(ctx, int64(id), m, body, false, e.limits())
		if err != nil {
			return false, err
		}
		if full {
			break // the rest of the list may not fit any more
		}
	}
	return len(wanted) > 0, nil
}
