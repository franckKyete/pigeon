// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/panel"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

// panelToggleRequest opens or closes the panel.
func (d *Daemon) panelToggleRequest() server.Request {
	return server.Define("panel.toggle", server.Command, func(ctx context.Context, _ server.NoFields) (any, error) {
		open, trouble := d.panel.Toggle(ctx)
		if trouble != panel.Fine {
			_, v, _ := d.panel.Trouble()
			return nil, &protocol.Error{Kind: protocol.NotSupported, Text: troubleText(trouble, v)}
		}
		d.syncMarks(ctx)
		return protocol.PanelToggled{Open: open}, nil
	})
}
