// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"encoding/json"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// noted waits for the n-th note that starts like this, and returns the rest of
// it.
func noted(t *testing.T, p *testkit.FakePanel, start string, n int) string {
	t.Helper()
	p.Wait(start, n)
	for _, line := range p.Notes() {
		if rest, ok := strings.CutPrefix(line, start); ok {
			if n--; n == 0 {
				return rest
			}
		}
	}
	return ""
}

func place(t *testing.T, text string) (at protocol.Place) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestOpenFromPopup(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("20", "")
	p := c.FakePanel()
	bar, popups := testkit.StartTray(t, c.BusAddr), testkit.StartPopups(t, c.BusAddr)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "open")
	c.Start()
	ready(t, c)
	m.add(t, c, "open")
	firstSync(t, c)
	started(t, p, 1)

	t.Log("one email: its conversation")
	box.Put("INBOX", testkit.Mail{Subject: subject("one")})
	shown := popup(t, popups, 1, friend, subject("one"))
	if len(shown.Actions) != 2 || shown.Actions[0] != "default" || shown.Actions[1] != "Open" {
		t.Fatalf("the popup's actions are %q", shown.Actions)
	}
	id := listInbox(t, c)[0].ID
	popups.Invoke("default")
	p.Wait("opened", 1)
	if at := place(t, noted(t, p, "at ", 1)); at != (protocol.Place{Conversation: id}) {
		t.Errorf("it opened at %+v, not at %s", at, id)
	}
	shows(t, bar, 0, false)

	t.Log("several: the list")
	p.Press()
	p.Wait("closed", 1)
	box.Put("INBOX", testkit.Mail{Subject: subject("two")})
	box.Put("INBOX", testkit.Mail{Subject: subject("three")})
	testkit.Eventually(t, "a popup about both", func() bool {
		all, _ := popups.Screen()
		return len(all) == 1 && all[0].Title == "2 new emails"
	})
	popups.Invoke("default")
	p.Wait("opened", 2)
	if n := p.Count("at "); n != 1 {
		t.Errorf("several emails opened at a place: %v", p.Notes())
	}

	t.Log("another action does nothing")
	p.Press()
	p.Wait("closed", 2)
	box.Put("INBOX", testkit.Mail{Subject: subject("four")})
	testkit.Eventually(t, "a popup", func() bool { all, _ := popups.Screen(); return len(all) == 1 })
	popups.Invoke("other")
	box.Put("INBOX", testkit.Mail{Subject: subject("five")})
	shows(t, bar, 2, false)
	if n := p.Count("row open=true"); n != 2 {
		t.Errorf("opened %d times: %v", n, p.Notes())
	}
}

func TestPanelComesBack(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	bar := testkit.StartTray(t, c.BusAddr)
	p.Set("place", `{"folder":"Sent","account":"1","name":"Sent","conversation":"c7"}`)
	want3 := protocol.Place{Folder: "Sent", Account: "1", Name: "Sent", Conversation: "c7"}
	d := c.Start()
	ready(t, c)
	started(t, p, 1)
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("placed", 1)

	t.Log("a crash while open: it comes back where it was")
	p.Set("place", "")
	p.Signal(syscall.SIGKILL)
	p.Wait("opened", 2)
	if at := place(t, noted(t, p, "at ", 1)); at != want3 {
		t.Errorf("it came back at %+v", at)
	}
	if strings.Contains(bar.Tooltip(), "panel") {
		t.Errorf("the tooltip says %q after one crash", bar.Tooltip())
	}

	t.Log("a second one within a minute: it stays closed")
	p.Signal(syscall.SIGKILL)
	p.Wait("start ", 3)
	p.Wait("row open=false", 2) // the first of all, and this one
	testkit.Eventually(t, "the tooltip says it", func() bool {
		return contains(bar.Tooltip(), "\nThe panel crashed twice and stays closed")
	})
	if n := p.Count("opened"); n != 2 {
		t.Errorf("opened %d times: %v", n, p.Notes())
	}

	t.Log("the next opening shows the list")
	bar.Click()
	p.Wait("opened", 3)
	if n := p.Count("at "); n != 1 {
		t.Errorf("it opened at a place again: %v", p.Notes())
	}
	testkit.Eventually(t, "the tooltip is as usual", func() bool { return !contains(bar.Tooltip(), "panel") })

	t.Log("a restarted pigeon leaves no second panel, and the panel closed")
	p.Set("mode", "silent") // a panel that wouldn't notice by itself
	p.Signal(syscall.SIGKILL)
	p.Wait("start ", 4)
	for _, stop := range []func(){func() { d.Stop() }, func() { d.Kill() }} {
		before := len(p.Starts())
		stop()
		d = c.Start()
		p.Wait("start ", before+1)
		for i, s := range p.Starts() {
			testkit.Eventually(t, "only the newest panel is left", func() bool { return alive(s.PID) == (i == len(p.Starts())-1) })
		}
	}
	if n := p.Count("opened"); n != 3 {
		t.Errorf("opened %d times: %v", n, p.Notes())
	}
}

func TestPanelState(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("10", "")
	p := c.FakePanel()
	p.Set("mode", "state")
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	faults := testkit.StartFaults(t, cert, dovecot.Plain)
	m := mailServers{&testkit.Dovecot{TLS: faults.Address}, testkit.StartSendingServer(t, &cert), cert}
	c.Keyring.SetLocked(true)
	c.Start()
	says := func(parts ...string) {
		t.Helper()
		testkit.Eventually(t, "the panel is told "+strings.Join(parts, ", "), func() bool {
			last := ""
			for _, line := range p.Notes() {
				if rest, ok := strings.CutPrefix(line, "state "); ok {
					last = rest
				}
			}
			for _, part := range parts {
				if !contains(last, part) {
					return false
				}
			}
			return last != ""
		})
	}
	says(`"id":"card"`, "Your keyring is locked", "Unlock your keyring")
	c.Keyring.SetLocked(false)
	says(`"id":"card"`, "No account yet", "pigeon account add")

	m.add(t, c, "state")
	dovecot.Mailbox(t, "state").Put("INBOX", testkit.Mail{})
	testkit.Eventually(t, "nothing is wrong", func() bool { return p.Count("state []") > 0 })

	want(t, c.Pigeon("pause"), 0)
	says(`"kind":"pause"`, "Paused until resumed", `"do":"resume"`)
	want(t, c.Pigeon("resume"), 0)
	says("[]")

	if err := os.MkdirAll(c.Paths.Config, 0o700); err != nil {
		t.Fatal(err)
	}
	save(t, c.Paths.Preferences(), "[keys.list]\nnext = [\"c\"]")
	says("Settings not loaded: line 2")
	save(t, c.Paths.Preferences(), "")
	says("[]")

	faults.Refuse()
	faults.Cut()
	says(`"kind":"problem"`, "Offline since ")
}
