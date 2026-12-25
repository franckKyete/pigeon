// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/version"
)

// alive says whether a process is there and not only waiting to be collected.
func alive(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && !strings.Contains(string(b), ") Z ")
}

// started waits for the n-th start of the panel, and until it listens.
func started(t *testing.T, p *testkit.FakePanel, n int) testkit.Start {
	t.Helper()
	p.Wait("row ", n)
	return p.Starts()[n-1]
}

func TestPanelProcess(t *testing.T) {
	// So that switching dumps off makes a difference.
	var core unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err != nil || core.Max == 0 {
		t.Fatalf("crash dumps can't be switched on for this test: %+v %v", core, err)
	}
	raised := core
	raised.Cur = core.Max
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &raised); err != nil {
		t.Fatal(err)
	}
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	// What the user's own environment says must not count.
	c.Setenv("QS_DISABLE_CRASH_HANDLER", "")
	c.Setenv("QS_CONFIG_NAME", "mine")
	d := c.Start()
	first := started(t, p, 1)

	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile("/proc/" + strconv.Itoa(first.PID) + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	env := strings.Split(read("environ"), "\x00")
	for _, want := range []string{"QS_DISABLE_CRASH_HANDLER=1", "QS_DISABLE_FILE_WATCHER=1", "PIGEON_SOCKET=" + c.Paths.Socket()} {
		if !slices.Contains(env, want) {
			t.Errorf("the panel's environment lacks %s", want)
		}
	}
	if slices.Contains(env, "QS_CONFIG_NAME=mine") {
		t.Error("the panel got the user's choice of files")
	}
	for line := range strings.Lines(read("limits")) {
		if f := strings.Fields(line); strings.HasPrefix(line, "Max core file size") && f[4] != "0" {
			t.Errorf("the panel can leave crash dumps: %s", line)
		}
	}

	if len(first.Args) != 2 || first.Args[0] != "-p" || filepath.Dir(first.Args[1]) != c.Paths.Runtime {
		t.Fatalf("started with %v", first.Args)
	}
	files := first.Args[1]
	if info, err := os.Stat(files); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the panel's folder: %v %v", info, err)
	}
	for _, name := range []string{"shell.qml", "views/Card.qml", "socket/Session.qml"} {
		if _, err := os.Stat(filepath.Join(files, name)); err != nil {
			t.Error(err)
		}
	}
	if got := p.Count("access panel"); got != 1 {
		t.Errorf("the panel didn't get its access: %v", p.Notes())
	}

	t.Log("another program")
	other, err := protocol.Dial(c.Paths.Socket(), version.String())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	var refused *protocol.Error
	if other.Daemon.Access != "command" {
		t.Errorf("it got the access %q", other.Daemon.Access)
	}
	for _, request := range []string{"panel.opened", "panel.closed"} {
		if err := other.Ask(request, protocol.PanelSerial{}, nil); !errors.As(err, &refused) || refused.Kind != protocol.NotAllowed {
			t.Errorf("%s: %v", request, err)
		}
	}
	var rows []protocol.PanelRow
	if _, err := other.Look("panel", nil, &rows); !errors.As(err, &refused) || refused.Kind != protocol.NotAllowed {
		t.Errorf("watching the panel: %v", err)
	}

	t.Log("stopping")
	want(t, c.Pigeon("status"), 0, "Panel: Quickshell 0.3.0, Qt 6.10.2")
	d.Stop()
	testkit.Eventually(t, "the panel is gone", func() bool { return !alive(first.PID) })
	if _, err := os.Stat(files); err == nil {
		t.Error("the panel's files are still there")
	}

	t.Log("a daemon that crashes takes the panel with it")
	p.Set("mode", "silent") // one that wouldn't notice by itself
	d = c.Start()
	p.Wait("start ", 2)
	second := p.Starts()[1]
	d.Kill()
	testkit.Eventually(t, "the panel is gone", func() bool { return !alive(second.PID) })
	p.Set("mode", "")
	c.Start()
	p.Wait("row ", 2)
	third := p.Starts()[2]
	old, _ := filepath.Glob(filepath.Join(c.Paths.Runtime, "panel-*"))
	if len(old) != 1 || old[0] != third.Args[1] {
		t.Errorf("folders of earlier runs are left: %v", old)
	}
}

