// SPDX-License-Identifier: GPL-3.0-only

// Package panel runs pigeon's panel: a Quickshell process that is always loaded
// and hidden. It decides whether the panel should be open, starts the process,
// starts it again after a crash, and knows which process may speak as the panel.
package panel

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/signal"
)

const (
	// tries and within: after this many ends of the process in this time, pigeon
	// stops starting it until the user opens the panel again. A second crash of
	// an open panel in this time leaves it closed.
	tries  = 5
	within = time.Minute
	// lookTime is how long Toggle waits for Quickshell to be looked for again.
	lookTime = 3 * time.Second
)

// Trouble is why there is no panel.
type Trouble int

// The reasons why there is no panel. Fine means that there is one, or that it is
// starting.
const (
	Fine      Trouble = iota
	NoSession         // there is no Wayland desktop to show it on
	Missing           // Quickshell isn't installed
	Old               // Quickshell is older than the panel needs
	Failing           // it ended too often
	Unwritten         // its files couldn't be written
)

// Versions are those of Quickshell and of Qt. They are empty if unknown.
type Versions struct {
	Quickshell string
	Qt         string // that Quickshell runs with
	QtBuilt    string // that Quickshell was built for
}

// Panel is the one panel. Its methods may be called at any time.
type Panel struct {
	// Changed is sent after any change.
	Changed signal.Signal

	mu       sync.Mutex
	open     bool  // it should be on screen
	serial   int64 // grows with each time it is asked to open or close
	onScreen bool  // the panel has said that it is there
	pid      int   // of the process that may speak as the panel, or 0
	ready    bool  // that process has connected
	trouble  Trouble
	// at is where the panel should open, and place where it says it is.
	at       *protocol.Place
	place    protocol.Place
	number   int64       // of the last place it said
	crashed  time.Time   // when an open panel last crashed
	stayed   bool        // closed after crashing twice
	ends     []time.Time // of the process
	failures int         // how often the user should have been told
	versions Versions
	again    chan struct{} // the user wants another try
	looked   chan struct{} // closed, and made anew, after each look for Quickshell
}

// New prepares a panel. Run starts it. session says whether there is a Wayland
// desktop to show it on.
func New(session bool) *Panel {
	p := &Panel{again: make(chan struct{}, 1), looked: make(chan struct{})}
	if !session {
		p.trouble = NoSession
	}
	return p
}

// State says whether the panel should be open, which time it was asked to, and
// where to open it, if not at the inbox.
func (p *Panel) State() (open bool, serial int64, at *protocol.Place) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.open, p.serial, p.at
}

// OnScreen says whether the panel is there for the user to see.
func (p *Panel) OnScreen() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.onScreen
}

// StayedClosed says that the panel crashed twice while it was open, and has not
// been opened since.
func (p *Panel) StayedClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stayed
}

// Toggle opens the panel, or closes it if it should be open. It returns the
// trouble that keeps it from opening, or Fine. What can have been mended since
// is looked at again first.
func (p *Panel) Toggle(ctx context.Context) (open bool, trouble Trouble) {
	return p.ask(ctx, nil, func(open bool) bool { return !open })
}

// Open opens the panel at a place, also if it is open already. at is nil for the
// inbox.
func (p *Panel) Open(ctx context.Context, at *protocol.Place) Trouble {
	_, trouble := p.ask(ctx, at, func(bool) bool { return true })
	return trouble
}

// ask is the user asking for the panel. want says from whether it should be open
// whether it now should.
func (p *Panel) ask(ctx context.Context, at *protocol.Place, want func(open bool) bool) (open bool, trouble Trouble) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.trouble {
	case Missing, Old, Unwritten:
		looked := p.looked
		p.try()
		p.mu.Unlock()
		select {
		case <-looked:
		case <-time.After(lookTime):
		case <-ctx.Done():
		}
		p.mu.Lock()
	}
	switch p.trouble {
	case Fine:
		p.turn(want(p.open), at)
		p.onScreen = p.onScreen && p.open
	case Failing:
		// Opening it again is the sign to try again.
		p.trouble, p.ends = Fine, nil
		p.turn(true, at)
		p.try()
	default:
		// A click while it is still wrong is answered again.
		p.failures++
		p.Changed.Send()
		return false, p.trouble
	}
	p.Changed.Send()
	return p.open, Fine
}

// turn opens or closes the panel. p is locked.
func (p *Panel) turn(open bool, at *protocol.Place) {
	p.open, p.at, p.place, p.stayed = open, nil, protocol.Place{}, false
	if open && at != nil {
		p.at, p.place = at, *at
	}
	p.serial++
}

// try wakes Run, if it waits.
func (p *Panel) try() {
	select {
	case p.again <- struct{}{}:
	default:
	}
}

// Shown notes that the panel is on screen. serial is the one it was told. An old
// one is ignored, because the panel was closed or opened again meanwhile.
func (p *Panel) Shown(serial int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if serial == p.serial && p.open {
		p.onScreen = true
		p.Changed.Send()
	}
}

// Closed notes that the user has closed the panel.
func (p *Panel) Closed(serial int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if serial == p.serial && p.open {
		p.onScreen = false
		p.turn(false, nil)
		p.Changed.Send()
	}
}

// At notes where the user is in the panel. An old serial or number is ignored.
func (p *Panel) At(serial, number int64, place protocol.Place) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if serial == p.serial && p.open && number > p.number {
		p.number, p.place = number, place
	}
}

// Is says whether a process is the panel that pigeon started.
func (p *Panel) Is(pid int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pid > 0 && pid == p.pid
}

// Connected notes that the panel has connected and listens.
func (p *Panel) Connected() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ready = p.pid != 0
	p.Changed.Send()
}

// Trouble says why there is no panel, and counts how often the user should have
// been told so.
func (p *Panel) Trouble() (Trouble, Versions, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.trouble, p.versions, p.failures
}

// ended notes the end of the process, and says whether to start another.
func (p *Panel) ended() (again bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pid, p.ready, p.onScreen, p.number = 0, false, false, 0
	now := clock.Now()
	p.ends = append(slices.DeleteFunc(p.ends, func(t time.Time) bool { return now.Sub(t) > within }), now)
	defer p.Changed.Send()
	if len(p.ends) < tries {
		if p.open {
			p.crashedOpen(now)
		}
		return true
	}
	p.trouble, p.open = Failing, false
	p.serial++
	p.failures++
	return false
}

// crashedOpen lets an open panel come back where it was, unless it crashed a
// moment ago as well. p is locked.
func (p *Panel) crashedOpen(now time.Time) {
	if !p.crashed.IsZero() && now.Sub(p.crashed) <= within {
		p.turn(false, nil)
		p.stayed = true
	} else {
		at := p.place
		p.at = &at
	}
	p.crashed = now
}

// cant notes why the process wasn't started.
func (p *Panel) cant(trouble Trouble) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Someone who has asked for the panel is told.
	if p.open {
		p.open = false
		p.serial++
		p.failures++
	}
	// This one is told without being asked for.
	if trouble == Unwritten && p.trouble != Unwritten {
		p.failures++
	}
	p.trouble = trouble
	p.hasLooked()
	p.Changed.Send()
}

// found notes a Quickshell that can be started.
func (p *Panel) found(v Versions) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.trouble, p.versions = Fine, v
	p.hasLooked()
	p.Changed.Send()
}

// hasLooked wakes whoever waits for the look. p is locked.
func (p *Panel) hasLooked() {
	close(p.looked)
	p.looked = make(chan struct{})
}

func (p *Panel) noteVersions(v Versions) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.versions = v
}
