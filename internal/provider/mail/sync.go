// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/weak"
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
	places  *places
	errands *errands[*syncer]
	asked   map[spot]bool
	index   *index
	pos     position
	folders []provider.Folder
	told    bool // the core knows these folders

	allIsArchive bool
	// empty are messages that came without a header.
	empty map[spot]bool
	// quick skips a folder whose numbers are the same, also if the server can't
	// say whether something else has changed.
	quick bool
	// followed is set when the position of a folder was changed outside a check.
	followed bool
	// checking is set while folders are compared with the server, and stale has
	// those to compare once more: what was fetched for the user was older than
	// what a check knew. Each comes with what it looked like to that fetch.
	checking bool
	stale    map[provider.FolderID]folderPosition
	// more is set if a check found something, so that more may be on its way.
	more bool
}

// lookForFolders asks the server which folders there are.
func (y *syncer) lookForFolders() error {
	list, err := y.session.folders()
	if err != nil {
		return err
	}
	if now := readFolders(list, y.allIsArchive); !slices.Equal(now, y.folders) {
		y.folders, y.told = now, false
		if y.index != nil {
			y.index.hidden = hidden(now)
		}
	}
	return nil
}

// round compares folders with the server and stores every difference. Messages
// that are gone go last, after all folders have been looked at, so that one that
// only moved is never missing.
func (y *syncer) round(ctx context.Context, folders []provider.FolderID) error {
	y.checking = true
	defer func() { y.checking = false }()
	var gone []spot
	done := map[provider.FolderID]folderPosition{}
	for _, f := range folders {
		missing, now, err := y.folder(ctx, f)
		var answer *imap.Error
		if f != y.index.inbox && errors.As(err, &answer) && answer.Type == imap.StatusResponseTypeNo {
			logs.Warn("a folder can't be read", logs.Err(err))
			continue // the rest of the account goes on, and nothing of it is dropped
		}
		if err != nil {
			return err
		}
		gone = append(gone, missing...)
		done[f] = now
	}
	return y.reached(ctx, gone, done)
}

// reached ends a round: what is gone goes, and the positions of the folders that
// were looked at are stored.
func (y *syncer) reached(ctx context.Context, gone []spot, done map[provider.FolderID]folderPosition) error {
	for _, at := range gone {
		y.index.gone(at)
	}
	changed := !y.pos.Synced || !y.told
	for f, now := range done {
		// Where a fetch for the user was older than the check, the rewound position
		// is what is stored, in case pigeon stops before the second comparison.
		if seen, ok := y.stale[f]; ok {
			now = rewind(now, seen)
		}
		changed = changed || y.pos.Folders[f] != now
		y.pos.Folders[f] = now
	}
	if !changed && y.index.changes() == 0 {
		return nil
	}
	y.more = true
	return y.store(ctx, true)
}

// changedBetween says whether a folder looked different the two times.
func changedBetween(a, b folderPosition) bool {
	return a.Validity != b.Validity || a.ModSeq != b.ModSeq || a.Next != b.Next || a.Messages != b.Messages
}

// rewind returns a position from which a check sees everything that has happened
// since either of the two.
func rewind(stored, seen folderPosition) folderPosition {
	if stored.Validity == seen.Validity {
		seen.ModSeq, seen.Next = min(stored.ModSeq, seen.ModSeq), min(stored.Next, seen.Next)
	}
	seen.Since = stored.Since
	return seen
}

// outpaced notes that what was just stored for a folder may be older than what a
// check has seen.
func (y *syncer) outpaced(f provider.FolderID, seen folderPosition) {
	if y.stale == nil {
		y.stale = map[provider.FolderID]folderPosition{}
	}
	if other, ok := y.stale[f]; ok {
		seen = rewind(other, seen)
	}
	y.stale[f] = seen
	// Also stored with what was fetched, so that a restart doesn't lose it. A check
	// that is under way writes its own position afterwards, so this is done again.
	y.pos.Folders[f] = rewind(y.pos.Folders[f], seen)
	y.followed = true
}

// reconcile compares the folders once more that a check had got ahead of.
func (y *syncer) reconcile(ctx context.Context) error {
	for len(y.stale) > 0 {
		var again []provider.FolderID
		for f, seen := range y.stale {
			if stored, ok := y.pos.Folders[f]; ok {
				y.pos.Folders[f] = rewind(stored, seen)
				if f != y.index.inbox {
					again = append(again, f)
				}
			}
		}
		clear(y.stale)
		y.quick = false
		if err := y.round(ctx, append(again, y.index.inbox)); err != nil { // the inbox stays open
			return err
		}
	}
	return nil
}

// drop forgets everything in folders that aren't kept in sync any more, for
// example because they were deleted or renamed.
func (y *syncer) drop(kept []provider.FolderID) {
	for _, at := range y.index.where(func(at spot) bool { return !slices.Contains(kept, at.folder) }) {
		y.index.gone(at)
	}
	maps.DeleteFunc(y.pos.Folders, func(f provider.FolderID, _ folderPosition) bool { return !slices.Contains(kept, f) })
}

