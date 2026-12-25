// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountSetRequest() server.Request {
	return server.Define("account.set", server.Command, func(ctx context.Context, f protocol.AccountChange) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			id, err := readID(f.Account)
			if err != nil {
				return nil, err
			}
			a, err := m.Set(ctx, id, f.Settings, asking(ctx))
			if err != nil {
				return nil, err
			}
			logs.Info("an account was changed", logs.Account(int64(a.ID)))
			return describe(a), nil
		})
	})
}
