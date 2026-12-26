// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package mail

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// held is a sink that keeps what it is given, as the core does.
type held struct {
	mu       sync.Mutex
	messages map[string]provider.Stored // by Message-ID
	read     map[string]bool
}

func (h *held) Apply(_ context.Context, b provider.Batch) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range b.Messages {
		h.messages[m.Global] = provider.Stored{ID: m.ID, Global: m.Global, Conversation: m.Conversation, References: m.References, Places: m.Places}
		h.read[m.Global] = m.Read
	}
	for global, m := range h.messages {
		if slices.Contains(b.Removed, m.ID) {
			delete(h.messages, global)
		}
		for _, u := range b.Updates {
			if u.ID == m.ID {
				m.Conversation, m.Places = u.Conversation, u.Places
				h.messages[global], h.read[global] = m, u.Read
			}
		}
	}
	return nil
}
func (*held) Status(provider.Status, error) {}
func (*held) Since() time.Time              { return time.Time{} }

func (h *held) Stored(context.Context) ([]provider.Stored, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Collect(maps.Values(h.messages)), nil
}

func (h *held) has(id string) (stored, read bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, stored = h.messages[id]
	return stored, h.read[id]
}

// watched is a running account whose traffic can be read.
type watched struct {
	*Account
	box    *testkit.Mailbox
	faults *testkit.Faults
	sink   *held
}

func watching(t *testing.T, fill func(*testkit.Mailbox)) watched {
	t.Helper()
	cert := testkit.NewAuthority(t).Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	smtp := testkit.StartSendingServer(t, &cert)
	box := dovecot.Mailbox(t, "watched")
	fill(box)
	f := testkit.StartFaults(t, cert, dovecot.Plain)
	receiver, err := receiving.parse(f.Address)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := sending.parse(smtp.TLS)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Open(provider.Settings{
		provider.SettingAddress: box.Address, settingPassword: testkit.Password,
		settingReceiving: f.Address, settingReceivingAccepted: noEncryption(receiver),
		settingSending: smtp.TLS, settingSendingAccepted: noEncryption(sender),
	}, Kind{Name: "imap"})
	if err != nil {
		t.Fatal(err)
	}
	w := watched{a, box, f, &held{messages: map[string]provider.Stored{}, read: map[string]bool{}}}
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		a.Sync(ctx, nil, w.sink)
	}()
	t.Cleanup(func() {
		stop()
		<-ended
	})
	return w
}

// quiet waits until nothing has been said for longer than the second look takes.
func (w watched) quiet(t *testing.T) {
	t.Helper()
	testkit.Eventually(t, "it is quiet", func() bool { return w.faults.Idle(lookAgain + time.Second) })
}

// since counts how often the client has said something since a moment.
func (w watched) since(before int, words ...string) (n int) {
	said := strings.ReplaceAll(w.faults.Said()[before:], `"`, "")
	for _, one := range words {
		n += strings.Count(said, one)
	}
	return n
}

// What the user's connection saw before a check ran doesn't undo what the check
// found.
func TestFetchThatACheckOvertook(t *testing.T) {
	var deleted, read string
	w := watching(t, func(box *testkit.Mailbox) {
		box.Create("Projects")
		deleted = box.Put("Projects", testkit.Mail{})
		read = box.Put("Projects", testkit.Mail{})
	})
	testkit.Eventually(t, "the folder is opened", func() bool {
		_, err := w.OpenFolder(t.Context(), "Projects", "")
		return err == nil
	})
	seen, err := w.look(t.Context(), "Projects", true, func(_ *session, all []imap.UID) ([]imap.UID, error) { return all, nil })
	if err != nil {
		t.Fatal(err)
	}
	w.box.Delete("Projects", deleted)
	w.box.SetRead("Projects", read, true)
	w.Wake() // a check of everything
	testkit.Eventually(t, "the check has seen both", func() bool {
		stored, _ := w.sink.has(deleted)
		_, isRead := w.sink.has(read)
		return !stored && isRead
	})
	testkit.Eventually(t, "what was seen before is stored", func() bool {
		return w.errands.run(t.Context(), func(y *syncer) { y.take(seen, nil) }) == nil
	})
	testkit.Eventually(t, "both are right again", func() bool {
		stored, _ := w.sink.has(deleted)
		_, isRead := w.sink.has(read)
		return !stored && isRead
	})
}

