// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

// save writes the file in place, as some editors do.
func save(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

// uses waits until the last settings that pigeond took over have this text. The
// log only tells the size, so the texts of a test differ in length.
func uses(t *testing.T, d *testkit.Daemon, text string) {
	t.Helper()
	testkit.Eventually(t, fmt.Sprintf("pigeon uses %q", text), func() bool {
		last := ""
		for line := range strings.Lines(d.Log()) {
			if strings.Contains(line, "settings") && strings.Contains(line, "bytes=") {
				last = line
			}
		}
		return strings.HasSuffix(last, fmt.Sprintf("bytes=%d\n", len(text)))
	})
}

func says(t *testing.T, c *testkit.Computer, text string) {
	t.Helper()
	testkit.Eventually(t, "status says "+text, func() bool { return contains(c.Pigeon("status").Out, text) })
}

func TestConfigWithoutDaemon(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	file := c.Paths.Preferences()
	want(t, c.Pigeon("config", "check"), 0, "There is no "+file)
	if _, err := os.Stat(c.Paths.Config); err == nil {
		t.Error("config check created the folder")
	}

	example := c.Pigeon("config", "example")
	want(t, example, 0, "[storage]\n", `max_age = "90d"`, "[quiet_hours]\n", `sunday = ""`)
	os.Mkdir(c.Paths.Config, 0o700)
	save(t, file, example.Out)
	want(t, c.Pigeon("config", "check"), 0, file+" has no mistakes")

	save(t, file, "[storage]\nmax_age = \"1d\"\n[undo]\n")
	r := c.Pigeon("config", "check")
	want(t, r, 1, `line 2: "storage.max_age" must be between 7d and 3650d`, `line 3: pigeon has no setting "undo"`)
	if r.Out != "" {
		t.Errorf("mistakes went to the normal output: %s", r.Out)
	}
	for _, args := range [][]string{{"config"}, {"config", "nonsense"}, {"config", "check", "extra"}} {
		want(t, c.Pigeon(args...), 2)
	}
	// Such as over ssh, where no session exists.
	c.Setenv("XDG_RUNTIME_DIR", "")
	want(t, c.Pigeon("config", "check"), 1, "line 2")
}

func TestPreferencesReload(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	file := c.Paths.Preferences()
	d := c.Start()
	ready(t, c)
	uses(t, d, "")
	if _, err := os.Stat(c.Paths.Config); err == nil {
		t.Error("pigeon created the folder")
	}

	os.Mkdir(c.Paths.Config, 0o700)
	text := "# the folder is new\n"
	save(t, file, text)
	uses(t, d, text)

	text = "[storage]\nmax_age = \"30d\"\n"
	save(t, file, text)
	uses(t, d, text)

	// As vim does it: the old file is moved away, and a new one takes its place.
	text = "[quiet_hours]\nmonday = \"22:00-07:00\"\n"
	os.Rename(file, file+"~")
	save(t, file, text)
	os.Remove(file + "~")
	uses(t, d, text)
	// Others write beside it and move that over the old one.
	text = "[quiet_hours]\nmonday = \"22:00-07:00\" # later\n"
	save(t, file+".new", text)
	os.Rename(file+".new", file)
	uses(t, d, text)

	os.Remove(file)
	uses(t, d, "")
	want(t, c.Pigeon("status"), 0)
}

func TestPreferencesBehindALink(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	// Not below the made-up computer, whose files are searched for the marker.
	dotfiles := t.TempDir()
	first, second := filepath.Join(dotfiles, "first.toml"), filepath.Join(dotfiles, "second", "pigeon.toml")
	text := "# first\n"
	save(t, first, text)
	os.Mkdir(c.Paths.Config, 0o700)
	if err := os.Symlink(first, c.Paths.Preferences()); err != nil {
		t.Fatal(err)
	}
	d := c.Start()
	ready(t, c)
	uses(t, d, text)

	text += "# edited\n"
	save(t, first, text)
	uses(t, d, text)

	text += "# another file\n"
	os.Mkdir(filepath.Dir(second), 0o700)
	save(t, second, text)
	os.Remove(c.Paths.Preferences())
	if err := os.Symlink(second, c.Paths.Preferences()); err != nil {
		t.Fatal(err)
	}
	uses(t, d, text)
	text += "# edited again\n"
	save(t, second, text)
	uses(t, d, text)

	// Names from the file are shown on the screen, but never logged. The test
	// kit searches the log at the end.
	word := testkit.Marker("name")
	save(t, second, word+" = 1\n")
	says(t, c, `Settings not loaded: line 1: pigeon has no setting "`+word+`"`)
	uses(t, d, text)
	save(t, second, "\n"+word)
	says(t, c, "Settings not loaded: line 2: this isn't valid TOML")
}

func TestBrokenPreferences(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	file := c.Paths.Preferences()
	os.Mkdir(c.Paths.Config, 0o700)
	good := "[storage]\nmax_age = \"30d\"\n"
	save(t, file, good)
	d := c.Start()
	ready(t, c)
	uses(t, d, good)

	broken := "[storage]\nmax_age = \"30d\"\n\n[quiet_hours]\nmonday = \"late\"\ntuesday = 5\n"
	save(t, file, broken)
	says(t, c, `Settings not loaded: line 5: "quiet_hours.monday" must be`)
	want(t, c.Pigeon("status"), 0, "and 1 more, see pigeon config check")
	want(t, c.Pigeon("status", "--json"), 0, `"kind": "settings"`, `"needs_you": false`)
	uses(t, d, good)

	// After a restart, the last good settings come from the encrypted data.
	d.Stop()
	c.Keyring.SetLocked(true)
	d = c.Start()
	says(t, c, "Unlock your keyring")
	want(t, c.Pigeon("status"), 4, "Settings not loaded: line 5")
	if contains(d.Log(), "settings loaded") || contains(d.Log(), "last good settings") {
		t.Errorf("settings were loaded from somewhere:\n%s", d.Log())
	}
	c.Keyring.SetLocked(false)
	uses(t, d, good)
	want(t, c.Pigeon("status"), 0, "Settings not loaded: line 5")

	fixed := broken[:strings.Index(broken, "monday")]
	save(t, file, fixed)
	uses(t, d, fixed)
	if r := c.Pigeon("status"); contains(r.Out, "Settings not loaded") {
		t.Errorf("the problem stays:\n%s", r.Out)
	}
}

// The file and its folder belong to the user, whatever is in them.
func TestPreferencesAreNeverWritten(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"[storage]\nmax_age = \"30d\"\n", "broken"} {
		c := testkit.NewComputer(t)
		file := c.Paths.Preferences()
		os.Mkdir(c.Paths.Config, 0o755)
		save(t, file, text)
		look := func() string {
			folder, err := os.Stat(c.Paths.Config)
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			content, _ := os.ReadFile(file)
			inside, _ := os.ReadDir(c.Paths.Config)
			// Ctim moves with every change, also when someone sets Mtim back.
			sys := info.Sys().(*syscall.Stat_t)
			return fmt.Sprintf("%v %v\n%v %v %v %v\n%s\n%v", folder.Mode(), folder.ModTime(), info.Mode(), info.ModTime(), sys.Ino, sys.Ctim, content, inside)
		}
		before := look()
		for range 2 {
			d := c.Start()
			ready(t, c)
			c.Pigeon("config", "check")
			c.Pigeon("config", "example")
			d.Stop()
		}
		if after := look(); after != before {
			t.Errorf("something changed, from\n%s\nto\n%s", before, after)
		}
	}
}
