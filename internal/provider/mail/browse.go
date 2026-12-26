// SPDX-License-Identifier: GPL-3.0-only

// What the user looks at is fetched over the extra connection, and handed to the
// one that syncs, which stores it like everything else.

package mail

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/weak"
)

const (
	// pageSize is how many messages a page of a folder has.
	pageSize = 50
	// A conversation is searched for by the IDs of its messages. These bound what
	// strangers can make pigeon ask.
	searchedIDs    = 100
	idsPerSearch   = 10
	maxID          = 250
	searchPasses   = 3
	maxFoundByPass = 500
	// What was just searched for isn't searched for again.
	searchAgainAfter = 2 * time.Minute
)

// looked is what the extra connection saw in a folder.
type looked struct {
	folder  provider.FolderID
	at      folderPosition
	listed  bool       // all is filled in
	all     []imap.UID // every message there, the newest first
	headers []fetched
}

// look opens a folder on the extra connection, and fetches the headers of the
// messages that pick chooses. If list is set, pick chooses among all messages of
// the folder, else it gets none.
func (a *Account) look(ctx context.Context, f provider.FolderID, list bool, pick func(*session, []imap.UID) ([]imap.UID, error)) (l looked, err error) {
	l.folder, l.listed = f, list
	err = a.useBetween(ctx, func(s *session) error {
		s.folder = ""
		data, err := s.examine(f)
		if err != nil {
			return err
		}
		s.folder, s.validity = f, data.UIDValidity
		l.at = folderPosition{Validity: data.UIDValidity, Next: uint32(data.UIDNext), Messages: data.NumMessages}
		if s.caps.Has(imap.CapCondStore) {
			l.at.ModSeq = data.HighestModSeq
		}
		if list {
			if l.all, err = s.present(time.Time{}); err != nil {
				return err
			}
			slices.Sort(l.all)
			slices.Reverse(l.all)
		}
		uids, err := pick(s, l.all)
		if err != nil || len(uids) == 0 {
			return err
		}
		l.headers, err = s.headers(uids)
		return err
	})
	var answer *imap.Error
	if errors.As(err, &answer) {
		err = &provider.Failure{Err: errFailed, Text: "The server doesn't open this folder", Server: answer.Text}
	}
	return l, err
}

// take stores what was seen, and returns the messages. wanted leaves out those
// that don't belong to what was asked for. What was asked for is kept until
// pigeon starts again, however old it is. A folder that was opened, or had
// something that was asked for, is looked at from now on.
func (y *syncer) take(l looked, wanted func(provider.Message) bool) []provider.Message {
	if l.listed {
		there := make(map[imap.UID]bool, len(l.all))
		for _, uid := range l.all {
			there[uid] = true
		}
		for uid := range y.index.in(l.folder, l.at.Validity) {
			// What came after the look isn't missing from it.
			if !there[uid] && uint32(uid) < l.at.Next {
				y.index.gone(spot{l.folder, l.at.Validity, uid})
			}
		}
	}
	if y.numberedAnew(l) {
		return nil
	}
	for _, at := range y.index.outdated(l.folder, l.at.Validity) {
		y.index.gone(at)
	}
	var all []provider.Message
	for _, m := range l.headers {
		if len(m.header) == 0 {
			continue // deleted just now
		}
		message := readHeader(m.header, m.arrived, m.size)
		if wanted != nil && !wanted(message) {
			continue
		}
		at := spot{l.folder, l.at.Validity, m.uid}
		switch {
		case l.listed || l.folder != y.index.inbox || weak.Without(weak.InboxLook):
			y.index.found(at, message, isRead(m.flags))
		case y.index.at[at] != nil:
			// The inbox is the check's: the look can be the older one, so what is
			// known there stays as it is.
		case y.droppedByCheck(at):
			continue
		default:
			y.index.found(at, message, isRead(m.flags))
		}
		y.asked[at] = true
		k := y.index.at[at]
		message.Conversation = k.conversation
		message.InInbox, message.Read, message.Places = k.state(y.index.inbox)
		all = append(all, message)
	}
	// A check may have looked at the folder since, or may be doing so right now.
	// What was stored here is then older than what it knows.
	before, known := y.pos.Folders[l.folder]
	if known && (y.checking || changedBetween(before, l.at)) {
		y.outpaced(l.folder, l.at)
	}
	// Not one that was only searched: every check would look at all of them. Nor
	// the inbox or sent mail: their positions say that everything up to there is
	// stored, which only a check can say.
	sent, _ := withRole(y.folders, provider.Sent)
	if !known && l.folder != y.index.inbox && l.folder != sent && (wanted == nil || len(all) > 0) {
		if l.folder != y.index.inbox {
			l.at.Since = y.sink.Since().Format(time.DateOnly)
		}
		y.pos.Folders[l.folder] = l.at
		y.followed = true
	}
	return all
}