func TestPanelAndNewMail(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	bar, popups := testkit.StartTray(t, c.BusAddr), testkit.StartPopups(t, c.BusAddr)
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "panel")
	box.Put("INBOX", testkit.Mail{Subject: subject("old")})
	c.Start()
	ready(t, c)
	m.add(t, c, "panel")
	eventuallyListed(t, c, subject("old"))
	started(t, p, 1)

	shown := func(what string, n int) {
		t.Helper()
		testkit.Eventually(t, what, func() bool { all, _ := popups.Screen(); return len(all) == n })
	}
	box.Put("INBOX", testkit.Mail{Subject: subject("first")})
	shows(t, bar, 1, false)
	shown("a popup", 1)

	// marked is the list as the panel asks for it: new ones first.
	marked := func() (s []string) {
		t.Helper()
		other, err := protocol.Dial(c.Paths.Socket(), version.String())
		if err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		var rows []protocol.ListRow
		if _, err := other.Look("list", protocol.ListFields{Folder: "inbox", Limit: 10, New: true}, &rows); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.New {
				s = append(s, "new "+r.Subject)
			} else {
				s = append(s, r.Subject)
			}
		}
		return s
	}
	wantMarked := func(want ...string) {
		t.Helper()
		testkit.Eventually(t, "the list is "+strings.Join(want, ", "), func() bool { return slices.Equal(marked(), want) })
	}
	wantMarked("new "+subject("first"), subject("old"))

	t.Log("opening")
	bar.Click()
	p.Wait("opened", 1)
	shows(t, bar, 0, false)
	shown("the popup has gone", 0)
	wantMarked("new "+subject("first"), subject("old"))

	box.Put("INBOX", testkit.Mail{Subject: subject("while open")})
	wantMarked("new "+subject("while open"), "new "+subject("first"), subject("old"))
	if got := badge(t, c); got != "" {
		t.Errorf("a number while the panel is open: %q", got)
	}
	_, before := popups.Screen()

	t.Log("closing with the tray icon")
	bar.Click()
	p.Wait("row open=false", 2)
	wantMarked(subject("while open"), subject("first"), subject("old"))
	if all, fresh := popups.Screen(); len(all) != 0 || fresh != before {
		t.Errorf("a popup for mail that came while the panel was open: %v", all)
	}
	box.Put("INBOX", testkit.Mail{Subject: subject("later")})
	shows(t, bar, 1, false)
	shown("a popup again", 1)

	t.Log("by command, and closed in the panel")
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("opened", 2)
	shows(t, bar, 0, false)
	p.Press()
	p.Wait("closed", 1)
	box.Put("INBOX", testkit.Mail{Subject: subject("last")})
	shows(t, bar, 1, false)
}

func TestPanelCrashes(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	bar, popups := testkit.StartTray(t, c.BusAddr), testkit.StartPopups(t, c.BusAddr)
	c.Start()
	ready(t, c)
	first := started(t, p, 1)

	p.Signal(syscall.SIGKILL)
	second := started(t, p, 2)
	if second.PID == first.PID || p.Count("row open=true") != 0 {
		t.Errorf("after a crash while closed: %v", p.Notes())
	}
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("opened", 1)
	p.Signal(syscall.SIGKILL)
	p.Wait("opened", 2) // it comes back open

	t.Log("it can't start")
	p.Set("mode", "crash")
	p.Signal(syscall.SIGKILL)
	popup := func() (title, text string) {
		t.Helper()
		var one testkit.PopupShown
		testkit.Eventually(t, "a popup about the panel", func() bool {
			all, _ := popups.Screen()
			if len(all) == 1 {
				one = all[0]
			}
			return len(all) == 1
		})
		return one.Title, one.Text
	}
	if title, text := popup(); title != "Pigeon's panel doesn't start" || !contains(text, "5 times in a minute") {
		t.Errorf("%q %q", title, text)
	}
	starts := len(p.Starts())
	if starts != 5 { // and the three crashes of before
		t.Errorf("it was started %d times", starts)
	}
	want(t, c.Pigeon("status"), 4, "failed 5 times in a minute")
	// The icon follows a moment after the status.
	testkit.Eventually(t, "the tooltip says it", func() bool { return contains(bar.Tooltip(), "\nThe panel doesn't start") })

	t.Log("opening it again tries again")
	p.Set("mode", "")
	bar.Click()
	p.Wait("opened", 3)
	want(t, c.Pigeon("status"), 0)
	testkit.Eventually(t, "the popup has gone", func() bool { all, _ := popups.Screen(); return len(all) == 0 })
}

