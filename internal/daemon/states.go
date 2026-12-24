// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"strconv"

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
		row := protocol.AccountState{ID: strconv.FormatInt(int64(a.ID), 10), Name: a.Name(), Since: protocol.Millis(s.Since)}
		row.State, row.Text = stateText(s)
		all = append(all, row)
	}
	return all, nil
}

func stateText(s engine.State) (state, text string) {
	why := ""
	var f *provider.Failure
	if errors.As(s.Err, &f) {
		why = ". " + f.Text
	}
	switch {
	case s.Status == provider.Online:
		return "online", "Connected"
	case s.Status == provider.SignInRefused:
		return "sign_in", "Sign-in refused" + why
	case !s.Synced && s.Err == nil:
		return "connecting", "Connecting"
	}
	return "offline", "Offline since " + s.Since.Format("15:04") + why
}
