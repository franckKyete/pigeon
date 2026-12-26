// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
)

// roleOrder is how folders with a purpose are listed, before all others.
var roleOrder = []provider.Role{provider.Inbox, provider.Sent, provider.Archive, provider.Drafts, provider.Spam, provider.Trash}

// foldersWatch shows the folders of every account.
func (d *Daemon) foldersWatch() server.Watch {
	return server.DefineWatch("folders", server.All, func(ctx context.Context, _ struct{}) (server.Live, error) {
		open, err := d.data.get()
		if err != nil {
			return server.Live{}, err
		}
		changed, stop := signal.Listen(&open.cache.Changed, &open.accounts.Changed)
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			list, err := open.accounts.List(ctx)
			if err != nil {
				return server.Rows{}, err
			}
			var rows server.Rows
			for i, a := range list {
				folders, err := open.cache.Folders(ctx, int64(a.ID))
				if err != nil {
					return server.Rows{}, err
				}
				account := strconv.FormatInt(int64(a.ID), 10)
				for _, f := range folders {
					rank := slices.Index(roleOrder, f.Role)
					if rank < 0 {
						rank = len(roleOrder)
					}
					row := protocol.FolderRow{
						ID: account + "/" + string(f.ID), Order: fmt.Sprintf("%04d.%d.%s", i, rank, f.Name),
						Account: account, Folder: string(f.ID), Name: f.Name, Role: string(f.Role),
					}
					rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
				}
			}
			return rows, nil
		}}, nil
	})
}
