// SPDX-License-Identifier: GPL-3.0-only

// Package engine keeps every account in sync with its provider. It treats them
// all alike.
package engine

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/weak"
)

// startAgain is how long to wait after an account couldn't be started, such as
// while the keyring is locked.
const startAgain = 10 * time.Second

// Engine runs the sync of all accounts.
type Engine struct {
	// Changed is sent when the state of an account changes.
	Changed signal.Signal

	accounts *accounts.Manager
	cache    *cache.Cache
	maxAge   func() time.Duration
	maxSize  func() int64

	woken  signal.Signal
	mu     sync.Mutex
	states map[accounts.ID]State
	open   map[accounts.ID]provider.Account // those that are syncing
	since  time.Time                        // when pigeon started or the computer woke up
	late   map[accounts.ID]*time.Timer      // until an account has been offline for long
	slept  time.Duration                    // how long the computer had slept in all by then
	listed bool                             // all accounts have been started once
	// behind are the accounts that haven't caught up since then. While the value
	// is true, even their old connection hasn't been dropped yet.
	behind map[accounts.ID]bool
}

// Wake makes every account connect again at once.
func (e *Engine) Wake() {
	e.mu.Lock()
	e.since, e.slept = clock.Now(), clock.Slept()
	for id, s := range e.states {
		if !s.NeedsYou() {
			e.behind[id] = s.Status != provider.Offline
		}
	}
	e.mu.Unlock()
	e.lookLater()
	e.woken.Send()
}

// lookLater makes those who watch look again once the time to catch up is over.
func (e *Engine) lookLater() { time.AfterFunc(clock.Real(catchUp+time.Second), e.Changed.Send) }

// catchUp is how long popups wait for all accounts after pigeon started or the
// computer slept.
const catchUp = 20 * time.Second

// CatchingUp says that some account isn't back yet after pigeon started or the
// computer slept, so what is known of its mail may be old.
func (e *Engine) CatchingUp() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if weak.Without(weak.CatchUp) {
		return false
	}
	if clock.Slept()-e.slept >= clock.ShortSleep {
		return true // the computer has just woken up, and Wake comes in a moment
	}
	return clock.Now().Sub(e.since) < catchUp && (!e.listed || len(e.behind) > 0)
}

// patience is how long an account may be without a connection before anyone is
// told.
const patience = time.Minute

// State is how an account is doing.
type State struct {
	Status provider.Status
	Err    error     // why it isn't online
	Since  time.Time // when Status began
}

// Offline says that the account has been without a connection for so long that
// the user should know.
func (s State) Offline() bool {
	return s.Status == provider.Offline && clock.Now().Sub(s.Since) >= patience
}

// NeedsYou says that the account has stopped until the user changes it.
func (s State) NeedsYou() bool {
	return s.Status == provider.SignInRefused || s.Status == provider.Unsafe
}

// New returns an engine that hasn't started. maxAge is how long mail outside the
// inbox is kept, and texts in general. maxSize is how many bytes of text are kept.
func New(m *accounts.Manager, c *cache.Cache, maxAge func() time.Duration, maxSize func() int64) *Engine {
	return &Engine{accounts: m, cache: c, maxAge: maxAge, maxSize: maxSize, open: map[accounts.ID]provider.Account{}, states: map[accounts.ID]State{}, late: map[accounts.ID]*time.Timer{}, since: clock.Now(), slept: clock.Slept(), behind: map[accounts.ID]bool{}}
}

// States returns the state of every account that runs.
func (e *Engine) States() map[accounts.ID]State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return maps.Clone(e.states)
}

// running is the sync of one account.
type running struct {
	account accounts.Account
	cancel  context.CancelFunc
	done    chan struct{}
}

func (r running) stop() {
	r.cancel()
	<-r.done
}

// Run syncs all accounts, and follows changes to them, until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	changed, stop := signal.Listen(&e.accounts.Changed)
	defer stop()
	e.lookLater()
	if err := e.cache.Unask(ctx); err != nil && ctx.Err() == nil {
		logs.Warn("old texts stay for now", logs.Err(err))
	}
	all := map[accounts.ID]running{}
	defer func() {
		for _, r := range all {
			r.stop()
		}
	}()
	for {
		var again <-chan time.Time
		if err := e.follow(ctx, all); err != nil && ctx.Err() == nil {
			logs.Warn("following the accounts failed", logs.Err(err))
			again = time.After(startAgain)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-again:
		}
	}
}

