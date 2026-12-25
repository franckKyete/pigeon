// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// panelOpenedRequest is the panel saying that it is on screen. From now on the
// number is zero.
func (d *Daemon) panelOpenedRequest() server.Request {
	return server.Define("panel.opened", server.Panel, func(ctx context.Context, f protocol.PanelSerial) (any, error) {
		d.panel.Shown(f.Serial)
		d.syncMarks(ctx)
		return nil, nil
	})
}
