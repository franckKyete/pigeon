// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
)

// index is what the core has stored for an account, arranged for comparing it
// with the server. It also groups messages into conversations.
type index struct {
	inbox provider.FolderID
	// hidden are Trash, Spam and Drafts. What is only there never joins
	// conversations: a stranger's spam must not tie two of them together.
	hidden   map[provider.FolderID]bool
	messages map[provider.MessageID]*known
	at       map[spot]*known
	byID     map[string]*known // by Message-ID, one of them if several share it
	// groups holds the messages of each conversation, and byReference the
	// conversation that each Message-ID belongs to, seen or only mentioned.
	groups      map[provider.ConversationKey]map[*known]bool
	byReference map[string]provider.ConversationKey
	// byThread is the conversation for each of the server's own, and claimed the
	// other way round. Only some servers have them.
	byThread map[uint64]provider.ConversationKey
	claimed  map[provider.ConversationKey]uint64

	// What has changed since the last batch.
	fresh   map[provider.MessageID]provider.Message
	touched map[*known]bool
	removed map[provider.MessageID]bool
}

// known is one stored message.
type known struct {
	global       string // its Message-ID
	id           provider.MessageID
	conversation provider.ConversationKey
	references   []string // its own Message-ID included
	thread       uint64   // the server's own conversation, or 0
	spots        map[spot]bool
}

// spot is one copy of a message on the server. The value in known.spots says
// whether that copy is read.
type spot struct {
	folder   provider.FolderID
	validity uint32 // changes when the server numbers the folder anew
	uid      imap.UID
}

// ref is how the core stores a spot.
func (s spot) ref(read bool, thread uint64) string {
	text := fmt.Sprintf("%d/%d", s.validity, s.uid)
	if read {
		text += " read"
	}
	if thread != 0 {
		text += fmt.Sprintf(" thread %x", thread)
	}
	return text
}

func readRef(p provider.Place) (s spot, read bool, thread uint64, ok bool) {
	s.folder = p.Folder
	text, name, _ := strings.Cut(p.Ref, " thread ")
	thread, _ = strconv.ParseUint(name, 16, 64)
	text, read = strings.CutSuffix(text, " read")
	_, err := fmt.Sscanf(text, "%d/%d", &s.validity, &s.uid)
	return s, read, thread, err == nil
}

func newIndex(stored []provider.Stored, hidden map[provider.FolderID]bool) *index {
	x := &index{
		hidden:      hidden,
		messages:    make(map[provider.MessageID]*known, len(stored)),
		at:          make(map[spot]*known, len(stored)),
		byID:        make(map[string]*known, len(stored)),
		groups:      map[provider.ConversationKey]map[*known]bool{},
		byReference: map[string]provider.ConversationKey{},
		byThread:    map[uint64]provider.ConversationKey{},
		claimed:     map[provider.ConversationKey]uint64{},
	}
	for _, s := range stored {
		k := &known{id: s.ID, global: s.Global, references: ownFirst(s.Global, s.References), spots: map[spot]bool{}}
		for _, p := range s.Places {
			if at, read, thread, ok := readRef(p); ok {
				k.spots[at], k.thread = read, thread
				x.at[at] = k
			}
		}
		x.messages[k.id] = k
		if x.onlyHidden(k) {
			x.put(k, s.Conversation)
		} else {
			x.named(k)
			x.join(k, s.Conversation)
		}
		if k.thread != 0 {
			x.claim(s.Conversation, k.thread)
		}
	}
	x.settled()
	return x
}

func ownFirst(global string, references []string) []string {
	if global == "" {
		return references
	}
	return append([]string{global}, references...)
}

// settled is called once the changes are stored.
func (x *index) settled() {
	x.fresh = map[provider.MessageID]provider.Message{}
	x.touched = map[*known]bool{}
	x.removed = map[provider.MessageID]bool{}
}

func (x *index) changes() int { return len(x.fresh) + len(x.touched) + len(x.removed) }

// batch is everything that has changed.
func (x *index) batch() provider.Batch {
	var b provider.Batch
	for k := range x.touched {
		inInbox, read, places := k.state(x.inbox)
		if m, isNew := x.fresh[k.id]; isNew {
			m.Conversation, m.InInbox, m.Read, m.Places = k.conversation, inInbox, read, places
			b.Messages = append(b.Messages, m)
		} else {
			b.Updates = append(b.Updates, provider.Update{ID: k.id, Conversation: k.conversation, InInbox: inInbox, Read: read, Places: places})
		}
	}
	// In a fixed order, so that the same mail always gives the same result.
	slices.SortFunc(b.Messages, func(a, c provider.Message) int {
		return cmp.Or(a.Sent.Compare(c.Sent), cmp.Compare(a.ID, c.ID))
	})
	slices.SortFunc(b.Updates, func(a, c provider.Update) int { return cmp.Compare(a.ID, c.ID) })
	b.Removed = slices.Sorted(maps.Keys(x.removed))
	return b
}

