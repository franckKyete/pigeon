// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/version"
)

func (d *Daemon) statusRequest() server.Request {
	return server.Define("status", server.Command, func(context.Context, server.NoFields) (any, error) {
		return protocol.Status{
			Version:  version.String(),
			Format:   protocol.Format,
			Started:  protocol.Millis(d.started),
			Problems: []protocol.Problem{},
		}, nil
	})
}
