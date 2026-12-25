// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// Build compiles pigeond and pigeon as test builds and returns their folder.
// It happens once for each test program.
func Build(t testing.TB) string {
	t.Helper()
	built.Store(true)
	dir, err := programs()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

var built atomic.Bool

var programs = sync.OnceValues(func() (string, error) { return BuildWith("") })

// BuildWith compiles both programs with a made-up version, or the usual one if
// it is empty. The caller of a special build may delete the folder.
func BuildWith(version string) (string, error) {
	dir, err := os.MkdirTemp("", "pigeon-programs-")
	if err != nil {
		return "", err
	}
	args := []string{"build", "-tags", "pigeontest", "-buildvcs=false", "-o", dir}
	if version != "" {
		args = append(args, "-ldflags", "-X github.com/franckKyete/pigeon/internal/version.stamped="+version)
	}
	root, err := Root()
	if err != nil {
		return "", err
	}
	cmd := exec.Command("go", append(args, "./cmd/...")...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("building pigeon: %v\n%s", err, out)
	}
	return dir, nil
}

// BuildCommit compiles the programs of an earlier commit, as test builds, and
// returns their folder, which the test deletes at its end. It needs the history
// of the repository.
func BuildCommit(t testing.TB, commit string) string {
	t.Helper()
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	source, programs := t.TempDir(), t.TempDir()
	run := func(dir, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("building commit %s: %s: %v\n%s", commit, name, err, out)
		}
	}
	archive := filepath.Join(source, "source.tar")
	run(root, "git", "-c", "safe.directory="+root, "archive", "-o", archive, commit)
	run(source, "tar", "-xf", archive)
	run(source, "go", "build", "-tags", "pigeontest", "-buildvcs=false", "-o", programs, "./cmd/...")
	return programs
}

// Clean removes what Build made. TestMain calls it at the end.
func Clean() {
	if built.Load() {
		dir, _ := programs()
		os.RemoveAll(dir)
	}
}

// Root is the top folder of the repository.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above the test")
		}
		dir = parent
	}
}
