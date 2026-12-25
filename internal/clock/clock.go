// SPDX-License-Identifier: GPL-3.0-only

// Package clock is the only place that pigeon asks for the time. Tests can make
// it run faster and let the computer seem to sleep, so that no test waits.
package clock

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// The test build takes its speed from here, and sleeps for this long at each
// SIGUSR1.
const (
	SpeedVariable = "PIGEON_CLOCK_SPEED"
	SleepVariable = "PIGEON_CLOCK_SLEEP"
)

// setting is how a test has changed the clock.
type setting struct {
	from  time.Time // real time at which the setting began
	now   time.Time // what the clock showed then
	speed float64
	slept time.Duration
}

var (
	mu      sync.RWMutex
	current = setting{speed: 1}
)

// Now is the current time.
func Now() time.Time {
	mu.RLock()
	defer mu.RUnlock()
	return current.at(time.Now())
}

func (s setting) at(real time.Time) time.Time {
	if s.from.IsZero() {
		return real.Add(s.slept)
	}
	return s.now.Add(time.Duration(float64(real.Sub(s.from)) * s.speed))
}

// Real is how long a duration of this clock really takes. It is for time limits
// that the system keeps, such as those of connections.
func Real(d time.Duration) time.Duration {
	mu.RLock()
	defer mu.RUnlock()
	return time.Duration(float64(d) / current.speed)
}

// After is like time.After. Like all of Go's timers, it stops while the computer
// sleeps.
func After(d time.Duration) <-chan time.Time { return time.After(Real(d)) }

// Sleep waits, or returns ctx's error if that ends first.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(Real(d))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ShortSleep is the shortest sleep that counts. The two clocks are never read at
// quite the same moment.
const ShortSleep = 2 * time.Second

// Slept is how long the computer has been asleep since it started.
func Slept() time.Duration {
	mu.RLock()
	defer mu.RUnlock()
	var with, without unix.Timespec
	if unix.ClockGettime(unix.CLOCK_BOOTTIME, &with) != nil || unix.ClockGettime(unix.CLOCK_MONOTONIC, &without) != nil {
		return current.slept
	}
	return time.Duration(with.Nano()-without.Nano()) + current.slept
}

// Speed makes the clock run faster. Only tests call it.
func Speed(times float64) {
	mu.Lock()
	defer mu.Unlock()
	real := time.Now()
	current = setting{from: real, now: current.at(real), speed: times, slept: current.slept}
}

// PretendSleep lets time pass without any timer noticing, as when the computer
// sleeps. Only tests call it.
func PretendSleep(d time.Duration) {
	mu.Lock()
	defer mu.Unlock()
	current.now = current.now.Add(d)
	current.slept += d
}
