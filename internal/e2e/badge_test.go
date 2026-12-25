// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/tray"
)

// shows waits until the tray has the icon with a number.
func shows(t *testing.T, bar *testkit.Tray, number int, dim bool) {
	t.Helper()
	showsState(t, bar, tray.State{Number: number, Dimmed: dim})
}

func showsState(t *testing.T, bar *testkit.Tray, s tray.State) {
	t.Helper()
	want := picture(s)
	testkit.Eventually(t, fmt.Sprintf("the icon shows %+v", s), func() bool {
		got := bar.Icon()
		return got.Width == want.Width && got.Height == want.Height && slices.Equal(got.Points, want.Points)
	})
}

func picture(s tray.State) testkit.Picture {
	img := tray.Icon(s)
	p := testkit.Picture{Width: int32(img.Rect.Dx()), Height: int32(img.Rect.Dy())}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r, g, b, a := img.At(x, y).RGBA()
			p.Points = append(p.Points, byte(a>>8), byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	return p
}

type barLine struct {
	Text, Alt, Tooltip string
	Class              []string
}

func readLine(t *testing.T, line string) (b barLine) {
	t.Helper()
	if err := json.Unmarshal([]byte(line), &b); err != nil {
		t.Fatalf("%v: %q", err, line)
	}
	if testkit.HasMarker([]byte(line)) {
		t.Errorf("a marker word is in %q", line)
	}
	return b
}

// badge is the exact number.
func badge(t *testing.T, c *testkit.Computer) string {
	t.Helper()
	r := c.Pigeon("badge")
	want(t, r, 0)
	return readLine(t, r.Out).Text
}

// firstSync waits until an account with an empty inbox is synced.
func firstSync(t *testing.T, c *testkit.Computer) {
	t.Helper()
	testkit.Eventually(t, "the first sync is over", func() bool { return contains(c.Pigeon("account", "list").Out, "Archive = ") })
}

// Every row of the table "What the number counts" that needs neither a panel nor
// a snooze.
func TestNumber(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("20", "")
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "number")
	box.Create("Sent")
	box.Create("Other")
	box.Put("INBOX", testkit.Mail{Subject: subject("first")})
	c.Start()
	ready(t, c)
	bar := testkit.StartTray(t, c.BusAddr) // later than pigeon
	shows(t, bar, 0, false)
	put := func(name string, mail testkit.Mail) string {
		t.Helper()
		mail.Subject = subject(name)
		id := box.Put("INBOX", mail)
		testkit.Eventually(t, name+" is listed", func() bool { return slices.Contains(subjects(listInbox(t, c)), subject(name)) })
		return id
	}
	unread := func(name string, is bool) {
		t.Helper()
		testkit.Eventually(t, fmt.Sprintf("%s is unread: %v", name, is), func() bool {
			return slices.Contains(subjects(listInbox(t, c, "--unread")), subject(name)) == is
		})
	}

	m.add(t, c, "number")
	eventuallyListed(t, c, subject("first"))
	a := put("a", testkit.Mail{})
	shows(t, bar, 1, false) // so the first sync didn't count
	if tip := bar.Tooltip(); tip != "1 new message" {
		t.Errorf("the tooltip says %q", tip)
	}

	put("read", testkit.Mail{Read: true})
	put("own", testkit.Mail{From: box.Address})
	box.Put("Sent", testkit.Mail{Subject: subject("sent")})
	b := put("b", testkit.Mail{})
	shows(t, bar, 2, false)

	t.Log("handled elsewhere")
	box.SetRead("INBOX", a, true)
	shows(t, bar, 1, false)
	box.SetRead("INBOX", a, false)
	unread("a", true)
	put("c", testkit.Mail{})
	shows(t, bar, 2, false) // b and c
	box.Move("INBOX", b, "Other")
	shows(t, bar, 1, false)
	box.Move("Other", b, "INBOX")
	testkit.Eventually(t, "b is back", func() bool { return slices.Contains(subjects(listInbox(t, c)), subject("b")) })
	d := put("d", testkit.Mail{})
	put("e", testkit.Mail{})
	shows(t, bar, 3, false) // c, d and e
	box.Delete("INBOX", d)
	shows(t, bar, 2, false)

	t.Log("after a restart")
	c.Running().Stop()
	c.Start()
	ready(t, c)
	shows(t, bar, 2, false)
	c.Running().Kill()
	c.Start()
	ready(t, c)
	shows(t, bar, 2, false)

	t.Log("a click")
	bar.Click()
	shows(t, bar, 0, false)
	if tip := bar.Tooltip(); tip != "No new messages" {
		t.Errorf("the tooltip says %q", tip)
	}
	c.Running().Kill()
	c.Start()
	ready(t, c)
	shows(t, bar, 0, false)
	if got := badge(t, c); got != "" {
		t.Errorf("a number after the click: %q", got)
	}
	unread("c", true)

	for i := range 12 {
		box.Put("INBOX", testkit.Mail{Subject: subject(fmt.Sprint("many", i))})
	}
	testkit.Eventually(t, "the tooltip has the exact number", func() bool { return bar.Tooltip() == "12 new messages" })
	shows(t, bar, 10, false) // 9+
	if got := badge(t, c); got != "12" {
		t.Errorf("the bar shows %q", got)
	}
}

