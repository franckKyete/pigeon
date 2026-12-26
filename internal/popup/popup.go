// SPDX-License-Identifier: GPL-3.0-only

// Package popup shows notifications through the desktop's own service. A popup
// that is still on screen is updated instead of shown again.
package popup

import (
	"context"
	"errors"
	"maps"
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
	busName = "org.freedesktop.DBus"

	// openAction is the name that the standard gives to a click on a popup.
	openAction = "default"

	// answerTime is how long the service may take for an answer.
	answerTime = 5 * time.Second
	// busAgain is how often pigeon looks for a desktop's bus while there is none.
	busAgain = 10 * time.Second
	// startAgain is how often the desktop is asked to start a service at most.
	startAgain = time.Minute
)

// ErrNoService means that nothing on this desktop shows popups now.
var ErrNoService = logs.Known(errors.New("no notification service"))

// ErrSlow means that the service hasn't answered yet. The popup may still appear.
var ErrSlow = logs.Known(errors.New("the notification service is slow"))

// Desktop is the connection to the notification service. Its zero value is ready
// to use, and works once Run does.
type Desktop struct {
	// Changed is sent when a popup has gone or appeared late, and when the service
	// has started.
	Changed signal.Signal

	mu  sync.Mutex
	bus *dbus.Conn // nil while there is none
	// owner is the service that runs, by the name that no other program ever gets,
	// so that a popup's number never reaches a service that didn't give it.
	owner string
	plain bool // the service shows texts as they are, without reading HTML
	open  map[uint32]*Popup
	// closed remembers when popups were closed, as this can be known before their
	// own number is.
	closed map[uint32]dbus.Sequence
	// coming are the popups that stay and that the service hasn't numbered yet.
	// leaving is set once no new one may be asked for.
	coming  map[chan struct{}]bool
	leaving bool
	started time.Time // when pigeon last asked the desktop to start a service
}

// Popup is one popup, on screen or not. Make one with New. Only one goroutine may
// show and close it.
type Popup struct {
	desktop *Desktop
	stays   bool
	opened  func() // "Open" was pressed, or nil if there is no such button

	id     uint32        // 0 while it isn't on screen
	shown  dbus.Sequence // when the service said so
	asking *dbus.Call    // a call that wasn't answered in time
	late   string        // what a call was about that was answered late
}

// New prepares a popup. One that stays is there until the user dismisses it.
func (d *Desktop) New(stays bool) *Popup { return &Popup{desktop: d, stays: stays} }

// OnOpen gives the popup the button "Open", which also is what a click on the
// popup does. f is called for it, and must not wait. Call this before Show.
func (p *Popup) OnOpen(f func()) {
	p.desktop.mu.Lock()
	defer p.desktop.mu.Unlock()
	p.opened = f
}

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
	// It stays open a moment longer than ctx, to close what would stay on screen.
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer bus.Close()
	signals := make(chan *dbus.Signal, 64)
	bus.Signal(signals)
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchInterface(service), dbus.WithMatchMember("NotificationClosed")},
		{dbus.WithMatchInterface(service), dbus.WithMatchMember("ActionInvoked")},
		{dbus.WithMatchSender(busName), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, service)},
	} {
		if err := bus.AddMatchSignalContext(ctx, match...); err != nil {
			logs.Warn("can't listen to the notification service", logs.Err(err))
			return
		}
	}
	d.mu.Lock()
	d.bus, d.leaving = bus, false
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.bus = nil
		d.mu.Unlock()
		d.use(ctx, nil, "")
	}()
	var owner string
	bus.BusObject().CallWithContext(ctx, busName+".GetNameOwner", 0, service).Store(&owner)
	d.use(ctx, bus, owner)
	for {
		var s *dbus.Signal
		select {
		case <-ctx.Done():
			d.leave(context.WithoutCancel(ctx))
			return
		case one, ok := <-signals:
			if !ok {
				return
			}
			s = one
		}
		switch s.Name {
		case service + ".NotificationClosed":
			if len(s.Body) > 0 {
				if id, ok := s.Body[0].(uint32); ok {
					d.gone(s.Sender, id, s.Sequence)
				}
			}
		case service + ".ActionInvoked":
			if len(s.Body) == 2 {
				id, ok := s.Body[0].(uint32)
				if key, _ := s.Body[1].(string); ok && key == openAction {
					d.invoked(s.Sender, id)
				}
			}
		case busName + ".NameOwnerChanged":
			if len(s.Body) == 3 {
				owner, _ := s.Body[2].(string)
				d.use(ctx, bus, owner)
			}
		}
	}
}

