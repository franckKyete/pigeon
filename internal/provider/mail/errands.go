// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"slices"
	"sync"

	"github.com/franckKyete/pigeon/internal/provider"
)

// errands are what others want done by a connection that only one goroutine
// uses, so they are left here for it: what is stored is touched by the
// connection that syncs, and a server's own search runs on the second one.
type errands[T any] struct {
	mu      sync.Mutex
	open    bool
	waiting []errand[T]
	ready   chan struct{} // has a value while something waits
}

type errand[T any] struct {
	do   func(T)
	done chan error
}

func newErrands[T any]() *errands[T] { return &errands[T]{ready: make(chan struct{}, 1)} }

// run has f done, and returns once what it changed is stored. f isn't running
// any more once it returns, and never will be if ctx ended first.
func (e *errands[T]) run(ctx context.Context, f func(T)) error {
	one := errand[T]{f, make(chan error, 1)}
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
		if !e.withdraw(one) {
			<-one.done // it is being done, and writes what the caller reads
		}
		return ctx.Err()
	}
}

// withdraw drops an errand that nobody has taken up yet.
func (e *errands[T]) withdraw(one errand[T]) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	before := len(e.waiting)
	e.waiting = slices.DeleteFunc(e.waiting, func(other errand[T]) bool { return other.done == one.done })
	return len(e.waiting) < before
}

func offline() error { return unavailable(provider.ErrOffline) }

// start is called once the connection takes errands, and stop when it is gone.
func (e *errands[T]) start() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.open = true
}

func (e *errands[T]) stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.open = false
	for _, one := range e.waiting {
		one.done <- offline()
	}
	e.waiting = nil
}

func (e *errands[T]) next() (errand[T], bool) {
	if e == nil {
		return errand[T]{}, false // some tests run a syncer alone
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.waiting) == 0 {
		return errand[T]{}, false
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
