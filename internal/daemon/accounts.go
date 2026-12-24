// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"strconv"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
)

// withAccounts runs f with the account manager, once the data is open, and
// translates its errors for clients.
func (d *Daemon) withAccounts(f func(*accounts.Manager) (any, error)) (any, error) {
	open, err := d.data.get()
	if err != nil {
		return nil, err
	}
	answer, err := f(open.accounts)
	return answer, forClients(err)
}

// forClients gives an error of a provider or the accounts its words for people.
func forClients(err error) error {
	var f *provider.Failure
	switch {
	case errors.As(err, &f):
		kind := protocol.Failed
		switch {
		case errors.Is(err, provider.ErrSettings):
			kind = protocol.BadRequest
		case errors.Is(err, provider.ErrOffline):
			kind = protocol.Offline
		case errors.Is(err, provider.ErrSignIn):
			kind = protocol.SignIn
		}
		return &protocol.Error{Kind: kind, Text: f.Text, Server: f.Server}
	case errors.Is(err, accounts.ErrChanged):
		return &protocol.Error{Kind: protocol.Changed, Text: "The account was changed at the same time. Try again"}
	case errors.Is(err, accounts.ErrNotFound):
		return &protocol.Error{Kind: protocol.NotFound, Text: "There is no such account"}
	case errors.Is(err, keyring.ErrLocked), errors.Is(err, keyring.ErrMissing):
		return &protocol.Error{Kind: protocol.Locked, Text: closedText(err)}
	}
	return err
}

// asking passes a provider's question on to the user.
func asking(ctx context.Context) accounts.Ask {
	return func(question, yes string) error { return server.Confirm(ctx, question, yes) }
}

func readID(text string) (accounts.ID, error) {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, accounts.ErrNotFound
	}
	return accounts.ID(n), nil
}

func describe(a accounts.Account) protocol.Account {
	return protocol.Account{
		ID:       strconv.FormatInt(int64(a.ID), 10),
		Name:     a.Name(),
		Address:  a.Address(),
		Provider: a.Provider,
		Main:     a.Main,
		Settings: a.Settings,
	}
}

func (d *Daemon) accountsWatch() server.Watch {
	return server.DefineWatch("accounts", server.Command, func(context.Context, server.NoFields) (server.Live, error) {
		open, err := d.data.get()
		if err != nil {
			return server.Live{}, err
		}
		changed, stop := signal.Listen(&open.accounts.Changed, &open.cache.Changed)
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			list, err := open.accounts.List(ctx)
			var rows server.Rows
			for _, a := range list {
				row := describe(a)
				folders, err := open.cache.Folders(ctx, int64(a.ID))
				if err != nil {
					return rows, err
				}
				for _, f := range folders {
					if f.Role != "" {
						if row.Folders == nil {
							row.Folders = map[string]string{}
						}
						row.Folders[string(f.Role)] = f.Name
					}
				}
				rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
			}
			return rows, err
		}}, nil
	})
}
