// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

const (
	// The folder for new, old and differing pictures. CI uploads it.
	outVariable = "PIGEON_SHOTS_OUT"
	// approveVariable makes the new pictures the committed ones.
	approveVariable = "PIGEON_SHOTS_APPROVE"
	versionsFile    = "versions.txt"
)

// needed finds a program that the view tests need. Only the quick tests may do
// without it.
func needed(t *testing.T, name string, elsewhere ...string) string {
	t.Helper()
	for _, candidate := range append([]string{name}, elsewhere...) {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	missing(t, name+" isn't installed")
	return ""
}

func missing(t *testing.T, why string) {
	t.Helper()
	if testing.Short() {
		t.Skip(why)
	}
	t.Fatal(why)
}

// inter is where the font is, and its version.
func inter(t *testing.T) (folder, version string) {
	t.Helper()
	out, err := exec.Command(needed(t, "fc-match"), "-f", "%{family[0]}\n%{file}\n%{fontversion}", "Inter:style=Regular").Output()
	f := strings.Split(string(out), "\n")
	if err != nil || len(f) != 3 || !strings.HasPrefix(f[0], "Inter") {
		missing(t, "the font Inter isn't installed")
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		t.Fatal(err)
	}
	// A fixed-point number: 16 bits before the point, 16 after.
	return filepath.Dir(f[1]), fmt.Sprintf("%.3f", float64(n)/65536)
}

// environ draws the same on every computer with the same versions: without a
// screen, by the processor, and with no settings of the user's own.
func environ(t *testing.T, fonts string) []string {
	t.Helper()
	home := t.TempDir()
	config := filepath.Join(home, "fonts.conf")
	err := os.WriteFile(config, []byte(`<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd">
<fontconfig>
  <dir>`+fonts+`</dir>
  <cachedir>`+filepath.Join(home, "fontcache")+`</cachedir>
  <match target="font">
    <edit name="antialias" mode="assign"><bool>true</bool></edit>
    <edit name="hinting" mode="assign"><bool>true</bool></edit>
    <edit name="hintstyle" mode="assign"><const>hintslight</const></edit>
    <edit name="rgba" mode="assign"><const>none</const></edit>
  </match>
</fontconfig>
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_RUNTIME_DIR=" + home, "TMPDIR=" + home,
		"LANG=C.UTF-8", "TZ=UTC", "FONTCONFIG_FILE=" + config,
		"QT_QPA_PLATFORM=offscreen", "QT_QUICK_BACKEND=software", "QT_SCALE_FACTOR=1", "QML_DISABLE_DISK_CACHE=1",
	}
}

// TestViews runs the behaviour tests of the panel's views, and compares their
// pictures with the committed ones. test/README.md says how to add to them.
func TestViews(t *testing.T) {
	root, err := testkit.Root()
	if err != nil {
		t.Fatal(err)
	}
	runner := needed(t, "qmltestrunner", "/usr/lib/qt6/bin/qmltestrunner")
	quickshell := needed(t, program)
	fonts, interVersion := inter(t)
	v := ask(t.Context(), quickshell, os.Environ())
	if v.Quickshell == "" || v.Qt == "" {
		t.Fatalf("quickshell doesn't say its versions: %+v", v)
	}
	versions := fmt.Sprintf("Qt %s\nQuickshell %s\nInter %s\n", v.Qt, v.Quickshell, interVersion)

	out := os.Getenv(outVariable)
	if out == "" {
		out = filepath.Join(root, "shots-out")
	}
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	drawn := filepath.Join(out, "new")
	if err := os.MkdirAll(drawn, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(drawn, versionsFile), []byte(versions), 0o644); err != nil {
		t.Fatal(err)
	}
	tests, err := filepath.Abs("test")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), runner, "-input", tests)
	cmd.Dir, cmd.Env = drawn, environ(t, fonts)
	report, err := cmd.CombinedOutput()
	// A mistake in QML is often only a warning, which must not pass.
	if err != nil || bytes.Contains(report, []byte("QWARN")) {
		t.Fatalf("%v\n%s", err, report)
	}
	compare(t, filepath.Join(tests, "shots"), out, versions)
}

// compare holds the new pictures against the committed ones.
func compare(t *testing.T, committed, out, versions string) {
	t.Helper()
	drawn := filepath.Join(out, "new")
	names := func(folder string) (all []string) {
		files, err := filepath.Glob(filepath.Join(folder, "*.png"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			all = append(all, filepath.Base(f))
		}
		return all
	}
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return b
	}
	write := func(path string, b []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now, before := names(drawn), names(committed)
	if len(now) == 0 {
		t.Fatal("no picture was drawn")
	}
	if os.Getenv(approveVariable) != "" {
		for _, name := range before {
			os.Remove(filepath.Join(committed, name))
		}
		for _, name := range append(now, versionsFile) {
			write(filepath.Join(committed, name), read(filepath.Join(drawn, name)))
		}
		t.Logf("%d pictures approved", len(now))
		return
	}
	if recorded := string(read(filepath.Join(committed, versionsFile))); recorded != versions {
		why := fmt.Sprintf("The panel's pictures were drawn with other versions, so new ones are needed, in a commit of their own (internal/panel/test/README.md). Recorded: %q. Here: %q", recorded, versions)
		if os.Getenv("GITHUB_ACTIONS") != "" {
			fmt.Println("::warning::" + strings.ReplaceAll(why, "\n", " "))
		}
		t.Log(why)
		return
	}
	all := append(slices.Clone(now), before...)
	slices.Sort(all)
	for _, name := range slices.Compact(all) {
		old, fresh := read(filepath.Join(committed, name)), read(filepath.Join(drawn, name))
		switch {
		case old == nil:
			t.Errorf("%s has no committed picture. Look at %s and approve it", name, filepath.Join(drawn, name))
		case fresh == nil:
			t.Errorf("%s is committed but no longer drawn", name)
		default:
			diff, same, err := difference(old, fresh)
			if err != nil {
				t.Fatal(err)
			}
			if !same {
				write(filepath.Join(out, "old", name), old)
				write(filepath.Join(out, "diff", name), diff)
				t.Errorf("%s looks different. Old, new and difference (in red) are in %s", name, out)
			}
		}
	}
}

// difference compares two pictures point by point, and draws the old one faded
// with the changed points in red.
func difference(old, fresh []byte) (diff []byte, same bool, err error) {
	a, err := png.Decode(bytes.NewReader(old))
	if err != nil {
		return nil, false, err
	}
	b, err := png.Decode(bytes.NewReader(fresh))
	if err != nil {
		return nil, false, err
	}
	bounds := a.Bounds().Union(b.Bounds())
	d := image.NewRGBA(bounds)
	same = a.Bounds() == b.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			p := image.Pt(x, y)
			one := color.RGBAModel.Convert(a.At(x, y)).(color.RGBA)
			two := color.RGBAModel.Convert(b.At(x, y)).(color.RGBA)
			if one != two || p.In(a.Bounds()) != p.In(b.Bounds()) {
				d.Set(x, y, color.RGBA{255, 0, 0, 255})
				same = false
				continue
			}
			g := color.GrayModel.Convert(one).(color.Gray)
			d.Set(x, y, color.Gray{g.Y / 3})
		}
	}
	var w bytes.Buffer
	err = png.Encode(&w, d)
	return w.Bytes(), same, err
}

func TestDifference(t *testing.T) {
	picture := func(c color.Color, width int) []byte {
		img := image.NewRGBA(image.Rect(0, 0, width, 2))
		img.Set(1, 1, c)
		var w bytes.Buffer
		if err := png.Encode(&w, img); err != nil {
			t.Fatal(err)
		}
		return w.Bytes()
	}
	red := picture(color.RGBA{9, 0, 0, 255}, 3)
	for what, other := range map[string][]byte{"a colour": picture(color.RGBA{8, 0, 0, 255}, 3), "the size": picture(color.RGBA{9, 0, 0, 255}, 4)} {
		if _, same, err := difference(red, other); same || err != nil {
			t.Errorf("%s: %v %v", what, same, err)
		}
	}
	if _, same, err := difference(red, red); !same || err != nil {
		t.Errorf("a picture and itself: %v %v", same, err)
	}
}
