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

// Listen returns a channel that gets a value after changes, until stop is called.
func (s *Signal) Listen() (changed <-chan struct{}, stop func()) {
	c := make(chan struct{}, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listeners == nil {
		s.listeners = map[chan struct{}]bool{}
	}
	s.listeners[c] = true
	return c, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.listeners, c)
	}
}
