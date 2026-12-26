// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

const (
	id       = "wanted@mail.example"
	original = "Message-ID: <wanted@mail.example>\r\n\r\nthe whole email\r\n"
)

// setup is a hand-off in a folder of its own, with a pretend aerc that isn't
// running yet.
func setup(t *testing.T) (*Handoff, *testkit.Aerc, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "pigeon-") // socket paths have to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	h := New(filepath.Join(dir, "pigeon"))
	if err := os.Mkdir(h.runtime, 0o700); err != nil {
		t.Fatal(err)
	}
	h.memoryBacked = func(string) bool { return true }
	h.steps = time.Second
	h.answer = 500 * time.Millisecond
	// Only a stand-in that is found, never run by these tests.
	script(t, dir, "aerc", "exit 0")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	a := testkit.NewAerc(t, dir)
	a.Accounts = []string{"Work", "Other"}
	a.Mail = []testkit.AercEmail{
		{Account: "Work", Folder: "INBOX", ID: id}, {Account: "Work", Folder: "INBOX", ID: "newer@mail.example"}, {Account: "Work", Folder: "Lists", ID: "listed@mail.example"},
	}
	return h, a, dir
}

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func email() Email {
	return Email{MessageID: id, Account: "Work", Folder: "INBOX", Original: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(original)), nil
	}}
}

func open(t *testing.T, h *Handoff, e Email) Result {
	t.Helper()
	return h.Open(t.Context(), Settings{}, e)
}

func sent(a *testkit.Aerc, command string) int {
	n := 0
	for _, line := range a.Commands() {
		if strings.HasPrefix(line, command+" ") || line == command {
			n++
		}
	}
	return n
}

// noCopies says that nothing is left of copies and answers.
func noCopies(t *testing.T, h *Handoff) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(h.folder(), "*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func wantCopy(t *testing.T, h *Handoff, a *testkit.Aerc, got Result) {
	t.Helper()
	if got.Kind != Copy {
		t.Fatalf("%+v, sent %q", got, a.Commands())
	}
	copies := a.Copies()
	if len(copies) != 1 || copies[0].Text != original || copies[0].Account != "Work" || copies[0].Mode != 0o600 {
		t.Errorf("copies: %+v", copies)
	}
	if len(a.Opened()) != 0 {
		t.Errorf("opened %v", a.Opened())
	}
	noCopies(t, h)
}

func TestRealEmail(t *testing.T) {
	for name, change := range map[string]func(*testkit.Aerc, *Email){
		"in the open folder": func(*testkit.Aerc, *Email) {},
		"in another folder": func(_ *testkit.Aerc, e *Email) {
			e.Folder, e.MessageID = "Lists", "listed@mail.example"
		},
		"found after a while": func(a *testkit.Aerc, _ *Email) { a.Slow = 3 },
	} {
		t.Run(name, func(t *testing.T) {
			h, a, _ := setup(t)
			e := email()
			change(a, &e)
			a.Start()
			if got := open(t, h, e); got.Kind != Real {
				t.Fatalf("%+v, sent %q", got, a.Commands())
			}
			if got := a.Opened(); !slices.Equal(got, []string{e.MessageID}) {
				t.Errorf("opened %v", got)
			}
			// Opening the folder that is open would drop the user's search.
			want := 0
			if e.Folder != "INBOX" {
				want = 1
			}
			if n := sent(a, ":cf"); n != want {
				t.Errorf("opened a folder %d times: %q", n, a.Commands())
			}
			noCopies(t, h)
		})
	}
}

// Without a match, ":view" would open whatever is selected.
func wrongEmail(t *testing.T) (failed bool) {
	h, a, _ := setup(t)
	a.Mail = []testkit.AercEmail{{Account: "Work", Folder: "INBOX", ID: "another@mail.example"}}
	a.Start()
	got := open(t, h, email())
	return got.Kind != Copy || len(a.Opened()) != 0 || sent(a, ":view") != 0
}

// A sender chooses the Message-ID, and aerc runs templates in its commands.
var hostile = []string{
	`{{exec "touch" "pwned"}}@mail.example`, `x}}@mail.example`, `a b@mail.example`, `a"b@mail.example`,
	`a'b@mail.example`, "a`b@mail.example", `a\b@mail.example`, "a\tb@mail.example", "a\nb@mail.example",
	"a\u202eb@mail.example", "-x@mail.example",
}

