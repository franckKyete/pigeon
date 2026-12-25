// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"maps"
	"testing"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/storage"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// openStorage opens pigeon's data as the daemon does, also while it runs.
func openStorage(t *testing.T, c *testkit.Computer) *storage.Storage {
	t.Helper()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", c.BusAddr)
	store, err := storage.Open(t.Context(), c.Paths, new(keyring.Keyring))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// storedTexts returns the stored texts by the subject of their message.
func storedTexts(t *testing.T, c *testkit.Computer) map[string]string {
	t.Helper()
	return read(t, openStorage(t, c))
}

func read(t *testing.T, store *storage.Storage) map[string]string {
	t.Helper()
	rows, err := store.Cache.Query(`SELECT m.subject, t.plain FROM texts t JOIN messages m ON m.number = t.message`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	all := map[string]string{}
	for rows.Next() {
		var subject, text string
		if err := rows.Scan(&subject, &text); err != nil {
			t.Fatal(err)
		}
		all[subject] = text
	}
	return all
}

// The texts of the inbox and of sent mail are stored encrypted, and fetching them
// marks nothing as read. Another converter fetches them again.
func TestTexts(t *testing.T) {
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "texts")
	box.Create("Sent")
	box.Put("INBOX", testkit.Mail{Subject: subject("unread"), Body: testkit.Marker("first")})
	box.Put("Sent", testkit.Mail{Subject: subject("sent"), Body: testkit.Marker("second"), Read: true})
	before := box.State("INBOX")
	c.Start()
	ready(t, c)
	m.add(t, c, "texts")
	store := openStorage(t, c)
	both := map[string]string{subject("unread"): testkit.Marker("first"), subject("sent"): testkit.Marker("second")}
	testkit.Eventually(t, "both texts are stored", func() bool { return maps.Equal(read(t, store), both) })
	if state := box.State("INBOX"); !maps.Equal(state, before) {
		t.Errorf("the mailbox changed: %v", state)
	}
	if rows := listInbox(t, c); len(rows) != 1 || !rows[0].Unread {
		t.Errorf("the list shows %+v", rows)
	}
	c.Running().Stop()

	if _, err := store.Cache.Exec(`UPDATE texts SET converter = ?, plain = 'made by an older pigeon'`, blocks.Version+1); err != nil {
		t.Fatal(err)
	}
	c.Start()
	testkit.Eventually(t, "they are fetched again", func() bool { return maps.Equal(read(t, store), both) })
}

// A crash at any step of storing a text loses nothing.
func TestCrashWhileStoringText(t *testing.T) {
	for _, step := range crashstep.Texts {
		t.Run(string(step), func(t *testing.T) {
			c := testkit.NewComputer(t)
			m := servers(t, c)
			box := m.dovecot.Mailbox(t, "crash")
			want := map[string]string{}
			for _, name := range []string{"a", "b", "c"} {
				box.Put("INBOX", testkit.Mail{Subject: subject(name), Body: testkit.Marker("text of " + name)})
				want[subject(name)] = testkit.Marker("text of " + name)
			}
			d := c.Start()
			ready(t, c)
			d.Stop()
			// The second text, so that one is stored already.
			crashing := c.LaunchCrashing(step, "1")
			testkit.Eventually(t, "pigeond answers", func() bool { return c.Pigeon("status").Code == 0 })
			// The command may not live to see the end of this.
			c.PigeonWithInput(testkit.Password+"\n", m.arguments("crash")...)
			if code := crashing.Wait(); code != -1 {
				t.Fatalf("pigeond didn't crash but ended with %d", code)
			}
			c.Start()
			ready(t, c)
			store := openStorage(t, c)
			testkit.Eventually(t, "all texts are stored", func() bool { return maps.Equal(read(t, store), want) })
		})
	}
}
