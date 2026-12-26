// SPDX-License-Identifier: GPL-3.0-only

// What a search asks the servers, one account apart from the other, so that a
// slow one holds back nobody.

package daemon

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

// serverSearch is what the servers have given for one search. It is kept while
// the same search is watched again, for more rows or another try.
type serverSearch struct {
	// Changed is sent when an account's part does.
	Changed signal.Signal

	query string
	// rows and retry are what the last view asked for. Only searches uses them.
	rows, retry int
	// mu is for the fields of the accounts and again, and never held while anyone
	// waits for a server.
	mu       sync.Mutex
	accounts []*searchedAccount
	// again is set when the user has asked to try once more.
	again bool
}

type searchedAccount struct {
	// turn is held while a page is fetched, so that one is fetched at a time.
	turn sync.Mutex

	id    accounts.ID
	name  string
	found []cache.Ref
	next  provider.Cursor
	// started is set by the first page, older once all places were looked at,
	// and done once there is nothing left to ask.
	started, older, done, busy bool
	// failed is why the last page didn't come, and partial why some of the mail
	// couldn't be searched.
	failed, partial error
}

// searches holds the search that was last asked of the servers.
type searches struct {
	mu   sync.Mutex
	last *serverSearch
}

// of returns the state of a search. It goes on with the last one for a view that
// asks for more rows of it, or once more for what failed. Any other one starts
// from the beginning.
func (s *searches) of(f protocol.SearchFields, list []accounts.Account) *serverSearch {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil || s.last.query != f.Query || f.Limit <= s.last.rows && f.Retry <= s.last.retry {
		s.last = &serverSearch{query: f.Query}
		for _, a := range list {
			s.last.accounts = append(s.last.accounts, &searchedAccount{id: a.ID, name: a.Name()})
		}
	}
	s.last.mu.Lock()
	s.last.again = f.Retry > s.last.retry
	s.last.mu.Unlock()
	s.last.rows, s.last.retry = f.Limit, f.Retry
	return s.last
}

// askPage gets a page of one account's search.
type askPage func(context.Context, accounts.ID, provider.Query, provider.Cursor) (provider.Page, error)

// start asks every account for as much as a view of rows rows needs, until ctx
// ends.
func (s *serverSearch) start(ctx context.Context, ask askPage, q provider.Query, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.accounts {
		// What failed is tried once more. A search that some of the mail was
		// missing from starts again, but only if the user asks: what has arrived
		// stays while there is only more to show.
		if s.again && a.partial != nil {
			a.found, a.next, a.started, a.older, a.done, a.partial = nil, "", false, false, false, nil
		}
		if errors.Is(a.failed, provider.ErrCannotRun) {
			continue
		}
		a.failed = nil
		a.busy = !a.enough(rows)
		logs.Go(func() { s.load(ctx, ask, a, q, rows) })
	}
}

// enough says that an account has nothing to do for a view of rows rows. s.mu is
// held.
func (a *searchedAccount) enough(rows int) bool { return a.done || a.older && len(a.found) >= rows }

// load fetches pages of one account.
func (s *serverSearch) load(ctx context.Context, ask askPage, a *searchedAccount, q provider.Query, rows int) {
	a.turn.Lock()
	defer a.turn.Unlock()
	defer s.Changed.Send()
	for ctx.Err() == nil {
		s.mu.Lock()
		next, over := a.next, a.enough(rows) || a.failed != nil
		a.busy = !over
		s.mu.Unlock()
		if over {
			return
		}
		s.Changed.Send()
		page, err := ask(ctx, a.id, q, next)
		if ctx.Err() != nil {
			return // nobody wants it any more
		}
		s.mu.Lock()
		for _, m := range page.Messages {
			a.found = append(a.found, cache.Ref{Account: int64(a.id), Message: m.ID})
		}
		switch {
		// Asked again later, it goes on where it was.
		case errors.Is(err, provider.ErrOffline), errors.Is(err, provider.ErrSignIn):
			a.failed = err
		case errors.Is(err, provider.ErrCannotRun):
			a.failed, a.done = err, true
		default:
			if err != nil {
				logs.Step(ctx, "a search is incomplete", logs.Err(err))
				a.partial = err
			}
			a.next, a.started, a.older, a.done = page.Next, true, page.Older, page.Next == ""
		}
		s.mu.Unlock()
	}
}

// computer is what a note calls the mail on this computer.
const computer = "this computer"

// report puts what is known of the accounts into the row of the search, and
// returns what their servers have found. unknown are the filters that the search
// on this computer doesn't know. more says that a server has older matches.
func (s *serverSearch) report(head *protocol.SearchRow, unknown []string) (found []cache.Ref, more bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The names of those that weren't searched, by the reason.
	var reasons []string
	skipped := map[string][]string{}
	skip := func(reason, name string) {
		if !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
		skipped[reason] = append(skipped[reason], name)
	}
	if len(unknown) > 0 {
		skip("doesn't know "+strings.Join(unknown, " "), computer)
	}
	var working []string
	offline, cannot := 0, 0
	for _, a := range s.accounts {
		found = append(found, a.found...)
		state := "done"
		switch {
		case a.busy:
			state = "searching"
			working = append(working, a.name)
		case errors.Is(a.failed, provider.ErrCannotRun):
			state = "skipped"
			cannot++
			skip(a.failed.Error(), a.name)
		case errors.Is(a.failed, provider.ErrSignIn):
			state = "failed"
			skip("sign-in refused", a.name)
		case a.failed != nil:
			state = "offline"
			offline++
			head.Retry = true
			skip("offline", a.name)
		case a.partial != nil:
			state = "failed"
			head.Retry = true
			skip("some mail couldn't be searched", a.name)
		}
		more = more || a.started && !a.done && a.failed == nil
		head.Accounts = append(head.Accounts, protocol.SearchedAccount{Account: strconv.FormatInt(int64(a.id), 10), State: state})
	}
	if len(working) > 0 {
		head.Working = "Searching " + sentence(working) + "…"
	}
	all := len(s.accounts)
	switch {
	case len(reasons) == 0:
	case offline == all && len(unknown) == 0:
		head.Note = "Offline: only mail on this computer"
	case len(reasons) == 1 && len(unknown) == 0 && len(skipped[reasons[0]]) == all && cannot == all:
		head.Note = "The servers weren't searched: " + reasons[0]
	default:
		parts := make([]string, len(reasons))
		for i, reason := range reasons {
			parts[i] = sentence(skipped[reason]) + " (" + reason + ")"
		}
		head.Note = "Not searched: " + strings.Join(parts, "; ")
	}
	return found, more
}

// sentence writes names as a sentence does.
func sentence(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}
