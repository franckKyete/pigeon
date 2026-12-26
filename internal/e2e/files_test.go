// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"bytes"
	"encoding/base64"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// attached is one part of an email that is a file.
func attached(name, mediaType string, content []byte) string {
	encoded := base64.StdEncoding.EncodeToString(content)
	var lines strings.Builder
	for len(encoded) > 76 {
		lines.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	return "--part\r\nContent-Type: " + mediaType + "\r\nContent-Disposition: attachment; filename=\"" + name + "\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + lines.String() + encoded + "\r\n"
}

// manyPieces is a made-up PDF that is fetched in several pieces.
func manyPieces() []byte {
	content := make([]byte, 13<<20) // more than 16 MB as it is sent
	rand.NewChaCha8([32]byte{7}).Read(content)
	copy(content, "%PDF-1.7\n")
	return content
}

func withFiles(big []byte) testkit.Mail {
	return testkit.Mail{
		Subject: subject("files"),
		Header:  "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=part\r\n",
		Body: "--part\r\nContent-Type: text/plain\r\n\r\nSee the files.\r\n" +
			attached("report.pdf", "application/pdf", big) +
			attached("../../.config/notes.txt", "text/plain", []byte("made-up notes\n")) +
			attached("run.sh", "text/plain", []byte("echo\n")) +
			attached("photo.pdf", "application/pdf", []byte("\x7fELF made up")) +
			"--part--",
	}
}

// names are the files in a folder.
func names(dir string) (all []string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}

// Attachments are opened and saved for the panel: by the real daemon, over the
// real socket, from a real mail server, through which faults are made.
func TestAttachments(t *testing.T) {
	c := testkit.NewComputer(t)
	c.RuntimeInMemory()
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	faults := testkit.StartFaults(t, cert, dovecot.Plain)
	m := mailServers{&testkit.Dovecot{TLS: faults.Address}, testkit.StartSendingServer(t, &cert), cert}
	box := dovecot.Mailbox(t, "files")

	downloads := filepath.Join(c.Dir, "down")
	config := filepath.Dir(c.Paths.Config)
	os.MkdirAll(config, 0o700)
	os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte("XDG_DOWNLOAD_DIR=\""+downloads+"\"\n"), 0o600)
	os.Mkdir(downloads, 0o700)
	os.WriteFile(filepath.Join(downloads, "report.pdf"), []byte("mine"), 0o600)

	opened := filepath.Join(c.Dir, "opened")
	programs := filepath.Join(c.Dir, "programs")
	writeProgram(t, programs, "xdg-open", `printf '%s\n' "$1" >> `+opened)
	p := c.FakePanel()
	p.Set("mode", "files")
	// After the fake panel, so that this folder comes first.
	c.Setenv("PATH", programs+":"+os.Getenv("PATH"))
	p.Install(programs)

	big := manyPieces()
	id := box.Put("INBOX", withFiles(big))
	before := box.State("INBOX")
	d := c.Start()
	ready(t, c)
	m.add(t, c, "files")
	firstSync(t, c)
	want(t, c.Pigeon("toggle"), 0)
	p.Wait("files ", 1)

	for _, listed := range []string{
		`{"file":1,"name":"report.pdf"`, `"name":"_.._.config_notes.txt"`, `"name":"run.sh","size"`,
	} {
		if !slices.ContainsFunc(p.Notes(), func(l string) bool { return strings.Contains(l, listed) }) {
			t.Errorf("%s isn't listed in %q", listed, p.Notes())
		}
	}
	if opened := strings.Count(strings.Join(p.Notes(), "\n"), `"opens":true`); opened != 3 {
		t.Errorf("%d files can be opened by their names, want 3", opened)
	}

	// No file is fetched before it is asked for.
	if said := faults.Said(); strings.Contains(said, "BODY.PEEK[2]") {
		t.Error("a file was fetched by itself")
	}

	// do asks and waits for the answer.
	answers := func() (all []string) {
		for _, line := range p.Notes() {
			if strings.HasPrefix(line, "done ") || strings.HasPrefix(line, "failed ") {
				all = append(all, line)
			}
		}
		return all
	}
	answered := 0
	answer := func() string {
		t.Helper()
		answered++
		testkit.Eventually(t, "answer "+strconv.Itoa(answered), func() bool { return len(answers()) >= answered })
		return answers()[answered-1]
	}
	do := func(what, wanted string) {
		t.Helper()
		p.Set("do", what)
		if got := answer(); !strings.HasPrefix(got, wanted) {
			t.Errorf("%s: %q, want %q", what, got, wanted)
		}
	}
	same := func(path string, content []byte) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, content) {
			t.Errorf("%s has %d bytes, want %d: %v", filepath.Base(path), len(got), len(content), err)
		}
	}

	// Saving never replaces.
	do("save 1", `done save 1 name="report (2).pdf"`)
	do("save 1", `done save 1 name="report (3).pdf"`)
	do("save 2", `done save 2 name="_.._.config_notes.txt"`)
	same(filepath.Join(downloads, "report.pdf"), []byte("mine"))
	same(filepath.Join(downloads, "report (2).pdf"), big)
	same(filepath.Join(downloads, "_.._.config_notes.txt"), []byte("made-up notes\n"))
	saved := names(downloads)

	// Opened from memory, and what would run isn't.
	do("open 1", `done open 1 name="" cancelled=false`)
	b, _ := os.ReadFile(opened)
	path := strings.TrimSuffix(string(b), "\n")
	if !strings.HasPrefix(path, filepath.Join(c.Paths.Runtime, "files")+"/") || filepath.Base(path) != "report.pdf" {
		t.Fatalf("the program got %q", path)
	}
	same(path, big)
	do("open 3", "failed open 3: Pigeon doesn't open this kind of file")
	do("open 4", "failed open 4: Pigeon doesn't open this kind of file")
	do("open 9", "failed open 9: This file is gone")
	if after, _ := os.ReadFile(opened); !bytes.Equal(after, b) {
		t.Errorf("the program got %q", after)
	}
	if left, _ := filepath.Glob(filepath.Join(c.Paths.Runtime, "files", "*", "*")); len(left) != 1 {
		t.Errorf("opened files: %q", left)
	}

	// held stops the next download before its second piece.
	held := func(then func()) (release func()) {
		reached, free := make(chan struct{}), make(chan struct{})
		faults.Before("<524288.524288>", func() {
			close(reached)
			<-free
		})
		p.Set("do", "save 1")
		select {
		case <-reached:
		case <-time.After(20 * time.Second):
			said := faults.Said()
			t.Fatalf("no second piece: %q; %q", said[max(0, len(said)-1500):], p.Notes()[max(0, len(p.Notes())-3):])
		}
		then()
		return func() { close(free) }
	}
	// unchanged says that a download that failed left nothing.
	unchanged := func() {
		t.Helper()
		if now := names(downloads); !slices.Equal(now, saved) {
			t.Errorf("the downloads folder has %q, want %q", now, saved)
		}
	}

	// New mail isn't held up, the progress shows, and it can be cancelled.
	release := held(func() {
		p.Wait(`files [{"file":1,"name":"report.pdf","size":`, 2)
		testkit.Eventually(t, "the progress is told", func() bool {
			return slices.ContainsFunc(p.Notes(), func(l string) bool { return strings.Contains(l, `"fetching":true,"percent":`) })
		})
		box.Put("INBOX", testkit.Mail{Subject: subject("meanwhile")})
		testkit.Eventually(t, "new mail is listed", func() bool { return contains(c.Pigeon("list").Out, subject("meanwhile")) })
		p.Set("do", "cancel 1")
		if got := answer(); got != `done save 1 name="" cancelled=true` {
			t.Errorf("cancelled: %q", got)
		}
		unchanged()
	})
	release()

	release = held(func() {
		faults.Refuse()
		faults.Cut()
	})
	release()
	if got := answer(); !strings.HasPrefix(got, "failed save 1: The server can't be reached") {
		t.Errorf("lost connection: %q", got)
	}
	unchanged()
	faults.Heal()
	// Once the account is connected again, it works again.
	testkit.Eventually(t, "a file is saved again", func() bool {
		p.Set("do", "save 2")
		got := answer()
		return strings.HasPrefix(got, `done save 2 name="_.._.config_notes (2).txt"`)
	})
	saved = names(downloads)

	release = held(func() { box.Delete("INBOX", id) })
	release()
	if got := answer(); got != "failed save 1: This file is no longer on the server" {
		t.Errorf("gone: %q", got)
	}
	unchanged()

	log := d.Log()
	for _, never := range []string{"report.pdf", "report (", "notes", "run.sh", downloads} {
		if strings.Contains(log, never) {
			t.Errorf("the log has %q", never)
		}
	}
	delete(before, id)
	for id, read := range before {
		if box.State("INBOX")[id] != read {
			t.Error("the mailbox changed")
		}
	}
	// Removing the account removes what was opened of its mail.
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	want(t, c.Pigeon("account", "remove", testkit.Marker("files"), "--yes"), 0)
	if _, err := os.Stat(path); err == nil {
		t.Error("the opened file of the removed account is still there")
	}
	// Opened files are gone once pigeon is.
	m.add(t, c, "files")
	firstSync(t, c)
	path = filepath.Join(c.Paths.Runtime, "files", "left")
	os.MkdirAll(filepath.Dir(path), 0o700)
	os.WriteFile(path, nil, 0o400)
	d.Stop()
	if _, err := os.Stat(path); err == nil {
		t.Error("the opened file is still there")
	}
}

