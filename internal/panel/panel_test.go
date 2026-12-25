// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"slices"
	"testing"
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
	if open, _ := p.State(); open || trouble != Failing || told != 1 {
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
	_, first := p.State()
	p.Toggle(t.Context())
	p.Toggle(t.Context())
	p.Shown(first)
	if p.OnScreen() {
		t.Error("an old answer counted")
	}
	p.Closed(first)
	if open, _ := p.State(); !open {
		t.Error("an old answer closed it")
	}
}
