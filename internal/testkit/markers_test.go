// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"os"
	"path/filepath"
	"testing"
)

// recorder notes that a check failed, instead of failing the test.
type recorder struct {
	testing.TB
	failed bool
}

func (r *recorder) Helper()               {}
func (r *recorder) Errorf(string, ...any) { r.failed = true }

func TestMarkersAreFound(t *testing.T) {
	for name, file := range map[string]struct{ name, text string }{
		"in a text":   {"mail", "Hello " + Marker("name") + "\n"},
		"in capitals": {"mail", "QUETZALMARKNAME"},
		"in a name":   {Marker("subject") + ".txt", ""},
		"nowhere":     {"mail", "Hello"},
	} {
		dir := filepath.Join(t.TempDir(), "deeper")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file.name), []byte(file.text), 0o600); err != nil {
			t.Fatal(err)
		}
		r := &recorder{TB: t}
		NoMarkersIn(r, filepath.Dir(dir))
		if want := name != "nowhere"; r.failed != want {
			t.Errorf("%s: found %v, want %v", name, r.failed, want)
		}
	}
}
