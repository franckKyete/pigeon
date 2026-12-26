// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"image"
	"image/color"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// The real window on a desktop without a screen, with the real Quickshell.
func TestPanelOnScreen(t *testing.T) {
	c := testkit.NewComputer(t)
	screen := c.StartScreen()
	bar := testkit.StartTray(t, c.BusAddr)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "screen")
	d := c.Start()
	ready(t, c)

	// The card's header has a colour that nothing else on this desktop has.
	red := color.RGBA{0x3a, 0x0d, 0x14, 0xff}
	closed := func() {
		t.Helper()
		testkit.Eventually(t, "the panel is closed", func() bool { return screen.Where(red).Empty() })
	}
	// opened waits until the card is on screen, at the top right and 10 px under
	// the bar. The corners are round, so the outline is left out.
	opened := func() {
		t.Helper()
		want := image.Rect(1280-10-388, 30+10, 1280-10, 30+10+48)
		var at image.Rectangle
		testkit.Eventually(t, "the panel is on screen", func() bool {
			at = screen.Where(red)
			return !at.Empty()
		})
		if !at.In(want) || !want.Inset(2).In(at) {
			t.Errorf("the header is at %v, not at %v", at, want)
		}
	}
	pid := func() int {
		t.Helper()
		out, err := exec.Command("pgrep", "-P", strconv.Itoa(d.PID()), "-x", "quickshell").Output()
		n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil || n == 0 {
			return 0
		}
		return n
	}
	testkit.Eventually(t, "the panel runs", func() bool { return pid() != 0 })
	time.Sleep(2 * time.Second)
	closed()
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid()) + "/smaps_rollup")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(b)) {
		if strings.HasPrefix(line, "Rss:") || strings.HasPrefix(line, "Pss:") || strings.HasPrefix(line, "Private_Dirty:") {
			t.Log("hidden, empty panel: " + strings.Join(strings.Fields(line), " "))
		}
	}

	m.add(t, c, "screen")
	firstSync(t, c)
	for i := range 3 {
		box.Put("INBOX", testkit.Mail{Subject: subject("screen" + strconv.Itoa(i))})
	}
	shows(t, bar, 3, false)

	// From the click to the number at zero: the panel has drawn a frame with its
	// list and said so.
	var took []time.Duration
	for range 5 {
		start := time.Now()
		bar.Click()
		testkit.Eventually(t, "the number is zero", func() bool { return bar.Tooltip() == "No new messages" })
		took = append(took, time.Since(start).Round(time.Millisecond))
		opened()
		if picture := os.Getenv("PIGEON_SCREEN_PICTURE"); picture != "" {
			screen.Picture(picture)
		}
		screen.Key("Escape")
		closed()
		box.Put("INBOX", testkit.Mail{})
		testkit.Eventually(t, "it counts again", func() bool { return bar.Tooltip() == "1 new message" })
	}
	t.Logf("from the tray click until the list is drawn and pigeon knows: %v", took)

	// open opens it, and waits until it has said so.
	open := func() {
		t.Helper()
		box.Put("INBOX", testkit.Mail{})
		testkit.Eventually(t, "something is new", func() bool { return badge(t, c) != "" })
		want(t, c.Pigeon("toggle"), 0)
		testkit.Eventually(t, "the panel says it is open", func() bool { return badge(t, c) == "" })
		opened()
	}
	for _, key := range []string{"q", "Escape"} {
		open()
		screen.Key(key)
		closed()
	}

	t.Log("Enter unfolds the email to the left, and Escape goes back one step")
	// The open email is drawn on the card's own colour.
	plain := color.RGBA{0x17, 0x17, 0x17, 0xff}
	left := func(x int) func() bool {
		return func() bool { at := screen.Where(plain); return !at.Empty() && at.Min.X >= x-2 && at.Min.X <= x+2 }
	}
	open()
	screen.Key("Return")
	testkit.Eventually(t, "the card is 976 wide", left(1280-10-976))
	// The list and its header stay where they are.
	opened()
	screen.Click(600, 300) // on the open email
	time.Sleep(300 * time.Millisecond)
	opened()
	screen.Key("Escape")
	testkit.Eventually(t, "only the list is left", func() bool { return screen.Where(plain).Min.X >= 1280-10-388-2 })
	screen.Key("Escape")
	closed()

	t.Log("/ searches, letters are typed, and a result opens")
	open()
	screen.Key("slash")
	// "q" would close the panel if the field didn't have the keyboard.
	for _, key := range []string{"q", "u", "e", "t"} { // as every marker word starts
		screen.Key(key)
	}
	time.Sleep(time.Second)
	opened()
	screen.Key("Return")
	screen.Key("Return")
	testkit.Eventually(t, "the result is open", left(1280-10-976))
	for range 3 { // the email, the search, the panel
		screen.Key("Escape")
		time.Sleep(200 * time.Millisecond)
	}
	closed()

	open()
	screen.Key("j")
	screen.Click(1000, 300) // on the card
	screen.Click(1000, 700) // and below it, still in its window
	closed()
	open()
	screen.Click(1000, 300)
	time.Sleep(300 * time.Millisecond)
	opened()
	screen.Click(100, 400) // outside
	closed()
	open()
	screen.Click(100, 10) // on the bar
	closed()

	t.Log("a second time by command")
	open()
	want(t, c.Pigeon("toggle"), 0)
	closed()
	// And pigeon knows: what arrives now is new.
	box.Put("INBOX", testkit.Mail{})
	testkit.Eventually(t, "it counts", func() bool { return badge(t, c) == "1" })

	t.Log("with a second screen, a click there closes it too")
	screen.AddScreen()
	time.Sleep(time.Second)
	open()
	screen.Click(1280+600, 400)
	closed()

	t.Log("killed with an email open, the panel comes back at it; killed again, it stays closed")
	open()
	screen.Key("Return")
	testkit.Eventually(t, "the card is 976 wide", left(1280-10-976))
	time.Sleep(500 * time.Millisecond) // for pigeond to hear where it is
	kill := func() {
		t.Helper()
		was := pid()
		if err := syscall.Kill(was, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		testkit.Eventually(t, "another panel runs", func() bool { now := pid(); return now != 0 && now != was })
	}
	kill()
	testkit.Eventually(t, "it is open on the email again", left(1280-10-976))
	// It has the keyboard.
	screen.Key("Escape")
	testkit.Eventually(t, "only the list is left", func() bool { return screen.Where(plain).Min.X >= 1280-10-388-2 })
	kill()
	testkit.Eventually(t, "the tooltip says it", func() bool { return contains(bar.Tooltip(), "stays closed") })
	time.Sleep(2 * time.Second)
	closed()
}