func crafted(t *testing.T, id string) (failed bool) {
	h, a, _ := setup(t)
	a.Mail = []testkit.AercEmail{{Account: "Work", Folder: "INBOX", ID: id}}
	a.Start()
	e := email()
	e.MessageID = id
	got := open(t, h, e)
	ran := len(a.Ran()) > 0
	put := slices.ContainsFunc(a.Commands(), func(line string) bool { return strings.Contains(line, id) })
	return got.Kind != Copy || ran || put
}

func TestUnsafeFolder(t *testing.T) {
	for _, folder := range []string{`{{exec "x"}}`, "[Gmail]/All Mail", `a"b`, ""} {
		h, a, _ := setup(t)
		a.Start()
		e := email()
		e.Folder = folder
		wantCopy(t, h, a, open(t, h, e))
		if sent(a, ":cf") != 0 || len(a.Ran()) != 0 {
			t.Errorf("%q: %q", folder, a.Commands())
		}
	}
}

// A name that can't be a command goes to an aerc of its own, as an argument.
func TestUnsafeAccount(t *testing.T) {
	for _, name := range []string{"My Work", `{{exec "x"}}`, "2"} {
		h, a, dir := setup(t)
		h.delete = 200 * time.Millisecond
		a.Start()
		started := filepath.Join(dir, "started")
		e := email()
		e.Account = name
		terminal := script(t, dir, "terminal", `printf '%s\n' "$@" > `+started+`.new; cat "${7#:eml }" > `+dir+`/read; mv `+started+`.new `+started)
		if got := h.Open(t.Context(), Settings{Terminal: []string{terminal}}, e); got.Kind != Copy {
			t.Fatalf("%q: %+v", name, got)
		}
		var args []string
		testkit.Eventually(t, "the terminal ran", func() bool {
			b, err := os.ReadFile(started)
			args = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			return err == nil
		})
		if len(args) != 5 || !slices.Equal(args[:4], []string{"aerc", "-I", "-a", name}) || !strings.HasPrefix(args[4], ":eml ") {
			t.Errorf("%q: started with %q", name, args)
		}
		if len(a.Commands()) != 0 {
			t.Errorf("%q: the running aerc got %q", name, a.Commands())
		}
		testkit.Eventually(t, "the copy is deleted", func() bool {
			left, _ := filepath.Glob(filepath.Join(h.folder(), "*"))
			return len(left) == 0
		})
	}
}

func TestUnknownAccount(t *testing.T) {
	h, a, _ := setup(t)
	a.Accounts = []string{"Other"}
	a.Start()
	got := open(t, h, email())
	if got.Kind != NotOpened || !strings.Contains(got.Reason, `no account called "Work"`) {
		t.Errorf("%+v", got)
	}
	if len(a.Opened()) != 0 || len(a.Copies()) != 0 {
		t.Error("an email was opened all the same")
	}
}

func TestNoCopy(t *testing.T) {
	h, a, _ := setup(t)
	a.Mail = nil
	a.Start()
	e := email()
	e.Original = func(context.Context) (io.ReadCloser, error) {
		return nil, errors.New("the server can't be reached right now")
	}
	got := open(t, h, e)
	if got.Kind != NotOpened || !strings.HasSuffix(got.Reason, "no copy could be made. The server can't be reached right now") {
		t.Errorf("%+v", got)
	}
	// A folder that is on a disk gets no copy.
	h.memoryBacked = func(string) bool { return false }
	got = open(t, h, email())
	if got.Kind != NotOpened || !strings.Contains(got.Reason, "isn't kept in memory") || len(a.Copies()) != 0 {
		t.Errorf("%+v %+v", got, a.Copies())
	}
}

func TestMemoryBacked(t *testing.T) {
	if !memoryBacked("/dev/shm") {
		t.Error("/dev/shm counts as a disk")
	}
	if memoryBacked("/proc") {
		t.Error("/proc counts as memory")
	}
}

