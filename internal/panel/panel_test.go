// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
)

func TestVersions(t *testing.T) {
	for out, want := range map[string]Versions{
		"===== Version Information =====\nQuickshell: 0.3.0 (revision 59e, distributed by x)\nQt: 6.11.2 (built against 6.10.0)\n": {"0.3.0", "6.11.2", "6.10.0"},
		"Quickshell 0.3.1 (revision 59e, distributed by x)\n":                                                                      {Quickshell: "0.3.1"},
		"quickshell 0.2.1, revision abc, distributed by: nixpkgs":                                                                  {Quickshell: "0.2.1"},
		"error: unknown option": {},
	} {
		if got := parseVersions(out); got != want {
			t.Errorf("%q: %+v", out, got)
		}
	}
	for version, is := range map[string]bool{"": true, "0.2.9": true, "0.3.0": false, "0.3.1": false, "0.10.0": false, "1.0.0": false} {
		if older(version, Oldest) != is {
			t.Errorf("is %q older than %s: %v", version, Oldest, !is)
		}
	}
}

func TestEnvironment(t *testing.T) {
	env := environment([]string{"HOME=/h", "QS_CONFIG_NAME=mine", "QT_QPA_PLATFORM=xcb", "QS_DISABLE_FILE_WATCHER="}, Config{Socket: "/s", Version: "v"})
	for _, want := range []string{"HOME=/h", "QS_DISABLE_CRASH_HANDLER=1", "QS_DISABLE_FILE_WATCHER=1", "QT_QPA_PLATFORM=wayland", "PIGEON_SOCKET=/s", "PIGEON_VERSION=v"} {
		if !slices.Contains(env, want) {
			t.Errorf("%s is missing", want)
		}
	}
	for _, not := range []string{"QS_CONFIG_NAME=mine", "QT_QPA_PLATFORM=xcb", "QS_DISABLE_FILE_WATCHER="} {
		if slices.Contains(env, not) {
			t.Errorf("%s is still there", not)
		}
	}
}

// Five ends within a minute stop pigeon from starting it, until it is opened.
func TestGivingUp(t *testing.T) {
	p := New(true)
	p.Toggle(t.Context())
	for i := range tries {
		if again := p.ended(); again != (i < tries-1) {
			t.Fatalf("after %d ends it tries again: %v", i+1, again)
		}
	}
	trouble, _, told := p.Trouble()
	if open, _, _ := p.State(); open || trouble != Failing || told != 1 {
		t.Errorf("open %v, trouble %v, told %d times", open, trouble, told)
	}
	if open, trouble := p.Toggle(t.Context()); !open || trouble != Fine || len(p.again) != 1 {
		t.Errorf("open %v, trouble %v", open, trouble)
	}
}

// An answer about an earlier opening changes nothing.
func TestOldAnswers(t *testing.T) {
	p := New(true)
	p.Toggle(t.Context())
	_, first, _ := p.State()
	p.Toggle(t.Context())
	p.Toggle(t.Context())
	p.Shown(first)
	if p.OnScreen() {
		t.Error("an old answer counted")
	}
	p.Closed(first)
	if open, _, _ := p.State(); !open {
		t.Error("an old answer closed it")
	}
}

// An open panel that crashes comes back where it was. The second time within a
// minute it stays closed.
func TestCrashedWhileOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(true)
		at := protocol.Place{Folder: "Sent", Account: "1", Conversation: "c7"}
		p.Toggle(t.Context())
		_, serial, _ := p.State()
		p.At(serial, 2, at)
		p.At(serial, 1, protocol.Place{Conversation: "c1"})   // overtaken
		p.At(serial-1, 3, protocol.Place{Conversation: "c2"}) // an earlier opening
		back := func() {
			t.Helper()
			p.ended()
			open, again, where := p.State()
			if !open || again != serial || where == nil || *where != at || p.StayedClosed() {
				t.Errorf("after a crash: open %v, serial %d, at %+v", open, again, where)
			}
		}
		back()
		// The new process counts its places from the start.
		at.Conversation = "c8"
		p.At(serial, 1, at)

		time.Sleep(within + time.Second)
		back()
		time.Sleep(within)
		p.ended()
		open, again, where := p.State()
		if open || again == serial || where != nil || !p.StayedClosed() {
			t.Errorf("after a second crash: open %v, serial %d, at %+v", open, again, where)
		}

		t.Log("the next opening shows the list")
		p.Toggle(t.Context())
		if open, _, where := p.State(); !open || where != nil || p.StayedClosed() {
			t.Errorf("open %v, at %+v", open, where)
		}
	})
}

// A crash while closed doesn't count, and one that the user closed leaves no
// place behind.
func TestCrashedWhileClosed(t *testing.T) {
	p := New(true)
	p.ended()
	p.ended()
	if open, _, where := p.State(); open || where != nil || p.StayedClosed() {
		t.Errorf("open %v, at %+v", open, where)
	}
	p.Open(t.Context(), &protocol.Place{Conversation: "c3"})
	p.ended()
	if open, _, where := p.State(); !open || where == nil || where.Conversation != "c3" {
		t.Errorf("a popup's conversation: open %v, at %+v", open, where)
	}
}
