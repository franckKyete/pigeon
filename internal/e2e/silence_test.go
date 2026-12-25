// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/tray"
)

func TestSilence(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Setenv("TZ", "Europe/Berlin")
	c.Speed("10", "2h")
	m := servers(t, c)
	front := testkit.StartSwitch(t, m.dovecot.TLS)
	box := m.dovecot.Mailbox(t, "silence")
	p, bar := testkit.StartPopups(t, c.BusAddr), testkit.StartTray(t, c.BusAddr)
	c.Start()
	ready(t, c)
	mailServers{&testkit.Dovecot{TLS: front.Address}, m.smtp, m.cert}.add(t, c, "silence")
	firstSync(t, c)
	silent := func(number int) tray.State { return tray.State{Number: number, Mark: tray.Silent} }

	t.Log("wrong use")
	for _, wrong := range [][]string{{"pause", "5s"}, {"pause", "until"}, {"pause", "1h", "2h"}, {"resume", "now"}} {
		want(t, c.Pigeon(wrong...), 2)
	}
	want(t, c.Pigeon("pause", "until", "8:00"), 1, "four digits")
	want(t, c.Pigeon("pause", "until", "25:00"), 1, "four digits")

	t.Log("a pause that survives a restart")
	want(t, c.Pigeon("pause"), 0, "Paused until resumed")
	showsState(t, bar, silent(0))
	a := box.Put("INBOX", testkit.Mail{Subject: subject("a")})
	box.Put("INBOX", testkit.Mail{Subject: subject("b")})
	showsState(t, bar, silent(2))
	if tip := bar.Tooltip(); tip != "2 new messages\nPaused until resumed" {
		t.Errorf("the tooltip says %q", tip)
	}
	if line := readLine(t, c.Pigeon("badge").Out); line.Text != "2" || line.Alt != "silent" {
		t.Errorf("the bar shows %+v", line)
	}
	c.Running().Stop()
	c.Start()
	ready(t, c)
	want(t, c.Pigeon("status"), 0, "Popups wait: Paused until resumed")
	box.Put("INBOX", testkit.Mail{Subject: subject("c")})
	showsState(t, bar, silent(3))
	box.SetRead("INBOX", a, true)
	showsState(t, bar, silent(2))
	noPopup(t, p, 0)

	t.Log("one summary")
	want(t, c.Pigeon("resume"), 0, "Resumed")
	if one := popupLike(t, p, "2 new emails since "); strings.Contains(one.Text, subject("a")) {
		t.Errorf("the summary is %+v", one)
	}
	showsState(t, bar, tray.State{Number: 2})
	p.Dismiss()
	// The next one is an ordinary popup again.
	box.Put("INBOX", testkit.Mail{Subject: subject("d")})
	box.Put("INBOX", testkit.Mail{Subject: subject("e")})
	popup1(t, p, "2 new emails")
	bar.Click()
	noPopup(t, p, 2)

	t.Log("nothing left to report")
	bar.Choose("Pause for 1 hour")
	showsState(t, bar, silent(0))
	f := box.Put("INBOX", testkit.Mail{Subject: subject("f")})
	showsState(t, bar, silent(1))
	box.SetRead("INBOX", f, true)
	showsState(t, bar, silent(0))
	c.Running().Sleep() // two hours
	shows(t, bar, 0, false)
	noPopup(t, p, 2)

	t.Log("a refused sign-in waits")
	bar.Choose("Pause until resumed")
	showsState(t, bar, silent(0))
	bad := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: m.cert, Password: testkit.Marker("changed")})
	front.To(bad.TLS)
	time.Sleep(1100 * time.Millisecond) // so that the next one is another sleep
	c.WakeUp()
	showsState(t, bar, tray.State{Mark: tray.Warning}) // which the icon shows at once
	time.Sleep(200 * time.Millisecond)
	noPopup(t, p, 2)
	bar.Choose("Resume")
	popup1(t, p, "Sign-in refused")
	bar.Choose("Pause until 08:00")
	p.Dismiss()
	front.To(m.dovecot.TLS)
	want(t, c.PigeonWithInput(testkit.Password+"\n", "account", "set", testkit.Marker("silence"), "password"), 0)
	front.To(bad.TLS)
	time.Sleep(1100 * time.Millisecond) // so that the next one is another sleep
	c.WakeUp()
	showsState(t, bar, tray.State{Mark: tray.Warning})
	front.To(m.dovecot.TLS)
	want(t, c.PigeonWithInput(testkit.Password+"\n", "account", "set", testkit.Marker("silence"), "password"), 0)
	showsState(t, bar, silent(0))
	want(t, c.Pigeon("resume"), 0)
	shows(t, bar, 0, false)
	time.Sleep(200 * time.Millisecond)
	noPopup(t, p, 3) // it isn't refused any more
}

func TestQuietHours(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Setenv("TZ", "UTC")
	c.Speed("10", "2h")
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "quiet")
	p, bar := testkit.StartPopups(t, c.BusAddr), testkit.StartTray(t, c.BusAddr)
	c.Start()
	ready(t, c)
	m.add(t, c, "quiet")
	firstSync(t, c)

	// From two hours ago until in an hour, perhaps past midnight.
	now := time.Now().UTC()
	from, until := now.Add(-2*time.Hour), now.Add(time.Hour)
	line := fmt.Sprintf("[quiet_hours]\n%s = \"%s-%s\"\n", strings.ToLower(from.Weekday().String()), from.Format("15:04"), until.Format("15:04"))
	if err := os.MkdirAll(c.Paths.Config, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Paths.Preferences(), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	showsState(t, bar, tray.State{Mark: tray.Silent})
	if tip := bar.Tooltip(); tip != "No new messages\nQuiet hours until "+until.Format("15:04") {
		t.Errorf("the tooltip says %q", tip)
	}
	want(t, c.Pigeon("resume"), 0, "Popups still wait: Quiet hours until "+until.Format("15:04"))
	box.Put("INBOX", testkit.Mail{Subject: subject("a")})
	box.Put("INBOX", testkit.Mail{Subject: subject("b")})
	showsState(t, bar, tray.State{Number: 2, Mark: tray.Silent})
	noPopup(t, p, 0)
	c.Running().Sleep()
	popup1(t, p, "2 new emails since "+from.Format("15:04"))
	shows(t, bar, 2, false)
}

func popupLike(t *testing.T, p *testkit.Popups, start string) (one testkit.PopupShown) {
	t.Helper()
	testkit.Eventually(t, "the popup starts with "+start, func() bool {
		all, _ := p.Screen()
		if len(all) == 1 {
			one = all[0]
		}
		return len(all) == 1 && strings.HasPrefix(one.Title, start)
	})
	return one
}