// follow starts and stops accounts until all fits what the user has set up.
func (e *Engine) follow(ctx context.Context, all map[accounts.ID]running) error {
	list, err := e.accounts.List(ctx)
	if err != nil {
		return err
	}
	wanted := map[accounts.ID]bool{}
	for _, a := range list {
		wanted[a.ID] = true
		if r, runs := all[a.ID]; runs {
			if r.account.Revision == a.Revision {
				continue
			}
			r.stop()
		}
		all[a.ID] = e.start(ctx, a)
	}
	for id, r := range all {
		if !wanted[id] {
			r.stop()
			delete(all, id)
			e.mu.Lock()
			delete(e.states, id)
			delete(e.behind, id)
			if t := e.late[id]; t != nil {
				t.Stop()
				delete(e.late, id)
			}
			e.mu.Unlock()
			e.Changed.Send()
		}
	}
	e.mu.Lock()
	e.listed = true
	e.mu.Unlock()
	// An account can be removed while its mail is being stored, so look at what
	// is there, not at what was running.
	cached, err := e.cache.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, id := range cached {
		if !wanted[accounts.ID(id)] {
			if err := e.cache.Forget(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) start(ctx context.Context, a accounts.Account) running {
	ctx, cancel := context.WithCancel(ctx)
	r := running{a, cancel, make(chan struct{})}
	e.set(a.ID, provider.Offline, nil)
	logs.Go(func() {
		defer close(r.done)
		for {
			err := e.sync(ctx, a)
			var question *provider.NeedsYes
			if ctx.Err() != nil || errors.Is(err, provider.ErrSignIn) || errors.As(err, &question) {
				return // the user has to change the account, and that starts it again
			}
			logs.Warn("syncing an account ended", logs.Account(int64(a.ID)), logs.Err(err))
			e.set(a.ID, provider.Offline, err)
			if clock.Sleep(ctx, startAgain) != nil {
				return
			}
		}
	})
	return r
}

func (e *Engine) sync(ctx context.Context, a accounts.Account) error {
	open, err := e.accounts.Open(ctx, a)
	if err != nil {
		return err
	}
	from, err := e.cache.Begin(ctx, int64(a.ID))
	if err != nil {
		return err
	}
	woken, stop := signal.Listen(&e.woken)
	defer stop()
	ctx, cancel := context.WithCancel(logs.WithAccount(ctx, int64(a.ID)))
	defer cancel()
	logs.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-woken:
				open.Wake()
			}
		}
	})
	e.mu.Lock()
	e.open[a.ID] = open
	e.mu.Unlock()
	fetched := make(chan struct{})
	logs.Go(func() {
		defer close(fetched)
		e.fetchTexts(ctx, a.ID, open)
	})
	defer func() {
		e.mu.Lock()
		delete(e.open, a.ID)
		e.mu.Unlock()
		cancel()
		<-fetched // before the data is closed
	}()
	return open.Sync(ctx, from, &sink{e, a})
}

func (e *Engine) set(id accounts.ID, status provider.Status, err error) {
	e.mu.Lock()
	old, had := e.states[id]
	now := State{Status: status, Err: err, Since: old.Since}
	if !had || old.Status != status {
		now.Since = clock.Now()
	}
	e.states[id] = now
	if !e.listed {
		e.behind[id] = false
	}
	if old, is := e.behind[id]; is {
		if status == provider.Offline {
			e.behind[id] = false
		} else if !old || now.NeedsYou() {
			delete(e.behind, id)
		}
	}
	if !had || old.Status != status {
		if t := e.late[id]; t != nil {
			t.Stop()
			delete(e.late, id)
		}
		if status == provider.Offline {
			// Those who watch have to look again once it has lasted.
			e.late[id] = time.AfterFunc(clock.Real(patience+time.Second), e.Changed.Send)
		}
	}
	e.mu.Unlock()
	if had && old.Status == status && old.Err == nil && err == nil {
		return
	}
	e.Changed.Send()
	if had && old.Status == status {
		return
	}
	switch status {
	case provider.Online:
		logs.Info("an account is connected", logs.Account(int64(id)), logs.Took(now.Since.Sub(old.Since)))
	case provider.Offline:
		if had {
			logs.Info("an account lost its connection", logs.Account(int64(id)), logs.Err(err))
		}
	case provider.SignInRefused:
		logs.Warn("a sign-in was refused", logs.Account(int64(id)))
	case provider.Unsafe:
		logs.Warn("a server is no longer as safe as before", logs.Account(int64(id)))
	}
}

// OpenFolder fetches a page of a folder and stores it. It returns where the next
// page starts, or "" after the last one.
func (e *Engine) OpenFolder(ctx context.Context, id accounts.ID, f provider.FolderID, page provider.Cursor) (provider.Cursor, error) {
	open := e.running(id)
	if open == nil {
		return "", provider.ErrOffline
	}
	got, err := open.OpenFolder(ctx, f, page)
	return got.Next, err
}

// Complete fetches the older messages of a conversation and stores them.
func (e *Engine) Complete(ctx context.Context, id accounts.ID, c provider.ConversationKey) error {
	open := e.running(id)
	if open == nil {
		return provider.ErrOffline
	}
	_, err := open.Complete(ctx, c)
	return err
}

// Search fetches a page of what an account's server finds, and stores it.
func (e *Engine) Search(ctx context.Context, id accounts.ID, q provider.Query, page provider.Cursor) (provider.Page, error) {
	open := e.running(id)
	if open == nil {
		return provider.Page{}, provider.ErrOffline
	}
	return open.Search(ctx, q, page)
}

// running returns an account that syncs, or nil.
func (e *Engine) running(id accounts.ID) provider.Account {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.open[id]
}

// sink is where a provider hands over an account's mail.
type sink struct {
	engine  *Engine
	account accounts.Account
}

func (s *sink) Apply(ctx context.Context, b provider.Batch) error {
	arrived, err := s.engine.cache.Apply(ctx, int64(s.account.ID), s.account.Address(), b)
	if err != nil {
		return err
	}
	if len(b.Messages) > 0 {
		logs.Info("messages stored", logs.Account(int64(s.account.ID)), logs.Count("messages", len(b.Messages)), logs.Count("arrived", arrived))
	}
	return nil
}

func (s *sink) Status(status provider.Status, err error) { s.engine.set(s.account.ID, status, err) }

func (s *sink) Stored(ctx context.Context) ([]provider.Stored, error) {
	return s.engine.cache.Stored(ctx, int64(s.account.ID))
}

func (s *sink) Since() time.Time { return clock.Now().Add(-s.engine.maxAge()) }
