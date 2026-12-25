// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountMainRequest() server.Request {
	return server.Define("account.main", server.Command, func(ctx context.Context, f protocol.AccountChoice) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			id, err := readID(f.Account)
			if err != nil {
				return nil, err
			}
			return nil, m.SetMain(ctx, id)
		})
	})
}