// state sums up all copies. A message counts as read once every copy is, and one
// in the inbox once that copy is: other folders are looked at less often.
func (k *known) state(inbox provider.FolderID) (inInbox, read bool, places []provider.Place) {
	read = true
	readThere := true
	for at, isRead := range k.spots {
		if at.folder == inbox {
			inInbox = true
			readThere = readThere && isRead
		}
		read = read && isRead
		places = append(places, provider.Place{Folder: at.folder, Ref: at.ref(isRead, k.thread)})
	}
	slices.SortFunc(places, func(a, b provider.Place) int { return strings.Compare(string(a.Folder)+a.Ref, string(b.Folder)+b.Ref) })
	if inInbox {
		read = readThere
	}
	return inInbox, read, places
}

// found takes in a message from the server. If it is known already, only the new
// place counts: the first copy decides what is shown.
func (x *index) found(at spot, m provider.Message, read bool) {
	k := x.messages[m.ID]
	if k == nil {
		k = &known{id: m.ID, global: m.Global, references: ownFirst(m.Global, m.References), spots: map[spot]bool{}}
		x.messages[m.ID] = k
		x.fresh[m.ID] = m
		if x.hidden[at.folder] {
			x.put(k, x.beside(k))
		} else {
			x.join(k, x.conversationOf(k))
			x.named(k)
		}
	} else if !x.hidden[at.folder] && x.onlyHidden(k) {
		// Rescued from Spam or Trash: from now on it counts like any other.
		delete(x.groups[k.conversation], k)
		key := k.conversation
		if k.thread == 0 { // else the server has said where it belongs
			key = x.conversationOf(k)
		}
		x.join(k, key)
		x.named(k)
	}
	k.spots[at] = read
	x.at[at] = k
	x.touched[k] = true
}

// onlyHidden says that every copy of a message is in Trash, Spam or Drafts.
func (x *index) onlyHidden(k *known) bool {
	for at := range k.spots {
		if !x.hidden[at.folder] {
			return false
		}
	}
	return len(k.spots) > 0
}

// mentioned returns the IDs that the rest of a conversation can be searched by,
// the most telling first: those of its own messages, the latest to arrive first,
// then those that they follow, the closest first. What is only in Trash, Spam or
// Drafts says nothing.
func (x *index) mentioned(key provider.ConversationKey) []string {
	var all []*known
	for k := range x.groups[key] {
		if !x.onlyHidden(k) {
			all = append(all, k)
		}
	}
	slices.SortFunc(all, func(a, b *known) int {
		return cmp.Or(cmp.Compare(x.arrival(b), x.arrival(a)), cmp.Compare(a.id, b.id))
	})
	var ids []string
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, k := range all {
		if k.global != "" {
			add(k.global)
		}
	}
	// One from each in turn, so that no message's long list crowds out the others.
	for back, more := 1, true; more; back++ {
		more = false
		for _, k := range all {
			if i := len(k.references) - back; i >= 0 {
				add(k.references[i])
				more = true
			}
		}
	}
	return ids
}

// arrival is higher for a message that came to the inbox later, and 0 for one
// that isn't there.
func (x *index) arrival(k *known) (uid imap.UID) {
	for at := range k.spots {
		if at.folder == x.inbox {
			uid = max(uid, at.uid)
		}
	}
	return uid
}

// flagged takes in the read state of one copy.
func (x *index) flagged(at spot, read bool) {
	if k := x.at[at]; k != nil && k.spots[at] != read {
		k.spots[at] = read
		x.touched[k] = true
	}
}

// gone removes one copy. Without any copy left, the message goes too.
func (x *index) gone(at spot) {
	k := x.at[at]
	if k == nil {
		return
	}
	delete(x.at, at)
	delete(k.spots, at)
	x.touched[k] = true
	if len(k.spots) > 0 {
		return
	}
	delete(x.touched, k)
	delete(x.messages, k.id)
	if x.byID[k.global] == k {
		delete(x.byID, k.global)
	}
	delete(x.groups[k.conversation], k)
	if _, isNew := x.fresh[k.id]; isNew {
		delete(x.fresh, k.id)
		return
	}
	x.removed[k.id] = true
}

