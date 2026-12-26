// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/version"
)

// The panel browses a folder to its end, and an old conversation completes
// itself. Without a server, what was stored is still there, and pigeon says what
// is missing. Nothing on the server changes.
func TestPanelBrowses(t *testing.T) {
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "browse")
	box.Create("Sent")
	box.Create("Projects")
	aged := time.Now().AddDate(0, 0, -200)
	var root string
	for i := range 119 {
		id := box.Put("Projects", testkit.Mail{Subject: subject(fmt.Sprintf("plan%d", i)), Date: aged.Add(time.Duration(i) * time.Minute), Read: true})
		if i == 0 {
			root = id // the oldest one, on the last page
		}
	}
	box.Put("Projects", testkit.Mail{Subject: subject("talk"), Date: aged, References: []string{root}, Read: true})
	box.Put("INBOX", testkit.Mail{Subject: subject("talk"), References: []string{root}})
	before := map[string]map[string]bool{"INBOX": box.State("INBOX"), "Projects": box.State("Projects")}

	p := c.FakePanel()
	p.Set("mode", "browse")
	p.Set("folder", "Projects")
	p.Set("subject", "talk") // the end of it: no file may hold a marker word
	// 119 conversations: the reply to the oldest one is part of it. It holds that
	// one, the reply in the folder and the one in the inbox.
	p.Set("want", "119 3")
	d := c.Start()
	ready(t, c)
	m.add(t, c, "browse")
	firstSync(t, c)
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("browsed", 1)
	for _, line := range []string{"rows 119", "messages 3"} {
		if !slices.Contains(p.Notes(), line) {
			t.Errorf("%q isn't in %q", line, p.Notes())
		}
	}
	for folder, want := range before {
		if state := box.State(folder); !maps.Equal(state, want) {
			t.Errorf("browsing changed %s", folder)
		}
	}
	if rows := listInbox(t, c); len(rows) != 1 {
		t.Errorf("the inbox shows %d conversations", len(rows))
	}

	// The command only gets the inbox.
	client, err := protocol.Dial(c.Paths.Socket(), version.String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var rows []protocol.ListRow
	if _, err := client.Look("list", protocol.ListFields{Folder: "Projects", Account: "1", Limit: 10}, &rows); err == nil {
		t.Errorf("the command listed a folder: %+v", rows)
	}

	t.Log("offline")
	d.Stop()
	c.Setenv("SSL_CERT_FILE", "/nowhere") // so that no server is trusted
	c.Start()
	testkit.Eventually(t, "the data is open", func() bool { return c.Pigeon("list").Code == 0 })
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("browsed", 2)
	if note := "folder note Offline: only mail stored on this computer"; !slices.Contains(p.Notes(), note) {
		t.Errorf("%q isn't in %q", note, p.Notes())
	}
}
