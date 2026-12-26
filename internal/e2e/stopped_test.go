// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/tray"
)

// An account stops when its server refuses the password, or is no longer as safe
// as the user accepted. It never tries again by itself, tells the user once, and
// goes on after a new password.
func TestStopsAndAsks(t *testing.T) {
	t.Parallel()
	for name, how := range map[string]struct {
		// server returns the one that takes the place of the good one.
		server       func(testkit.Certificate) *testkit.Dovecot
		title, state string
		tries        int // how often the password may be sent to it
	}{
		"refused": {
			func(c testkit.Certificate) *testkit.Dovecot {
				return testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: c, Password: testkit.Marker("changed")})
			}, "Sign-in refused", "Sign-in refused. 127.0.0.1 refused the user name or the password", 1,
		},
		"another certificate": {
			func(testkit.Certificate) *testkit.Dovecot {
				return testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: testkit.SelfSigned(t)})
			}, "An email account has stopped", "Stopped. The certificate of 127.0.0.1 can't be verified", 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := testkit.NewComputer(t)
			c.Speed("10", "")
			m := servers(t, c)
			front := testkit.StartSwitch(t, m.dovecot.TLS)
			box := m.dovecot.Mailbox(t, "stops")
			box.Put("INBOX", testkit.Mail{Subject: subject("stored")})
			p, bar := testkit.StartPopups(t, c.BusAddr), testkit.StartTray(t, c.BusAddr)
			c.Start()
			ready(t, c)
			mailServers{&testkit.Dovecot{TLS: front.Address}, m.smtp, m.cert}.add(t, c, "stops")
			eventuallyListed(t, c, subject("stored"))
			connected(t, c)
			// The connection that fetches the text comes a moment later, and the
			// server's log another moment after it.
			time.Sleep(2 * time.Second)
			good := m.dovecot.SignInTries()

			bad := how.server(m.cert)
			front.To(bad.TLS)
			c.WakeUp()
			one := popup1(t, p, how.title)
			if !one.Stays || testkit.HasMarker([]byte(one.Title+one.Text)) {
				t.Errorf("the popup is %+v", one)
			}
			stopped := tray.State{Mark: tray.Warning}
			showsState(t, bar, stopped)
			want(t, c.Pigeon("status"), 4, how.state, "To go on: pigeon account set "+testkit.Marker("stops")+" password")
			want(t, c.Pigeon("list"), 0, subject("stored"))

			t.Log("nothing starts it again")
			p.Dismiss()
			for range 3 {
				c.WakeUp()
				time.Sleep(1100 * time.Millisecond) // each counts as a sleep of its own
			}
			if n := bad.SignInTries(); n != how.tries {
				t.Errorf("the password was sent %d times", n)
			}
			noPopup(t, p, 1)
			showsState(t, bar, stopped)
			if m.dovecot.SignInTries() != good {
				t.Error("the old server was asked")
			}

			t.Log("after a restart it tries once more")
			c.Running().Stop()
			c.Start()
			popup1(t, p, how.title)
			// The server's log can be a moment late.
			testkit.Eventually(t, "it tried once more", func() bool { return bad.SignInTries() >= 2*how.tries })
			if _, fresh := p.Screen(); fresh != 2 || bad.SignInTries() != 2*how.tries {
				t.Errorf("%d popups, %d tries", fresh, bad.SignInTries())
			}

			t.Log("a new password")
			set := []string{"account", "set", testkit.Marker("stops"), "password"}
			want(t, c.PigeonWithInput("wrong\n", set...), 4)
			front.To(m.dovecot.TLS)
			box.Put("INBOX", testkit.Mail{Subject: subject("later")})
			want(t, c.PigeonWithInput(testkit.Password+"\n", set...), 0)
			eventuallyListed(t, c, subject("later"), subject("stored"))
			connected(t, c) // which comes a moment after the mail
			want(t, c.Pigeon("status"), 0, "Connected")
			showsState(t, bar, tray.State{Number: 1})
			testkit.Eventually(t, "the warning is gone", func() bool {
				all, _ := p.Screen()
				return len(all) == 1 && all[0].Title == friend
			})
		})
	}
}

// A warning never outlives the pigeon that can update it.
func TestWarningAndRestart(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	front := testkit.StartSwitch(t, m.dovecot.TLS)
	p := testkit.StartPopups(t, c.BusAddr)
	c.Start()
	ready(t, c)
	mailServers{&testkit.Dovecot{TLS: front.Address}, m.smtp, m.cert}.add(t, c, "restart")
	connected(t, c)
	front.To(testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: m.cert, Password: testkit.Marker("changed")}).TLS)
	c.WakeUp()
	popup1(t, p, "Sign-in refused")
	c.Running().Stop()
	noPopup(t, p, 1)
	c.Start()
	popup1(t, p, "Sign-in refused")
	front.To(m.dovecot.TLS)
	want(t, c.PigeonWithInput(testkit.Password+"\n", "account", "set", testkit.Marker("restart"), "password"), 0)
	noPopup(t, p, 2)
}

// The command that status names also accepts changed encryption, and works for
// every account name.
func TestAcceptsChangedEncryption(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("10", "")
	m := servers(t, c)
	first, second := testkit.StartSwitch(t, m.dovecot.TLS), testkit.StartSwitch(t, m.dovecot.TLS)
	p := testkit.StartPopups(t, c.BusAddr)
	c.Start()
	ready(t, c)
	mailServers{&testkit.Dovecot{TLS: first.Address}, m.smtp, m.cert}.add(t, c, "one")
	mailServers{&testkit.Dovecot{TLS: second.Address}, m.smtp, m.cert}.add(t, c, "two")
	odd := "-odd " + testkit.Marker("name")
	want(t, c.Pigeon("account", "set", testkit.Marker("two"), "name="+odd), 0)
	both := func() bool { return strings.Count(c.Pigeon("status").Out, "Connected") == 2 }
	testkit.Eventually(t, "both are connected", both)

	changed := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: testkit.SelfSigned(t)})
	first.To(changed.TLS)
	second.To(changed.TLS)
	c.WakeUp()
	if one := popup1(t, p, "2 email accounts have stopped"); testkit.HasMarker([]byte(one.Title + one.Text)) {
		t.Errorf("the popup is %+v", one)
	}
	command := regexp.MustCompile(`To go on: pigeon (account set \S+ password)`)
	commands := command.FindAllStringSubmatch(c.Pigeon("status").Out, -1)
	if len(commands) != 2 {
		t.Fatalf("status names %d commands", len(commands))
	}
	set := strings.Fields(commands[0][1])
	want(t, c.PigeonWithInput(testkit.Password+"\n", set...), 4, "can't be verified")
	if n := changed.SignInTries(); n != 0 {
		t.Errorf("the password was sent %d times before the user agreed", n)
	}
	want(t, c.PigeonWithInput(testkit.Password+"\n", append(set, "--yes")...), 0)
	popup1(t, p, "An email account has stopped")
	set = append(strings.Fields(commands[1][1]), "--yes")
	want(t, c.PigeonWithInput(testkit.Password+"\n", set...), 0)
	testkit.Eventually(t, "both are connected", both)
	noPopup(t, p, 1)
}

// popup1 waits for one popup with a title.
func popup1(t *testing.T, p *testkit.Popups, title string) (one testkit.PopupShown) {
	t.Helper()
	testkit.Eventually(t, "the popup is there", func() bool {
		all, _ := p.Screen()
		if len(all) == 1 {
			one = all[0]
		}
		return len(all) == 1 && one.Title == title
	})
	return one
}