// After a crash between storing mail and marking it, the number is right again
// without any help from the server.
func TestNumberAfterCrash(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "crashnumber")
	c.Start()
	ready(t, c)
	m.add(t, c, "crashnumber")
	firstSync(t, c)
	box.Put("INBOX", testkit.Mail{})
	testkit.Eventually(t, "one is new", func() bool { return badge(t, c) == "1" })
	c.Running().Stop()
	for i, step := range []crashstep.Step{crashstep.BatchStored, crashstep.MarksHalf} {
		box.Put("INBOX", testkit.Mail{})
		if code := c.LaunchCrashing(step, "0").Wait(); code != -1 {
			t.Fatalf("pigeond didn't crash at %q but ended with %d", step, code)
		}
		online := c.Switch("SSL_CERT_FILE", "/nowhere") // so that no server is trusted
		c.Start()
		want := fmt.Sprint(i + 2)
		testkit.Eventually(t, want+" are new", func() bool { return badge(t, c) == want })
		online()
		c.Running().Stop()
	}
	c.Start()
	connected(t, c)
	box.Put("INBOX", testkit.Mail{})
	testkit.Eventually(t, "4 are new", func() bool { return badge(t, c) == "4" })
}

// The cache can be downloaded again, so losing it must neither forget what is
// new nor announce old mail.
func TestNumberAfterNewCache(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "newcache")
	c.Start()
	ready(t, c)
	m.add(t, c, "newcache")
	firstSync(t, c)
	old := box.Put("INBOX", testkit.Mail{Subject: subject("old")})
	eventuallyListed(t, c, subject("old"))
	bar := testkit.StartTray(t, c.BusAddr)
	testkit.Eventually(t, "the icon is there", func() bool { return bar.Item() != nil })
	bar.Click()
	shows(t, bar, 0, false)
	box.SetRead("INBOX", old, false)
	box.Put("INBOX", testkit.Mail{Subject: subject("one")})
	two := box.Put("INBOX", testkit.Mail{Subject: subject("two")})
	gone := box.Put("INBOX", testkit.Mail{Subject: subject("gone")})
	shows(t, bar, 3, false)
	c.Running().Stop()
	if err := os.RemoveAll(c.Paths.Cache); err != nil {
		t.Fatal(err)
	}
	box.SetRead("INBOX", two, true)
	box.Delete("INBOX", gone)
	c.Start()
	ready(t, c)
	testkit.Eventually(t, "the mail is back", func() bool { return len(listInbox(t, c)) == 3 })
	shows(t, bar, 1, false)
	box.Put("INBOX", testkit.Mail{Subject: subject("three")})
	shows(t, bar, 2, false)
}

func TestOfflineIcon(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("10", "")
	bar := testkit.StartTray(t, c.BusAddr)
	box, faults := troubled(t, c, "dimmed")
	firstSync(t, c)
	box.Put("INBOX", testkit.Mail{})
	shows(t, bar, 1, false)
	faults.Refuse()
	faults.Cut()
	testkit.Eventually(t, "it is connecting again", func() bool { return contains(c.Pigeon("status").Out, "Connecting") })
	// A minute is 6 seconds here. Before that nothing is dimmed.
	for start := time.Now(); time.Since(start) < 3*time.Second; time.Sleep(100 * time.Millisecond) {
		if got := bar.Icon(); !slices.Equal(got.Points, picture(tray.State{Number: 1}).Points) {
			t.Fatal("the icon is dimmed too early")
		}
	}
	shows(t, bar, 1, true)
	if tip := bar.Tooltip(); !strings.HasPrefix(tip, "1 new message\nOffline since ") {
		t.Errorf("the tooltip says %q", tip)
	}
	if line := readLine(t, c.Pigeon("badge").Out); line.Text != "1" || line.Alt != "offline" || !slices.Equal(line.Class, []string{"new", "offline"}) {
		t.Errorf("the bar gets %+v", line)
	}

	t.Log("with a second account")
	want(t, c.PigeonWithInput(testkit.Password, append(servers(t, c).arguments("well"), "--yes")...), 0) // its authority is a new one
	testkit.Eventually(t, "the tooltip counts accounts", func() bool { return contains(bar.Tooltip(), "\n1 of 2 accounts offline since ") })
	want(t, c.Pigeon("account", "remove", testkit.Marker("dimmed"), "--yes"), 0)
	shows(t, bar, 0, false)
	if tip := bar.Tooltip(); tip != "No new messages" {
		t.Errorf("after removing it, the tooltip says %q", tip)
	}
}

