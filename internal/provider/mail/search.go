// SPDX-License-Identifier: GPL-3.0-only

// Searching a server: with its own search where it has one, and else with the
// standard search, one folder after the other. Where one folder holds all mail,
// its own search needs only that one.

package mail

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/query"
)

// toSearch is a folder that has matches left to give. Below is 0 until it was
// searched, and then the lowest number that was given.
type toSearch struct {
	Folder   provider.FolderID
	Validity uint32
	Below    uint32
}

// Search finds a page of one folder, the newest first, and stores it before it
// returns. All folders are searched first, and then those with older matches go
// on. It needs Sync to be running.
func (a *Account) Search(ctx context.Context, q provider.Query, cursor provider.Cursor) (page provider.Page, err error) {
	if err := a.canRun(q); err != nil {
		return page, err
	}
	var queue []toSearch
	if cursor != "" {
		if err := json.Unmarshal([]byte(cursor), &queue); err != nil {
			return page, &provider.Failure{Err: errFailed, Text: "This search has to be started again"}
		}
	} else if !query.Nothing(q) {
		var folders []provider.Folder
		if err := a.errands.run(ctx, func(y *syncer) { folders = slices.Clone(y.folders) }); err != nil {
			return page, err
		}
		for _, f := range a.toSearch(folders) {
			queue = append(queue, toSearch{Folder: f})
		}
	}
	if len(queue) == 0 {
		return page, nil
	}
	one := queue[0]

	// The server's own search runs on the second connection. What it finds is
	// fetched over the extra one, like the rest.
	find := func(s *session) ([]imap.UID, error) { return s.matching(q) }
	if a.settings.kind.Search != nil {
		validity, uids, err := a.askOwn(ctx, one.Folder, a.settings.kind.Search(q))
		if errors.Is(err, errFailed) {
			return a.after(page, queue[1:]), err
		}
		if err != nil {
			return page, err
		}
		find = func(s *session) ([]imap.UID, error) {
			if s.validity != validity {
				return nil, nil // numbered anew in between
			}
			return uids, nil
		}
	}

	var picked []imap.UID
	more := false
	l, err := a.look(ctx, one.Folder, false, func(s *session, _ []imap.UID) ([]imap.UID, error) {
		uids, err := find(s)
		if err != nil {
			return nil, err
		}
		if one.Validity == s.validity {
			uids = slices.DeleteFunc(uids, func(uid imap.UID) bool { return uint32(uid) >= one.Below })
		}
		slices.Sort(uids)
		slices.Reverse(uids)
		more = len(uids) > pageSize
		picked = uids[:min(len(uids), pageSize)]
		return picked, nil
	})
	var failure *provider.Failure
	if errors.As(err, &failure) && errors.Is(err, errFailed) {
		return a.after(page, queue[1:]), err // the others still can
	}
	if err != nil {
		return page, err
	}
	// A server's own search finds drafts too.
	l.headers = slices.DeleteFunc(l.headers, func(m fetched) bool { return slices.Contains(m.flags, imap.FlagDraft) })
	var refused error
	if len(picked) > 0 {
		err := a.errands.run(ctx, func(y *syncer) {
			if y.numberedAnew(l) {
				refused = &provider.Failure{Err: errFailed, Text: "The inbox is being numbered anew"}
				return
			}
			// Unlike a folder that was opened, one with nothing in it isn't followed.
			page.Messages = y.take(l, func(provider.Message) bool { return true })
		})
		if err != nil {
			return provider.Page{}, err
		}
	}
	queue = queue[1:]
	if more {
		queue = append(queue, toSearch{one.Folder, l.at.Validity, uint32(picked[len(picked)-1])})
	}
	return a.after(page, queue), refused
}

// after says how a search goes on after a page.
func (a *Account) after(page provider.Page, queue []toSearch) provider.Page {
	if len(queue) > 0 {
		next, err := json.Marshal(queue)
		if err == nil {
			page.Next = provider.Cursor(next)
		}
		page.Older = !slices.ContainsFunc(queue, func(f toSearch) bool { return f.Below == 0 })
	}
	return page
}

// canRun says why a server can't be asked, if so.
func (a *Account) canRun(q provider.Query) error {
	cannot := func(why string) error { return &provider.Failure{Err: provider.ErrCannotRun, Text: why} }
	if len(q.Extra) > 0 && a.settings.kind.Search == nil {
		return cannot("doesn't know " + strings.Join(q.Extra, " "))
	}
	// Such words would be sent as literals, which the read-only guard refuses, and
	// it ends the connection with that. So they are never sent.
	all := strings.Join(append([]string{q.Words, q.From, q.To, q.Subject}, q.Extra...), " ")
	if strings.ContainsFunc(all, func(r rune) bool { return r > unicode.MaxASCII }) {
		return cannot("words with accents are searched only on this computer")
	}
	return nil
}

// toSearch are the folders to search, in order. With a search of its own, the
// folder with all mail is enough.
func (a *Account) toSearch(folders []provider.Folder) []provider.FolderID {
	if f, ok := withRole(folders, provider.Archive); ok && a.settings.kind.Search != nil && a.settings.kind.AllIsArchive {
		return []provider.FolderID{f}
	}
	var all []provider.FolderID
	for _, role := range []provider.Role{provider.Inbox, provider.Sent, provider.Archive, ""} {
		for _, f := range folders {
			if f.Role == role {
				all = append(all, f.ID)
			}
		}
	}
	return all
}

// askOwn runs the server's own search on the second connection.
func (a *Account) askOwn(ctx context.Context, f provider.FolderID, text string) (validity uint32, uids []imap.UID, err error) {
	var failed error
	err = a.searches.run(ctx, func(c *threadSession) {
		failed = c.conn.await(longTime, func() (err error) {
			validity, uids, err = c.threads.Search(string(f), text)
			return err
		})
		var answer *imap.Error
		if failed != nil && !errors.As(failed, &answer) {
			c.lost = failed
		}
	})
	if err != nil {
		return 0, nil, err
	}
	var answer *imap.Error
	if errors.As(failed, &answer) {
		return 0, nil, &provider.Failure{Err: errFailed, Text: "the server doesn't run this search", Server: answer.Text}
	}
	return validity, uids, nil
}

// matching returns the messages of the open folder that fit a query, but drafts.
func (s *session) matching(q provider.Query) (uids []imap.UID, err error) {
	criteria := searchCriteria(q)
	err = s.conn.await(longTime, func() error {
		data, err := s.client.UIDSearch(&criteria, nil).Wait()
		if err == nil {
			uids = data.AllUIDs()
		}
		return err
	})
	return uids, err
}

// searchCriteria writes a query for the standard search. What is only there for
// a server's own search is left out.
func searchCriteria(q provider.Query) imap.SearchCriteria {
	header := func(key, value string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: value}}}
	}
	c := imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted, imap.FlagDraft}, SentSince: q.After, SentBefore: q.Before}
	if q.UnreadOnly {
		c.NotFlag = append(c.NotFlag, imap.FlagSeen)
	}
	for _, t := range query.Terms(q.Words) {
		c.Text = append(c.Text, t.Text)
	}
	for _, t := range query.Terms(q.From) {
		from := header("From", t.Text)
		c.And(&from)
	}
	for _, t := range query.Terms(q.Subject) {
		subject := header("Subject", t.Text)
		c.And(&subject)
	}
	for _, t := range query.Terms(q.To) {
		one := either([]imap.SearchCriteria{header("To", t.Text), header("Cc", t.Text), header("Bcc", t.Text)})
		c.And(&one)
	}
	return c
}
