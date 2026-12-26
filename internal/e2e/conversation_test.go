// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"maps"
	"slices"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// The panel reads a conversation of two folders, and nothing is marked as read,
// neither on the server nor in pigeon.
func TestPanelReads(t *testing.T) {
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "read")
	box.Create("Sent")
	p := c.FakePanel()
	p.Set("mode", "read")
	first := box.Put("Sent", testkit.Mail{Subject: subject("talk"), Body: "the question about the canal", Read: true})
	box.Put("INBOX", testkit.Mail{Subject: subject("talk"), Body: "the answer about the canal", References: []string{first}})
	before := box.State("INBOX")
	c.Start()
	ready(t, c)
	m.add(t, c, "read")
	store := openStorage(t, c)
	testkit.Eventually(t, "both texts are stored", func() bool { return len(read(t, store)) > 0 })
	firstSync(t, c)
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("read", 1)
	notes := p.Notes()
	for _, line := range []string{"text unread=false " + "the question about the canal", "text unread=true " + "the answer about the canal"} {
		if !slices.Contains(notes, line) {
			t.Errorf("%q isn't in %q", line, notes)
		}
	}
	if state := box.State("INBOX"); !maps.Equal(state, before) {
		t.Errorf("the mailbox changed: %v", state)
	}
	if rows := listInbox(t, c); len(rows) != 1 || !rows[0].Unread {
		t.Errorf("the list shows %+v", rows)
	}
}
