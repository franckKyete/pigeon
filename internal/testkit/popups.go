// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const notifications = "org.freedesktop.Notifications"

// Popups is a pretend notification service. Popups stay on screen until the test
// or pigeon closes them.
type Popups struct {
	t   testing.TB
	bus *dbus.Conn

	mu     sync.Mutex
	next   uint32
	screen []PopupShown
	fresh  int
	plain  bool
	slow   time.Duration
}

// PopupShown is one popup on screen.
type PopupShown struct {
	ID          uint32
	Title, Text string // as they came
	Actions     []string
	Category    string
	Urgency     byte
	Stays       bool
}

// StartPopups runs it on a D-Bus.
func StartPopups(t testing.TB, busAddress string) *Popups {
	t.Helper()
	bus, err := dbus.Connect(busAddress)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bus.Close() })
	p := &Popups{t: t, bus: bus}
	if err := bus.Export(popupService{p}, "/org/freedesktop/Notifications", notifications); err != nil {
		t.Fatal(err)
	}
	p.appear()
	return p
}

func (p *Popups) appear() {
	p.t.Helper()
	if a, err := p.bus.RequestName(notifications, 0); err != nil || a != dbus.RequestNameReplyPrimaryOwner {
		p.t.Fatalf("pretend notification service: %v %v", a, err)
	}
}

// Restart ends the service with all its popups, and starts it again. while runs in
// between, if it isn't nil.
func (p *Popups) Restart(while func()) {
	p.t.Helper()
	p.bus.ReleaseName(notifications)
	p.mu.Lock()
	p.screen, p.next = nil, 0 // the numbers start again
	p.mu.Unlock()
	if while != nil {
		while()
	}
	p.appear()
}

// Plain makes the service show texts as they are, without reading HTML in them.
func (p *Popups) Plain() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.plain = true
}

// Slow makes the service take this long for each answer. The popup appears before
// that.
func (p *Popups) Slow(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.slow = d
}

func (p *Popups) wait() {
	p.mu.Lock()
	d := p.slow
	p.mu.Unlock()
	time.Sleep(d)
}

// Screen is what is on screen now, and fresh how many popups appeared so far, not
// counting changes to one that was there.
func (p *Popups) Screen() (all []PopupShown, fresh int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.screen), p.fresh
}

// Invoke is the user pressing an action of the one popup on screen. The service
// then closes it, as most do.
func (p *Popups) Invoke(action string) {
	p.t.Helper()
	p.mu.Lock()
	all := p.screen
	p.screen = nil
	p.mu.Unlock()
	if len(all) != 1 {
		p.t.Fatalf("%d popups are on screen", len(all))
	}
	if err := p.bus.Emit("/org/freedesktop/Notifications", notifications+".ActionInvoked", all[0].ID, action); err != nil {
		p.t.Fatal(err)
	}
	p.closed(all[0].ID, 2)
}

// Dismiss closes all popups, as the user or the time does.
func (p *Popups) Dismiss() {
	p.mu.Lock()
	all := p.screen
	p.screen = nil
	p.mu.Unlock()
	for _, one := range all {
		p.closed(one.ID, 2)
	}
}

func (p *Popups) closed(id, reason uint32) {
	if err := p.bus.Emit("/org/freedesktop/Notifications", notifications+".NotificationClosed", id, reason); err != nil {
		p.t.Error(err)
	}
}

type popupService struct{ p *Popups }

func (s popupService) GetCapabilities() ([]string, *dbus.Error) {
	s.p.wait()
	s.p.mu.Lock()
	defer s.p.mu.Unlock()
	if s.p.plain {
		return []string{"body"}, nil
	}
	return []string{"actions", "body", "body-markup", "persistence"}, nil
}

func (s popupService) Notify(_ string, replaces uint32, _, title, text string, actions []string, hints map[string]dbus.Variant, expires int32) (uint32, *dbus.Error) {
	defer s.p.wait()
	s.p.mu.Lock()
	defer s.p.mu.Unlock()
	one := PopupShown{ID: replaces, Title: title, Text: text, Actions: actions, Stays: expires == 0}
	one.Category, _ = hints["category"].Value().(string)
	one.Urgency, _ = hints["urgency"].Value().(byte)
	i := slices.IndexFunc(s.p.screen, func(o PopupShown) bool { return o.ID == replaces })
	if replaces != 0 && i >= 0 {
		s.p.screen[i] = one
		return one.ID, nil
	}
	s.p.next++
	s.p.fresh++
	one.ID = s.p.next
	s.p.screen = append(s.p.screen, one)
	return one.ID, nil
}

func (s popupService) CloseNotification(id uint32) *dbus.Error {
	s.p.mu.Lock()
	n := len(s.p.screen)
	s.p.screen = slices.DeleteFunc(s.p.screen, func(o PopupShown) bool { return o.ID == id })
	was := len(s.p.screen) < n
	s.p.mu.Unlock()
	if was {
		s.p.closed(id, 3)
	}
	return nil
}