// numberedAnew says that a look at the inbox and what is stored of it go by
// different numberings. The inbox is the check's: the look can be the older one,
// and taking it would drop mail that is there.
func (y *syncer) numberedAnew(l looked) bool {
	return l.folder == y.index.inbox && len(y.index.outdated(l.folder, l.at.Validity)) > 0 && !weak.Without(weak.InboxLook)
}

// droppedByCheck says that a check of the inbox has been past a message that
// isn't stored: it has left the inbox since it was looked at.
func (y *syncer) droppedByCheck(at spot) bool {
	stored := y.pos.Folders[at.folder]
	return y.pos.Synced && stored.Validity == at.validity && uint32(at.uid) < stored.Next
}

// OpenFolder fetches a page of a folder, the newest first, and stores it before
// it returns. It needs Sync to be running.
func (a *Account) OpenFolder(ctx context.Context, f provider.FolderID, cursor provider.Cursor) (page provider.Page, err error) {
	var validity, before uint32
	if cursor != "" {
		if _, err := fmt.Sscanf(string(cursor), "%d/%d", &validity, &before); err != nil {
			return page, &provider.Failure{Err: errFailed, Text: "This folder has to be opened again"}
		}
	}
	more := false
	l, err := a.look(ctx, f, true, func(s *session, all []imap.UID) ([]imap.UID, error) {
		if validity == s.validity {
			i := slices.IndexFunc(all, func(uid imap.UID) bool { return uint32(uid) < before })
			if i < 0 {
				return nil, nil
			}
			all = all[i:]
		}
		more = len(all) > pageSize
		return all[:min(len(all), pageSize)], nil
	})
	if err != nil {
		return page, err
	}
	err = a.errands.run(ctx, func(y *syncer) { page.Messages = y.take(l, nil) })
	if err != nil {
		return provider.Page{}, err
	}
	if more {
		lowest := l.headers[0].uid
		for _, m := range l.headers {
			lowest = min(lowest, m.uid)
		}
		page.Next = provider.Cursor(fmt.Sprintf("%d/%d", l.at.Validity, lowest))
	}
	return page, nil
}

