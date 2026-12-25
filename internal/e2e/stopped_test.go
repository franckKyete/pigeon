// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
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
			want(t, c.Pigeon("status"), 0, "Connected")
			showsState(t, bar, tray.State{Number: 1})
			testkit.Eventually(t, "the warning is gone", func() bool {
				all, _ := p.Screen()
				return len(all) == 1 && all[0].Title == friend
			})
		})
	}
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
