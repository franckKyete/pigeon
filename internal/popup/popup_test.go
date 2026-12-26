// SPDX-License-Identifier: GPL-3.0-only

package popup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func start(t *testing.T) (d *Desktop, bus string) {
	t.Helper()
	testkit.Full(t)
	bus = testkit.StartBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", bus)
	d = &Desktop{}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); d.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
	return d, bus
}

func screen(t *testing.T, p *testkit.Popups, fresh int, texts ...string) {
	t.Helper()
	testkit.Eventually(t, "the screen is right", func() bool {
		all, n := p.Screen()
		var got []string
		for _, one := range all {
			got = append(got, one.Text)
		}
		return n == fresh && strings.Join(got, "|") == strings.Join(texts, "|")
	})
}

func shown(t *testing.T, one *Popup, text string) {
	t.Helper()
	testkit.Eventually(t, "it can be shown", func() bool { return one.Show(t.Context(), "title", text, "email") == nil })
}

func TestLifeOfAPopup(t *testing.T) {
	d, bus := start(t)
	changed, stop := signal.Listen(&d.Changed)
	defer stop()
	one := d.New(false)
	if err := one.Show(t.Context(), "title", "a", "email"); !errors.Is(err, ErrNoService) {
		t.Errorf("without a service: %v", err)
	}
	p := testkit.StartPopups(t, bus)
	shown(t, one, "a <b>")
	screen(t, p, 1, "a &lt;b&gt;")
	shown(t, one, "b")
	screen(t, p, 1, "b")

	for len(changed) > 0 {
		<-changed
	}
	p.Dismiss()
	<-changed
	if one.OnScreen() {
		t.Error("a dismissed popup is still there")
	}
	shown(t, one, "c")
	screen(t, p, 2, "c")
	one.Close(t.Context())
	screen(t, p, 2)

	// The next service counts from the start again, and another program is first.
	shown(t, one, "d")
	screen(t, p, 3, "d")
	other := d.New(false)
	p.Restart(nil)
	testkit.Eventually(t, "it is forgotten", func() bool { return !one.OnScreen() })
	shown(t, other, "other")
	shown(t, one, "e")
	screen(t, p, 5, "other", "e")
}

// A service that takes long never makes a popup appear twice, and its late answer
// counts.
func TestSlowService(t *testing.T) {
	d, bus := start(t)
	p := testkit.StartPopups(t, bus)
	one := d.New(false)
	shown(t, one, "a")
	p.Dismiss()
	testkit.Eventually(t, "it is gone", func() bool { return !one.OnScreen() })
	p.Slow(answerTime + time.Second)
	if err := one.Show(t.Context(), "title", "b", "email"); !errors.Is(err, ErrSlow) {
		t.Fatalf("got %v", err)
	}
	if err := one.Show(t.Context(), "title", "b", "email"); !errors.Is(err, ErrSlow) {
		t.Fatalf("asked again: %v", err)
	}
	testkit.Eventually(t, "the late answer is there", one.OnScreen)
	p.Slow(0)
	// The user dismisses it before pigeon looks again. It doesn't come back.
	p.Dismiss()
	testkit.Eventually(t, "it is gone", func() bool { return !one.OnScreen() })
	shown(t, one, "b")
	screen(t, p, 2)
	shown(t, one, "c")
	screen(t, p, 3, "c")
}

// Until the service has said that it doesn't read HTML, it may.
func TestUnknownServiceGetsNoHTML(t *testing.T) {
	d, bus := start(t)
	p := testkit.StartPopups(t, bus)
	p.Plain()
	one := d.New(false)
	shown(t, one, "a")
	p.Slow(300 * time.Millisecond)
	p.Restart(nil)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if one.Show(t.Context(), "title", "<b>", "email") == nil {
			break
		}
	}
	// It has answered by now, so its own way is known.
	screen(t, p, 2, "<b>")
}

// A popup that stays also goes if pigeon stops before the service has given it
// its number.
func TestStopWhileShowing(t *testing.T) {
	testkit.Full(t)
	bus := testkit.StartBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", bus)
	d := &Desktop{}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan struct{})
	go func() { defer close(done); d.Run(ctx) }()
	p := testkit.StartPopups(t, bus)
	shown(t, d.New(false), "first")
	p.Dismiss()
	p.Slow(300 * time.Millisecond)
	one := d.New(true)
	showing := make(chan error)
	go func() { showing <- one.Show(ctx, "title", "stays", "email") }()
	screen(t, p, 2, "stays")
	stop()
	<-done
	if err := <-showing; err != nil {
		t.Errorf("showing: %v", err)
	}
	screen(t, p, 2)
}
