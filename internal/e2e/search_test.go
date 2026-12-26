// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"maps"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// The panel searches the mail on this computer through the socket: the text that
// was fetched, without its accent, and what arrives while it watches. Nothing is
// marked as read.
func TestPanelSearches(t *testing.T) {
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "search")
	box.Put("INBOX", testkit.Mail{Subject: subject("first"), Body: "the café by the canal, " + testkit.Marker("one")})
	before := box.State("INBOX")
	p := c.FakePanel()
	p.Set("mode", "search")
	p.Set("query", "cafe")
	c.Start()
	ready(t, c)
	m.add(t, c, "search")
	store := openStorage(t, c)
	testkit.Eventually(t, "the text is stored", func() bool { return len(read(t, store)) > 0 })
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("found ", 1)
	if state := box.State("INBOX"); !maps.Equal(state, before) {
		t.Errorf("the mailbox changed: %v", state)
	}
	box.Put("INBOX", testkit.Mail{Subject: subject("second"), Body: "another café, " + testkit.Marker("two")})
	testkit.Eventually(t, "the new mail is among the results", func() bool {
		ids := map[string]bool{}
		for _, line := range p.Notes() {
			if id, ok := strings.CutPrefix(line, "found "); ok {
				ids[id] = true
			}
		}
		return len(ids) == 2
	})
}
