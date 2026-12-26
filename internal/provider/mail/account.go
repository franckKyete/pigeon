// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/weak"
)

const (
	// checkEvery is how often everything is compared, because servers don't
	// report every change.
	checkEvery = 2 * time.Minute
	// pollEvery is how often the inbox is compared on a server that can't report
	// new mail by itself.
	pollEvery = 30 * time.Second

	// After a connection is lost, pigeon tries again quickly for a while, and then
	// less and less often.
	quickly     = 500 * time.Millisecond
	quicklyFor  = 30 * time.Second
	longestWait = time.Minute
	// lookAgain is how long after a check there is a second one. Servers don't
	// always report mail that came in the moment before pigeon began to listen.
	lookAgain = 5 * time.Second
	// steady is how long a connection has to last before the next loss counts as
	// a new one.
	steady = time.Minute
)

// Account is one mailbox. It only reads so far.
type Account struct {
	provider.Unsupported
	settings account
	woken    signal.Signal
	gate     *gate
	extra    *extra
	places   places
}

// Open prepares an account. It connects once Sync runs.
func Open(s provider.Settings, kind Kind) (*Account, error) {
	a, err := readAccount(s, kind)
	if err != nil {
		return nil, err
	}
	return &Account{settings: a, gate: newGate(), extra: newExtra()}, nil
}

// Wake drops the connections and opens new ones at once.
func (a *Account) Wake() {
	a.extra.woken()
	a.woken.Send()
}

// Sync keeps the core up to date until ctx ends, or until the server refuses the
// sign-in.
func (a *Account) Sync(ctx context.Context, from provider.Position, sink provider.Sink) error {
	pos := readPosition(from)
	a.gate.reset()
	// A refusal on any connection ends both.
	both, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	a.extra.start(both, cancel)
	defer a.extra.stop()
	if a.settings.kind.Threads == nil {
		err := a.keep(both, sink.Status, func(ctx context.Context, signedIn *time.Time) error {
			return a.stay(ctx, &pos, sink, nil, signedIn)
		})
		return a.ended(ctx, both, sink, err)
	}
	var s sorting
	second := make(chan struct{})
	logs.Go(func() {
		defer close(second)
		// Mail arrives without this connection, so its status isn't shown.
		quiet := func(status provider.Status, err error) {
			if status == provider.Offline && err == nil {
				// After waking up it must not come back before the other one, or a
				// refused password would be sent twice.
				s.offline()
			}
		}
		cancel(a.keep(both, quiet, func(ctx context.Context, signedIn *time.Time) error { return a.sort(ctx, &s, signedIn) }))
	})
	err := a.keep(both, sink.Status, func(ctx context.Context, signedIn *time.Time) error {
		return a.stay(ctx, &pos, sink, &s, signedIn)
	})
	cancel(nil)
	<-second
	return a.ended(ctx, both, sink, err)
}

// ended is how Sync ends. A refusal on any connection stops the account.
func (a *Account) ended(ctx, both context.Context, sink provider.Sink, err error) error {
	if cause := context.Cause(both); ctx.Err() == nil && errors.Is(cause, provider.ErrSignIn) {
		sink.Status(provider.SignInRefused, cause)
		return cause
	}
	return err
}

