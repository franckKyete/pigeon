// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/tray"
)

// milestone1 is the commit of M1 that was released.
const milestone1 = "67ac669"

// What M1 wrote is used by this version without the user doing anything: the
// accounts, the marks, the pause and the settings stay. The mail is downloaded
// again, and nothing old is announced.
func TestUpgradeFromMilestone1(t *testing.T) {
	c := testkit.NewComputer(t)
	current := c.Programs
	old := testkit.BuildCommit(t, milestone1)
	m := servers(t, c)
	one, two := m.dovecot.Mailbox(t, "upgrade"), m.dovecot.Mailbox(t, "second")
	one.Create("Sent")
	one.Put("INBOX", testkit.Mail{Subject: subject("old"), Body: testkit.Marker("oldtext")})
	one.Put("Sent", testkit.Mail{Subject: subject("sent"), Read: true})
	two.Put("INBOX", testkit.Mail{Subject: subject("other")})
	// Too old for its text under the preference below, not under the default.
	one.Put("INBOX", testkit.Mail{Subject: subject("aged"), Read: true, Date: time.Now().AddDate(0, 0, -40)})
	p, bar := testkit.StartPopups(t, c.BusAddr), testkit.StartTray(t, c.BusAddr)
	if err := os.MkdirAll(c.Paths.Config, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Paths.Preferences(), []byte("[storage]\nmax_age = \"30d\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c.Programs = old
	c.Start()
	ready(t, c)
	m.add(t, c, "upgrade")
	m.add(t, c, "second")
	want(t, c.Pigeon("account", "main", testkit.Marker("second")), 0)
	testkit.Eventually(t, "both are synced", func() bool { return strings.Count(c.Pigeon("account", "list").Out, "Archive = ") == 2 })
	// One that a popup has shown, one that is read elsewhere while pigeon is off,
	// one that is deleted then, and one that waits for the end of the pause.
	one.Put("INBOX", testkit.Mail{Subject: subject("told")})
	popup1(t, p, testkit.Marker("friend"))
	read := one.Put("INBOX", testkit.Mail{Subject: subject("read")})
	deleted := one.Put("INBOX", testkit.Mail{Subject: subject("deleted")})
	popup1(t, p, "3 new emails")
	p.Dismiss()
	want(t, c.Pigeon("pause"), 0)
	one.Put("INBOX", testkit.Mail{Subject: subject("untold")})
	showsState(t, bar, tray.State{Number: 4, Mark: tray.Silent})
	accounts := c.Pigeon("account", "list", "--json").Out
	c.Running().Stop()
	_, popups := p.Screen()

	one.SetRead("INBOX", read, true)
	one.Delete("INBOX", deleted)
	one.Put("INBOX", testkit.Mail{Subject: subject("between")})

	c.Programs = current
	d := c.Start()
	ready(t, c)
	testkit.Eventually(t, "the mail is back", func() bool { return len(listInbox(t, c)) == 7 })
	if got := subjects(listInbox(t, c)); !slices.Contains(got, subject("between")) || slices.Contains(got, subject("deleted")) {
		t.Errorf("the inbox has %v", got)
	}
	if got := c.Pigeon("account", "list", "--json").Out; got != accounts {
		t.Errorf("the accounts were\n%s\nand are\n%s", accounts, got)
	}
	want(t, c.Pigeon("status"), 0, "Popups wait: Paused until resumed", "Connected")
	// The marks of "told" and "untold".
	showsState(t, bar, tray.State{Number: 2, Mark: tray.Silent})
	noPopup(t, p, popups)

	want(t, c.Pigeon("resume"), 0)
	// Only what no popup had shown yet.
	shown := popup1(t, p, testkit.Marker("friend"))
	if !strings.Contains(shown.Text, subject("untold")) {
		t.Errorf("the popup is %+v", shown)
	}
	showsState(t, bar, tray.State{Number: 2})

	d.Stop()
	texts := storedTexts(t, c)
	if !strings.Contains(texts[subject("old")], testkit.Marker("oldtext")) || len(texts) != 7 {
		t.Errorf("%d texts are stored", len(texts))
	}
	// The preferences file is still read.
	if _, ok := texts[subject("aged")]; ok {
		t.Error("the text of an email older than max_age is stored")
	}
	if n := arrivals(t, c); n != 4 {
		t.Errorf("%d emails count as arrived", n)
	}
}
