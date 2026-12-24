// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountCheckRequest() server.Request {
	return server.Define("account.check", server.Command, func(ctx context.Context, f protocol.AccountSettings) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			return nil, m.Check(ctx, f.Settings, asking(ctx))
		})
	})
}
