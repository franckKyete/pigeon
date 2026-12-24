// SPDX-License-Identifier: GPL-3.0-only

// Package repo checks the repository itself.
package repo

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

const licence = "SPDX-License-Identifier: GPL-3.0-only"

func TestEverySourceFileHasItsLicenceLine(t *testing.T) {
	root, err := testkit.Root()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch d.Name() {
		case ".git", ".agents", ".claude": // the skills have a licence of their own
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil // .git is a file in a worktree
		}
		want := ""
		switch filepath.Ext(path) {
		case ".go":
			want = "// " + licence + "\n\n"
		case ".qml":
			want = "// " + licence + "\n"
		case ".yml", ".sh":
			want = "# " + licence + "\n"
		}
		if d.Name() == "Makefile" {
			want = "# " + licence + "\n"
		}
		if d.IsDir() || want == "" {
			return nil
		}
		checked++
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(b)
		if strings.HasPrefix(text, "#!") {
			_, text, _ = strings.Cut(text, "\n")
		}
		if !strings.HasPrefix(text, want) {
			t.Errorf("%s doesn't start with its licence line", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 10 {
		t.Errorf("only %d files were checked", checked)
	}
}

// The provider contract is in the spec and in the code. They must not drift
// apart.
func TestContractIsTheSameInTheSpec(t *testing.T) {
	root, err := testkit.Root()
	if err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile(filepath.Join(root, "docs/spec/contracts.md"))
	if err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(filepath.Join(root, "internal/provider/provider.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, contract, _ := strings.Cut(string(code), "\n\n")
	if !strings.Contains(string(spec), "```go\n"+contract+"```") {
		t.Error("internal/provider/provider.go and docs/spec/contracts.md differ")
	}
}
