// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// realAerc is an installed aerc with one account on a Dovecot of its own.
type realAerc struct {
	h    *Handoff
	box  *testkit.Mailbox
	env  []string
	args string // where the pretend terminal notes what it was started with
	term string
}

// newRealAerc sets one up. The other tests run against the pretend aerc, which
// only does what is believed about the real one.
func newRealAerc(t *testing.T) *realAerc {
	t.Helper()
	testkit.Full(t)
	program, err := exec.LookPath("aerc")
	if err != nil {
		t.Skip("aerc isn't installed")
	}
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{NoTLS: true})
	box := dovecot.Mailbox(t, "aerc")
	box.Create("Lists")

	dir, err := os.MkdirTemp("", "pigeon-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	config := filepath.Join(dir, "config", "aerc")
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("[Work]\nsource = imap+insecure://%s:%s@%s\nfrom = %s\n",
		url.QueryEscape(box.Address), testkit.Password, dovecot.Plain, box.Address)
	for name, text := range map[string]string{"accounts.conf": account, "aerc.conf": "", "binds.conf": ""} {
		if err := os.WriteFile(filepath.Join(config, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := New(filepath.Join(dir, "pigeon"))
	if err := os.Mkdir(h.runtime, 0o700); err != nil {
		t.Fatal(err)
	}
	h.memoryBacked = func(string) bool { return true }
	r := &realAerc{h: h, box: box, args: filepath.Join(dir, "started")}
	r.env = []string{
		"PATH=" + filepath.Dir(program) + ":/usr/bin:/bin", "HOME=" + dir, "LANG=C.UTF-8", "TERM=xterm-256color",
		"XDG_RUNTIME_DIR=" + dir, "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "XDG_DATA_HOME=" + filepath.Join(dir, "data"),
	}
	r.term = script(t, dir, "terminal", `printf '%s\n' "$@" > `+r.args+`.new; mv `+r.args+`.new `+r.args)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	return r
}

// open hands the email over. If pigeon starts aerc, it is run in a pretend
// terminal.
func (r *realAerc) open(t *testing.T, e Email) Result {
	t.Helper()
	done := make(chan Result, 1)
	go func() { done <- r.h.Open(context.Background(), Settings{Terminal: []string{r.term}}, e) }()
	for {
		select {
		case got := <-done:
			return got
		case <-time.After(20 * time.Millisecond):
		}
		if b, err := os.ReadFile(r.args); err == nil {
			os.Remove(r.args)
			testkit.InTerminal(t, r.env, strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")...)
		}
	}
}

// read are the Message-IDs of a folder that are marked as read.
func (r *realAerc) read(folder string) (all []string) {
	for id, read := range r.box.State(folder) {
		if read {
			all = append(all, id)
		}
	}
	return all
}

func TestRealAerc(t *testing.T) {
	r := newRealAerc(t)
	// Characters that mean something to a shell or to aerc's own lexer, but that
	// aren't refused.
	odd := "a#b$c&d|e~f*g{h}%i=j?k^l!m+n@mail.example"
	wanted := r.box.Put("INBOX", testkit.Mail{Subject: "wanted"})
	r.box.Put("INBOX", testkit.Mail{Subject: "newer"})
	listed := r.box.Put("Lists", testkit.Mail{Subject: "listed"})
	r.box.Put("Lists", testkit.Mail{Subject: "odd", ID: odd})
	r.box.Put("Lists", testkit.Mail{Subject: "newest of the list"})

	mail := func(id, folder string) Email {
		return Email{MessageID: id, Account: "Work", Folder: folder, Original: func(context.Context) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("Message-ID: <" + id + ">\r\nSubject: a copy\r\n\r\nhello\r\n")), nil
		}}
	}
	opened := func(what string, got Result, want Kind, folder string, ids ...string) {
		t.Helper()
		if got.Kind != want {
			t.Fatalf("%s: %+v", what, got)
		}
		// aerc marks it a moment after it has opened it.
		testkit.Eventually(t, what+": the right emails are read", func() bool {
			return len(r.read(folder)) == len(ids)
		})
		for _, id := range ids {
			if !r.box.State(folder)[id] {
				t.Errorf("%s: %s isn't read: %v", what, id, r.read(folder))
			}
		}
	}

	// aerc isn't running: pigeon starts it.
	opened("first", r.open(t, mail(wanted, "INBOX")), Real, "INBOX", wanted)
	// It is running, with the email's tab open, and another folder is needed.
	opened("another folder", r.open(t, mail(listed, "Lists")), Real, "Lists", listed)
	opened("odd characters", r.open(t, mail(odd, "Lists")), Real, "Lists", listed, odd)
	// Not there: nothing may be opened or marked, and aerc gets the copy.
	r.h.steps = 2 * time.Second
	opened("missing", r.open(t, mail("missing@mail.example", "Lists")), Copy, "Lists", listed, odd)
	// An ID that aerc reports differently when it is put into a command.
	r.box.Create("Fake")
	r.box.Put("Fake", testkit.Mail{ID: `tar""get@mail.example`})
	opened("lookalike", r.open(t, mail("target@mail.example", "Fake")), Copy, "Fake")
	opened("unsafe", r.open(t, mail(`{{exec "false"}}@mail.example`, "INBOX")), Copy, "INBOX", wanted)

	e := mail(wanted, "INBOX")
	e.Account = "Nobody"
	if got := r.open(t, e); got.Kind != NotOpened || !strings.Contains(got.Reason, "no account") {
		t.Errorf("unknown account: %+v", got)
	}
}