func TestFrozenAerc(t *testing.T) {
	h, a, _ := setup(t)
	a.Frozen = true
	a.Start()
	before := time.Now()
	got := open(t, h, email())
	if got.Kind != NotOpened || got.Reason != "aerc doesn't answer" {
		t.Errorf("%+v", got)
	}
	if took := time.Since(before); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}

// Only one email is handed over at a time, or their commands would mix.
func TestOneAtATime(t *testing.T) {
	h, a, _ := setup(t)
	a.Start()
	h.busy <- struct{}{}
	if got := open(t, h, email()); got.Kind != NotOpened || len(a.Commands()) != 0 {
		t.Errorf("%+v %q", got, a.Commands())
	}
}

func TestStartsAerc(t *testing.T) {
	h, a, dir := setup(t)
	started := filepath.Join(dir, "started")
	terminal := script(t, dir, "foot", `printf '%s\n' "$@" > `+started+`.new; mv `+started+`.new `+started)
	done := make(chan Result, 1)
	go func() { done <- h.Open(context.Background(), Settings{Terminal: []string{terminal, "-e"}}, email()) }()
	testkit.Eventually(t, "the terminal ran", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	a.Start()
	if got := <-done; got.Kind != Real {
		t.Fatalf("%+v %q", got, a.Commands())
	}
	b, _ := os.ReadFile(started)
	// Its own window name stands before "-e".
	if string(b) != "--app-id=pigeon-aerc\n-e\naerc\n" {
		t.Errorf("started with %q", b)
	}
}

// With "disable-ipc" a started aerc has no socket, so it can only get a copy.
func TestAercWithoutSocket(t *testing.T) {
	h, _, dir := setup(t)
	h.start = 200 * time.Millisecond
	log := filepath.Join(dir, "started")
	terminal := script(t, dir, "terminal", `echo "$*" >> `+log)
	settings := Settings{Terminal: []string{terminal}}
	starts := func(n int) []string {
		var lines []string
		testkit.Eventually(t, "the terminal ran", func() bool {
			b, _ := os.ReadFile(log)
			lines = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			return len(lines) >= n
		})
		return lines
	}
	if got := h.Open(t.Context(), settings, email()); got.Kind != Copy {
		t.Fatalf("%+v", got)
	}
	if lines := starts(2); lines[0] != "aerc" || !strings.HasPrefix(lines[1], "aerc -I -a Work :eml ") {
		t.Errorf("started %q", lines)
	}
	// The next time it starts only the one with the copy.
	if got := h.Open(t.Context(), settings, email()); got.Kind != Copy {
		t.Fatalf("%+v", got)
	}
	if lines := starts(3); len(lines) != 3 || !strings.HasPrefix(lines[2], "aerc -I -a Work :eml ") {
		t.Errorf("started %q", lines)
	}
}

// A terminal that fails opened nothing. It says nothing about aerc's socket, so
// the real email is tried again the next time.
func TestTerminalFails(t *testing.T) {
	h, a, dir := setup(t)
	failing := Settings{Terminal: []string{script(t, dir, "broken", "exit 1")}}
	for name, account := range map[string]string{"aerc": "Work", "aerc with the copy": "My Work"} {
		e := email()
		e.Account = account
		got := h.Open(t.Context(), failing, e)
		if got.Kind != NotOpened || !strings.Contains(got.Reason, "broken ended with an error") {
			t.Errorf("%s: %+v", name, got)
		}
		noCopies(t, h)
	}
	if h.silent.Load() {
		t.Error("aerc counts as one without a socket")
	}
	// The same for one that only fails to start the copy.
	h.silent.Store(true)
	if got := h.Open(t.Context(), failing, email()); got.Kind != NotOpened {
		t.Errorf("%+v", got)
	}
	noCopies(t, h)
	h.silent.Store(false)

	started := filepath.Join(dir, "started")
	done := make(chan Result, 1)
	go func() {
		done <- h.Open(context.Background(), Settings{Terminal: []string{script(t, dir, "working", "touch "+started)}}, email())
	}()
	testkit.Eventually(t, "the terminal ran", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	a.Start()
	if got := <-done; got.Kind != Real {
		t.Errorf("%+v", got)
	}
}

// The name of an account's tab can also be that of an open email, of any account.
func TestAnotherAccountsTab(t *testing.T) {
	h, a, _ := setup(t)
	a.Tabs = map[string]string{"Work": "Other"}
	a.Start()
	got := open(t, h, email())
	if got.Kind != NotOpened || !strings.Contains(got.Reason, "which account is selected") {
		t.Errorf("%+v, sent %q", got, a.Commands())
	}
	if len(a.Copies()) != 0 || len(a.Opened()) != 0 {
		t.Errorf("another account got %+v %v", a.Copies(), a.Opened())
	}
	noCopies(t, h)
}

func TestNoTerminal(t *testing.T) {
	h, _, dir := setup(t)
	t.Setenv("PATH", dir) // without xdg-terminal-exec
	got := open(t, h, email())
	if got.Kind != NotOpened || !strings.Contains(got.Reason, `Set "terminal"`) {
		t.Errorf("%+v", got)
	}
}

func TestCommand(t *testing.T) {
	h, _, dir := setup(t)
	h.delete = time.Second
	out := filepath.Join(dir, "out")
	program := script(t, dir, "mail", `printf '%s\n' "$@" > `+out+`.new; cat "$2" > `+dir+`/read; mv `+out+`.new `+out)
	settings := Settings{Command: []string{program, "mid:{message-id}", "{file}", "{account}/{folder}", "a b;$(x)"}}
	e := email()
	e.Account = "a b"
	if got := h.Open(t.Context(), settings, e); got.Kind != NotOpened {
		t.Errorf("an unsafe name went through: %+v", got)
	}
	e.Account = "{folder}" // a value is never read as a placeholder
	if got := h.Open(t.Context(), settings, e); got.Kind != Unknown {
		t.Fatalf("%+v", got)
	}
	var args []string
	testkit.Eventually(t, "the command ran", func() bool {
		b, err := os.ReadFile(out)
		args = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		return err == nil
	})
	if len(args) != 4 || args[0] != "mid:"+id || args[2] != "{folder}/INBOX" || args[3] != "a b;$(x)" {
		t.Errorf("ran with %q", args)
	}
	if read, _ := os.ReadFile(filepath.Join(dir, "read")); string(read) != original {
		t.Errorf("the file held %q", read)
	}
	testkit.Eventually(t, "the copy is deleted", func() bool {
		_, err := os.Stat(args[1])
		return os.IsNotExist(err)
	})
}

func TestCommandNotStarted(t *testing.T) {
	h, _, dir := setup(t)
	ran := filepath.Join(dir, "ran")
	program := script(t, dir, "mail", "touch "+ran)
	for what, change := range map[string]func(*Email){
		"no ID":     func(e *Email) { e.MessageID = "" },
		"unsafe ID": func(e *Email) { e.MessageID = `{{x}}` },
		"an option": func(e *Email) { e.MessageID = "--help" },
		"no folder": func(e *Email) { e.Folder = "" },
		"no copy": func(e *Email) {
			e.Original = func(context.Context) (io.ReadCloser, error) { return nil, errors.New("offline") }
		},
	} {
		e := email()
		change(&e)
		got := h.Open(t.Context(), Settings{Command: []string{program, "{message-id}", "{folder}", "{file}"}}, e)
		if got.Kind != NotOpened || got.Reason == "" {
			t.Errorf("%s: %+v", what, got)
		}
		noCopies(t, h)
	}
	// What the command doesn't ask for may be missing, and no copy is made.
	e := email()
	e.MessageID = ""
	e.Original = func(context.Context) (io.ReadCloser, error) {
		t.Error("a copy was made for nothing")
		return nil, errors.New("no")
	}
	if got := h.Open(t.Context(), Settings{Command: []string{program, "{account}"}}, e); got.Kind != Unknown {
		t.Errorf("%+v", got)
	}
	testkit.Eventually(t, "the command ran", func() bool {
		_, err := os.Stat(ran)
		return err == nil
	})
}

func TestLeftovers(t *testing.T) {
	h, _, _ := setup(t)
	dir, err := h.private()
	if err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(dir, "1.eml")
	if err := os.WriteFile(left, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	New(h.runtime)
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("a copy of an earlier run is still there: %v", err)
	}
}
