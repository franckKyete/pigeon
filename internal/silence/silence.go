// SPDX-License-Identifier: GPL-3.0-only

// Package silence knows when popups have to wait: during a pause that the user
// asked for, and during the quiet hours in the settings.
package silence

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/prefs"
	"github.com/franckKyete/pigeon/internal/signal"
)

// lookEvery limits how late the end of a silence is noticed after the computer
// slept, because timers stop during sleep.
const lookEvery = 30 * time.Second

// State is the silence at one moment.
type State struct {
	Silent bool
	Paused bool      // by the user, else it is quiet hours
	Until  time.Time // zero if nobody knows
	// Began is when the last silence began, until Over is called for it. It is zero if
	// there was none.
	Began time.Time
}

// Store keeps a text for a silence, so that it survives a restart.
type Store interface {
	Silence(ctx context.Context) (string, error)
	SetSilence(ctx context.Context, text string) error
}

// Silence is ready to use after New.
type Silence struct {
	// Changed is sent when a silence begins, ends or changes.
	Changed signal.Signal

	store Store
	hours func() [7]prefs.Span

	mu   sync.Mutex
	kept kept
	loud time.Time // when it was last seen that nothing is silent
}

// kept is what is stored.
type kept struct {
	Paused bool      `json:"paused,omitempty"`
	Since  time.Time `json:"since,omitzero"` // of the pause
	Until  time.Time `json:"until,omitzero"` // of the pause, zero until resumed
	Began  time.Time `json:"began,omitzero"` // of the silence, with quiet hours
}

// New reads what was stored. hours returns the quiet hours in use.
func New(ctx context.Context, store Store, hours func() [7]prefs.Span) (*Silence, error) {
	s := &Silence{store: store, hours: hours}
	text, err := store.Silence(ctx)
	if err != nil {
		return nil, err
	}
	if text != "" {
		if err := json.Unmarshal([]byte(text), &s.kept); err != nil {
			// Popups that come too early are better than no mail at all.
			logs.Warn("the stored pause can't be read", logs.Err(err))
			s.kept = kept{}
		}
	}
	return s, nil
}

// Run notices when silences begin and end, until ctx ends. changed gets a value
// when the quiet hours may be others.
func (s *Silence) Run(ctx context.Context, changed <-chan struct{}) {
	var before State
	for {
		if err := s.note(ctx); err != nil && ctx.Err() == nil {
			logs.Warn("remembering a silence failed", logs.Err(err))
		}
		now := s.Now()
		if now != before {
			if now.Silent != before.Silent {
				if now.Silent {
					logs.Info("popups wait from now on")
				} else {
					logs.Info("popups are shown again")
				}
			}
			before = now
			s.Changed.Send()
		}
		pause := lookEvery
		if now.Silent && !now.Until.IsZero() {
			pause = min(pause, max(now.Until.Sub(clock.Now()), 0)+10*time.Millisecond)
		} else if next, ok := begins(s.hours(), clock.Now()); ok {
			pause = min(pause, next.Sub(clock.Now())+10*time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-clock.After(pause):
		}
	}
}

// note stores when a silence began.
func (s *Silence) note(ctx context.Context) error {
	return s.change(ctx, s.begin)
}

// begin sets when the current silence began, unless that is known.
func (s *Silence) begin(k *kept, now time.Time) {
	quiet, isQuiet := during(s.hours(), now)
	switch {
	case !k.Began.IsZero():
	case k.Paused:
		k.Began = k.Since
	case isQuiet:
		// Quiet hours that were only just set begin now, not at their start.
		if k.Began = quiet.from; s.loud.After(quiet.from) {
			k.Began = s.loud.Round(0)
		}
	}
	if !k.Paused && !isQuiet {
		s.loud = now
	}
}

// change stores a change, and first ends a pause whose time is over.
func (s *Silence) change(ctx context.Context, f func(*kept, time.Time)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, now := s.kept, clock.Now()
	if next.Paused && !next.Until.IsZero() && !now.Before(next.Until) {
		next.Paused, next.Since, next.Until = false, time.Time{}, time.Time{}
	}
	f(&next, now)
	if next == s.kept {
		return nil
	}
	text, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := s.store.SetSilence(ctx, string(text)); err != nil {
		return err
	}
	s.kept = next
	return nil
}

// Pause begins a pause, or changes the end of the one there is. Without an end it
// lasts until Resume.
func (s *Silence) Pause(ctx context.Context, until time.Time) error {
	err := s.change(ctx, func(k *kept, now time.Time) {
		if !k.Paused {
			k.Paused, k.Since = true, now.Round(0)
			if k.Began.IsZero() {
				k.Began = k.Since
			}
		}
		k.Until = until.Round(0)
	})
	s.Changed.Send()
	return err
}

// Resume ends a pause. Quiet hours go on.
func (s *Silence) Resume(ctx context.Context) error {
	err := s.change(ctx, func(k *kept, _ time.Time) { k.Paused, k.Since, k.Until = false, time.Time{}, time.Time{} })
	s.Changed.Send()
	return err
}

// Over is called once the user was told about what came during a silence, which
// began at the given time. If another one has begun meanwhile, its own start is kept.
func (s *Silence) Over(ctx context.Context, began time.Time) error {
	return s.change(ctx, func(k *kept, now time.Time) {
		if k.Began.Equal(began) {
			k.Began = time.Time{}
			s.begin(k, now)
		}
	})
}

// Now is the current state.
func (s *Silence) Now() State {
	s.mu.Lock()
	k := s.kept
	s.mu.Unlock()
	now := clock.Now()
	if k.Paused && (k.Until.IsZero() || now.Before(k.Until)) {
		return State{Silent: true, Paused: true, Until: k.Until, Began: k.Began}
	}
	if span, ok := during(s.hours(), now); ok {
		return State{Silent: true, Until: span.until, Began: k.Began}
	}
	return State{Began: k.Began}
}