func TestTrayComesAndGoes(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	bar := testkit.StartTray(t, c.BusAddr)
	d := c.Start()
	ready(t, c)
	shows(t, bar, 0, false)
	bar.Vanish()
	bar.Appear()
	shows(t, bar, 0, false)

	t.Log("nonsense from another program")
	nonsense := func(on dbus.BusObject, method string, args ...any) {
		// Some of it gets no answer.
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		t.Logf("%s: %v", method, on.CallWithContext(ctx, method, 0, args...).Err)
	}
	const menu, item = "com.canonical.dbusmenu.", "org.kde.StatusNotifierItem."
	nonsense(bar.Menu(), menu+"GetProperty", int32(99), "label")
	nonsense(bar.Menu(), menu+"GetLayout", int32(-7), int32(-7), []string{"x"})
	nonsense(bar.Menu(), menu+"GetGroupProperties", []int32{99, -1, 0}, []string{})
	nonsense(bar.Menu(), menu+"Event", int32(99), "clicked", dbus.MakeVariant(1), uint32(0))
	nonsense(bar.Menu(), menu+"AboutToShowGroup", []int32{99})
	nonsense(bar.Item(), item+"Activate", "wrong", "types")
	nonsense(bar.Item(), item+"ContextMenu", int32(1), int32(1))
	nonsense(bar.Item(), "org.freedesktop.DBus.Properties.Set", "org.kde.StatusNotifierItem", "IconPixmap", dbus.MakeVariant("none"))
	shows(t, bar, 0, false)
	want(t, c.Pigeon("status"), 0)

	bar.Choose("Quit")
	if code := d.Wait(); code != 0 {
		t.Errorf("Quit ended with %d", code)
	}
	want(t, c.Pigeon("status"), 3, "Pigeon isn't running\n")
}

// Without a desktop pigeon still runs, and it finds one that comes later or comes
// back.
func TestNoDesktop(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("50", "")
	socket := filepath.Join(c.Dir, "late-bus")
	c.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+socket)
	d := c.Start()
	want(t, c.Pigeon("status"), 4)
	want(t, c.Pigeon("badge"), 0, `"text":""`)
	for range 2 {
		address, stop := testkit.StartBusAt(t, socket)
		bar := testkit.StartTray(t, address)
		shows(t, bar, 0, false)
		stop()
		want(t, c.Pigeon("status"), 4)
	}
	if code := d.Stop(); code != 0 {
		t.Errorf("pigeond ended with %d", code)
	}
}

func TestBadgeForWaybar(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	want(t, c.Pigeon("badge"), 3, "Pigeon isn't running")
	want(t, c.Pigeon("badge", "extra"), 2)
	bar := c.Follow("badge", "--follow")
	time.Sleep(300 * time.Millisecond)
	if n := len(bar.Lines()); n != 0 || bar.Problems() != "" {
		t.Errorf("%d lines before pigeon runs, and %q", n, bar.Problems())
	}
	last := func(what string, ok func(barLine) bool) {
		t.Helper()
		testkit.Eventually(t, what, func() bool {
			all := bar.Lines()
			return len(all) > 0 && ok(readLine(t, all[len(all)-1]))
		})
	}
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "waybar")
	c.Start()
	ready(t, c)
	last("nothing is new", func(b barLine) bool { return b.Text == "" && b.Alt == "none" && b.Tooltip == "No new messages" })
	m.add(t, c, "waybar")
	firstSync(t, c)
	box.Put("INBOX", testkit.Mail{Subject: subject("one")})
	isNew := func(b barLine) bool {
		return b.Text == "1" && b.Alt == "new" && b.Tooltip == "1 new message" && slices.Equal(b.Class, []string{"new"})
	}
	last("one is new", isNew)
	c.Running().Stop()
	last("pigeon has stopped", func(b barLine) bool { return b.Text == "" && b.Alt == "stopped" })
	c.Start()
	last("one is new again", isNew)
	c.Running().Kill()
	last("pigeon was killed", func(b barLine) bool { return b.Alt == "stopped" })

	all := bar.Lines()
	for i := range all[1:] {
		if all[i] == all[i+1] {
			t.Errorf("printed twice: %s", all[i])
		}
	}
	if bar.Problems() != "" {
		t.Errorf("problems: %s", bar.Problems())
	}
	if code := bar.StopReading(); code != 0 {
		t.Errorf("ended with %d", code)
	}
}
