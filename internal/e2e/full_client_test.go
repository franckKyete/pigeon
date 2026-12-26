// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// fullClientTest is pigeon with one account, a pretend panel and a pretend aerc
// that knows the account.
type fullClientTest struct {
	c       *testkit.Computer
	box     *testkit.Mailbox
	panel   *testkit.FakePanel
	aerc    *testkit.Aerc
	daemon  *testkit.Daemon
	runtime string
	handed  int
	// server is between pigeon and the mail server.
	server *testkit.Faults
}

func newFullClientTest(t *testing.T, settings string) *fullClientTest {
	t.Helper()
	c := testkit.NewComputer(t)
	// A copy of an email is only made in memory.
	c.RuntimeInMemory()
	m := servers(t, c)
	server := testkit.StartFaults(t, m.cert, m.dovecot.Plain)
	m.dovecot.TLS = server.Address
	box := m.dovecot.Mailbox(t, "full")
	box.Create("Sent")
	p := c.FakePanel()
	programs := filepath.Join(c.Dir, "programs")
	writeProgram(t, programs, "aerc", "exit 0") // only has to be found
	c.Setenv("PATH", programs+":"+filepath.Join(c.Dir, "none")+":"+os.Getenv("PATH"))
	p.Install(programs)
	if settings != "" {
		os.Mkdir(c.Paths.Config, 0o700)
		save(t, c.Paths.Preferences(), strings.ReplaceAll(settings, "DIR", c.Dir))
	}
	f := &fullClientTest{c: c, box: box, panel: p, runtime: filepath.Dir(c.Paths.Runtime), server: server}
	f.aerc = testkit.NewAerc(t, f.runtime)
	f.aerc.Accounts = []string{testkit.Marker("full")}
	f.daemon = c.Start()
	ready(t, c)
	m.add(t, c, "full")
	firstSync(t, c)
	started(t, p, 1)
	return f
}

