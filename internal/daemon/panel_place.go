// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// panelPlaceRequest is the panel saying where the user is, to come back there
// after a crash.
func (d *Daemon) panelPlaceRequest() server.Request {
	return server.Define("panel.place", server.Panel, func(_ context.Context, f protocol.PanelPlace) (any, error) {
		d.panel.At(f.Serial, f.Number, f.Place)
		return nil, nil
	})
}
