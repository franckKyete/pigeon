// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	at := func(name string) string { return filepath.Join(t.TempDir(), name) }

	path := at("none/config.toml")
	if f := Load(path); f.Found || len(f.Mistakes) > 0 || f.Prefs != Default() {
		t.Errorf("no file gives %+v", f)
	}
	path = at("good")
	write(t, path, "storage.max_age = \"8d\"")
	if f := Load(path); !f.Found || len(f.Mistakes) > 0 || f.Prefs.MaxAge != 8*24*time.Hour {
		t.Errorf("a good file gives %+v", f)
	}

	for want, make := range map[string]func(path string){
		"leads nowhere": func(p string) { link(t, "nothing", p) },
		"symbolic link": func(p string) { link(t, p, p) }, // in a circle
		"a folder":      func(p string) { os.Mkdir(p, 0o700) },
		"or a device":   func(p string) { syscall.Mkfifo(p, 0o600) },
		"64 KB":         func(p string) { write(t, p, strings.Repeat("#", maxSize+1)) },
	} {
		path := at("config.toml")
		make(path)
		f := Load(path)
		if !f.Found || len(f.Mistakes) != 1 || !strings.Contains(f.Mistakes[0].String(), want) || f.Prefs != Default() {
			t.Errorf("%s: got %+v", want, f)
		} else if strings.Contains(f.Mistakes[0].Text, path) {
			t.Errorf("the path is repeated: %s", f.Mistakes[0])
		}
	}
}

func TestFolders(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	in := func(name string) string { return filepath.Join(dir, name) }
	write(t, in("plain/config.toml"), "")
	write(t, in("dotfiles/pigeon/config.toml"), "")
	link(t, "../dotfiles/pigeon/config.toml", in("file/config.toml"))
	link(t, "dotfiles/pigeon", in("folder"))
	link(t, in("file/config.toml"), in("twice/config.toml"))
	link(t, "config.toml", in("circle/config.toml"))
	link(t, "../gone/config.toml", in("broken/config.toml"))
	for path, want := range map[string][]string{
		"plain/config.toml":   {"plain"},
		"missing/config.toml": {""},
		"file/config.toml":    {"file", "dotfiles/pigeon"},
		"folder/config.toml":  {"", "dotfiles/pigeon"},
		"twice/config.toml":   {"twice", "file", "dotfiles/pigeon"},
		"circle/config.toml":  {"circle"},
		"broken/config.toml":  {"broken", ""},
	} {
		for i := range want {
			want[i] = in(want[i])
		}
		if got := folders(in(path)); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}

// The system may report nothing, such as on a network folder.
func TestLooksAnyway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		looks := 0
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			keepLooking(ctx, nil, "", nil, func() { looks++ })
		}()
		time.Sleep(3*lookAnyway + 3*settle + 1)
		stop()
		<-ended
		if looks != 4 {
			t.Errorf("looked %d times", looks)
		}
	})
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config", "pigeon", "config.toml")
	looks := make(chan string, 1000)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		Watch(ctx, path, func() { looks <- Load(path).Text })
	}()
	t.Cleanup(func() { stop(); <-ended })
	seen := func(want string) {
		t.Helper()
		for {
			select {
			case got := <-looks:
				if got == want {
					return
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("%q was not noticed", want)
			}
		}
	}
	seen("")
	write(t, path, "# created")
	seen("# created")
	write(t, path, "# in place")
	seen("# in place")
	write(t, path+"~", "# replaced")
	os.Rename(path+"~", path)
	seen("# replaced")
	os.RemoveAll(filepath.Join(dir, "config"))
	seen("")
	write(t, filepath.Join(dir, "a", "f"), "# first target")
	link(t, filepath.Join(dir, "a"), filepath.Join(dir, "current"))
	link(t, "../../current/f", path)
	seen("# first target")
	write(t, filepath.Join(dir, "a", "f"), "# edited target")
	seen("# edited target")
	// Another link on the way.
	write(t, filepath.Join(dir, "b", "f"), "# second target")
	link(t, "b", filepath.Join(dir, "next"))
	os.Rename(filepath.Join(dir, "next"), filepath.Join(dir, "current"))
	seen("# second target")
	write(t, filepath.Join(dir, "b", "f"), "# second edited")
	seen("# second edited")
}
