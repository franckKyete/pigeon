// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/franckKyete/pigeon/internal/provider"
)

// An errand whose caller has left is never done, and one that is being done is
// waited for, as it writes what the caller reads.
func TestErrandsOfOnesWhoLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newErrands[*syncer]()
		e.start()
		leaving := func() (leave func(), left chan error) {
			ctx, leave := context.WithCancel(t.Context())
			left = make(chan error, 1)
			go func() { left <- e.run(ctx, func(*syncer) {}) }()
			synctest.Wait()
			return leave, left
		}

		leave, left := leaving()
		leave()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
		if _, ok := e.next(); ok {
			t.Error("what was asked for by one who left is still to be done")
		}

		leave, left = leaving()
		one, _ := e.next()
		leave()
		synctest.Wait()
		select {
		case <-left:
			t.Error("returned while the errand was being done")
			return
		default:
		}
		one.done <- nil
		<-left
	})
}

// What is in Spam says nothing about what to search for, however much it is.
func TestSearchedIDs(t *testing.T) {
	own := storedAs("own", "A", 2, 0, "root", "parent")
	own.Global = "own"
	junk := storedAs("junk", "A", 1, 0)
	for i := range 2 * searchedIDs {
		junk.References = append(junk.References, fmt.Sprintf("a%03d", i))
	}
	junk.Places[0].Folder = "Junk"
	x := newIndex([]provider.Stored{own, junk}, map[provider.FolderID]bool{"Junk": true})
	x.inbox = "INBOX"
	if got, want := x.mentioned("A"), []string{"own", "parent", "root"}; !slices.Equal(got, want) {
		t.Errorf("searching for %d IDs, starting with %q", len(got), got[:min(len(got), 3)])
	}
}

// A message that was first seen in Spam or Trash counts like any other once it
// is rescued: replies join it.
func TestRescuedMessageIsJoined(t *testing.T) {
	x := newIndex(nil, map[provider.FolderID]bool{"Junk": true})
	message := func(id string, references ...string) provider.Message {
		return provider.Message{ID: provider.MessageID(id), Global: id, References: references}
	}
	x.found(spot{"Junk", 1, 1}, message("rescued"), false)
	x.found(spot{"INBOX", 1, 1}, message("rescued"), false)
	x.gone(spot{"Junk", 1, 1})
	x.found(spot{"INBOX", 1, 2}, message("reply", "rescued"), false)
	if a, b := x.messages["rescued"].conversation, x.messages["reply"].conversation; a != b {
		t.Errorf("the message is in %q, the reply in %q", a, b)
	}
}