func writeProgram(t *testing.T, folder, name, body string) string {
	t.Helper()
	path := filepath.Join(folder, name)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// mail puts an email into the inbox and waits until it is listed.
func (f *fullClientTest) mail(t *testing.T, name, id string) string {
	t.Helper()
	id = f.box.Put("INBOX", testkit.Mail{ID: id, Subject: subject(name), Body: "the whole " + testkit.Marker(name)})
	testkit.Eventually(t, "the mail is listed", func() bool {
		rows := listInbox(t, f.c)
		return len(rows) > 0 && rows[0].Subject == subject(name)
	})
	return id
}

// hand presses "x", and returns what the panel was told.
func (f *fullClientTest) hand(t *testing.T) string {
	t.Helper()
	f.panel.HandOver()
	f.handed++
	f.panel.Wait("handed ", f.handed)
	var all []string
	for _, line := range f.panel.Notes() {
		if rest, ok := strings.CutPrefix(line, "handed "); ok {
			all = append(all, strings.TrimSpace(rest))
		}
	}
	return all[len(all)-1]
}

func (f *fullClientTest) leftovers(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(f.c.Paths.Runtime, "handoff", "*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestFullClient(t *testing.T) {
	t.Parallel()
	f := newFullClientTest(t, "")
	id := f.mail(t, "real", testkit.Marker("real")+"@mail.example")
	// aerc lists the email, and another one that it has selected.
	f.aerc.Mail = []testkit.AercEmail{
		{Account: testkit.Marker("full"), Folder: "INBOX", ID: id},
		{Account: testkit.Marker("full"), Folder: "INBOX", ID: "other@mail.example"},
	}
	f.aerc.Start()
	before := f.box.State("INBOX")
	if got := f.hand(t); got != "real" {
		t.Fatalf("%s: %q", got, f.aerc.Commands())
	}
	if got := f.aerc.Opened(); !slices.Equal(got, []string{id}) {
		t.Errorf("opened %v", got)
	}

	// An ID with a template in it goes as a copy, and is never put into a command.
	evil := testkit.Marker("evil") + `{{exec."x"}}@mail.example`
	f.mail(t, "evil", evil)
	sent := len(f.aerc.Commands())
	if got := f.hand(t); got != "copy" {
		t.Fatalf("%s: %q", got, f.aerc.Commands())
	}
	copies := f.aerc.Copies()
	if len(copies) != 1 || !strings.Contains(copies[0].Text, "the whole "+testkit.Marker("evil")) || !strings.Contains(copies[0].Text, "Subject: "+subject("evil")) {
		t.Errorf("the copy: %+v", copies)
	}
	for _, line := range f.aerc.Commands()[sent:] {
		if strings.Contains(line, "Message-ID") || strings.Contains(line, "{{exec") {
			t.Errorf("sent %q", line)
		}
	}
	if len(f.aerc.Ran()) != 0 || len(f.aerc.Opened()) != 1 {
		t.Errorf("ran %v, opened %v", f.aerc.Ran(), f.aerc.Opened())
	}
	f.leftovers(t)
	// Pigeon changes nothing in the mailbox, also by fetching the whole email.
	after := f.box.State("INBOX")
	for id, read := range after {
		if read {
			t.Errorf("%s is marked as read", id)
		}
	}
	if len(after) != len(before)+1 {
		t.Errorf("the mailbox went from %v to %v", before, after)
	}
	if log := f.daemon.Log(); !strings.Contains(log, "an email was handed to the full client") {
		t.Error("the log says nothing about it")
	}
}

// aerc isn't running, so pigeon starts it in the terminal, and gives it back the
// crash dumps that pigeon switches off for itself.
func TestFullClientStartsAerc(t *testing.T) {
	var core unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err != nil || core.Max == 0 {
		t.Fatalf("crash dumps can't be switched on for this test: %+v %v", core, err)
	}
	raised := core
	raised.Cur = core.Max
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &raised); err != nil {
		t.Fatal(err)
	}
	f := newFullClientTest(t, "[full_client]\nterminal = [\"DIR/terminal\"]\n")
	started := filepath.Join(f.c.Dir, "started")
	writeProgram(t, f.c.Dir, "terminal", `{ echo "$*"; grep "core file" /proc/self/limits; } > `+started+`.new; mv `+started+`.new `+started)
	id := f.mail(t, "start", testkit.Marker("start")+"@mail.example")
	f.aerc.Mail = []testkit.AercEmail{{Account: testkit.Marker("full"), Folder: "INBOX", ID: id}}
	go func() {
		for range 1000 {
			if _, err := os.Stat(started); err == nil {
				f.aerc.Start()
				return
			}
			testkit.Pause()
		}
	}()
	if got := f.hand(t); got != "real" {
		t.Fatalf("%s: %q", got, f.aerc.Commands())
	}
	b, err := os.ReadFile(started)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	if lines[0] != "aerc" {
		t.Errorf("the terminal got %q", lines[0])
	}
	want := "unlimited"
	if raised.Cur != unix.RLIM_INFINITY {
		want = strconv.FormatUint(raised.Cur, 10)
	}
	if fields := strings.Fields(lines[1]); len(fields) < 5 || fields[4] != want {
		t.Errorf("the terminal can't leave crash dumps: %q, want %s", lines[1], want)
	}
}

// A command of the user's own, with the account's name in that program.
func TestFullClientCommand(t *testing.T) {
	t.Parallel()
	f := newFullClientTest(t, "[full_client]\ncommand = [\"DIR/mail\", \"{message-id}\", \"{account}\", \"{folder}\", \"{file}\"]\n")
	out := filepath.Join(f.c.Dir, "out")
	writeProgram(t, f.c.Dir, "mail", `printf '%s\n' "$1" "$2" "$3" > `+out+`.new; mv `+out+`.new `+out)
	id := f.mail(t, "command", testkit.Marker("command")+"@mail.example")
	want(t, f.c.Pigeon("account", "set", testkit.Marker("full"), "client_name=Personal"), 0, "Changed")
	if got := f.hand(t); got != "unknown" {
		t.Fatal(got)
	}
	var said []byte
	testkit.Eventually(t, "the command ran", func() bool {
		var err error
		said, err = os.ReadFile(out)
		return err == nil
	})
	if string(said) != id+"\nPersonal\nINBOX\n" {
		t.Errorf("ran with %q", said)
	}
	os.Remove(out) // it holds marker words
	if state := f.box.State("INBOX"); !maps.Equal(state, map[string]bool{id: false}) {
		t.Errorf("the mailbox changed: %v", state)
	}

	// The copy is gone once pigeon stops.
	if code := f.daemon.Stop(); code != 0 {
		t.Errorf("pigeond ended with %d", code)
	}
	f.leftovers(t)

	// A mistake in the settings is named with its line.
	save(t, f.c.Paths.Preferences(), "[full_client]\ncommand = [\"mail\", \"{subject}\"]\n")
	want(t, f.c.Pigeon("config", "check"), 1, "line 2:", "{subject}")
}

// Without the server there is no copy, and pigeon says why.
func TestFullClientOffline(t *testing.T) {
	t.Parallel()
	f := newFullClientTest(t, "")
	f.mail(t, "offline", testkit.Marker("offline")+"@mail.example")
	f.aerc.Start() // which doesn't list the email
	f.server.Refuse()
	f.server.Cut()
	got := f.hand(t)
	if !strings.HasPrefix(got, "not_opened ") || !strings.HasSuffix(got, "no copy could be made. The server can't be reached right now") {
		t.Errorf("%q", got)
	}
	if len(f.aerc.Opened()) != 0 || len(f.aerc.Copies()) != 0 {
		t.Error("something was opened all the same")
	}
	f.leftovers(t)
}