func TestNoUsableQuickshell(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		set  func(*testkit.Computer, *testkit.FakePanel)
		mend func(*testkit.Computer, *testkit.FakePanel)
		says string
	}{
		"old": {func(_ *testkit.Computer, p *testkit.FakePanel) { p.Set("version", "0.2.1") }, func(_ *testkit.Computer, p *testkit.FakePanel) { p.Set("version", "0.3.0") }, "Quickshell 0.2.1 is too old. The panel needs 0.3.0 or newer."},
		"missing": {func(c *testkit.Computer, _ *testkit.FakePanel) {
			c.Setenv("PATH", filepath.Join(c.Dir, "nothing"))
		}, func(c *testkit.Computer, p *testkit.FakePanel) {
			p.Install(filepath.Join(c.Dir, "nothing"))
		}, "Quickshell isn't installed."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := testkit.NewComputer(t)
			p := c.FakePanel()
			test.set(c, p)
			bar, popups := testkit.StartTray(t, c.BusAddr), testkit.StartPopups(t, c.BusAddr)
			m := servers(t, c)
			box := m.dovecot.Mailbox(t, "no-"+name)
			c.Start()
			testkit.Eventually(t, "the data is open", func() bool { return c.Pigeon("list").Code == 0 })
			testkit.Eventually(t, "status says it", func() bool { return contains(c.Pigeon("status").Out, test.says) })
			m.add(t, c, "no-"+name)
			firstSync(t, c)

			t.Log("everything else goes on")
			box.Put("INBOX", testkit.Mail{Subject: subject("one")})
			shows(t, bar, 1, false)
			testkit.Eventually(t, "a popup about the mail", func() bool { all, _ := popups.Screen(); return len(all) == 1 })
			want(t, c.Pigeon("toggle"), 1, test.says)
			bar.Click() // without a panel a click still sets the number to zero
			shows(t, bar, 0, false)
			testkit.Eventually(t, "a popup about the panel", func() bool {
				all, _ := popups.Screen()
				return len(all) == 1 && all[0].Title == "Pigeon's panel doesn't start" && contains(all[0].Text, "needs") && contains(all[0].Text, "0.3.0")
			})
			if n := len(p.Starts()); n != 0 {
				t.Errorf("it was started %d times", n)
			}

			t.Log("installed or updated: the first try opens it")
			test.mend(c, p)
			want(t, c.Pigeon("toggle"), 0)
			p.Wait("opened", 1)
			want(t, c.Pigeon("status"), 0)
		})
	}
}

func TestPanelFilesNotWritten(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	popups := testkit.StartPopups(t, c.BusAddr)
	// Something in the way that pigeon can't remove.
	stuck := filepath.Join(c.Paths.Runtime, "panel-stuck")
	if err := os.MkdirAll(filepath.Join(stuck, "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(stuck, 0o700) })
	c.Start()
	says := "couldn't write the panel's files"
	testkit.Eventually(t, "status says it", func() bool { return contains(c.Pigeon("status").Out, says) })
	testkit.Eventually(t, "a popup says it", func() bool {
		all, _ := popups.Screen()
		return len(all) == 1 && contains(all[0].Text, "write the panel")
	})
	want(t, c.Pigeon("toggle"), 1, says)

	if err := os.Chmod(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("opened", 1)
}

func TestPanelThatNeverConnects(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	c.Speed("20", "")
	p := c.FakePanel()
	p.Set("mode", "silent")
	c.Start()
	testkit.Eventually(t, "pigeon gives up", func() bool { return contains(c.Pigeon("status").Out, "failed 5 times") })
	for _, s := range p.Starts() {
		if alive(s.PID) {
			t.Errorf("process %d is still there", s.PID)
		}
	}
}

func TestPanelBuiltForAnotherQt(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	p := c.FakePanel()
	p.Set("qt", "6.12.1 (built against 6.11.2)")
	c.Start()
	testkit.Eventually(t, "status warns", func() bool {
		return contains(c.Pigeon("status").Out, "Quickshell was built for Qt 6.11.2 but runs with Qt 6.12.1")
	})
	want(t, c.Pigeon("status"), 0, "Qt 6.12.1")
}

func TestToggleWithoutPigeon(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	want(t, c.Pigeon("toggle"), 3, "Pigeon isn't running")
	want(t, c.Pigeon("toggle", "extra"), 2)
}
