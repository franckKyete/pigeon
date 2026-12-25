// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountAddRequest() server.Request {
	return server.Define("account.add", server.Command, func(ctx context.Context, f protocol.AccountSettings) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			a, err := m.Add(ctx, f.Settings, asking(ctx))
			if err != nil {
				return nil, err
			}
			logs.Info("an account was added", logs.Account(int64(a.ID)))
			return describe(a), nil
		})
	})
}
