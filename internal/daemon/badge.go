// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/panel"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/silence"
	"github.com/franckKyete/pigeon/internal/tray"
)

// stateOffline says that an account has been offline for so long that the user
// should know.
const stateOffline = "offline"

// stateSilent says that popups wait.
const stateSilent = "silent"

// stateNeedsYou says that an account has stopped until the user does something.
const stateNeedsYou = "needs_you"

// badge is what the tray icon and the bar show.
func (d *Daemon) badge(ctx context.Context) (protocol.Badge, error) {
	b := protocol.Badge{ID: "badge", States: []string{}}
	open, err := d.data.get()
	if err != nil {
		b.Tooltip = err.Error()
		return b, nil
	}
	if b.Number, err = open.marks.Count(ctx); err != nil {
		return b, err
	}
	switch b.Number {
	case 0:
		b.Tooltip = "No new messages"
	case 1:
		b.Tooltip = "1 new message"
	default:
		b.Tooltip = fmt.Sprintf("%d new messages", b.Number)
	}
	offline, stopped, all, since := 0, 0, 0, time.Time{}
	for _, s := range open.engine.States() {
		all++
		if s.NeedsYou() {
			stopped++
		}
		if s.Offline() {
			if offline++; offline == 1 || s.Since.Before(since) {
				since = s.Since
			}
		}
	}
	if offline > 0 {
		b.States = append(b.States, stateOffline)
		who := "Offline"
		if all > 1 {
			who = fmt.Sprintf("%d of %d accounts offline", offline, all)
		}
		b.Tooltip += "\n" + who + " since " + moment(since)
	}
	if s := describeSilence(open.silence.Now()); s.Text != "" {
		b.States = append(b.States, stateSilent)
		b.Tooltip += "\n" + s.Text
	}
	if t, _, _ := d.panel.Trouble(); t != panel.Fine && t != panel.NoSession {
		b.Tooltip += "\nThe panel doesn't start: pigeon status"
	}
	if d.panel.StayedClosed() {
		b.Tooltip += "\nThe panel crashed twice and stays closed"
	}
	if stopped > 0 {
		b.States = append(b.States, stateNeedsYou)
		who := "The account has stopped"
		if all > 1 {
			who = fmt.Sprintf("%d of %d accounts stopped", stopped, all)
		}
		b.Tooltip += "\n" + who + " and needs you: pigeon status"
	}
	return b, nil
}

// followBadge passes on everything that can change the badge.
func (d *Daemon) followBadge(ctx context.Context, o *opened) {
	changed, stop := signal.Listen(&o.marks.Changed, &o.engine.Changed, &o.accounts.Changed, &o.silence.Changed)
	defer stop()
	for {
		d.badgeChanged.Send()
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}

func (d *Daemon) listenToBadge() (changed <-chan struct{}, stop func()) {
	return signal.Listen(&d.badgeChanged, &d.data.changed)
}

func (d *Daemon) badgeWatch() server.Watch {
	return server.DefineWatch("badge", server.Command, func(context.Context, server.NoFields) (server.Live, error) {
		changed, stop := d.listenToBadge()
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			b, err := d.badge(ctx)
			return server.Rows{List: []server.Row{{ID: b.ID, Value: b}}}, err
		}}, nil
	})
}

// showTray runs the tray icon. A click opens or closes the panel.
func (d *Daemon) showTray(ctx context.Context, quit func()) {
	changed, stop := d.listenToBadge()
	defer stop()
	pauseUntil := func(end func(now time.Time) time.Time) func() {
		return func() {
			if _, err := d.pause(ctx, end(clock.Now())); err != nil && ctx.Err() == nil {
				logs.Warn("pausing failed", logs.Err(err))
			}
		}
	}
	var last tray.State
	tray.Tray{
		Changed: changed,
		Look: func() tray.State {
			b, err := d.badge(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logs.Warn("reading the number failed", logs.Err(err))
				}
				return last
			}
			last = tray.State{Number: b.Number, Dimmed: slices.Contains(b.States, stateOffline), Tooltip: b.Tooltip}
			switch {
			case slices.Contains(b.States, stateNeedsYou):
				last.Mark = tray.Warning
			case slices.Contains(b.States, stateSilent):
				last.Mark = tray.Silent
			}
			return last
		},
		Click: func() { d.clickPanel(ctx) },
		Menu: []tray.Item{
			{Label: "Pause for 1 hour", Do: pauseUntil(func(now time.Time) time.Time { return now.Add(time.Hour) })},
			{Label: "Pause until 08:00", Do: pauseUntil(func(now time.Time) time.Time { return silence.Next(now, 8, 0) })},
			{Label: "Pause until resumed", Do: pauseUntil(func(time.Time) time.Time { return time.Time{} })},
			{Label: "Resume", Do: func() {
				if _, err := d.resume(ctx); err != nil && ctx.Err() == nil {
					logs.Warn("resuming failed", logs.Err(err))
				}
			}},
			{Label: "Quit", Do: func() {
				logs.Info("asked to quit")
				quit()
			}},
		},
	}.Run(ctx)
}
