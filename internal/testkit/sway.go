// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Screen is a desktop without a screen: sway, drawing into memory.
type Screen struct {
	t      testing.TB
	socket string
	env    []string
	mouse  *pointer
	width  int // of all screens, side by side
}

// StartScreen runs a desktop of 1280x800 with a bar at the top, and gives the
// computer's programs that start from now on its Wayland session.
func (c *Computer) StartScreen() *Screen {
	c.t.Helper()
	for _, program := range []string{"sway", "swaymsg", "swaybar", "quickshell", "wtype", "grim"} {
		if _, err := exec.LookPath(program); err != nil {
			c.t.Fatalf("%s isn't installed", program)
		}
	}
	runtime := filepath.Dir(c.Paths.Runtime)
	config := filepath.Join(c.Dir, "sway.conf")
	// Without a bar command of its own, sway's bar takes its usual place.
	if err := os.WriteFile(config, []byte("xwayland disable\noutput HEADLESS-1 resolution 1280x800 position 0 0\noutput HEADLESS-2 resolution 1280x800 position 1280 0\nbar {\n  position top\n  height 30\n  tray_output none\n}\n"), 0o600); err != nil {
		c.t.Fatal(err)
	}
	log := &syncBuffer{}
	cmd := exec.Command("sway", "-c", config)
	cmd.Env = append(append([]string{}, c.env...), "WLR_BACKENDS=headless", "WLR_RENDERER=pixman", "WLR_LIBINPUT_NO_DEVICES=1")
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		if c.t.Failed() {
			c.t.Logf("log of sway:\n%s", log.String())
		}
	})
	s := &Screen{t: c.t, width: 1280}
	var display string
	Eventually(c.t, "sway listens", func() bool {
		sockets, _ := filepath.Glob(filepath.Join(runtime, "sway-ipc.*.sock"))
		displays, _ := filepath.Glob(filepath.Join(runtime, "wayland-*"))
		for _, d := range displays {
			if !strings.HasSuffix(d, ".lock") {
				display = filepath.Base(d)
			}
		}
		if len(sockets) == 1 {
			s.socket = sockets[0]
		}
		return s.socket != "" && display != ""
	})
	s.mouse = startPointer(c.t, filepath.Join(runtime, display))
	c.Setenv("WAYLAND_DISPLAY", display)
	c.Setenv("QT_QUICK_BACKEND", "software") // there is no graphics card
	s.env = append([]string{}, c.env...)
	// A keyboard that stays, so that programs have one before the first key: without
	// devices, the desktop only has one while wtype runs.
	keyboard := exec.Command("wtype", "-s", "3600000")
	keyboard.Env = s.env
	if err := keyboard.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		keyboard.Process.Kill()
		keyboard.Wait()
	})
	return s
}

func (s *Screen) run(program string, args ...string) []byte {
	s.t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Env = append(append([]string{}, s.env...), "SWAYSOCK="+s.socket)
	out, err := cmd.Output()
	if err != nil {
		s.t.Fatalf("%s %v: %v %s", program, args, err, out)
	}
	return out
}

// Where is the box around all points of the screen that have a colour, or an
// empty one if none has it. sway doesn't say where its layers are, so tests look.
func (s *Screen) Where(want color.RGBA) (box image.Rectangle) {
	s.t.Helper()
	picture, err := png.Decode(bytes.NewReader(s.run("grim", "-")))
	if err != nil {
		s.t.Fatal(err)
	}
	b := picture.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.RGBAModel.Convert(picture.At(x, y)) == want {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// AddScreen plugs in a second one of the same size, right of the first.
func (s *Screen) AddScreen() {
	s.t.Helper()
	s.run("swaymsg", "create_output")
	s.width = 2560
}

// Click presses the left button at a point.
func (s *Screen) Click(x, y int) {
	s.t.Helper()
	s.mouse.click(x, y, s.width, 800)
}

// Key types a key, such as "Escape" or "j".
func (s *Screen) Key(name string) {
	s.t.Helper()
	s.run("wtype", "-k", name)
}

// Ctrl types a key while Ctrl is held.
func (s *Screen) Ctrl(name string) {
	s.t.Helper()
	s.run("wtype", "-M", "ctrl", "-k", name, "-m", "ctrl")
}

// Clipboard is what was last copied.
func (s *Screen) Clipboard() string {
	s.t.Helper()
	return string(s.run("wl-paste", "--no-newline"))
}

// Picture saves what is on screen, for someone to look at.
func (s *Screen) Picture(path string) {
	s.t.Helper()
	s.run("grim", path)
}
