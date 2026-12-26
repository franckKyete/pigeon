// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/testkit"
)

type listedRow struct {
	ID, Account, Subject, Order string
	Unread                      bool
	Senders                     []struct {
		Name string
		Own  bool
	}
}

func listInbox(t *testing.T, c *testkit.Computer, args ...string) []listedRow {
	t.Helper()
	r := c.Pigeon(append([]string{"list", "--json"}, args...)...)
	var all []listedRow
	if err := json.Unmarshal([]byte(r.Out), &all); err != nil {
		t.Fatalf("%v:\n%s%s", err, r.Out, r.Err)
	}
	return all
}

func subjects(all []listedRow) (s []string) {
	for _, r := range all {
		s = append(s, r.Subject)
	}
	return s
}

func eventuallyListed(t *testing.T, c *testkit.Computer, want ...string) {
	t.Helper()
	testkit.Eventually(t, "the inbox shows "+strings.Join(want, ", "), func() bool { return slices.Equal(subjects(listInbox(t, c)), want) })
}

func subject(name string) string { return testkit.Marker(name) }

func TestList(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	one, two := m.dovecot.Mailbox(t, "one"), m.dovecot.Mailbox(t, "two")
	one.Create("Sent")
	first := one.Put("INBOX", testkit.Mail{Subject: subject("first"), From: testkit.Marker("ann") + " <ann@else.example>"})
	one.Put("Sent", testkit.Mail{Subject: "Re: " + subject("first"), From: one.Address, References: []string{first}, Read: true})
	d := c.Start()
	ready(t, c)
	want(t, c.Pigeon("list"), 0, "No account yet")
	m.add(t, c, "one")
	eventuallyListed(t, c, "Re: "+subject("first"))
	two.Put("INBOX", testkit.Mail{Subject: subject("second"), Read: true})
	m.add(t, c, "two")
	eventuallyListed(t, c, subject("second"), "Re: "+subject("first"))

	rows := listInbox(t, c)
	if s := rows[1].Senders; len(s) != 2 || s[0].Name != testkit.Marker("ann") || !s[1].Own || !rows[1].Unread || rows[0].Unread || rows[0].Order <= rows[1].Order {
		t.Errorf("%+v", rows)
	}
	if got := subjects(listInbox(t, c, "--unread")); !slices.Equal(got, []string{"Re: " + subject("first")}) {
		t.Errorf("unread: %v", got)
	}
	if got := subjects(listInbox(t, c, "--account", testkit.Marker("two"))); !slices.Equal(got, []string{subject("second")}) {
		t.Errorf("one account: %v", got)
	}
	want(t, c.Pigeon("list", "--account", "nobody"), 1, "no such account")
	want(t, c.Pigeon("list"), 0, "* ", testkit.Marker("ann")+", me", subject("second"))
	want(t, c.Pigeon("account", "list"), 0, "Archive = none on the server", "Sent = Sent")
	want(t, c.Pigeon("status"), 0, testkit.Marker("one"), "Connected")
	if one.State("INBOX")[first] {
		t.Error("pigeon marked an email as read")
	}

	t.Log("offline")
	d.Stop()
	c.Setenv("SSL_CERT_FILE", "/nowhere") // so that no server is trusted
	c.Start()
	testkit.Eventually(t, "the data is open", func() bool { return c.Pigeon("list").Code == 0 })
	eventuallyListed(t, c, subject("second"), "Re: "+subject("first"))

	want(t, c.Pigeon("account", "remove", testkit.Marker("one"), "--yes"), 0)
	eventuallyListed(t, c, subject("second"))
}

func TestCrashWhileSyncing(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "crash")
	d := c.Start()
	ready(t, c)
	m.add(t, c, "crash")
	d.Stop()
	var all []string
	for _, step := range crashstep.Sync {
		all = append([]string{subject(strings.ReplaceAll(string(step), " ", "-"))}, all...)
		box.Put("INBOX", testkit.Mail{Subject: all[0]})
		if code := c.LaunchCrashing(step, "0").Wait(); code != -1 {
			t.Fatalf("pigeond didn't crash at %q but ended with %d", step, code)
		}
		d := c.Start()
		ready(t, c)
		eventuallyListed(t, c, all...)
		d.Stop()
	}
	if files, _ := filepath.Glob(filepath.Join(c.Paths.Cache, "*.unreadable-*")); len(files) > 0 {
		t.Errorf("set aside: %v", files)
	}
}
