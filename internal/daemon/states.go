// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"strconv"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/engine"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
)

// accountStates describes how each account is doing. It is empty while the data
// isn't open.
func (d *Daemon) accountStates(ctx context.Context) ([]protocol.AccountState, error) {
	all := []protocol.AccountState{}
	open, err := d.data.get()
	if err != nil {
		return all, nil // the problems say why
	}
	list, err := open.accounts.List(ctx)
	if err != nil {
		return nil, err
	}
	states := open.engine.States()
	for _, a := range list {
		s, runs := states[a.ID]
		if !runs {
			continue // it is being added or removed
		}
		all = append(all, describeState(a, s))
	}
	return all, nil
}

func describeState(a accounts.Account, s engine.State) protocol.AccountState {
	row := protocol.AccountState{ID: strconv.FormatInt(int64(a.ID), 10), Name: a.Name(), Since: protocol.Millis(s.Since)}
	why := ""
	var f *provider.Failure
	if errors.As(s.Err, &f) {
		why, row.Server = ". "+f.Text, f.Server
	}
	switch {
	case s.Status == provider.Online:
		row.State, row.Text = "online", "Connected"
	case s.Status == provider.SignInRefused:
		row.State, row.Text, row.NeedsYou = "sign_in", "Sign-in refused"+why, true
	case s.Status == provider.Unsafe:
		row.State, row.Text, row.NeedsYou = "unsafe", "Stopped. "+s.Err.Error(), true
	case !s.Synced && s.Err == nil:
		row.State, row.Text = "connecting", "Connecting"
	default:
		row.State, row.Text = "offline", "Offline since "+s.Since.Format("15:04")+why
	}
	return row
}
