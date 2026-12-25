// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/tray"
)

// stateOffline says that an account has been offline for so long that the user
// should know.
const stateOffline = "offline"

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
		b.Tooltip += "\n" + who + " since " + since.Format("15:04")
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
	changed, stop := signal.Listen(&o.marks.Changed, &o.engine.Changed, &o.accounts.Changed)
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

// showTray runs the tray icon. Until there is a panel, a click only sets the
// number to zero.
func (d *Daemon) showTray(ctx context.Context, quit func()) {
	changed, stop := d.listenToBadge()
	defer stop()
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
			if slices.Contains(b.States, stateNeedsYou) {
				last.Mark = tray.Warning
			}
			return last
		},
		Click: func() {
			open, err := d.data.get()
			if err == nil {
				err = open.marks.Clear(ctx)
			}
			if err != nil && ctx.Err() == nil {
				logs.Warn("setting the number to zero failed", logs.Err(err))
			}
		},
		Quit: func() {
			logs.Info("asked to quit")
			quit()
		},
	}.Run(ctx)
}
