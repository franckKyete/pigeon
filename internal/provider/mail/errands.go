// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"sync"

	"github.com/franckKyete/pigeon/internal/provider"
)

// errands are what others want done with what is stored. Only the connection
// that syncs touches that, so they are left here for it, as the threads are.
type errands struct {
	mu      sync.Mutex
	open    bool
	waiting []errand
	ready   chan struct{} // has a value while something waits
}

type errand struct {
	do   func(*syncer)
	done chan error
}

func newErrands() *errands { return &errands{ready: make(chan struct{}, 1)} }

// run has f done, and returns once what it changed is stored.
func (e *errands) run(ctx context.Context, f func(*syncer)) error {
	one := errand{f, make(chan error, 1)}
	e.mu.Lock()
	if !e.open {
		e.mu.Unlock()
		return offline()
	}
	e.waiting = append(e.waiting, one)
	note(e.ready)
	e.mu.Unlock()
	select {
	case err := <-one.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func offline() error { return unavailable(provider.ErrOffline) }

// start is called once the connection that syncs takes errands, and stop when it
// is gone.
func (e *errands) start() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.open = true
}

func (e *errands) stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.open = false
	for _, one := range e.waiting {
		one.done <- offline()
	}
	e.waiting = nil
}

func (e *errands) next() (errand, bool) {
	if e == nil {
		return errand{}, false // some tests run a syncer alone
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.waiting) == 0 {
		return errand{}, false
	}
	one := e.waiting[0]
	e.waiting = e.waiting[1:]
	return one, true
}

// serve does what waits.
func (y *syncer) serve(ctx context.Context) error {
	for {
		one, ok := y.errands.next()
		if !ok {
			return nil
		}
		one.do(y)
		var err error
		if y.index.changes() > 0 || y.followed {
			err = y.store(ctx, false)
		}
		if err != nil {
			one.done <- offline()
			return err
		}
		one.done <- nil
	}
}
