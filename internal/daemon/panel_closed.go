// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// panelClosedRequest is the panel saying that the user has closed it.
func (d *Daemon) panelClosedRequest() server.Request {
	return server.Define("panel.closed", server.Panel, func(ctx context.Context, f protocol.PanelSerial) (any, error) {
		d.panel.Closed(f.Serial)
		d.syncMarks(ctx)
		return nil, nil
	})
}
