// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/silence"
)

// maxPause is longer than anyone plans. Without a time, a pause never ends.
const maxPause = 366 * 24 * 60

func (d *Daemon) pauseRequest() server.Request {
	return server.Define("pause", server.Command, func(ctx context.Context, f protocol.PauseFields) (any, error) {
		until := time.Time{}
		switch {
		case f.Minutes < 0 || f.Minutes > maxPause || f.Minutes > 0 && f.Until != "":
			return nil, &protocol.Error{Kind: protocol.BadRequest, Text: "A pause lasts from 1 minute to a year, or until a time"}
		case f.Minutes > 0:
			until = clock.Now().Add(time.Duration(f.Minutes) * time.Minute)
		case f.Until != "":
			t, err := time.Parse("15:04", f.Until)
			if err != nil || len(f.Until) != 5 {
				return nil, &protocol.Error{Kind: protocol.BadRequest, Text: "Write the time with four digits, such as 08:00"}
			}
			until = silence.Next(clock.Now(), t.Hour(), t.Minute())
		}
		return d.pause(ctx, until)
	})
}

func (d *Daemon) resumeRequest() server.Request {
	return server.Define("resume", server.Command, func(ctx context.Context, _ server.NoFields) (any, error) {
		return d.resume(ctx)
	})
}

func (d *Daemon) pause(ctx context.Context, until time.Time) (s protocol.Silence, err error) {
	open, err := d.data.get()
	if err != nil {
		return s, err
	}
	if err := open.silence.Pause(ctx, until); err != nil {
		return s, err
	}
	logs.Info("paused")
	return describeSilence(open.silence.Now()), nil
}

func (d *Daemon) resume(ctx context.Context) (s protocol.Silence, err error) {
	open, err := d.data.get()
	if err != nil {
		return s, err
	}
	if err := open.silence.Resume(ctx); err != nil {
		return s, err
	}
	logs.Info("resumed")
	return describeSilence(open.silence.Now()), nil
}

func describeSilence(s silence.State) protocol.Silence {
	if !s.Silent {
		return protocol.Silence{}
	}
	what, p := "Quiet hours", protocol.Silence{Paused: s.Paused}
	if s.Paused {
		what = "Paused"
	}
	if !s.Until.IsZero() {
		p.Until = protocol.Millis(s.Until)
		what += " until " + moment(s.Until)
	} else if s.Paused {
		what += " until resumed"
	}
	p.Text = what
	return p
}

// moment is a time as short as it can be understood: with the day if it isn't
// within a day from now.
func moment(t time.Time) string {
	if d := t.Sub(clock.Now()); d > 24*time.Hour || d < -24*time.Hour {
		return t.Format("Mon 2 Jan 15:04")
	}
	return t.Format("15:04")
}