// keep opens a connection again whenever stay loses it. It returns when ctx ends,
// or when trying again makes no sense until the user has done something.
func (a *Account) keep(ctx context.Context, status func(provider.Status, error), stay func(ctx context.Context, signedIn *time.Time) error) error {
	woken, stop := signal.Listen(&a.woken)
	defer stop()
	var tries retries
	for {
		signedIn := time.Time{}
		err := a.untilWoken(ctx, woken, func(ctx context.Context) error { return stay(ctx, &signedIn) })
		var store *storeError
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.As(err, &store):
			return err
		case errors.Is(err, provider.ErrSignIn):
			status(provider.SignInRefused, err)
			return err
		case errors.Is(err, errWoken):
			logs.Step(ctx, "connecting again after waking up")
			status(provider.Offline, nil)
			tries = retries{}
			continue
		}
		var other *otherKind
		if errors.As(err, &other) {
			err = &provider.Failure{Err: provider.ErrOffline, Text: "This server belongs to another service now. Enter the password again with pigeon account set"}
		}
		var u *unsafe
		if errors.As(err, &u) {
			err = question(a.settings.kind, err, nil)
		}
		// Nothing secret was sent yet, and nothing is until the user says yes.
		var yes *provider.NeedsYes
		if errors.As(err, &yes) {
			status(provider.Unsafe, yes)
			return yes
		}
		if signedIn.IsZero() {
			logs.Step(ctx, "connecting failed", logs.Err(err))
		} else {
			logs.Step(ctx, "the connection ended", logs.Err(err))
		}
		status(provider.Offline, err)
		if !signedIn.IsZero() {
			tries.lost(clock.Now().Sub(signedIn))
		}
		pause := tries.next()
		if weak.Without(weak.Again) {
			pause = 24 * time.Hour
		}
		logs.Step(ctx, "waiting before the next try", logs.Took(pause))
		wait := clock.After(pause)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-woken:
			status(provider.Offline, nil)
			tries = retries{}
		case <-wait:
		}
	}
}

var errWoken = errors.New("woken")

// untilWoken runs f, and ends it when the account is woken.
func (a *Account) untilWoken(ctx context.Context, woken <-chan struct{}, f func(context.Context) error) error {
	inner, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	logs.Go(func() {
		defer close(done)
		for {
			select {
			case <-inner.Done():
				return
			case <-woken:
				if !weak.Without(weak.WakeUp) {
					cancel(errWoken)
				}
			}
		}
	})
	err := f(inner)
	cancel(nil)
	<-done // so that it can't take a wake-up that comes later
	// After a refusal the password must not be sent again, woken or not.
	if context.Cause(inner) == errWoken && !errors.Is(err, provider.ErrSignIn) {
		return errWoken
	}
	return err
}

// retries decides how long to wait before the next try.
type retries struct {
	since time.Time // of the first failure
	wait  time.Duration
	short int // connections that worked, but not for long
}

// lost is called when a connection ended that had worked for some time.
func (r *retries) lost(after time.Duration) {
	if after >= steady {
		*r = retries{}
		return
	}
	r.since = time.Time{}
	if r.short++; r.short < 3 {
		r.wait = 0
	}
}

func (r *retries) next() time.Duration {
	if r.since.IsZero() {
		r.since = clock.Now()
	}
	// A server that lets pigeon in and throws it out again isn't pestered.
	if clock.Now().Sub(r.since) < quicklyFor && r.short < 3 {
		return quickly
	}
	r.wait = min(max(2*r.wait, time.Second), longestWait)
	return r.wait
}

