// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
)

var all = Limits{Size: 1 << 30}

// numbers returns the IDs of the stored messages in the order of their numbers.
func numbers(t *testing.T, c *Cache) (ids []string) {
	t.Helper()
	rows, err := c.db.Query(`SELECT id FROM messages ORDER BY number`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// at sends a message at a time.
func at(when time.Time) func(*provider.Message) {
	return func(m *provider.Message) { m.Sent = when }
}

// Numbers sort by date, however late a message is stored, also with many of the
// same second and with dates that make no sense.
func TestNumbersSortByDate(t *testing.T) {
	c := open(t)
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	apply(t, c, provider.Batch{Messages: []provider.Message{
		message("today", "a", 0, at(day)),
		message("future", "b", 0, at(time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))),
		message("yesterday", "c", 0, at(day.Add(-24*time.Hour))),
		message("no date", "d", 0, at(time.Time{})),
		message("absurd", "e", 0, at(time.Date(400000, 1, 1, 0, 0, 0, 0, time.UTC))),
		message("before 1970", "f", 0, at(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC))),
	}})
	var same []provider.Message
	var want []string
	for i := range 3000 {
		id := fmt.Sprintf("same %04d", i)
		same = append(same, message(id, id, 0, at(day.Add(-time.Hour+time.Duration(i%1000)*time.Microsecond))))
		want = append(want, id)
	}
	apply(t, c, provider.Batch{Messages: same})
	// Older mail comes last, as in a first sync.
	apply(t, c, provider.Batch{Messages: []provider.Message{message("last year", "g", 0, at(day.AddDate(-1, 0, 0)))}})

	got := numbers(t, c)
	want = append([]string{"no date", "before 1970", "last year", "yesterday"}, want...)
	want = append(want, "today", "future", "absurd")
	if !slices.Equal(got, want) {
		t.Errorf("the order is %v … %v", got[:6], got[len(got)-4:])
	}

	// A message that comes again with another date moves, with its places.
	apply(t, c, provider.Batch{Messages: []provider.Message{message("today", "a", 0, at(day.AddDate(-2, 0, 0)))}})
	if got := numbers(t, c); got[2] != "today" {
		t.Errorf("an edited message stays: %v", got[:5])
	}
	stored, err := c.Stored(t.Context(), acct)
	if err != nil || len(stored) != len(want) {
		t.Fatal(len(stored), err)
	}
	for _, s := range stored {
		if len(s.Places) != 1 {
			t.Fatalf("%s has %v", s.ID, s.Places)
		}
	}
}

func put(t *testing.T, c *Cache, id, text string, asked bool, l Limits) {
	t.Helper()
	body := provider.Body{Text: text, Converter: 1, Blocks: []provider.Block{{Spans: []provider.Span{{Text: "x"}}}}}
	if _, err := c.PutText(t.Context(), acct, provider.MessageID(id), body, asked, l); err != nil {
		t.Fatal(err)
	}
}

