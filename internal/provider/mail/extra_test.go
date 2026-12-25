// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package mail

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/weak"
)

// Two connections can sign in at the same moment, such as after the network came
// back. A refused password is still sent once.
func TestGate(t *testing.T) {
	run := func() (sent int) {
		g := newGate()
		first, answer := make(chan struct{}), make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			g.signIn(t.Context(), func() error {
				close(first)
				<-answer
				return provider.ErrSignIn
			})
		}()
		<-first
		second := make(chan int)
		go func() {
			n := 0
			g.signIn(context.Background(), func() error { n++; return provider.ErrSignIn })
			second <- n
		}()
		select {
		case n := <-second: // it didn't wait for the answer
			close(answer)
			<-done
			return 1 + n
		case <-time.After(50 * time.Millisecond):
		}
		close(answer)
		<-done
		return 1 + <-second
	}
	if n := run(); n != 1 {
		t.Errorf("sent %d times", n)
	}
	weak.Switch(weak.OneSignIn)
	defer weak.Switch("")
	if run() == 1 {
		t.Errorf("the test passes although %q is switched off", weak.OneSignIn)
	}
}

// A connection that syncs doesn't wait for another one's sign-in, but a password
// that is refused soon enough isn't sent again.
func TestGateLetsSyncFirst(t *testing.T) {
	for _, sends := range []bool{false, true} {
		g := newGate()
		started, stopped, answer := make(chan struct{}), make(chan struct{}), make(chan error)
		go g.signInBehind(context.Background(), func() { close(stopped) }, func(sending func() error) error {
			if sends {
				sending()
			}
			close(started)
			select {
			case <-stopped:
				return context.Canceled
			case err := <-answer:
				return err
			}
		})
		<-started
		if sends {
			time.AfterFunc(100*time.Millisecond, func() { answer <- provider.ErrSignIn })
		}
		before, ran := time.Now(), false
		err := g.signIn(t.Context(), func() error { ran = true; return nil })
		if sends && (ran || !errors.Is(err, provider.ErrSignIn)) {
			t.Errorf("the password was sent again: %v", err)
		}
		if !sends && (!ran || time.Since(before) > time.Second) {
			t.Errorf("it waited %v: %v", time.Since(before), err)
		}
	}
}
