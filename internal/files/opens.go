// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/franckKyete/pigeon/internal/weak"
)

// opened are the endings of files that the usual program only shows or plays,
// each with what the content has to look like. Every other file can only be
// saved: what a desktop starts for an ending that isn't known here may run it.
var opened = map[string]func(start []byte) bool{}

func init() {
	// Some desktops go by the content, so a binary ending needs a mark of its own
	// family. Within one, such as pictures, the name may be wrong.
	for endings, mark := range map[string]func([]byte) bool{
		"pdf":                                startsWith("%PDF-"),
		"png jpg jpeg gif webp bmp tif tiff": picture,
		"heic avif mp3 m4a ogg oga opus wav flac aac mp4 m4v mkv webm mov avi": media,
		"zip odt ods odp odg epub": startsWith("PK\x03\x04", "PK\x05\x06"),
		// With a password, the newer Office files look like the older ones.
		"docx xlsx pptx":  startsWith("PK\x03\x04", ole),
		"doc xls ppt rtf": startsWith(ole, `{\rtf`),
		"7z":              startsWith("7z\xbc\xaf\x27\x1c"),
		"rar":             startsWith("Rar!\x1a\x07"),
		"gz tgz":          startsWith("\x1f\x8b"),
		"bz2":             startsWith("BZh"),
		"xz":              startsWith("\xfd7zXZ\x00"),
		"zst":             startsWith("\x28\xb5\x2f\xfd"),
		"tar": func(s []byte) bool {
			return at(s, 257, "ustar") && !markup.Match(s[:257])
		},
		"txt text log md csv tsv": noMarkup,
		// A desktop knows these by their first line, whatever follows.
		"eml": textStarting("Return-Path:", "Received:", "From:", "Date:", "Delivered-To:"),
		"ics": textStarting("BEGIN:VCALENDAR"),
		"vcf": textStarting("BEGIN:VCARD"),
	} {
		for _, e := range strings.Fields(endings) {
			opened["."+e] = mark
		}
	}
}

const ole = "\xd0\xcf\x11\xe0"

// markup is anything that looks like a tag, a comment or a prolog. A browser
// that is given a page runs its scripts.
var markup = regexp.MustCompile(`(?i)<(!|\?|/?[a-z][a-z0-9:._-]*(\s|/?>|$))`)

// noMarkup also sees through text of two bytes a letter.
func noMarkup(s []byte) bool { return !markup.Match(bytes.ReplaceAll(s, []byte{0}, nil)) }

func textStarting(marks ...string) func([]byte) bool {
	known := startsWith(marks...)
	return func(s []byte) bool { return known(bytes.TrimPrefix(s, []byte("\xef\xbb\xbf"))) || noMarkup(s) }
}

func at(s []byte, offset int, mark string) bool {
	return len(s) >= offset && bytes.HasPrefix(s[offset:], []byte(mark))
}

func startsWith(marks ...string) func([]byte) bool {
	return func(s []byte) bool {
		return slices.ContainsFunc(marks, func(m string) bool { return at(s, 0, m) })
	}
}

var picture = startsWith("\x89PNG\r\n\x1a\n", "\xff\xd8\xff", "GIF87a", "GIF89a", "BM", "II*\x00", "MM\x00*", "RIFF")

func media(s []byte) bool {
	// MP4 and its relatives start with the size of a box, and then its name.
	for _, box := range []string{"ftyp", "moov", "mdat", "wide", "free", "skip"} {
		if at(s, 0, "\x00") && at(s, 4, box) {
			return true
		}
	}
	// MP3 and AAC without a tag start with a frame. The mark of a text of two
	// bytes a letter looks much like one, so the usual frames are listed.
	return startsWith("ID3", "OggS", "RIFF", "fLaC", "ADIF", "\x1a\x45\xdf\xa3",
		"\xff\xfb", "\xff\xfa", "\xff\xf3", "\xff\xf2", "\xff\xf1", "\xff\xf9")(s)
}

// Opens says whether a file of this name may be opened. Its content is looked at
// once it is there.
func Opens(name string) bool {
	return weak.Without(weak.NoPrograms) || opened[strings.ToLower(filepath.Ext(name))] != nil
}

// head is further than a desktop looks to tell what a file is.
const head = 64 << 10

// harmless says whether the content is nothing that a desktop would run, whatever
// its name says.
func harmless(path string) (bool, error) {
	if weak.Without(weak.NoPrograms) {
		return true, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	start := make([]byte, head)
	n, err := io.ReadFull(f, start)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	start = start[:n]
	// Programs of Linux, Windows and Java, scripts and Windows shortcuts.
	if startsWith("\x7fELF", "MZ", "#!", "\xca\xfe\xba\xbe", "L\x00\x00\x00\x01\x14\x02\x00")(start) {
		return false, nil
	}
	// Files that start or install a program.
	if bytes.Contains(start, []byte("[Desktop Entry]")) || bytes.Contains(start, []byte("[Flatpak Ref]")) {
		return false, nil
	}
	mark := opened[strings.ToLower(filepath.Ext(path))]
	// Nothing to read is nothing to run.
	if mark == nil || n > 0 && !mark(start) {
		return false, nil
	}
	switch {
	case bytes.HasPrefix(start, []byte("PK")):
		return !javaProgram(path), nil
	case bytes.HasPrefix(start, []byte(ole)):
		// A Windows installer looks like an old Office file. Its class says.
		rest, err := io.ReadAll(f)
		if err != nil {
			return false, err
		}
		installer := []byte("\x84\x10\x0c\x00\x00\x00\x00\x00\xc0\x00\x00\x00\x00\x00\x00\x46")
		return !bytes.Contains(append(start, rest...), installer), nil
	}
	return true, nil
}

// javaProgram says whether a ZIP file is a Java program.
func javaProgram(path string) bool {
	z, err := zip.OpenReader(path)
	if err != nil {
		return false // no program can be started from a broken one
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.EqualFold(f.Name, "META-INF/MANIFEST.MF") {
			return true
		}
	}
	return false
}
