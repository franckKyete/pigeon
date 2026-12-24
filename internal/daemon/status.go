// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/version"
)

func (d *Daemon) statusRequest() server.Request {
	return server.Define("status", server.Command, func(ctx context.Context, _ server.NoFields) (any, error) {
		problems, err := d.data.problems(ctx)
		if err != nil {
			return nil, err
		}
		states, err := d.accountStates(ctx)
		if err != nil {
			return nil, err
		}
		return protocol.Status{
			Version:  version.String(),
			Format:   protocol.Format,
			Started:  protocol.Millis(d.started),
			Problems: append(append([]protocol.Problem{}, problems...), d.prefs.problems()...),
			Accounts: states,
		}, nil
	})
}