func wanted(t *testing.T, c *Cache, converter int, l Limits) (ids []string) {
	t.Helper()
	all, err := c.Wanted(t.Context(), acct, converter, l, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range all {
		ids = append(ids, string(id))
	}
	return ids
}

func stored(t *testing.T, c *Cache, ids ...string) (have []string) {
	t.Helper()
	for _, id := range ids {
		if _, ok, err := c.Text(t.Context(), acct, provider.MessageID(id)); err != nil {
			t.Fatal(err)
		} else if ok {
			have = append(have, id)
		}
	}
	return have
}

func folders() []provider.Folder {
	return []provider.Folder{
		{ID: "INBOX", Role: provider.Inbox}, {ID: "Sent", Role: provider.Sent}, {ID: "Other"},
	}
}

func in(folder provider.FolderID) func(*provider.Message) {
	return func(m *provider.Message) {
		m.InInbox, m.Places = folder == "INBOX", []provider.Place{{Folder: folder, Ref: string(m.ID)}}
	}
}

func TestWantedTexts(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Folders: folders(), Messages: []provider.Message{
		message("old", "a", 1), message("inbox", "b", 100), message("sent", "c", 101, in("Sent")), message("other", "d", 102, in("Other")),
	}})
	if got := wanted(t, c, 1, all); !slices.Equal(got, []string{"sent", "inbox", "old"}) {
		t.Errorf("wanted: %v", got)
	}
	// Old texts aren't fetched by themselves, also not of the inbox.
	young := Limits{Since: time.UnixMilli(50 * 60_000), Size: 1 << 30}
	put(t, c, "inbox", "text", false, young)
	if got := wanted(t, c, 1, young); !slices.Equal(got, []string{"sent"}) {
		t.Errorf("wanted: %v", got)
	}
	// Another version of the converter.
	if got := wanted(t, c, 2, young); !slices.Equal(got, []string{"sent", "inbox"}) {
		t.Errorf("wanted: %v", got)
	}
	body, ok, err := c.Text(t.Context(), acct, "inbox")
	if !ok || err != nil || body.Text != "text" || body.Blocks[0].Spans[0].Text != "x" || body.Converter != 1 {
		t.Errorf("stored: %+v %v %v", body, ok, err)
	}
	// An edited message loses its text.
	apply(t, c, provider.Batch{Messages: []provider.Message{message("inbox", "b", 100)}})
	if len(stored(t, c, "inbox")) != 0 {
		t.Error("the text of an edited message stays")
	}
	apply(t, c, provider.Batch{Messages: []provider.Message{message("new", "e", 103, func(m *provider.Message) {
		m.Body = &provider.Body{Text: "it came along"}
	})}})
	if len(stored(t, c, "new")) != 1 {
		t.Error("a text that comes with a message isn't stored")
	}
	put(t, c, "inbox", "text", false, all)
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"inbox"}})
	var n int
	if err := c.db.QueryRow(`SELECT count(*) FROM texts`).Scan(&n); err != nil || n != 1 {
		t.Error("the text of a removed message stays", n, err)
	}
	put(t, c, "inbox", "text", false, all) // gone meanwhile
}

func TestAgeOfTexts(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Folders: folders(), Messages: []provider.Message{message("old", "a", 1), message("asked", "b", 2), message("young", "c", 100)}})
	put(t, c, "old", "1", false, all)
	put(t, c, "asked", "2", true, all)
	put(t, c, "young", "3", false, all)
	young := Limits{Since: time.UnixMilli(50 * 60_000), Size: 1 << 30}
	prune := func() []string {
		t.Helper()
		if err := c.Prune(t.Context(), young); err != nil {
			t.Fatal(err)
		}
		return stored(t, c, "old", "asked", "young")
	}
	if got := prune(); !slices.Equal(got, []string{"asked", "young"}) {
		t.Errorf("left: %v", got)
	}
	if err := c.Unask(t.Context()); err != nil { // the next start
		t.Fatal(err)
	}
	if got := prune(); !slices.Equal(got, []string{"young"}) {
		t.Errorf("left: %v", got)
	}
	// The headers stay.
	if n := len(list(t, c, Filter{})); n != 3 {
		t.Error(n, "conversations")
	}
}

// The oldest texts go first when there are too many, and aren't fetched again
// until the limit grows.
func TestSizeOfTexts(t *testing.T) {
	c := open(t)
	var messages []provider.Message
	for i := range 6 {
		messages = append(messages, message(fmt.Sprint(i), fmt.Sprint(i), i))
	}
	apply(t, c, provider.Batch{Folders: folders(), Messages: messages})
	text := strings.Repeat("a", 10_000)
	room := Limits{Size: 35_000}
	// The newest first, as they are fetched.
	for wantedNow := wanted(t, c, 1, room); len(wantedNow) > 0; wantedNow = wanted(t, c, 1, room) {
		put(t, c, wantedNow[0], text, false, room)
		if len(stored(t, c, "0", "1", "2", "3", "4", "5")) > 3 {
			t.Fatal("too many are stored")
		}
	}
	if got := stored(t, c, "0", "1", "2", "3", "4", "5"); !slices.Equal(got, []string{"3", "4", "5"}) {
		t.Errorf("stored: %v", got)
	}
	apply(t, c, provider.Batch{Messages: []provider.Message{message("6", "6", 6)}})
	put(t, c, "6", text, false, room)
	if got := stored(t, c, "3", "4", "5", "6"); !slices.Equal(got, []string{"4", "5", "6"}) {
		t.Errorf("stored: %v", got)
	}
	if got := wanted(t, c, 1, room); len(got) != 0 {
		t.Errorf("fetched again: %v", got)
	}
	// An old one that is asked for stays, another one goes for it, and nothing
	// comes back.
	put(t, c, "1", text, true, room)
	if got := stored(t, c, "1", "4", "5", "6"); !slices.Equal(got, []string{"1", "5", "6"}) {
		t.Errorf("stored: %v", got)
	}
	if got := wanted(t, c, 1, room); len(got) != 0 {
		t.Errorf("fetched again: %v", got)
	}
	if got := wanted(t, c, 1, Limits{Size: 1_000_000}); !slices.Equal(got, []string{"4", "3", "2", "0"}) {
		t.Errorf("with more room: %v", got)
	}
	// A lower limit removes at once.
	if err := c.Prune(t.Context(), Limits{Size: 15_000}); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, c, "1", "5", "6"); !slices.Equal(got, []string{"1"}) {
		t.Errorf("stored: %v", got)
	}
	if n := len(list(t, c, Filter{})); n != 7 {
		t.Error(n, "conversations")
	}
}

