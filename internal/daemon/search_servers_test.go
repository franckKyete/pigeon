// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"errors"
	"testing"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
)

func TestSearchNotes(t *testing.T) {
	cannot := func(why string) error { return &provider.Failure{Err: provider.ErrCannotRun, Text: why} }
	accents := cannot("words with accents are searched only on this computer")
	part := &provider.Failure{Err: errors.New("x"), Text: "a folder can't be searched"}
	for name, one := range map[string]struct {
		accounts []*searchedAccount
		unknown  []string
		note     string
		working  string
		retry    bool
	}{
		"all done":    {accounts: []*searchedAccount{{name: "Work", done: true}}},
		"searching":   {accounts: []*searchedAccount{{name: "Work", busy: true}, {name: "Club", busy: true}}, working: "Searching Work and Club…"},
		"offline":     {accounts: []*searchedAccount{{name: "Work", failed: provider.ErrOffline}}, note: "Offline: only mail on this computer", retry: true},
		"one offline": {accounts: []*searchedAccount{{name: "Work", done: true}, {name: "Club", failed: provider.ErrOffline}}, note: "Not searched: Club (offline)", retry: true},
		"accents":     {accounts: []*searchedAccount{{name: "Work", failed: accents}, {name: "Club", failed: accents}}, note: "The servers weren't searched: words with accents are searched only on this computer"},
		"a filter":    {accounts: []*searchedAccount{{name: "Work", done: true}, {name: "Club", failed: cannot("doesn't know has:drive")}, {name: "Home", failed: cannot("doesn't know has:drive")}}, unknown: []string{"has:drive"}, note: "Not searched: this computer, Club and Home (doesn't know has:drive)"},
		"a folder":    {accounts: []*searchedAccount{{name: "Work", partial: part, done: true}}, note: "Not searched: Work (some mail couldn't be searched)", retry: true},
		"sign-in":     {accounts: []*searchedAccount{{name: "Work", done: true}, {name: "Club", failed: provider.ErrSignIn}}, note: "Not searched: Club (sign-in refused)"},
		"two reasons": {accounts: []*searchedAccount{{name: "Work", failed: accents}, {name: "Club", failed: provider.ErrOffline}}, note: "Not searched: Work (words with accents are searched only on this computer); Club (offline)", retry: true},
		"no accounts": {},
	} {
		s := &serverSearch{accounts: one.accounts}
		var head protocol.SearchRow
		s.report(&head, one.unknown)
		if head.Note != one.note || head.Working != one.working || head.Retry != one.retry {
			t.Errorf("%s: %+v", name, head)
		}
	}
}

// A search goes on for more rows or another try, and starts again otherwise.
func TestSearchGoesOn(t *testing.T) {
	var s searches
	list := []accounts.Account{{ID: 1}}
	of := func(query string, limit, retry int) *serverSearch {
		return s.of(protocol.SearchFields{Query: query, Limit: limit, Retry: retry}, list)
	}
	first := of("walk", 50, 0)
	if of("walk", 100, 0) != first || of("walk", 100, 1) != first {
		t.Error("it started again for more rows or another try")
	}
	again := of("walk", 50, 0)
	if again == first {
		t.Error("the same search, asked for anew, didn't start again")
	}
	if of("boat", 100, 1) == again {
		t.Error("another search went on with this one")
	}
}
