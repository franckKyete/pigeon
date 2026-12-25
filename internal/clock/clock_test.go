// SPDX-License-Identifier: GPL-3.0-only

package clock

import (
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	near := func(got, want time.Duration) bool { return got > want-want/10 && got < want+want/2+20*time.Millisecond }
	if d := time.Since(Now()); d > time.Second || d < -time.Second {
		t.Errorf("the clock is off by %v", d)
	}
	asleep := Slept()
	PretendSleep(time.Hour)
	if d := Now().Sub(time.Now()); d < 59*time.Minute {
		t.Errorf("after sleeping an hour, %v have passed", d)
	}
	if d := Slept() - asleep; !near(d, time.Hour) {
		t.Errorf("slept %v", d)
	}
	Speed(100)
	defer Speed(1)
	before, real := Now(), time.Now()
	Sleep(t.Context(), 5*time.Second)
	if d := time.Since(real); !near(d, 50*time.Millisecond) {
		t.Errorf("5 seconds took %v", d)
	}
	if d := Now().Sub(before); d < 5*time.Second || d > 20*time.Second {
		t.Errorf("5 seconds were %v", d)
	}
}
