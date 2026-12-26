// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package files

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/weak"
)

// without runs f with the protection in place, and then with it switched off.
// f says whether all was well, which it must only be in the first run.
func without(t *testing.T, p weak.Protection, f func(*testing.T) bool) {
	t.Helper()
	if !f(t) {
		t.Errorf("not true: %s", p)
	}
	weak.Switch(p)
	defer weak.Switch("")
	if f(t) {
		t.Errorf("still true with %q switched off, so the test can't fail", p)
	}
}

func TestNamesWithout(t *testing.T) {
	without(t, weak.PlainNames, func(*testing.T) bool { return !strings.Contains(Name("../x", ""), "/") })
}

func TestProgramsWithout(t *testing.T) {
	without(t, weak.NoPrograms, func(t *testing.T) bool {
		_, byName := memoryStore(t).Put("x", "a.sh", 0, bytesOf("echo"))
		_, byContent := memoryStore(t).Put("x", "a.pdf", 0, bytesOf("#!/bin/sh"))
		return byName != nil && byContent != nil
	})
}

func TestOpenedFilesWithout(t *testing.T) {
	without(t, weak.OnlyInMemory, func(t *testing.T) bool {
		disk := memoryStore(t)
		disk.memory = func(string) bool { return false }
		_, err := disk.Put("x", "a.txt", 0, bytesOf("Hello"))
		return errors.Is(err, ErrNotMemory) && len(all(disk.folder)) == 0
	})
}

func TestSavingNeverReplaces(t *testing.T) {
	for way, saver := range ways {
		t.Run(way, func(t *testing.T) {
			without(t, weak.KeepOthers, func(t *testing.T) bool {
				dir := filepath.Join(t.TempDir(), "Downloads")
				var names []string
				for _, content := range []string{"one", "two", "three"} {
					name, err := saver.Save(dir, "a.tar.gz", bytesOf(content))
					if err != nil {
						t.Fatal(err)
					}
					names = append(names, name)
				}
				first, _ := os.ReadFile(filepath.Join(dir, "a.tar.gz"))
				return slices.Equal(names, []string{"a.tar.gz", "a (2).tar.gz", "a (3).tar.gz"}) &&
					string(first) == "one" && len(all(dir)) == 3
			})
		})
	}
	// A link that leads nowhere is something too.
	dir := t.TempDir()
	os.Symlink(filepath.Join(dir, "elsewhere"), filepath.Join(dir, "a.txt"))
	if name, err := (Saver{}).Save(dir, "a.txt", bytesOf("x")); err != nil || name != "a (2).txt" {
		t.Error(name, err)
	}
}

func TestSavingLeavesNoHalfFile(t *testing.T) {
	for way, saver := range ways {
		t.Run(way, func(t *testing.T) {
			without(t, weak.OnlyWhole, func(t *testing.T) bool {
				dir := t.TempDir()
				_, err := saver.Save(dir, "a.txt", half)
				return errors.Is(err, errCut) && len(all(dir)) == 0
			})
		})
	}
	without(t, weak.OnlyWhole, func(t *testing.T) bool {
		s := memoryStore(t)
		_, err := s.Put("x", "a.txt", 0, half)
		return errors.Is(err, errCut) && len(all(s.folder)) == 0
	})
}
