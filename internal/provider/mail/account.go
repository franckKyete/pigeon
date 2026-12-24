// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/provider"
)

const (
	// checkEvery is how often everything is compared, because servers don't
	// report every change.
	checkEvery = 2 * time.Minute
	retryAfter = 10 * time.Second
)

// Account is one mailbox. It only reads so far.
type Account struct {
	provider.Unsupported
	settings account
}

// Open prepares an account. It connects once Sync runs.
func Open(s provider.Settings) (*Account, error) {
	a, err := readAccount(s)
	if err != nil {
		return nil, err
	}
	return &Account{settings: a}, nil
}

// Sync keeps the core up to date until ctx ends, or until the server refuses the
// sign-in.
func (a *Account) Sync(ctx context.Context, from provider.Position, sink provider.Sink) error {
	pos := readPosition(from)
	for {
		err := a.stay(ctx, &pos, sink)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var store *storeError
		if errors.As(err, &store) {
			return err
		}
		if errors.Is(err, provider.ErrSignIn) {
			sink.Status(provider.SignInRefused, err)
			return err
		}
		// Nothing secret was sent yet, and nothing is until the user says yes.
		var yes *provider.NeedsYes
		if errors.As(question(err, nil), &yes) {
			sink.Status(provider.Unsafe, yes)
			return yes
		}
		sink.Status(provider.Offline, err)
		if err := clock.Sleep(ctx, retryAfter); err != nil {
			return err
		}
	}
}

// stay signs in and syncs until something goes wrong.
func (a *Account) stay(ctx context.Context, pos *position, sink provider.Sink) error {
	s, err := openSession(ctx, a.settings, nil)
	if err != nil {
		return err
	}
	defer s.close()
	y := &syncer{session: s, sink: sink, pos: *pos}
	stored, err := sink.Stored(ctx)
	if err != nil {
		return &storeError{err}
	}
	y.index = newIndex(stored)
	for {
		if err := y.lookForFolders(); err != nil {
			return err
		}
		inbox, ok := withRole(y.folders, provider.Inbox)
		if !ok {
			return &provider.Failure{Err: provider.ErrOffline, Text: "The server has no inbox"}
		}
		y.index.inbox = inbox
		watched := []provider.FolderID{inbox}
		if sent, ok := withRole(y.folders, provider.Sent); ok {
			watched = append(watched, sent)
		}
		y.drop(watched)
		err := y.round(ctx, watched)
		*pos = y.pos
		if err != nil {
			return err
		}
		sink.Status(provider.Online, nil)
		if err := clock.Sleep(ctx, checkEvery); err != nil {
			return err
		}
	}
}

// Supports lists nothing yet: everything that changes a mailbox comes with M3.
func (a *Account) Supports() []provider.Feature { return nil }

// Limits aren't known before anything can be sent.
func (a *Account) Limits() provider.Limits { return provider.Limits{} }

// The rest of the contract comes with reading in M2 and sending in M4.

func (a *Account) OpenFolder(context.Context, provider.FolderID, provider.Cursor) (provider.Page, error) {
	return provider.Page{}, provider.ErrNotSupported
}

func (a *Account) Complete(context.Context, provider.ConversationKey) ([]provider.Message, error) {
	return nil, provider.ErrNotSupported
}

func (a *Account) Body(context.Context, provider.MessageID) (provider.Body, error) {
	return provider.Body{}, provider.ErrNotSupported
}

func (a *Account) Attachment(context.Context, provider.MessageID, string) (io.ReadCloser, error) {
	return nil, provider.ErrNotSupported
}

func (a *Account) SetRead(context.Context, []provider.MessageID, bool) error {
	return provider.ErrNotSupported
}

func (a *Account) Send(context.Context, provider.Outgoing) error { return provider.ErrNotSupported }
