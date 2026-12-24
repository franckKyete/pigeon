// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/provider"
)

// position is how far an account is synced. The core stores it without looking
// inside. Which messages there are isn't part of it, as the core stores those
// too.
type position struct {
	// Synced is set once the first sync is complete.
	Synced  bool                                 `json:"synced"`
	Folders map[provider.FolderID]folderPosition `json:"folders"`
}

// folderPosition is what a folder looked like when it was last complete. If it
// still looks like that, nothing has changed.
type folderPosition struct {
	Validity uint32 `json:"validity"`
	ModSeq   uint64 `json:"modseq,omitempty"` // 0 if the server doesn't count changes
	Next     uint32 `json:"next"`
	Messages uint32 `json:"messages"`
	Since    string `json:"since,omitempty"` // the age limit, as a day
}

func readPosition(p provider.Position) position {
	var pos position
	if json.Unmarshal(p, &pos) != nil {
		pos = position{} // start again: known messages are recognised
	}
	if pos.Folders == nil {
		pos.Folders = map[provider.FolderID]folderPosition{}
	}
	return pos
}

// chunk is how many messages are fetched and stored at once.
const chunk = 200

// syncer brings the core up to date over one session.
type syncer struct {
	session *session
	sink    provider.Sink
	index   *index
	pos     position
	folders []provider.Folder // what the core knows
}

// round compares folders with the server and stores every difference. Messages
// that are gone go last, after all folders have been looked at, so that one that
// only moved is never missing.
func (y *syncer) round(ctx context.Context, folders []provider.FolderID) error {
	var gone []spot
	done := map[provider.FolderID]folderPosition{}
	for _, f := range folders {
		missing, now, err := y.folder(ctx, f)
		if err != nil {
			return err
		}
		gone = append(gone, missing...)
		done[f] = now
	}
	for _, at := range gone {
		y.index.gone(at)
	}
	changed := !y.pos.Synced
	for f, now := range done {
		changed = changed || y.pos.Folders[f] != now
		y.pos.Folders[f] = now
	}
	if !changed && y.index.changes() == 0 {
		return nil
	}
	return y.store(ctx, true)
}

// store hands the changes to the core. last is set at the end of a round, which
// also ends the first sync.
func (y *syncer) store(ctx context.Context, last bool) error {
	b := y.index.batch()
	b.Initial = !y.pos.Synced
	b.Folders = y.folders
	next := y.pos
	next.Synced = next.Synced || last
	var err error
	if b.Position, err = json.Marshal(next); err != nil {
		return err
	}
	if err := y.sink.Apply(ctx, b); err != nil {
		return &storeError{err}
	}
	crashstep.At(crashstep.BatchStored)
	y.pos, y.folders = next, nil
	y.index.settled()
	return nil
}

// storeError means that the core couldn't store something. The index then knows
// more than the core.
type storeError struct{ error }

func (e *storeError) Unwrap() error { return e.error }

// folder fetches what is new in a folder, and returns what is gone from it. The
// inbox is complete, other folders reach back to the age limit.
func (y *syncer) folder(ctx context.Context, f provider.FolderID) (gone []spot, now folderPosition, err error) {
	data, err := y.session.examine(f)
	if err != nil {
		return nil, now, err
	}
	now = folderPosition{Validity: data.UIDValidity, Next: uint32(data.UIDNext), Messages: data.NumMessages}
	if y.session.caps.Has(imap.CapCondStore) {
		now.ModSeq = data.HighestModSeq
	}
	var since time.Time
	if f != y.index.inbox {
		since = y.sink.Since()
		now.Since = since.Format(time.DateOnly)
	}
	before := y.pos.Folders[f]
	if now == before && now.ModSeq != 0 {
		return nil, now, nil
	}

	uids, err := y.session.present(since)
	if err != nil {
		return nil, now, err
	}
	known := y.index.in(f, now.Validity)
	present := make(map[imap.UID]bool, len(uids))
	var missing []imap.UID
	for _, uid := range uids {
		present[uid] = true
		if !known[uid] {
			missing = append(missing, uid)
		}
	}
	// The newest first, so that they are there soon.
	slices.Sort(missing)
	slices.Reverse(missing)
	for part := range slices.Chunk(missing, chunk) {
		if err := y.fetch(ctx, f, now.Validity, part); err != nil {
			return nil, now, err
		}
	}

	if len(known) > 0 {
		changedSince := uint64(0)
		if before.Validity == now.Validity && now.ModSeq != 0 {
			changedSince = before.ModSeq
		}
		if changedSince == 0 || changedSince != now.ModSeq {
			if err := y.flags(f, now.Validity, changedSince); err != nil {
				return nil, now, err
			}
		}
	}
	for uid := range known {
		if !present[uid] {
			gone = append(gone, spot{f, now.Validity, uid})
		}
	}
	return append(gone, y.index.outdated(f, now.Validity)...), now, nil
}

func (y *syncer) fetch(ctx context.Context, f provider.FolderID, validity uint32, uids []imap.UID) error {
	all, err := y.session.headers(uids)
	if err != nil {
		return err
	}
	for _, m := range all {
		raw := m.FindBodySection(headerPart)
		at := spot{f, validity, m.UID}
		y.index.found(at, readHeader(raw, m.InternalDate, m.RFC822Size), isRead(m.Flags))
	}
	crashstep.At(crashstep.BatchFetched)
	return y.store(ctx, false)
}

func (y *syncer) flags(f provider.FolderID, validity uint32, changedSince uint64) error {
	all, err := y.session.flags(changedSince)
	if err != nil {
		return err
	}
	for _, m := range all {
		y.index.flagged(spot{f, validity, m.UID}, isRead(m.Flags))
	}
	return nil
}

func isRead(flags []imap.Flag) bool { return slices.Contains(flags, imap.FlagSeen) }
