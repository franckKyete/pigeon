// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestNames(t *testing.T) {
	long := strings.Repeat("a", 400)
	for _, c := range []struct{ said, mediaType, want string }{
		{"report.pdf", "", "report.pdf"},
		{"../../.ssh/authorized_keys", "", "_.._.ssh_authorized_keys"},
		{"/etc/passwd", "", "_etc_passwd"},
		{`..\..\boot.ini`, "", `_.._boot.ini`},
		{"..", "", "attachment"},
		{".bashrc", "", "bashrc"},
		{"invoice\u202efdp.exe", "", "invoicefdp.exe"},
		{"invoice.pdf\u2800\u2800  \t\u3000.exe", "", "invoice.pdf .exe"},
		{"run.exe. . ", "", "run.exe"},
		{"a\x00b\nc", "", "ab c"},
		{"bad\xff.txt", "", "bad_.txt"},
		{"", "application/PDF", "attachment.pdf"},
		{" . ", "application/x-thing", "attachment"},
		{long + ".exe", "", long[:196] + ".exe"},
		// A cut never leaves an ending that the name didn't have.
		{long[:196] + ".pdf." + strings.Repeat("x", 30), "", long[:196] + "_pdf"},
		{"a.pdf." + long, "", "a_pdf_" + long[:194]},
		{strings.Repeat("é", 300) + ".txt", "", strings.Repeat("é", 98) + ".txt"},
	} {
		if got := Name(c.said, c.mediaType); got != c.want {
			t.Errorf("Name(%q) = %q, want %q", c.said, got, c.want)
		}
	}
}

func zipWith(name string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create(name)
	io.WriteString(w, "made up")
	z.Close()
	return b.Bytes()
}

func bytesOf(s string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
}

func memoryStore(t *testing.T) *Store {
	t.Helper()
	dir, err := os.MkdirTemp("/dev/shm", "pigeon-files-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return NewStore(filepath.Join(dir, "pigeon"))
}

// all are the files below a folder.
func all(dir string) (found []string) {
	filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			found = append(found, e.Name())
		}
		return nil
	})
	return found
}

