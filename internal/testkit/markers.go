// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// stem is part of every marker word. It is no real word, so finding it proves
// that made-up mail got where it must not be.
const stem = "quetzalmark"

// Marker makes a made-up address, name, subject or text recognisable. Every
// made-up piece of mail in a test contains one.
func Marker(name string) string { return stem + name }

// HasMarker says whether a marker word is in b, whatever its case.
func HasMarker(b []byte) bool { return bytes.Contains(bytes.ToLower(b), []byte(stem)) }

// NoMarkersIn fails the test if a file below dir contains a marker word, or has
// one in its name.
func NoMarkersIn(t testing.TB, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if HasMarker([]byte(d.Name())) {
			t.Errorf("a marker word is in the file name %s", path)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if HasMarker(b) {
			t.Errorf("a marker word is readable in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Errorf("searching for marker words: %v", err)
	}
}
