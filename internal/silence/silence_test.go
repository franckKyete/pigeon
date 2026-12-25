// SPDX-License-Identifier: GPL-3.0-only

package silence

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	_ "time/tzdata"

	"github.com/franckKyete/pigeon/internal/prefs"
)

func TestQuietHours(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	const layout = "2006-01-02 15:04"
	night := func(days ...time.Weekday) (h [7]prefs.Span) {
		for _, d := range days {
			h[d] = prefs.Span{From: 22 * 60, To: 7 * 60}
		}
		return h
	}
	var always, twoDays [7]prefs.Span
	for d := range always {
		always[d] = prefs.Span{From: 0, To: 24 * 60}
	}
	twoDays[time.Saturday] = prefs.Span{From: 12 * 60, To: 24 * 60}
	twoDays[time.Sunday] = prefs.Span{From: 0, To: 24 * 60}
	twoDays[time.Monday] = prefs.Span{From: 0, To: 6 * 60}
	saturday := night(time.Saturday)
	early := [7]prefs.Span{time.Saturday: {From: 22 * 60, To: 150}} // until 02:30
	for _, c := range []struct {
		hours       [7]prefs.Span
		now         string
		from, until string // empty if it isn't quiet
	}{
		{night(time.Monday), "2026-12-21 21:59", "", ""}, // a Monday
		{night(time.Monday), "2026-12-21 22:00", "2026-12-21 22:00", "2026-12-22 07:00"},
		{night(time.Monday), "2026-12-22 06:59", "2026-12-21 22:00", "2026-12-22 07:00"},
		{night(time.Monday), "2026-12-22 07:00", "", ""},
		{night(time.Monday), "2026-12-22 23:00", "", ""},
		{night(time.Sunday), "2027-01-01 01:00", "", ""}, // a Friday
		{night(time.Thursday), "2027-01-01 01:00", "2026-12-31 22:00", "2027-01-01 07:00"},
		{twoDays, "2026-12-26 13:00", "2026-12-26 12:00", "2026-12-28 06:00"},
		{twoDays, "2026-12-27 13:00", "2026-12-27 00:00", "2026-12-28 06:00"},
		{always, "2026-12-26 13:00", "2026-12-26 00:00", "never"},
		// The night to 28 March 2027 is an hour shorter, and the one to 25 October
		// 2026 an hour longer.
		{saturday, "2027-03-28 06:59", "2027-03-27 22:00", "2027-03-28 07:00"},
		{saturday, "2027-03-28 07:00", "", ""},
		{saturday, "2026-10-25 06:59", "2026-10-24 22:00", "2026-10-25 07:00"},
		{early, "2027-03-28 01:59", "2027-03-27 22:00", "2027-03-28 03:30"}, // 02:30 doesn't exist
	} {
		now, err := time.ParseInLocation(layout, c.now, berlin)
		if err != nil {
			t.Fatal(err)
		}
		s, ok := during(c.hours, now)
		from, until := "", ""
		if ok {
			from, until = s.from.Format(layout), "never"
			if !s.until.IsZero() {
				until = s.until.Format(layout)
			}
		}
		if from != c.from || until != c.until {
			t.Errorf("at %s: from %q until %q, want %q and %q", c.now, from, until, c.from, c.until)
		}
	}

	// In the longer night, half past two comes twice. The quiet hours end once.
	start := time.Date(2026, 10, 24, 22, 0, 0, 0, berlin)
	ends := 0
	for m := range 9 * 60 {
		_, a := during(early, start.Add(time.Duration(m)*time.Minute))
		_, b := during(early, start.Add(time.Duration(m+1)*time.Minute))
		if a && !b {
			ends++
		}
	}
	if ends != 1 {
		t.Errorf("the quiet hours end %d times", ends)
	}
}

func TestNext(t *testing.T) {
	for now, want := range map[int]time.Time{
		7: time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC), 8: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC), 23: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
	} {
		if got := Next(time.Date(2026, 12, 31, now, 0, 0, 0, time.UTC), 8, 0); !got.Equal(want) {
			t.Errorf("at %d: %v", now, got)
		}
	}
}

