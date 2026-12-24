// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/server"
)

func (d *Daemon) accountFormRequest() server.Request {
	return server.Define("account.form", server.Command, func(ctx context.Context, f protocol.AccountSettings) (any, error) {
		return d.withAccounts(func(m *accounts.Manager) (any, error) {
			known, ask, err := m.Form(ctx, f.Settings)
			if err != nil {
				return nil, err
			}
			form := protocol.AccountForm{Settings: known, Ask: []protocol.FormField{}}
			for _, a := range ask {
				form.Ask = append(form.Ask, protocol.FormField{Name: a.Name, Label: a.Label, Hint: a.Hint, Value: a.Value, Secret: a.Secret})
			}
			return form, nil
		})
	})
}
