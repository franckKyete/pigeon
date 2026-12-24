// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountRemoveRequest() server.Request {
	return server.Define("account.remove", server.Command, func(ctx context.Context, f protocol.AccountChoice) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			id, err := readID(f.Account)
			if err != nil {
				return nil, err
			}
			a, err := m.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			question := fmt.Sprintf("Remove %s? Mail stored on this computer is deleted. Nothing changes on the server.", a.Name())
			if err := server.Confirm(ctx, question, "Remove"); err != nil {
				return nil, err
			}
			if err := m.Remove(ctx, id); err != nil {
				return nil, err
			}
			logs.Info("an account was removed", logs.Account(int64(id)))
			return nil, nil
		})
	})
}
