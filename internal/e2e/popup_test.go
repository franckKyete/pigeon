// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

var friend = testkit.Marker("friend")

// popup waits until exactly one popup is there, with this title and text, and
// until so many have appeared in all.
func popup(t *testing.T, p *testkit.Popups, fresh int, title string, lines ...string) testkit.PopupShown {
	t.Helper()
	var one testkit.PopupShown
	defer func() {
		if t.Failed() {
			all, n := p.Screen()
			t.Logf("wanted number %d, %q %q, but there are %+v and %d appeared", fresh, title, lines, all, n)
		}
	}()
	testkit.Eventually(t, "the popup is right", func() bool {
		all, n := p.Screen()
		if len(all) != 1 || n != fresh {
			return false
		}
		one = all[0]
		return one.Title == title && one.Text == strings.Join(lines, "\n")
	})
	return one
}

func noPopup(t *testing.T, p *testkit.Popups, fresh int) {
	t.Helper()
	testkit.Eventually(t, "no popup is there", func() bool { all, n := p.Screen(); return len(all) == 0 && n == fresh })
}

func TestPopups(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("20", "")
	m := servers(t, c)
	box, other := m.dovecot.Mailbox(t, "popups"), m.dovecot.Mailbox(t, "others")
	box.Create("Other")
	box.Put("INBOX", testkit.Mail{Subject: subject("old")})
	p, bar := testkit.StartPopups(t, c.BusAddr), testkit.StartTray(t, c.BusAddr)
	c.Start()
	ready(t, c)
	m.add(t, c, "popups")
	eventuallyListed(t, c, subject("old"))

	// None of these is announced, and neither is the first sync.
	box.Put("INBOX", testkit.Mail{Subject: subject("read"), Read: true})
	box.Put("INBOX", testkit.Mail{Subject: subject("own"), From: box.Address})
	a := box.Put("INBOX", testkit.Mail{Subject: subject("a")})
	one := popup(t, p, 1, friend, subject("a"))
	if len(one.Actions) != 0 || one.Urgency != 1 || one.Category != "email.arrived" || one.Stays {
		t.Errorf("the popup is %+v", one)
	}
	shows(t, bar, 1, false)

	t.Log("more mail updates it")
	line := func(name string) string { return friend + ": " + subject(name) }
	date := time.Now()
	later := func() time.Time { date = date.Add(2 * time.Second); return date }
	b := box.Put("INBOX", testkit.Mail{Subject: subject("b"), Date: later()})
	popup(t, p, 1, "2 new emails", line("b"), line("a"))
	box.Put("INBOX", testkit.Mail{Subject: subject("c"), Date: later()})
	d := box.Put("INBOX", testkit.Mail{Subject: subject("d"), Date: later()})
	popup(t, p, 1, "4 new emails", line("d"), line("c"), line("b"), "and 1 more")

	t.Log("handled elsewhere")
	box.SetRead("INBOX", d, true)
	box.Move("INBOX", b, "Other")
	popup(t, p, 1, "2 new emails", line("c"), line("a"))
	box.Delete("INBOX", a)
	popup(t, p, 1, friend, subject("c"))

	t.Log("once it is gone, a fresh one")
	p.Dismiss()
	e := box.Put("INBOX", testkit.Mail{Subject: subject("e")})
	popup(t, p, 2, friend, subject("e"))
	shows(t, bar, 2, false)
	box.SetRead("INBOX", e, true)
	noPopup(t, p, 2)

	t.Log("a click on the icon")
	box.Put("INBOX", testkit.Mail{Subject: subject("f")})
	popup(t, p, 3, friend, subject("f"))
	bar.Click()
	noPopup(t, p, 3)

	t.Log("two accounts")
	m.add(t, c, "others")
	box.Put("INBOX", testkit.Mail{Subject: subject("g")})
	popup(t, p, 4, friend, subject("g"), testkit.Marker("popups"))
	testkit.Eventually(t, "both are synced", func() bool { return strings.Count(c.Pigeon("status").Out, "Connected") == 2 })
	other.Put("INBOX", testkit.Mail{Subject: subject("h"), Date: later()})
	popup(t, p, 4, "2 new emails", line("h"), line("g"))

	t.Log("the service restarts")
	p.Restart(func() {
		box.Put("INBOX", testkit.Mail{Subject: subject("i"), Date: later()})
		shows(t, bar, 3, false)
	})
	popup(t, p, 5, friend, subject("i"), testkit.Marker("popups"))

	t.Log("pigeon restarts")
	p.Dismiss()
	c.Running().Stop()
	other.Put("INBOX", testkit.Mail{Subject: subject("j")})
	c.Start()
	popup(t, p, 6, friend, subject("j"), testkit.Marker("others"))
}

// Senders write what they like.
func TestHostilePopup(t *testing.T) {
	t.Parallel()
	for _, plain := range []bool{false, true} {
		c := testkit.NewComputer(t)
		m := servers(t, c)
		box := m.dovecot.Mailbox(t, "hostile")
		p := testkit.StartPopups(t, c.BusAddr)
		if plain {
			p.Plain()
		}
		c.Start()
		ready(t, c)
		m.add(t, c, "hostile")
		firstSync(t, c)
		box.Put("INBOX", testkit.Mail{
			From:    `=?utf-8?Q?=3Cb=3E` + friend + `=3C/b=3E=1B=5B31m=E2=80=AE?= <x@else.example>`,
			Subject: `<img src="https://` + friend + `.example/x.png"> & 'more' ` + "\x07\u200b" + `<a href="x">click</a>`,
		})
		text := `<img src="https://` + friend + `.example/x.png"> & 'more' <a href="x">click</a>`
		if !plain {
			text = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(text)
		}
		popup(t, p, 1, "<b>"+friend+"</b>[31m", text)
	}
}

func TestPopupAfterSleep(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("10", "")
	box, faults := troubled(t, c, "asleep")
	p := testkit.StartPopups(t, c.BusAddr)
	connected(t, c)
	firstSync(t, c)
	read := box.Put("INBOX", testkit.Mail{Subject: subject("read")})
	popup(t, p, 1, friend, subject("read"))

	faults.Silence()
	for _, name := range []string{"x", "y", "z"} {
		box.Put("INBOX", testkit.Mail{Subject: subject(name)})
	}
	box.SetRead("INBOX", read, true)
	faults.Heal()
	c.WakeUp()
	// The popup goes straight from the old state to the final one.
	for all, _ := p.Screen(); all[0].Title != "3 new emails"; all, _ = p.Screen() {
		if len(all) != 1 || all[0].Text != subject("read") {
			t.Fatalf("in between: %+v", all)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, fresh := p.Screen(); fresh != 1 {
		t.Errorf("%d popups appeared", fresh)
	}
}