// store hands the changes to the core. last is set at the end of a round, which
// also ends the first sync.
func (y *syncer) store(ctx context.Context, last bool) error {
	b := y.index.batch()
	logs.Step(ctx, "storing", logs.Count("new", len(b.Messages)), logs.Count("changed", len(b.Updates)), logs.Count("gone", len(b.Removed)))
	b.Initial, b.Complete = !y.pos.Synced, last
	if !y.told {
		b.Folders = y.folders
	}
	next := y.pos
	next.Synced = next.Synced || last
	var err error
	if b.Position, err = json.Marshal(next); err != nil {
		return err
	}
	// Before the core has them: it asks for the texts of new messages as soon as
	// it has stored them. If it can't, this Sync ends, and the next one loads the
	// places anew.
	y.places.apply(b)
	if err := y.sink.Apply(ctx, b); err != nil {
		return &storeError{err}
	}
	crashstep.At(crashstep.BatchStored)
	if b.Initial {
		// The first sync can take long. Later ones only count once they are
		// complete, so that nobody believes old news after a sleep.
		y.sink.Status(provider.Online, nil)
	}
	y.pos, y.told, y.followed = next, true, false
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
	logs.Step(ctx, "looking at a folder", logs.Count("messages", int(data.NumMessages)))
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
	if now == before && (now.ModSeq != 0 || y.quick) {
		return nil, now, nil
	}

	uids, err := y.session.present(since)
	if err != nil {
		return nil, now, err
	}
	known := y.index.in(f, now.Validity)
	present := make(map[imap.UID]bool, len(uids))
	var missing []imap.UID
	from := y.from(f, now)
	for _, uid := range uids {
		present[uid] = true
		if !known[uid] && uint32(uid) >= from {
			missing = append(missing, uid)
		}
	}
	// The newest first, so that they are there soon.
	slices.Sort(missing)
	slices.Reverse(missing)
	if weak.Without(weak.Together) {
		y.pos.Folders[f] = now
	}
	complete := true
	for part := range slices.Chunk(missing, chunk) {
		all, err := y.fetch(ctx, f, now.Validity, part)
		if err != nil {
			return nil, now, err
		}
		complete = complete && all
		if err := y.serve(ctx); err != nil { // nobody waits for a long check
			return nil, now, err
		}
	}

	if len(known) > 0 {
		changedSince := uint64(0)
		if before.Validity == now.Validity && now.ModSeq != 0 {
			changedSince = before.ModSeq
		}
		if changedSince == 0 || changedSince != now.ModSeq {
			if err := y.flags(ctx, f, now.Validity, changedSince); err != nil {
				return nil, now, err
			}
		}
	}
	// What was asked for stays however old it is, as long as the server has it.
	var all map[imap.UID]bool
	for uid := range known {
		at := spot{f, now.Validity, uid}
		if present[uid] {
			continue
		}
		if y.asked[at] {
			if all == nil {
				every, err := y.session.present(time.Time{})
				if err != nil {
					return nil, now, err
				}
				all = make(map[imap.UID]bool, len(every))
				for _, uid := range every {
					all[uid] = true
				}
			}
			if all[uid] {
				continue
			}
		}
		gone = append(gone, at)
	}
	gone = append(gone, y.index.outdated(f, now.Validity)...)
	if !complete {
		y.more = true
		return gone, before, nil // look again next time
	}
	return gone, now, nil
}

// from is the number that a folder is fetched from. Inbox and sent mail are
// fetched in advance. Other folders are only kept up with what arrives after
// they were last looked at: what is older is fetched when it is asked for.
func (y *syncer) from(f provider.FolderID, now folderPosition) uint32 {
	if sent, _ := withRole(y.folders, provider.Sent); f == y.index.inbox || f == sent {
		return 0
	}
	if before := y.pos.Folders[f]; before.Validity == now.Validity {
		return before.Next
	}
	return now.Next
}

// fetch stores new messages. complete is false if the server didn't send all of
// them, even when asked again. Some may just have been deleted.
func (y *syncer) fetch(ctx context.Context, f provider.FolderID, validity uint32, uids []imap.UID) (complete bool, err error) {
	before := maps.Clone(y.empty)
	for range 2 {
		all, err := y.session.headers(uids)
		if err != nil {
			return false, err
		}
		for _, m := range all {
			// A flag that changes at this moment can take the place of the answer.
			if m.header == nil {
				continue
			}
			// Servers answer with an empty message if it was deleted or moved just
			// now. Storing that would announce an email that nobody sent. If it is
			// still there in the next check, it really is like that. The first sync
			// announces nothing, so there it can be stored at once.
			at := spot{f, validity, m.uid}
			if y.pos.Synced && len(m.header) == 0 && !before[at] && !weak.Without(weak.StillThere) {
				y.empty[at] = true
				continue
			}
			delete(y.empty, at)
			y.index.found(at, readHeader(m.header, m.arrived, m.size), isRead(m.flags))
			uids = slices.DeleteFunc(slices.Clone(uids), func(uid imap.UID) bool { return uid == m.uid })
		}
		if len(uids) == 0 {
			break
		}
	}
	crashstep.At(crashstep.BatchFetched)
	return len(uids) == 0, y.store(ctx, false)
}

func (y *syncer) flags(ctx context.Context, f provider.FolderID, validity uint32, changedSince uint64) error {
	all, err := y.session.flags(changedSince)
	if err != nil {
		return err
	}
	for _, m := range all {
		y.index.flagged(spot{f, validity, m.uid}, isRead(m.flags))
		if y.index.changes() >= 5*chunk { // so that no other account has to wait long
			if err := y.store(ctx, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func isRead(flags []imap.Flag) bool { return slices.Contains(flags, imap.FlagSeen) }