func TestPrograms(t *testing.T) {
	installer := "\xd0\xcf\x11\xe0 made up \x84\x10\x0c\x00\x00\x00\x00\x00\xc0\x00\x00\x00\x00\x00\x00\x46"
	for _, c := range []struct {
		name, content string
		opens         bool
	}{
		{"a.pdf", "%PDF-1.7 made up", true},
		{"a.PNG", "\x89PNG\r\n\x1a\n made up", true},
		{"a.txt", "Hello", true},
		{"a.docx", string(zipWith("word/document.xml")), true},
		{"a.odt", string(zipWith("META-INF/manifest.xml")), true},
		{"a.doc", "\xd0\xcf\x11\xe0 made up", true},
		{"a.sh", "echo", false},
		{"a.desktop", "x", false},
		{"a.exe", "x", false},
		{"a.AppImage", "x", false},
		{"a.jar", "x", false},
		{"a.html", "x", false},
		{"a.svg", "x", false},
		{"a.docm", "x", false},
		{"noending", "x", false},
		// The name says one thing and the content another.
		{"a.pdf", "\x7fELF", false},
		{"a.jpg", "MZ\x90\x00", false},
		{"a.txt", "#!/bin/sh\nrm -r ~\n", false},
		{"b.txt", "# a note\n\n[Desktop Entry]\nExec=x\n", false},
		{"a.png", "[Desktop Entry]\nExec=x\n", false},
		{"a.csv", "a,b\n<script>x()</script>", false},
		{"a.pdf", "\xef\xbb\xbf\n <!DOCTYPE html><p>", false},
		{"a.zip", string(zipWith("META-INF/MANIFEST.MF")), false},
		{"a.xls", installer, false},
		// Pages that hide from a look at the first bytes.
		{"x.pdf", "<?xml version=\"1.0\"?><svg xmlns=\"http://www.w3.org/2000/svg\"/>", false},
		{"t.pdf", "<title>made up</title>", false},
		{"p.pdf", "\n\n\n<p><script>x()</script>", false},
		{"f.pdf", "\f<html>", false},
		{"x.png", "<?xml version=\"1.0\"?>\n<html xmlns=\"http://www.w3.org/1999/xhtml\"/>", false},
		{"t.txt", "<title>made up</title>", false},
		{"p.txt", "\n\n\n<p><script>x()</script>", false},
		{"f.txt", "\f<html>", false},
		{"x.md", "<?xml version=\"1.0\"?><svg/>", false},
		{"s.csv", "a,b\n<svg:svg xmlns:svg=\"x\">", false},
		{"u.log", "\xff\xfe<\x00h\x00t\x00m\x00l\x00>\x00", false},
		{"b.txt", "From: a@x.example\nSubject: x\n\n<html>", false},
		{"s.eml", "Subject: x\n\n<html><script>x()</script>", false},
		// A binary ending has its own mark, or it isn't opened.
		{"w.pdf", "just words", false},
		{"w.jpg", "just words", false},
		{"w.zip", "just words", false},
		{"w.mp3", "\xff\xfe<\x00a\x00>\x00", false},
		{"w.mp4", "<!--ftyp--> made up", false},
		// What these say at their start is taken for mail, events and contacts,
		// also with a page inside.
		{"m.eml", "From: a@x.example\nSubject: x\n\n<html><body>Hi</body></html>", true},
		{"m.ics", "BEGIN:VCALENDAR\nX-ALT-DESC:<html></html>\n", true},
		{"m.vcf", "BEGIN:VCARD\nNOTE:<p>x</p>\n", true},
		{"a.txt", "Ada <ada@x.example> wrote: 1 < 2, see <https://x.example/>", true},
		{"a.jpg", "\xff\xd8\xff\xe0 made up", true},
		{"b.jpg", "\x89PNG\r\n\x1a\n a picture of another kind", true},
		{"a.gif", "GIF89a made up", true},
		{"a.webp", "RIFF\x00\x00\x00\x00WEBP", true},
		{"a.mp4", "\x00\x00\x00\x18ftypisom", true},
		{"a.mp3", "ID3\x04 made up", true},
		{"a.mkv", "\x1a\x45\xdf\xa3 made up", true},
		{"a.ogg", "OggS made up", true},
		{"a.gz", "\x1f\x8b made up", true},
		{"a.tar", strings.Repeat("a", 257) + "ustar", true},
		{"a.rtf", "{\\rtf1 made up}", true},
		{"b.doc", "{\\rtf1 made up}", true},
	} {
		s := memoryStore(t)
		path, err := s.Put("x", c.name, 0, bytesOf(c.content))
		if c.opens && (err != nil || len(all(s.folder)) != 1) {
			t.Errorf("%s %.12q isn't opened: %v", c.name, c.content, err)
		}
		if !c.opens && (!errors.Is(err, ErrProgram) || path != "" || len(all(s.folder)) != 0) {
			t.Errorf("%s %.12q: %q %v, left %v", c.name, c.content, path, err, all(s.folder))
		}
	}
}

func TestOpenedFiles(t *testing.T) {
	s := memoryStore(t)
	path, err := s.Put("x", "a.txt", 0, bytesOf("Hello"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, filepath.Dir(path), s.folder} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is open to others: %v %v", p, info.Mode(), err)
		}
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o400 {
		t.Errorf("the mode is %v", info.Mode())
	}
	NewStore(s.runtime)
	if left := all(s.folder); len(left) != 0 {
		t.Errorf("a new start keeps %v", left)
	}
}

