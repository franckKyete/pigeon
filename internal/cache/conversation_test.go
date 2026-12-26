// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
)

// reading returns the thread and the IDs in it, the newest first.
func reading(t *testing.T, c *Cache, r Reading) (Thread, []string) {
	t.Helper()
	thread, err := c.Read(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range thread.Messages {
		ids = append(ids, string(m.ID))
	}
	return thread, ids
}

func conversationOf(t *testing.T, c *Cache, id string) (number int64) {
	t.Helper()
	if err := c.db.QueryRow(`SELECT conversation FROM messages WHERE id = ?`, id).Scan(&number); err != nil {
		t.Fatal(err)
	}
	return number
}

// A conversation spans its folders except Trash and Spam, and has no drafts.
func TestReadConversation(t *testing.T) {
	c := open(t)
	begin(t, c, acct)
	draft := func(m *provider.Message) { m.Draft = true }
	apply(t, c, provider.Batch{
		Folders: []provider.Folder{{ID: "i", Role: provider.Inbox}, {ID: "t", Role: provider.Trash}, {ID: "s", Role: provider.Spam}, {ID: "o"}},
		Messages: []provider.Message{
			message("first", "a", 1, in("i")),
			message("trashed", "a", 2, in("t")),
			message("spam", "a", 3, in("s")),
			message("filed", "a", 4, in("o")),
			message("draft", "a", 5, in("i"), draft),
			message("copy", "a", 6, func(m *provider.Message) {
				m.Places = []provider.Place{{Folder: "t", Ref: "1"}, {Folder: "i", Ref: "2"}}
			}),
			message("else", "b", 7, in("i")),
		},
	})
	put(t, c, "first", "> quoted\nHello", false, all)
	thread, ids := reading(t, c, Reading{Conversation: conversationOf(t, c, "first")})
	if !slices.Equal(ids, []string{"copy", "filed", "first"}) {
		t.Fatalf("read %v", ids)
	}
	if first := thread.Messages[2]; first.Start != "> quoted\nHello" || thread.Account != acct {
		t.Errorf("%+v", first)
	}
	account, id, err := c.MessageAt(t.Context(), thread.Messages[2].Number)
	if err != nil || account != acct || id != "first" {
		t.Error(account, id, err)
	}
	if _, _, err := c.MessageAt(t.Context(), 1); !errors.Is(err, ErrNoMessage) {
		t.Error(err)
	}
	if _, err := c.Read(t.Context(), Reading{Conversation: 999}); !errors.Is(err, ErrNoMessage) {
		t.Error(err)
	}
}

// What has been shown stays when the provider regroups, and a conversation that
// was joined with another one is followed there.
func TestReadRegrouped(t *testing.T) {
	c := open(t)
	begin(t, c, acct)
	apply(t, c, provider.Batch{Messages: []provider.Message{message("one", "a", 1), message("two", "a", 2), message("other", "b", 3)}})
	thread, _ := reading(t, c, Reading{Conversation: conversationOf(t, c, "one")})
	was := thread.Conversation

	// Split: "two" leaves, and stays on screen.
	apply(t, c, provider.Batch{Updates: []provider.Update{{ID: "two", Conversation: "c", InInbox: true}}})
	thread, ids := reading(t, c, thread.Reading)
	if thread.Conversation != was || !slices.Equal(ids, []string{"two", "one"}) {
		t.Fatalf("after a split: %d, %v", thread.Conversation, ids)
	}
	// Joined: both now belong to "other".
	apply(t, c, provider.Batch{Updates: []provider.Update{{ID: "one", Conversation: "b", InInbox: true}, {ID: "two", Conversation: "b", InInbox: true}}})
	thread, ids = reading(t, c, thread.Reading)
	if thread.Conversation != conversationOf(t, c, "other") || !slices.Equal(ids, []string{"other", "two", "one"}) {
		t.Fatalf("after joining: %d, %v", thread.Conversation, ids)
	}
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"one", "two", "other"}})
	if _, err := c.Read(t.Context(), thread.Reading); !errors.Is(err, ErrNoMessage) {
		t.Error("nothing is left:", err)
	}
}

// Reading one conversation doesn't look at all the other messages.
func TestReadUsesItsIndexes(t *testing.T) {
	c := open(t)
	rows, err := c.db.Query(`EXPLAIN QUERY PLAN `+readMessages, 1, 1, 1, "[]", "inbox")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	for _, step := range plan {
		if strings.HasPrefix(step, "SCAN ") && !strings.HasPrefix(step, "SCAN json_each") {
			t.Errorf("a whole table is read: %s\n%s", step, strings.Join(plan, "\n"))
		}
	}
}

// A popup opens the conversation of its email only while that is in the inbox.
func TestInboxConversation(t *testing.T) {
	c := open(t)
	begin(t, c, acct)
	apply(t, c, provider.Batch{
		Messages: []provider.Message{message("here", "a", 1), message("filed", "b", 2, in("o"))},
	})
	got, err := c.InboxConversation(t.Context(), Ref{acct, "here"})
	if err != nil || got != conversationOf(t, c, "here") {
		t.Error(got, err)
	}
	for _, id := range []provider.MessageID{"filed", "gone"} {
		if _, err := c.InboxConversation(t.Context(), Ref{acct, id}); !errors.Is(err, ErrNoMessage) {
			t.Error(id, err)
		}
	}
}
