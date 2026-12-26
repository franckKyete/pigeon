// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/franckKyete/pigeon/internal/weak"
)

// opened are the endings of files that the usual program only shows or plays.
// Every other file can only be saved: what a desktop starts for an ending that
// isn't known here may run it.
var opened = endingSet("pdf txt text log md csv tsv rtf " +
	"doc docx xls xlsx ppt pptx odt ods odp odg epub " +
	"png jpg jpeg gif webp bmp tif tiff heic avif " +
	"mp3 m4a ogg oga opus wav flac aac mp4 m4v mkv webm mov avi " +
	"zip 7z rar tar gz tgz bz2 xz zst " +
	"eml ics vcf")

// plain are those without a mark of their own, which a desktop may take for
// something else by what is anywhere near their start.
var plain = endingSet("txt text log md csv tsv")

func endingSet(all string) map[string]bool {
	set := map[string]bool{}
	for _, e := range strings.Fields(all) {
		set["."+e] = true
	}
	return set
}

// Opens says whether a file of this name may be opened. Its content is looked at
// once it is there.
func Opens(name string) bool {
	return weak.Without(weak.NoPrograms) || opened[strings.ToLower(filepath.Ext(name))]
}

// head is as far as a desktop looks to tell what a file is.
const head = 4096

// harmless says whether the content is nothing that a desktop would run, whatever
// its name says. Some go by the content and not by the name.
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
	for _, mark := range []string{"\x7fELF", "MZ", "#!", "\xca\xfe\xba\xbe", "L\x00\x00\x00\x01\x14\x02\x00"} {
		if bytes.HasPrefix(start, []byte(mark)) {
			return false, nil
		}
	}
	// Files that start or install a program.
	if bytes.Contains(start, []byte("[Desktop Entry]")) || bytes.Contains(start, []byte("[Flatpak Ref]")) {
		return false, nil
	}
	// A page would run its scripts in the browser.
	lower := bytes.ToLower(start)
	text := bytes.TrimLeft(bytes.TrimPrefix(lower, []byte("\xef\xbb\xbf")), " \t\r\n")
	for _, mark := range []string{"<!doctype html", "<html", "<head", "<body", "<script", "<svg", "<!--"} {
		if bytes.HasPrefix(text, []byte(mark)) || plain[strings.ToLower(filepath.Ext(path))] && bytes.Contains(lower, []byte(mark)) {
			return false, nil
		}
	}
	switch {
	case bytes.HasPrefix(start, []byte("PK")):
		return !javaProgram(path), nil
	case bytes.HasPrefix(start, []byte("\xd0\xcf\x11\xe0")):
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
