// SPDX-License-Identifier: GPL-3.0-only

// Package tray shows pigeon's icon in the desktop's tray. Without a tray, or
// without a desktop at all, it waits for one.
package tray

import (
	"bytes"
	"context"
	"image/png"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/sessionbus"
)

// lookAgain is how often pigeon looks for a desktop's bus while there is none.
const lookAgain = 10 * time.Second

// State is what the icon shows. Tooltip never contains anything from a message.
type State struct {
	Number  int
	Dimmed  bool
	Mark    Mark
	Tooltip string
}

// Tray is the icon and what it does. The library behind it has only one, so Run
// it once in a program.
type Tray struct {
	// Look returns the current state. Changed gets a value when that may be a new
	// one.
	Look    func() State
	Changed <-chan struct{}
	// Click is called for a click on the icon.
	Click func()
	Menu  []Item
}

// Item is one line of the menu.
type Item struct {
	Label string
	Do    func()
}

// Run shows the icon until ctx ends.
func (t Tray) Run(ctx context.Context) {
	// The library reads this when it starts. Without it, a left click would open
	// the menu.
	systray.SetOnTapped(func() { logs.Go(t.Click) })
	systray.SetTitle("Pigeon")
	for _, item := range t.Menu {
		line := systray.AddMenuItem(item.Label, "")
		logs.Go(func() {
			for range line.ClickedCh {
				logs.Go(item.Do) // the library drops clicks that nobody waits for
			}
		})
	}
	told := false
	for {
		// The library uses this same connection. It would end the program if it
		// was asked to stop without one, so it never is.
		var bus *dbus.Conn
		err := sessionbus.Check()
		if err == nil {
			bus, err = dbus.SessionBus()
		}
		if err == nil {
			told = false
			t.show(ctx, bus)
		} else if !told {
			told = true
			logs.Info("no session bus, so there is no tray icon", logs.Err(err))
		}
		if clock.Sleep(ctx, lookAgain) != nil {
			return
		}
	}
}

// show keeps the icon up to date until the bus goes away. The library itself
// waits for a tray, and comes back when the tray does.
func (t Tray) show(ctx context.Context, bus *dbus.Conn) {
	start, _ := systray.RunWithExternalLoop(nil, nil)
	start()
	var shown State
	for first := true; ; first = false {
		if now := t.Look(); first || now != shown {
			shown = now
			put(now)
		}
		select {
		case <-ctx.Done():
			return
		case <-bus.Context().Done():
			return
		case <-t.Changed:
		}
	}
}

func put(s State) {
	var b bytes.Buffer
	if err := png.Encode(&b, Icon(s)); err != nil {
		logs.Warn("the tray icon couldn't be drawn", logs.Err(err))
		return
	}
	// The library panics if the bus goes away at this moment. The next bus gets
	// the state again.
	defer func() {
		if recover() != nil {
			logs.Warn("the tray icon couldn't be changed")
		}
	}()
	systray.SetIcon(b.Bytes())
	systray.SetTooltip(s.Tooltip)
}