type memory struct{ text string }

func (m *memory) Silence(context.Context) (string, error)         { return m.text, nil }
func (m *memory) SetSilence(_ context.Context, text string) error { m.text = text; return nil }

func TestPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hours atomic.Pointer[[7]prefs.Span]
		hours.Store(new([7]prefs.Span))
		store := &memory{}
		open := func() (*Silence, func()) {
			s, err := New(t.Context(), store, func() [7]prefs.Span { return *hours.Load() })
			if err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(t.Context())
			go s.Run(ctx, nil)
			synctest.Wait()
			return s, func() { stop(); synctest.Wait() }
		}
		check := func(what string, s *Silence, silent, paused bool, began, until time.Time) {
			t.Helper()
			synctest.Wait()
			if got := s.Now(); got.Silent != silent || got.Paused != paused || !got.Began.Equal(began) || !got.Until.Equal(until) {
				t.Errorf("%s: %+v", what, got)
			}
		}
		never := time.Time{}
		s, stop := open()
		check("at first", s, false, false, never, never)

		start := time.Now()
		hour := start.Add(time.Hour)
		if err := s.Pause(t.Context(), hour); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Minute)
		check("paused", s, true, true, start, hour)
		stop()
		s, stop = open()
		check("after a restart", s, true, true, start, hour)

		// The quiet hours begin before the pause ends, and go on.
		now := time.Now()
		from := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute()+10, 0, 0, now.Location())
		var quiet [7]prefs.Span
		quiet[now.Weekday()] = prefs.Span{From: from.Hour()*60 + from.Minute(), To: from.Hour()*60 + from.Minute() + 120}
		hours.Store(&quiet)
		time.Sleep(31 * time.Minute)
		check("quiet hours take over", s, true, false, start, from.Add(2*time.Hour))
		s.Resume(t.Context())
		check("resuming doesn't end them", s, true, false, start, from.Add(2*time.Hour))

		changed := make(chan time.Time, 1)
		go func() {
			for s.Now().Silent {
				time.Sleep(time.Second)
			}
			changed <- time.Now()
		}()
		if at := <-changed; at.Sub(from.Add(2*time.Hour)) > 2*time.Second {
			t.Errorf("it ended at %v", at)
		}
		check("over, but not told", s, false, false, start, never)
		if err := s.Over(t.Context(), s.Now().Began); err != nil {
			t.Fatal(err)
		}
		check("told", s, false, false, never, never)

		s.Pause(t.Context(), never)
		time.Sleep(1000 * time.Hour)
		if now := s.Now(); !now.Paused || !now.Until.IsZero() {
			t.Errorf("an endless pause ended: %+v", now)
		}
		stop()
	})
}

func TestUnreadablePause(t *testing.T) {
	s, err := New(t.Context(), &memory{"from the future"}, func() (h [7]prefs.Span) { return h })
	if err != nil || s.Now().Silent {
		t.Errorf("got %+v, %v", s, err)
	}
}

// A popup that is finished just when a pause begins doesn't end that silence.
func TestOverComesLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := New(t.Context(), &memory{}, func() (h [7]prefs.Span) { return h })
		if err != nil {
			t.Fatal(err)
		}
		before := s.Now().Began
		if err := s.Pause(t.Context(), time.Time{}); err != nil {
			t.Fatal(err)
		}
		first := s.Now().Began
		for _, began := range []time.Time{before, first} {
			if err := s.Over(t.Context(), began); err != nil || !s.Now().Began.Equal(first) {
				t.Errorf("the pause that began at %v is forgotten: %+v, %v", first, s.Now(), err)
			}
		}

		// It ends and another begins before the summary of the first is finished.
		s.Resume(t.Context())
		time.Sleep(time.Minute)
		if err := s.Over(t.Context(), before); err != nil || !s.Now().Began.Equal(first) {
			t.Errorf("a silence that nobody was told about is over: %+v, %v", s.Now(), err)
		}
		if err := s.Over(t.Context(), first); err != nil || !s.Now().Began.IsZero() {
			t.Errorf("it isn't over: %+v, %v", s.Now(), err)
		}
	})
}