// Texts that were asked for can take all the room. From the next start on they
// are as old as they are, and the newer ones are fetched in their place.
func TestRoomAfterAskedTexts(t *testing.T) {
	c := open(t)
	var messages []provider.Message
	for i := range 6 {
		messages = append(messages, message(fmt.Sprint(i), fmt.Sprint(i), i))
	}
	apply(t, c, provider.Batch{Folders: folders(), Messages: messages})
	text := strings.Repeat("a", 10_000)
	room := Limits{Size: 25_000}
	put(t, c, "0", text, true, room)
	put(t, c, "1", text, true, room)
	put(t, c, "5", text, false, room) // no room for it
	if got := stored(t, c, "0", "1", "5"); !slices.Equal(got, []string{"0", "1"}) {
		t.Fatalf("stored: %v", got)
	}
	if err := c.Unask(t.Context()); err != nil { // the next start
		t.Fatal(err)
	}
	for now := wanted(t, c, 1, room); len(now) > 0; now = wanted(t, c, 1, room) {
		put(t, c, now[0], text, false, room)
	}
	if got := stored(t, c, "0", "1", "2", "3", "4", "5"); !slices.Equal(got, []string{"4", "5"}) {
		t.Errorf("stored: %v", got)
	}
}

// After the mail was downloaded again, what isn't in the inbox any more isn't
// waiting to be seen.
func TestFirstSyncEndsOldArrivals(t *testing.T) {
	c := open(t)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("stays", "a", 1), message("goes", "b", 2)}})
	before, err := c.News(t.Context(), Point{}, nil)
	if err != nil || len(before.Fresh) != 2 {
		t.Fatal(before, err)
	}
	if _, err := c.db.Exec(`DELETE FROM messages; DELETE FROM conversations`); err != nil {
		t.Fatal(err)
	}
	apply(t, c, provider.Batch{Initial: true, Messages: []provider.Message{message("stays", "a", 1), message("while away", "c", 3)}})
	if n, _ := c.News(t.Context(), before.Now, before.Fresh); len(n.Over) != 0 || len(n.Fresh) != 0 {
		t.Errorf("before the end: %+v", n)
	}
	apply(t, c, provider.Batch{Initial: true, Complete: true})
	if n, _ := c.News(t.Context(), before.Now, before.Fresh); len(n.Over) != 1 || n.Over[0].Message != "goes" || len(n.Fresh) != 0 {
		t.Errorf("after the end: %+v", n)
	}
}

// Room that is freed is used again, but not for every little bit.
func TestRoomForTexts(t *testing.T) {
	c := open(t)
	var messages []provider.Message
	for i := range 30 {
		id := fmt.Sprintf("%02d", i)
		messages = append(messages, message(id, id, i+1))
	}
	apply(t, c, provider.Batch{Folders: folders(), Messages: messages})
	one := func() int64 {
		put(t, c, "29", strings.Repeat("x", 1000), false, all)
		var n int64
		if err := c.db.QueryRow(`SELECT size FROM texts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}()
	small := Limits{Size: 20 * one}
	for i := range 30 {
		put(t, c, fmt.Sprintf("%02d", 29-i), strings.Repeat("x", 1000), false, small)
	}
	missing := func() int {
		t.Helper()
		if err := c.Prune(t.Context(), small); err != nil {
			t.Fatal(err)
		}
		return len(wanted(t, c, 1, small))
	}
	if n := missing(); n != 0 {
		t.Errorf("full, and %d wanted", n)
	}
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"29"}})
	if n := missing(); n != 0 {
		t.Errorf("little was freed, and %d wanted", n)
	}
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"28", "27", "26"}})
	if n := missing(); n == 0 {
		t.Error("room was freed, and nothing is wanted")
	}
}