// stay signs in and syncs until something goes wrong. s is nil if the server has
// no conversations of its own.
func (a *Account) stay(ctx context.Context, pos *position, sink provider.Sink, s *sorting, signedIn *time.Time) error {
	reported := make(chan struct{}, 1)
	c, err := openSession(ctx, a.settings, a.gate, listening(reported), nil)
	if err != nil {
		return err
	}
	defer c.close()
	if s != nil {
		defer s.offline()
	}
	*signedIn = clock.Now()
	stored, err := sink.Stored(ctx)
	if err != nil {
		return &storeError{err}
	}
	a.places.load(stored)
	a.extra.up()
	defer a.extra.down()

	y := &syncer{places: &a.places, session: c, sink: sink, index: newIndex(stored), pos: *pos, allIsArchive: a.settings.kind.AllIsArchive, empty: map[spot]bool{}}
	full := clock.After(checkEvery)
	again := true
	for all := true; ; {
		first := !y.pos.Synced
		y.more = false
		err := y.check(ctx, all)
		*pos = y.pos
		if err != nil {
			return err
		}
		sink.Status(provider.Online, nil)
		var answers <-chan struct{}
		if s != nil {
			answers = s.ask(y.index.unsorted())
		}
		if all = false; first {
			continue // so that the inbox is open for the next step
		}

		var poll <-chan time.Time
		if !c.caps.Has(imap.CapIdle) {
			poll = clock.After(pollEvery)
		}
		if weak.Without(weak.FullCheck) {
			full = nil
		}
		// Another one follows until a look finds nothing.
		var look <-chan time.Time
		if (again || y.more) && poll == nil && !weak.Without(weak.SecondLook) {
			look = clock.After(lookAgain)
		}
		again, y.quick = true, false
		live := reported
		if weak.Without(weak.Live) {
			live = nil
		}
		err = c.watch(func(lost <-chan struct{}) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-lost:
				return errLost
			case <-live:
				logs.Step(ctx, "the server reports a change")
			case <-poll:
			case <-look:
				again, y.quick = false, true
			case <-answers:
			case <-full:
				logs.Step(ctx, "time for a full check")
				all, full = true, clock.After(checkEvery)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if s != nil {
			for _, a := range s.answers() {
				y.index.sorted(a.at, a.thread)
				if y.index.changes() >= 5*chunk { // so that no other account has to wait long
					if err := y.store(ctx, false); err != nil {
						return err
					}
				}
			}
			if y.index.changes() > 0 {
				if err := y.store(ctx, false); err != nil {
					return err
				}
			}
		}
	}
}

// check compares the inbox with the server, or all folders that are kept in
// sync. Except in the first sync, the inbox is the last one and stays open.
func (y *syncer) check(ctx context.Context, all bool) error {
	if !all {
		return y.round(ctx, []provider.FolderID{y.index.inbox})
	}
	if err := y.lookForFolders(); err != nil {
		return err
	}
	inbox, ok := withRole(y.folders, provider.Inbox)
	if !ok {
		return &provider.Failure{Err: provider.ErrOffline, Text: "The server has no inbox"}
	}
	y.index.inbox = inbox
	kept := []provider.FolderID{inbox}
	if sent, ok := withRole(y.folders, provider.Sent); ok {
		if y.pos.Synced {
			kept = []provider.FolderID{sent, inbox}
		} else {
			kept = []provider.FolderID{inbox, sent} // what the user waits for comes first
		}
	}
	y.drop(kept)
	return y.round(ctx, kept)
}

// errLost means that the server or the network ended the connection.
var errLost = logs.Known(errors.New("connection lost"))

// listening makes a client that notes every report of the server in a channel.
func listening(reported chan<- struct{}) *imapclient.Options {
	note := func() {
		select {
		case reported <- struct{}{}:
		default: // one is waiting already
		}
	}
	return &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{
		Mailbox: func(*imapclient.UnilateralDataMailbox) { note() },
		Expunge: func(uint32) { note() },
		Fetch: func(m *imapclient.FetchMessageData) {
			for m.Next() != nil {
			}
			note()
		},
	}}
}

// Supports lists no change yet: everything that changes a mailbox comes with M3.
func (a *Account) Supports() []provider.Feature { return []provider.Feature{provider.FeatureOriginal} }

// Limits aren't known before anything can be sent.
func (a *Account) Limits() provider.Limits { return provider.Limits{} }

// The rest of the contract comes with reading in M2 and sending in M4.

func (a *Account) OpenFolder(context.Context, provider.FolderID, provider.Cursor) (provider.Page, error) {
	return provider.Page{}, provider.ErrNotSupported
}

func (a *Account) Complete(context.Context, provider.ConversationKey) ([]provider.Message, error) {
	return nil, provider.ErrNotSupported
}

func (a *Account) Attachment(context.Context, provider.MessageID, string) (io.ReadCloser, error) {
	return nil, provider.ErrNotSupported
}

func (a *Account) SetRead(context.Context, []provider.MessageID, bool) error {
	return provider.ErrNotSupported
}

func (a *Account) Send(context.Context, provider.Outgoing) error { return provider.ErrNotSupported }