// openedAs puts a file of four bytes and says whether it had to be written.
func openedAs(t *testing.T, s *Store, of string) (path string, written bool) {
	t.Helper()
	path, err := s.Put(of, of+".txt", 4, func(w io.Writer) error {
		written = true
		_, err := io.WriteString(w, "four")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return path, written
}

// Opened files share a small folder with every program of the user.
// The copies of an account that is removed go, also one that is being written.
func TestDroppedFiles(t *testing.T) {
	s := memoryStore(t)
	put := func(of string, fill func(io.Writer) error) (string, error) {
		return s.Put(of, "a.txt", 0, fill)
	}
	gone, err := put("1\x00m", bytesOf("Hello"))
	if err != nil {
		t.Fatal(err)
	}
	stays, err := put("11\x00m", bytesOf("Hello"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = put("1\x00n", func(w io.Writer) error {
		s.Drop("1\x00")
		_, err := io.WriteString(w, "Hello")
		return err
	})
	if !errors.Is(err, ErrDropped) {
		t.Error("written while its account was removed:", err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("its copy is still there")
	}
	if _, err := os.Stat(stays); err != nil || len(all(s.folder)) != 1 {
		t.Errorf("left %v: %v", all(s.folder), err)
	}
	// A later account may get the same number.
	if _, err := put("1\x00m", bytesOf("Hello")); err != nil {
		t.Error(err)
	}
}

func TestOpenedFilesDontPileUp(t *testing.T) {
	s := memoryStore(t)
	s.most = 10
	first, _ := openedAs(t, s, "a")
	openedAs(t, s, "b")
	if path, written := openedAs(t, s, "a"); written || path != first {
		t.Error("the same attachment was written again")
	}
	// There is room for two: the one opened longest ago goes.
	openedAs(t, s, "c")
	if left := all(s.folder); !slices.Equal(sorted(left), []string{"a.txt", "c.txt"}) {
		t.Errorf("left: %v", left)
	}
	// One that is larger than all the room is still opened, alone.
	s.most = 1
	openedAs(t, s, "d")
	if left := all(s.folder); !slices.Equal(left, []string{"d.txt"}) {
		t.Errorf("left: %v", left)
	}
	// One that something else removed is written again.
	path, _ := openedAs(t, s, "d")
	os.Remove(path)
	if _, written := openedAs(t, s, "d"); !written {
		t.Error("a removed copy counts as there")
	}
}

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}

var errCut = errors.New("cut off")

func half(w io.Writer) error {
	io.WriteString(w, "half of it")
	return errCut
}

// ways are the two ways of writing a file.
var ways = map[string]Saver{"without a name": {}, "with a temporary name": {named: true}}

// A write to /dev/full fails as on a full disk.
func TestFullDisk(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer full.Close()
	fill := func(io.Writer) error { _, err := full.WriteString("x"); return err }
	dir := t.TempDir()
	if _, err := (Saver{}).Save(dir, "a.txt", fill); !errors.Is(err, syscall.ENOSPC) || len(all(dir)) != 0 {
		t.Error(err, all(dir))
	}
}

func TestDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	want := filepath.Join(home, "Downloads")
	if got := Downloads(home); got != want {
		t.Error(got)
	}
	os.Mkdir(filepath.Join(home, ".config"), 0o700)
	for content, want := range map[string]string{
		"XDG_DOWNLOAD_DIR=\"$HOME/Téléchargements\"\n": filepath.Join(home, "Téléchargements"),
		"# x\nXDG_DOWNLOAD_DIR=\"/srv/down\"\n":        "/srv/down",
		"XDG_DOWNLOAD_DIR=\"$HOME/\"\n":                want,
		"XDG_DOWNLOAD_DIR=\"relative\"\n":              want,
	} {
		os.WriteFile(filepath.Join(home, ".config", "user-dirs.dirs"), []byte(content), 0o600)
		if got := Downloads(home); got != want {
			t.Errorf("%q gave %q, want %q", content, got, want)
		}
	}
}