// Leaving the conversation cancels an open, as nothing should pop up later, and
// never a save, which only the user's own cancel stops.
func TestAttachmentLeft(t *testing.T) {
	for _, verb := range []string{"save", "open"} {
		t.Run(verb, func(t *testing.T) {
			c := testkit.NewComputer(t)
			c.RuntimeInMemory()
			authority := testkit.NewAuthority(t)
			c.Setenv("SSL_CERT_FILE", authority.File)
			cert := authority.Issue()
			dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
			faults := testkit.StartFaults(t, cert, dovecot.Plain)
			m := mailServers{&testkit.Dovecot{TLS: faults.Address}, testkit.StartSendingServer(t, &cert), cert}
			box := dovecot.Mailbox(t, "left")
			p := c.FakePanel()
			p.Set("mode", "files")
			programs := filepath.Join(c.Dir, "programs")
			p.Install(programs)
			c.Setenv("PATH", programs+":"+os.Getenv("PATH"))
			writeProgram(t, programs, "xdg-open", "true")
			box.Put("INBOX", withFiles(manyPieces()))
			c.Start()
			ready(t, c)
			m.add(t, c, "left")
			firstSync(t, c)
			want(t, c.Pigeon("toggle"), 0)
			p.Wait("files ", 1)

			reached, free := make(chan struct{}), make(chan struct{})
			release := sync.OnceFunc(func() { close(free) })
			defer release()
			faults.Before("<524288.524288>", func() {
				close(reached)
				<-free
			})
			p.Set("do", verb+" 1")
			<-reached
			p.Set("do", "leave")
			if verb == "open" {
				p.Wait(`done open 1 name="" cancelled=true`, 1)
				return
			}
			// The daemon has ended the watch long before this, and the save goes on.
			time.Sleep(time.Second)
			if n := p.Count("done save"); n != 0 {
				t.Error("leaving cancelled the save:", p.Notes()[len(p.Notes())-1])
			}
			release()
			p.Wait(`done save 1 name="report.pdf" cancelled=false`, 1)
		})
	}
}