// in returns the numbers of the messages known in a folder.
func (x *index) in(folder provider.FolderID, validity uint32) map[imap.UID]bool {
	uids := map[imap.UID]bool{}
	for at := range x.at {
		if at.folder == folder && at.validity == validity {
			uids[at.uid] = true
		}
	}
	return uids
}

// outdated returns the copies in a folder from before it was numbered anew.
func (x *index) outdated(folder provider.FolderID, validity uint32) []spot {
	return x.where(func(at spot) bool { return at.folder == folder && at.validity != validity })
}

func (x *index) where(f func(spot) bool) []spot {
	var found []spot
	for at := range x.at {
		if f(at) {
			found = append(found, at)
		}
	}
	return found
}

// conversationOf finds the conversation of a new message by its headers. If it
// ties several together, they become one.
func (x *index) conversationOf(k *known) provider.ConversationKey {
	var keys []provider.ConversationKey
	for _, id := range k.references {
		key, ok := x.byReference[id]
		// Where a message is counts more than where it was mentioned.
		if other := x.byID[id]; other != nil {
			key, ok = other.conversation, true
		}
		if ok {
			keys = append(slices.DeleteFunc(keys, func(k provider.ConversationKey) bool { return k == key }), key)
		}
	}
	if len(keys) == 0 {
		return provider.ConversationKey(k.id) // the first message gives its name
	}
	// Once the server has said anything about them, it knows better than to join
	// them. The message then belongs to the last one it refers to.
	if slices.ContainsFunc(keys, func(k provider.ConversationKey) bool { return x.claimed[k] != 0 }) {
		return keys[len(keys)-1]
	}
	// The largest one keeps its key, so that the fewest messages move.
	slices.SortFunc(keys, func(a, b provider.ConversationKey) int {
		if d := len(x.groups[b]) - len(x.groups[a]); d != 0 {
			return d
		}
		return strings.Compare(string(a), string(b))
	})
	for _, other := range keys[1:] {
		x.merge(other, keys[0])
	}
	return keys[0]
}

func (x *index) merge(from, to provider.ConversationKey) {
	for k := range x.groups[from] {
		x.join(k, to)
		x.touched[k] = true
	}
	delete(x.groups, from)
}

// beside is the conversation that a message follows, without joining any.
func (x *index) beside(k *known) provider.ConversationKey {
	for _, id := range slices.Backward(k.references) {
		if other := x.byID[id]; other != nil {
			return other.conversation
		}
		if key, ok := x.byReference[id]; ok {
			return key
		}
	}
	return provider.ConversationKey(k.id)
}

// put puts a message into a conversation, without tying others to it.
func (x *index) put(k *known, key provider.ConversationKey) {
	k.conversation = key
	if x.groups[key] == nil {
		x.groups[key] = map[*known]bool{}
	}
	x.groups[key][k] = true
}

// join puts a message into a conversation.
func (x *index) join(k *known, key provider.ConversationKey) {
	x.put(k, key)
	for _, id := range k.references {
		x.byReference[id] = key
	}
}

// unsorted returns the places of all messages whose thread isn't known.
func (x *index) unsorted() map[spot]bool {
	all := map[spot]bool{}
	for at, k := range x.at {
		if k.thread == 0 {
			all[at] = true
		}
	}
	return all
}

// sorted takes in what the server says about the thread of a message. A
// conversation keeps its key as long as it can.
func (x *index) sorted(at spot, thread uint64) {
	k := x.at[at]
	if k == nil || thread == 0 || k.thread == thread {
		return
	}
	k.thread = thread
	x.touched[k] = true
	key, known := x.byThread[thread]
	if !known {
		key = k.conversation
		if x.claimed[key] != 0 { // by another thread
			key = provider.ConversationKey(fmt.Sprintf("thread %x", thread))
			for x.claimed[key] != 0 {
				key += "'"
			}
		}
		x.claim(key, thread)
	}
	if key != k.conversation {
		delete(x.groups[k.conversation], k)
		x.join(k, key)
	}
}

// named makes a message findable by its Message-ID.
func (x *index) named(k *known) {
	if k.global != "" && x.byID[k.global] == nil {
		x.byID[k.global] = k
	}
}

func (x *index) claim(key provider.ConversationKey, thread uint64) {
	x.byThread[thread], x.claimed[key] = key, thread
}
