// SPDX-License-Identifier: GPL-3.0-only

package dumps

import (
	"os"
	"path/filepath"
	"testing"
)

// The test program stands in for pigeond.
func TestMain(m *testing.M) {
	Launch()
	os.Exit(m.Run())
}

func TestStart(t *testing.T) {
	old := before
	defer func() { before = old }()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := write("good", "#!/bin/sh\nexit 0\n")
	bad := write("without-a-first-line", "exit 0\n")
	// With dumps to give back, a pigeond starts in between, and without, not.
	for _, before = range []uint64{0, 1 << 20} {
		cmd, err := Start(good, nil, nil)
		if err != nil {
			t.Fatalf("%d: %v", before, err)
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("%d: %v", before, err)
		}
		if _, err := Start(bad, nil, nil); err == nil {
			t.Errorf("%d: a program that can't be run counts as started", before)
		}
	}
}
