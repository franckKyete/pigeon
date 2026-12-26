// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"slices"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
)

// A folder lists the conversations that have a message there. What is only in
// Trash, Spam or Drafts counts nowhere else.
func TestListFolder(t *testing.T) {
	c := open(t)
	begin(t, c, acct)
	unread := func(m *provider.Message) { m.Read = false }
	read := func(m *provider.Message) { m.Read = true }
	apply(t, c, provider.Batch{
		Folders: []provider.Folder{{ID: "INBOX", Role: provider.Inbox}, {ID: "t", Role: provider.Trash}, {ID: "o"}},
		Messages: []provider.Message{
			message("kept", "a", 1, in("INBOX"), read),
			message("binned", "a", 5, in("t"), unread),
			message("filed", "b", 2, in("o"), read),
			message("answer", "b", 3, in("INBOX"), read),
			message("other", "c", 4, in("INBOX"), read),
		},
	})
	list := func(f Filter) []Conversation {
		t.Helper()
		f.Account, f.Limit = acct, 10
		all, _, err := c.List(t.Context(), f)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	numbers := func(all []Conversation) (n []int64) {
		for _, v := range all {
			n = append(n, v.ID)
		}
		return n
	}
	a, b, other := conversationOf(t, c, "kept"), conversationOf(t, c, "filed"), conversationOf(t, c, "other")

	inbox := list(Filter{})
	if !slices.Equal(numbers(inbox), []int64{other, b, a}) || inbox[2].Unread || inbox[2].Newest != list(Filter{Folder: "INBOX"})[2].Newest {
		t.Errorf("the inbox: %+v", inbox)
	}
	if got := list(Filter{Folder: "o"}); !slices.Equal(numbers(got), []int64{b}) || got[0].Newest != inbox[1].Newest {
		t.Errorf("a folder: %+v", got)
	}
	trash := list(Filter{Folder: "t"})
	if !slices.Equal(numbers(trash), []int64{a}) || !trash[0].Unread || trash[0].Newest <= inbox[2].Newest {
		t.Errorf("Trash: %+v", trash)
	}
	if got := list(Filter{Skip: 1}); !slices.Equal(numbers(got), []int64{b, a}) {
		t.Errorf("after the first one: %v", numbers(got))
	}

	_, ids := reading(t, c, Reading{Conversation: a})
	if !slices.Equal(ids, []string{"kept"}) {
		t.Errorf("read %v", ids)
	}
	_, ids = reading(t, c, Reading{Conversation: a, Folder: "t"})
	if !slices.Equal(ids, []string{"binned", "kept"}) {
		t.Errorf("read from Trash: %v", ids)
	}
}
