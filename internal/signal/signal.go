// SPDX-License-Identifier: GPL-3.0-only

// Package signal tells several listeners that something changed. It never says
// what, so a listener that was busy misses nothing by looking once.
package signal

import "sync"

// Signal is ready to use as its zero value.
type Signal struct {
	mu        sync.Mutex
	listeners map[chan struct{}]bool
}

// Send wakes every listener and never waits.
func (s *Signal) Send() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.listeners {
		select {
		case c <- struct{}{}:
		default: // it hasn't looked since the last time
		}
	}
}

// Listen returns a channel that gets a value after changes to any of the signals,
// until stop is called.
func Listen(signals ...*Signal) (changed <-chan struct{}, stop func()) {
	c := make(chan struct{}, 1)
	for _, s := range signals {
		s.mu.Lock()
		if s.listeners == nil {
			s.listeners = map[chan struct{}]bool{}
		}
		s.listeners[c] = true
		s.mu.Unlock()
	}
	return c, func() {
		for _, s := range signals {
			s.mu.Lock()
			delete(s.listeners, c)
			s.mu.Unlock()
		}
	}
}
