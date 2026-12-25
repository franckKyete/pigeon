// SPDX-License-Identifier: GPL-3.0-only

package silence

import (
	"time"

	"github.com/franckKyete/pigeon/internal/prefs"
)

// span is one stretch of quiet hours. until is zero if they never end.
type span struct{ from, until time.Time }

// on returns the quiet hours that start on a day. Working with real moments keeps
// them whole when the clocks change between summer and winter time.
func on(hours [7]prefs.Span, year int, month time.Month, day int, zone *time.Location) (s span, ok bool) {
	h := hours[time.Date(year, month, day, 12, 0, 0, 0, zone).Weekday()]
	if h == (prefs.Span{}) {
		return s, false
	}
	at := func(day, minutes int) time.Time {
		return time.Date(year, month, day, minutes/60, minutes%60, 0, 0, zone)
	}
	s = span{at(day, h.From), at(day, h.To)}
	if h.To < h.From {
		s.until = at(day+1, h.To)
	}
	return s, true
}

// during returns the quiet hours around a moment. If more follow without a
// gap, until is the end of the last ones.
func during(hours [7]prefs.Span, now time.Time) (s span, ok bool) {
	one := func(t time.Time) (found span, ok bool) {
		year, month, day := t.Date()
		for _, d := range []int{day - 1, day} {
			if s, set := on(hours, year, month, d, t.Location()); set && !t.Before(s.from) && t.Before(s.until) &&
				(!ok || s.until.After(found.until)) {
				found, ok = s, true
			}
		}
		return found, ok
	}
	if s, ok = one(now); !ok {
		return s, false
	}
	for range 8 { // more than a week of it never ends
		next, more := one(s.until)
		if !more {
			return s, true
		}
		s.until = next.until
	}
	s.until = time.Time{}
	return s, true
}

// begins returns when the next quiet hours start, today or tomorrow.
func begins(hours [7]prefs.Span, now time.Time) (time.Time, bool) {
	year, month, day := now.Date()
	for _, d := range []int{day, day + 1} {
		if s, ok := on(hours, year, month, d, now.Location()); ok && s.from.After(now) {
			return s.from, true
		}
	}
	return time.Time{}, false
}

// Next returns the next moment at which clocks show a time of the day.
func Next(now time.Time, hour, minute int) time.Time {
	year, month, day := now.Date()
	t := time.Date(year, month, day, hour, minute, 0, 0, now.Location())
	if !t.After(now) {
		t = time.Date(year, month, day+1, hour, minute, 0, 0, now.Location())
	}
	return t
}