// Complete looks for older messages of a conversation on the server, stores them
// folder by folder, and returns those it found. Trash, Spam and Drafts are left
// out. The inbox is all there already. What was searched for a moment ago isn't
// searched for again.
func (a *Account) Complete(ctx context.Context, key provider.ConversationKey) ([]provider.Message, error) {
	var ids []string
	var known []provider.Folder
	err := a.errands.run(ctx, func(y *syncer) {
		ids = y.index.mentioned(key)
		known = slices.Clone(y.folders)
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	var all []provider.Message
	var failed error
	var done []string
	found := map[provider.MessageID]bool{}
	folders := searched(known, a.settings.kind.AllIsArchive)
	next := a.unsearched(ids)
	for range searchPasses {
		part := searchable(next, searchedIDs-len(done))
		next = nil
		if len(part) == 0 {
			break
		}
		done = append(done, part...)
		for _, f := range folders {
			l, err := a.look(ctx, f, false, func(s *session, _ []imap.UID) ([]imap.UID, error) { return s.mentioning(part) })
			var one *provider.Failure
			if errors.As(err, &one) && errors.Is(err, errFailed) {
				logs.Step(ctx, "a folder can't be searched", logs.Err(err))
				failed = err
				continue // the others still can
			}
			if err != nil {
				return all, err
			}
			if len(l.headers) == 0 {
				continue
			}
			err = a.errands.run(ctx, func(y *syncer) {
				for _, m := range y.take(l, func(m provider.Message) bool { return mentions(m, seen) }) {
					for _, id := range ownFirst(m.Global, m.References) {
						if !seen[id] {
							seen[id] = true
							next = append(next, id) // for the next pass
						}
					}
					if !found[m.ID] {
						found[m.ID] = true
						all = append(all, m)
					}
				}
			})
			if err != nil {
				return all, err
			}
		}
	}
	if failed == nil {
		a.remember(done)
	}
	return all, failed
}

// unsearched leaves out the IDs that were searched for a moment ago.
func (a *Account) unsearched(ids []string) []string {
	a.searchedMu.Lock()
	defer a.searchedMu.Unlock()
	maps.DeleteFunc(a.searchedAt, func(_ string, at time.Time) bool { return clock.Now().Sub(at) >= searchAgainAfter })
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { _, ok := a.searchedAt[id]; return ok })
}

func (a *Account) remember(ids []string) {
	a.searchedMu.Lock()
	defer a.searchedMu.Unlock()
	for _, id := range ids {
		a.searchedAt[id] = clock.Now()
	}
}

// searched are the folders to look through, in order: sent mail and the archive
// first. Where the archive holds all mail, the others add nothing.
func searched(folders []provider.Folder, allIsArchive bool) []provider.FolderID {
	var first, others []provider.FolderID
	for _, role := range []provider.Role{provider.Sent, provider.Archive} {
		if f, ok := withRole(folders, role); ok {
			first = append(first, f)
		}
	}
	if _, ok := withRole(folders, provider.Archive); ok && allIsArchive {
		return first
	}
	for _, f := range folders {
		if f.Role == "" {
			others = append(others, f.ID)
		}
	}
	return append(first, others...)
}

// searchable are the first IDs, at most limit, that can be put into a search.
// Anything but plain ASCII would have to be sent as a literal, which the
// read-only guard refuses.
func searchable(ids []string, limit int) []string {
	var all []string
	for _, id := range ids {
		if len(all) < limit && len(id) <= maxID && !strings.ContainsFunc(id, func(r rune) bool { return r <= ' ' || r > '~' }) {
			all = append(all, id)
		}
	}
	return all
}

func mentions(m provider.Message, ids map[string]bool) bool {
	return ids[m.Global] || slices.ContainsFunc(m.References, func(id string) bool { return ids[id] })
}

// mentioning returns the messages of the open folder that have one of the IDs,
// or follow one.
func (s *session) mentioning(ids []string) ([]imap.UID, error) {
	var all []imap.UID
	for part := range slices.Chunk(ids, idsPerSearch) {
		var each []imap.SearchCriteria
		for _, id := range part {
			for _, field := range []string{"Message-ID", "References", "In-Reply-To"} {
				each = append(each, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: field, Value: "<" + id + ">"}}})
			}
		}
		criteria := either(each)
		criteria.NotFlag = []imap.Flag{imap.FlagDeleted}
		err := s.conn.await(longTime, func() error {
			data, err := s.client.UIDSearch(&criteria, nil).Wait()
			if err == nil {
				all = append(all, data.AllUIDs()...)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(all)
	all = slices.Compact(all)
	return all[max(0, len(all)-maxFoundByPass):], nil
}

// either matches what matches any of them. There is at least one.
func either(of []imap.SearchCriteria) imap.SearchCriteria {
	if len(of) == 1 {
		return of[0]
	}
	return imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{either(of[:len(of)/2]), either(of[len(of)/2:])}}}
}
