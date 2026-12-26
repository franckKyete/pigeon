// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
)

// panelWatch tells the panel whether it should be on screen.
func (d *Daemon) panelWatch() server.Watch {
	return server.DefineWatch("panel", server.Panel, func(context.Context, server.NoFields) (server.Live, error) {
		changed, stop := signal.Listen(&d.panel.Changed, &d.prefs.used)
		d.panel.Connected()
		return server.Live{Changed: changed, Stop: stop, Read: func(context.Context) (server.Rows, error) {
			open, serial, at := d.panel.State()
			row := protocol.PanelRow{ID: "panel", Open: open, Serial: serial, At: at, Client: "aerc"}
			if now, _ := d.prefs.get(); len(now.Command) > 0 {
				row.Client = "your mail program"
			}
			return server.Rows{List: []server.Row{{ID: row.ID, Value: row}}}, nil
		}}, nil
	})
}