// Opening a conversation asks the server for little: one search per folder, no
// list of everything, no look at the inbox, and nothing the next time.
func TestCompletingAsksForLittle(t *testing.T) {
	var last string
	w := watching(t, func(box *testkit.Mailbox) {
		for _, f := range []string{"One", "Two", "Three"} {
			box.Create(f)
		}
		last = box.Put("INBOX", testkit.Mail{References: []string{"gone@else.example"}})
	})
	testkit.Eventually(t, "the message is stored", func() bool { stored, _ := w.sink.has(last); return stored })
	w.quiet(t)
	key := w.sink.messages[last].Conversation
	before := len(w.faults.Said())
	if _, err := w.Complete(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	w.quiet(t)
	if n := w.since(before, "EXAMINE One", "EXAMINE Two", "EXAMINE Three"); n != 3 {
		t.Errorf("3 folders were opened %d times", n)
	}
	if n := w.since(before, "UID SEARCH"); n != 3 {
		t.Errorf("%d searches", n)
	}
	if n := w.since(before, "EXAMINE INBOX"); n != 0 {
		t.Errorf("the inbox was looked at %d times", n)
	}
	before = len(w.faults.Said())
	if _, err := w.Complete(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if n := w.since(before, "EXAMINE"); n != 0 {
		t.Errorf("asked again at once, it opened %d folders", n)
	}
}

// Leaving a conversation ends the search: no further folder is opened.
func TestLeavingEndsCompleting(t *testing.T) {
	var last string
	w := watching(t, func(box *testkit.Mailbox) {
		for _, f := range []string{"One", "Two", "Three"} {
			box.Create(f)
		}
		last = box.Put("INBOX", testkit.Mail{References: []string{"gone@else.example"}})
	})
	testkit.Eventually(t, "the message is stored", func() bool { stored, _ := w.sink.has(last); return stored })
	w.quiet(t)
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	before := len(w.faults.Said())
	w.faults.Before("UID SEARCH", leave) // while the first folder is searched
	if _, err := w.Complete(ctx, w.sink.messages[last].Conversation); err == nil {
		t.Error("it went on")
	}
	w.quiet(t)
	if n := w.since(before, "EXAMINE One", "EXAMINE Two", "EXAMINE Three"); n != 1 {
		t.Errorf("%d folders were opened", n)
	}
}

// The position of the inbox and of sent mail says that all up to there is
// stored. A page of a folder, or what a search finds, says no such thing: else
// the first sync would pass the folder by.
func TestOnlyACheckSaysHowFarInboxAndSentAre(t *testing.T) {
	for name, wanted := range map[string]func(provider.Message) bool{
		"opened":   nil,
		"searched": func(provider.Message) bool { return true },
	} {
		x := newIndex(nil, nil)
		x.inbox = "INBOX"
		y := &syncer{index: x, asked: map[spot]bool{}, sink: &held{},
			folders: []provider.Folder{{ID: "INBOX", Role: provider.Inbox}, {ID: "Sent", Role: provider.Sent}},
			pos:     position{Folders: map[provider.FolderID]folderPosition{}}}
		for _, f := range []provider.FolderID{"INBOX", "Sent", "Projects"} {
			y.take(looked{folder: f, listed: wanted == nil, all: []imap.UID{1}, at: folderPosition{Validity: 1, Next: 2, Messages: 1},
				headers: []fetched{{uid: 1, header: []byte("Message-ID: <" + string(f) + "@mail.example>\r\n\r\n")}}}, wanted)
		}
		if got := slices.Collect(maps.Keys(y.pos.Folders)); !slices.Equal(got, []provider.FolderID{"Projects"}) {
			t.Errorf("%s: there are positions for %v", name, got)
		}
	}
}

// keeping is a sink that keeps the position it was last given.
type keeping struct {
	held
	position provider.Position
}

func (k *keeping) Apply(_ context.Context, b provider.Batch) error {
	k.position = b.Position
	return nil
}

// A check that was overtaken stores the rewound position itself, so that the
// folder is compared again even if pigeon stops right after.
func TestPositionOfAnOvertakenCheck(t *testing.T) {
	sink := &keeping{}
	x := newIndex(nil, nil)
	x.inbox = "INBOX"
	seen := folderPosition{Validity: 1, ModSeq: 5, Next: 2, Messages: 1}
	now := folderPosition{Validity: 1, ModSeq: 9, Next: 3, Messages: 2}
	y := &syncer{index: x, sink: sink, places: &places{}, told: true,
		pos:   position{Synced: true, Folders: map[provider.FolderID]folderPosition{"Projects": seen}},
		stale: map[provider.FolderID]folderPosition{"Projects": seen}}
	y.places.load(nil)
	if err := y.reached(t.Context(), nil, map[provider.FolderID]folderPosition{"Projects": now, "INBOX": now}); err != nil {
		t.Fatal(err)
	}
	stored := readPosition(sink.position).Folders
	if stored["Projects"].ModSeq != seen.ModSeq || stored["INBOX"] != now {
		t.Errorf("stored %+v", stored)
	}
}
