// SPDX-License-Identifier: GPL-3.0-only

package pictures

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore(filepath.Join(t.TempDir(), "pigeon"))
	s.memory = func(string) bool { return true }
	return s
}

func there(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Pictures stay as long as some conversation with their message is open.
func TestStoreRemovesPictures(t *testing.T) {
	s := newStore(t)
	if _, err := s.Of(1); !errors.Is(err, ErrClosed) {
		t.Fatal("nobody looks:", err)
	}
	one, two := s.View(), s.View()
	one.Show([]int64{1, 2})
	two.Show([]int64{1})
	save := func(message int64) (*Held, Picture) {
		h, err := s.Of(message)
		if err != nil {
			t.Fatal(err)
		}
		p, err := h.Save(1, asPNG(20, 20))
		if err != nil {
			t.Fatal(err)
		}
		return h, p
	}
	first, a := save(1)
	second, b := save(2)
	info, err := os.Stat(a.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	if p, ok := first.Saved(1); !ok || p != a {
		t.Error("not remembered")
	}
	ctx, done := second.While(t.Context())
	defer done()
	one.Show([]int64{1}) // the second message is gone
	if there(b.Path) || !there(a.Path) {
		t.Error("after a message is gone", there(a.Path), there(b.Path))
	}
	<-ctx.Done() // loading it stops
	if _, err := second.Save(2, asPNG(20, 20)); !errors.Is(err, ErrClosed) {
		t.Error("saved after closing:", err)
	}
	one.Close()
	if !there(a.Path) {
		t.Error("another view still shows it")
	}
	two.Close()
	if there(a.Path) {
		t.Error("left behind")
	}
	if left, _ := filepath.Glob(filepath.Join(s.folder, "*")); len(left) > 0 {
		t.Error(left)
	}
}

// Nothing is written to a disk, and nothing of an earlier run stays.
func TestStoreInMemoryOnly(t *testing.T) {
	s := newStore(t)
	s.memory = func(string) bool { return false }
	s.View().Show([]int64{1})
	h, _ := s.Of(1)
	if _, err := h.Save(1, asPNG(20, 20)); !errors.Is(err, errNotMemory) {
		t.Error(err)
	}
	left := filepath.Join(s.folder, "old", "a.png")
	os.MkdirAll(filepath.Dir(left), 0o700)
	os.WriteFile(left, nil, 0o600)
	NewStore(s.runtime)
	if there(left) {
		t.Error("an earlier run's picture is still there")
	}
}

// A picture that waited for others to be decoded isn't decoded for nobody.
func TestSaveAfterClosingDecodesNothing(t *testing.T) {
	s := newStore(t)
	view := s.View()
	view.Show([]int64{1})
	held, err := s.Of(1)
	if err != nil {
		t.Fatal(err)
	}
	s.decoding.Lock()
	saved := make(chan error)
	go func() {
		// Decoding this would say that it isn't a picture.
		_, err := held.Save(1, []byte("junk"))
		saved <- err
	}()
	view.Close()
	s.decoding.Unlock()
	if err := <-saved; !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}
