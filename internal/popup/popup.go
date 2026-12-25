// SPDX-License-Identifier: GPL-3.0-only

// Package popup shows notifications through the desktop's own service. A popup
// that is still on screen is updated instead of shown again.
package popup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/sessionbus"
	"github.com/franckKyete/pigeon/internal/signal"
)

const (
	service = "org.freedesktop.Notifications"
	object  = "/org/freedesktop/Notifications"

	// answerTime is how long the service may take for an answer.
	answerTime = 5 * time.Second
	// busAgain is how often pigeon looks for a desktop's bus while there is none.
	busAgain = 10 * time.Second
)

// ErrNoService means that nothing on this desktop shows popups now.
var ErrNoService = logs.Known(errors.New("no notification service"))

// Desktop is the connection to the notification service. Its zero value is ready
// to use, and works once Run does.
type Desktop struct {
	// Changed is sent when a popup has gone, and when the service has started.
	Changed signal.Signal

	mu     sync.Mutex
	bus    *dbus.Conn // nil while there is none
	markup bool       // the service reads some HTML in the text
	open   map[uint32]*Popup
}

// Popup is one popup, on screen or not. Make one with New.
type Popup struct {
	desktop *Desktop
	stays   bool
	id      uint32 // 0 while it isn't on screen
}

// New prepares a popup. One that stays is there until the user dismisses it.
func (d *Desktop) New(stays bool) *Popup { return &Popup{desktop: d, stays: stays} }

// Run connects, and follows what happens to the popups, until ctx ends.
func (d *Desktop) Run(ctx context.Context) {
	for {
		d.follow(ctx)
		if clock.Sleep(ctx, busAgain) != nil {
			return
		}
	}
}

// follow returns once the bus is gone.
func (d *Desktop) follow(ctx context.Context) {
	if sessionbus.Check() != nil {
		return // the tray icon says so in the log
	}
	bus, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return
	}
	defer bus.Close()
	signals := make(chan *dbus.Signal, 64)
	bus.Signal(signals)
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(service), dbus.WithMatchInterface(service), dbus.WithMatchMember("NotificationClosed")},
		{dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, service)},
	} {
		if err := bus.AddMatchSignalContext(ctx, match...); err != nil {
			logs.Warn("can't listen to the notification service", logs.Err(err))
			return
		}
	}
	d.started(ctx, bus)
	defer d.started(ctx, nil)
	for s := range signals {
		switch s.Name {
		case service + ".NotificationClosed":
			if id, ok := first[uint32](s); ok {
				d.closed(id)
			}
		case "org.freedesktop.DBus.NameOwnerChanged":
			d.started(ctx, bus) // or ended, and with it all popups
		}
	}
}

func first[T any](s *dbus.Signal) (v T, ok bool) {
	if len(s.Body) > 0 {
		v, ok = s.Body[0].(T)
	}
	return v, ok
}

// started forgets all popups, because the service that showed them is gone.
func (d *Desktop) started(ctx context.Context, bus *dbus.Conn) {
	markup := false
	if bus != nil {
		var can []string
		limited, cancel := context.WithTimeout(ctx, answerTime)
		defer cancel()
		if bus.Object(service, object).CallWithContext(limited, service+".GetCapabilities", 0).Store(&can) == nil {
			markup = slices.Contains(can, "body-markup")
		}
	}
	d.mu.Lock()
	for _, p := range d.open {
		p.id = 0
	}
	d.bus, d.markup, d.open = bus, markup, map[uint32]*Popup{}
	d.mu.Unlock()
	d.Changed.Send()
}

func (d *Desktop) closed(id uint32) {
	d.mu.Lock()
	p := d.open[id]
	if p != nil {
		p.id = 0
		delete(d.open, id)
	}
	d.mu.Unlock()
	if p != nil {
		d.Changed.Send()
	}
}

// OnScreen says whether the popup is there.
func (p *Popup) OnScreen() bool {
	p.desktop.mu.Lock()
	defer p.desktop.mu.Unlock()
	return p.id != 0
}

// Show puts the popup on screen, or changes the text of the one that is there.
// Both texts may have been written by strangers.
func (p *Popup) Show(ctx context.Context, title, text, category string) error {
	d := p.desktop
	// Kept until the answer is there, so that a popup that closes at once is
	// already known by then.
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.bus == nil {
		return ErrNoService
	}
	if d.markup {
		text = escape(text)
	}
	expires := int32(-1) // as the desktop likes
	if p.stays {
		expires = 0
	}
	limited, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	var id uint32
	err := d.bus.Object(service, object).CallWithContext(limited, service+".Notify", 0,
		"Pigeon", p.id, "mail-unread", title, text, []string{}, map[string]dbus.Variant{
			"urgency":  dbus.MakeVariant(byte(1)),
			"category": dbus.MakeVariant(category),
		}, expires).Store(&id)
	if err != nil {
		return errors.Join(ErrNoService, err)
	}
	delete(d.open, p.id)
	p.id, d.open[id] = id, p
	return nil
}

// Close takes the popup off the screen.
func (p *Popup) Close(ctx context.Context) {
	d := p.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.id == 0 || d.bus == nil {
		return
	}
	d.bus.Object(service, object).CallWithContext(ctx, service+".CloseNotification", dbus.FlagNoReplyExpected, p.id)
	delete(d.open, p.id)
	p.id = 0
}

// escape keeps a text from being read as HTML.
var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace
