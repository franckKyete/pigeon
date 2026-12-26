// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// called adds an account under a plain name, which notes can hold: no file may
// hold a marker word.
func (m mailServers) called(t *testing.T, c *testkit.Computer, user, name string) {
	t.Helper()
	args := m.arguments(user)
	args[len(args)-1] = "name=" + name
	want(t, c.PigeonWithInput(testkit.Password+"\n", args...), 0, "Added "+name)
}

// found returns the conversations that the panel has been given.
func found(p *testkit.FakePanel) []string {
	var all []string
	for _, line := range p.Notes() {
		if id, ok := strings.CutPrefix(line, "found "); ok && !slices.Contains(all, id) {
			all = append(all, id)
		}
	}
	return all
}

func panelSaid(p *testkit.FakePanel, part string) bool {
	return slices.ContainsFunc(p.Notes(), func(line string) bool { return strings.Contains(line, part) })
}

// The panel finds mail that isn't on this computer and opens it. Its old text is
// kept only until pigeon restarts. The mailbox doesn't change.
func TestPanelSearchesTheServer(t *testing.T) {
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "far")
	box.Create("Projects")
	box.Create("Trash")
	aged := time.Now().AddDate(0, 0, -200)
	word := testkit.Marker("zither")
	box.Put("Projects", testkit.Mail{Subject: subject("old"), Date: aged, Body: word})
	box.Put("Trash", testkit.Mail{Subject: subject("binned"), Date: aged, Body: word})
	before := map[string]map[string]bool{"Projects": box.State("Projects"), "Trash": box.State("Trash")}
	p := c.FakePanel()
	p.Set("mode", "search")
	p.Set("query", "zither")
	p.Set("servers", "yes")
	p.Set("open", "yes")
	d := c.Start()
	ready(t, c)
	m.called(t, c, "far", "Work")
	firstSync(t, c)
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("read ", 1)
	testkit.Eventually(t, "the search is complete", func() bool { return panelSaid(p, `servers working="" retry=false note=`) })
	if got := found(p); len(got) != 1 || panelSaid(p, "read 0") {
		t.Errorf("found %v: %q", got, p.Notes())
	}
	for folder, state := range before {
		if !maps.Equal(box.State(folder), state) {
			t.Errorf("searching changed %s", folder)
		}
	}
	store := openStorage(t, c)
	stored := func() (n int) {
		if err := store.Cache.QueryRow(`SELECT count(*) FROM texts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := stored(); n != 1 {
		t.Errorf("%d texts are stored", n)
	}
	d.Stop()
	c.Start()
	testkit.Eventually(t, "the old text is gone", func() bool { return stored() == 0 })
}

// A slow account doesn't hold back the others, and one that can't be reached is
// named.
func TestPanelSearchDoesNotWaitForASlowAccount(t *testing.T) {
	c := testkit.NewComputer(t)
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	slow := testkit.StartFaults(t, cert, dovecot.Plain)
	smtp := testkit.StartSendingServer(t, &cert)
	for _, user := range []string{"quick", "slow"} {
		box := dovecot.Mailbox(t, user)
		box.Create("Projects")
		box.Put("Projects", testkit.Mail{Subject: subject(user), Date: time.Now().AddDate(0, 0, -200), Body: "zither " + testkit.Marker(user)})
	}
	p := c.FakePanel()
	p.Set("mode", "search")
	p.Set("query", "zither")
	p.Set("servers", "yes")
	c.Start()
	ready(t, c)
	mailServers{dovecot, smtp, cert}.called(t, c, "quick", "Work")
	mailServers{&testkit.Dovecot{TLS: slow.Address}, smtp, cert}.called(t, c, "slow", "Club")
	testkit.Eventually(t, "both are connected", func() bool { return strings.Count(c.Pigeon("status").Out, "Connected") == 2 })
	slow.Silence()
	want(t, c.Pigeon("toggle"), 0)
	testkit.Eventually(t, "the quick one's mail is there while the other is searched", func() bool {
		return len(found(p)) == 1 && panelSaid(p, `servers working="Searching Club…"`)
	})
	slow.Refuse()
	slow.Cut()
	testkit.Eventually(t, "the other one is named", func() bool {
		return panelSaid(p, `servers working="" retry=true note=Not searched: Club (offline)`)
	})
}

// With a filter that only Gmail knows, the others and this computer are skipped,
// and named. Words with accents are not sent to any server.
func TestPanelSearchesWithAGmailFilter(t *testing.T) {
	c := testkit.NewComputer(t)
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	g := testkit.StartGmail(t, cert)
	smtp := testkit.StartSendingServer(t, &cert)
	ordinary := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	g.Dovecot.Mailbox(t, "gmail").Put("INBOX", testkit.Mail{Subject: subject("there"), Body: "zither " + testkit.Marker("one")})
	ordinary.Mailbox(t, "other").Put("INBOX", testkit.Mail{Subject: subject("here"), Body: "zither " + testkit.Marker("two")})
	p := c.FakePanel()
	p.Set("mode", "search")
	p.Set("query", "zither -parcel")
	p.Set("servers", "yes")
	d := c.Start()
	ready(t, c)
	mailServers{&testkit.Dovecot{TLS: g.TLS}, smtp, cert}.called(t, c, "gmail", "Work")
	mailServers{ordinary, smtp, cert}.called(t, c, "other", "Club")
	testkit.Eventually(t, "both are connected", func() bool { return strings.Count(c.Pigeon("status").Out, "Connected") == 2 })
	testkit.Eventually(t, "Gmail's second connection is there", func() bool { open, _ := g.Second(); return open == 1 })
	want(t, c.Pigeon("toggle"), 0)
	testkit.Eventually(t, "Gmail's mail is found and the rest is named", func() bool {
		return len(found(p)) == 1 && panelSaid(p, `note=Not searched: this computer and Club (doesn't know -parcel)`)
	})
	if g.Searched() == 0 {
		t.Error("Gmail's search wasn't asked")
	}

	searched := g.Searched()
	d.Stop()
	p.Set("query", "zïther")
	c.Start()
	testkit.Eventually(t, "both are connected again", func() bool { return strings.Count(c.Pigeon("status").Out, "Connected") == 2 })
	want(t, c.Pigeon("toggle"), 0)
	testkit.Eventually(t, "it says why", func() bool {
		return panelSaid(p, `note=The servers weren't searched: words with accents are searched only on this computer`)
	})
	if g.Searched() != searched {
		t.Error("words with accents were sent")
	}
}
