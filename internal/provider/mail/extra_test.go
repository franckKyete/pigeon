// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package mail

import (
	"context"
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