// leave closes the popups that stay, because nobody would update them any more.
func (d *Desktop) leave(ctx context.Context) {
	limited, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	// One that was just asked for can only be closed once its number is here.
	d.mu.Lock()
	d.leaving = true
	coming := slices.Collect(maps.Keys(d.coming))
	d.mu.Unlock()
	for _, numbered := range coming {
		select {
		case <-numbered:
		case <-limited.Done():
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, p := range d.open {
		if p.stays {
			d.bus.Object(d.owner, object).CallWithContext(limited, service+".CloseNotification", 0, id)
		}
	}
}

// use changes to another service, or to none if owner is empty. All popups were
// those of the old one.
func (d *Desktop) use(ctx context.Context, bus *dbus.Conn, owner string) {
	d.mu.Lock()
	if owner != "" && owner == d.owner {
		d.mu.Unlock()
		return
	}
	for _, p := range d.open {
		p.id = 0
	}
	d.owner, d.open, d.closed = "", map[uint32]*Popup{}, map[uint32]dbus.Sequence{}
	d.mu.Unlock()
	if owner != "" {
		var can []string
		limited, cancel := context.WithTimeout(ctx, answerTime)
		defer cancel()
		err := bus.Object(owner, object).CallWithContext(limited, service+".GetCapabilities", 0).Store(&can)
		d.mu.Lock()
		d.owner = owner
		d.plain = err == nil && !slices.Contains(can, "body-markup") // else it may read it
		d.mu.Unlock()
	}
	d.Changed.Send()
}

func (d *Desktop) gone(sender string, id uint32, at dbus.Sequence) {
	d.mu.Lock()
	if sender != d.owner {
		d.mu.Unlock()
		return
	}
	if len(d.closed) > 1000 {
		clear(d.closed) // most were popups of other programs
	}
	d.closed[id] = at
	p := d.open[id]
	was := p != nil && p.shown < at // else it is about an older popup with this number
	if was {
		p.id = 0
		delete(d.open, id)
	}
	d.mu.Unlock()
	if was {
		d.Changed.Send()
	}
}

// invoked passes on a press of "Open". Other programs' popups have numbers too.
func (d *Desktop) invoked(sender string, id uint32) {
	d.mu.Lock()
	var f func()
	if p := d.open[id]; p != nil && sender == d.owner {
		f = p.opened
	}
	d.mu.Unlock()
	if f != nil {
		f()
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
	d.mu.Lock()
	bus, owner, plain, id := d.bus, d.owner, d.plain, p.id
	if p.asking != nil {
		d.mu.Unlock()
		return ErrSlow // asking again would show it twice
	}
	content := title + "\n" + text
	actions := []string{}
	if p.opened != nil {
		actions = []string{openAction, "Open"}
	}
	late := p.late
	p.late = ""
	d.mu.Unlock()
	if late == content {
		return nil // it was shown after all, and may be dismissed by now
	}
	if owner == "" {
		d.start(ctx)
		return ErrNoService
	}
	if !plain {
		text = escape(text)
	}
	expires := int32(-1) // as the desktop likes
	numbered := func() {}
	if p.stays {
		expires = 0
		// The answer is wanted even while pigeon stops, to close the popup.
		done, ok := d.expect()
		if !ok {
			return ErrNoService
		}
		numbered, ctx = done, context.WithoutCancel(ctx)
	}
	call := bus.Object(owner, object).GoWithContext(ctx, service+".Notify", 0, make(chan *dbus.Call, 1),
		"Pigeon", id, "mail-unread", title, text, actions, map[string]dbus.Variant{
			"urgency":  dbus.MakeVariant(byte(1)),
			"category": dbus.MakeVariant(category),
		}, expires)
	select {
	case <-call.Done:
		defer numbered()
		return p.answered(call, owner)
	case <-time.After(answerTime):
	}
	d.mu.Lock()
	p.asking = call
	d.mu.Unlock()
	logs.Go(func() {
		<-call.Done
		err := p.answered(call, owner)
		numbered()
		d.mu.Lock()
		p.asking = nil
		if err == nil {
			p.late = content
		}
		d.mu.Unlock()
		d.Changed.Send()
	})
	return ErrSlow
}

// expect notes that a popup that stays is being asked for, unless it is too late
// for that. done is called once its number is known.
func (d *Desktop) expect() (done func(), ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.leaving {
		return nil, false
	}
	if d.coming == nil {
		d.coming = map[chan struct{}]bool{}
	}
	c := make(chan struct{})
	d.coming[c] = true
	return func() {
		d.mu.Lock()
		delete(d.coming, c)
		d.mu.Unlock()
		close(c)
	}, true
}

// answered takes in the number that the service gave the popup.
func (p *Popup) answered(call *dbus.Call, owner string) error {
	var id uint32
	if err := call.Store(&id); err != nil {
		return errors.Join(ErrNoService, err)
	}
	d := p.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.owner != owner {
		return nil // it went away together with its service
	}
	delete(d.open, p.id)
	p.id = 0
	if d.closed[id] <= call.ResponseSequence {
		p.id, p.shown, d.open[id] = id, call.ResponseSequence, p
	}
	return nil
}

// start asks the desktop to start its notification service, if it knows one. As
// that can end again at once, it isn't asked often.
func (d *Desktop) start(ctx context.Context) {
	d.mu.Lock()
	bus := d.bus
	ask := bus != nil && time.Since(d.started) > startAgain
	if ask {
		d.started = time.Now()
	}
	d.mu.Unlock()
	if ask {
		bus.BusObject().CallWithContext(ctx, busName+".StartServiceByName", dbus.FlagNoReplyExpected, service, uint32(0))
	}
}

// Close takes the popup off the screen.
func (p *Popup) Close(ctx context.Context) {
	d := p.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.id == 0 {
		return
	}
	// Also while pigeon stops: the popup counts as gone from here on, so nothing
	// else would close it.
	d.bus.Object(d.owner, object).CallWithContext(context.WithoutCancel(ctx), service+".CloseNotification", dbus.FlagNoReplyExpected, p.id)
	delete(d.open, p.id)
	p.id = 0
}

// escape keeps a text from being read as HTML.
var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace
