// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
)

// maxList is how many conversations a client can watch at once.
const maxList = 1000

func (d *Daemon) listWatch() server.Watch {
	return server.DefineWatch("list", server.Command, func(ctx context.Context, f protocol.ListFields) (server.Live, error) {
		open, err := d.data.get()
		if err != nil {
			return server.Live{}, err
		}
		if f.Limit < 1 || f.Limit > maxList || f.Skip < 0 {
			return server.Live{}, &protocol.Error{Kind: protocol.BadRequest, Text: fmt.Sprintf("The limit has to be between 1 and %d", maxList)}
		}
		filter := cache.Filter{Unread: f.Unread, Limit: f.Limit, Skip: f.Skip}
		if f.Account != "" {
			id, err := readID(f.Account)
			if err == nil {
				_, err = open.accounts.Get(ctx, id)
			}
			if errors.Is(err, accounts.ErrNotFound) {
				return server.Live{}, forClients(err)
			}
			if err != nil {
				return server.Live{}, err
			}
			filter.Account = int64(id)
		}
		if f.Folder != "inbox" {
			// The command only gets the inbox.
			if server.AccessOf(ctx) < server.All {
				return server.Live{}, &protocol.Error{Kind: protocol.NotAllowed, Text: "This program can only list the inbox"}
			}
			if err := knownFolder(ctx, open, filter.Account, f.Folder); err != nil {
				return server.Live{}, err
			}
			filter.Folder = provider.FolderID(f.Folder)
		}
		signals := []*signal.Signal{&open.cache.Changed}
		if f.New && filter.Folder == "" {
			signals = append(signals, &open.marks.Changed)
		}
		var load *loading
		var pages *paging
		if filter.Folder != "" {
			load = &loading{}
			signals = append(signals, &load.Changed, &open.engine.Changed)
		}
		changed, stop := signal.Listen(signals...)
		if load != nil {
			pages = d.folders.of(folderKey{accounts.ID(filter.Account), filter.Folder}, f.Skip == 0 && f.Limit <= firstRows)
			// ctx ends when the client leaves this view.
			logs.Go(func() {
				status, stop := signal.Listen(&open.engine.Changed)
				defer stop()
				loadFolder(ctx, folderSource(open, filter), load, pages, filter.Skip+filter.Limit, status)
			})
		}
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			if f.New && filter.Folder == "" {
				fresh, err := open.marks.Fresh(ctx)
				if err != nil {
					return server.Rows{}, err
				}
				filter.New = fresh
			}
			list, more, err := open.cache.List(ctx, filter)
			rows := server.Rows{More: more}
			if load != nil {
				rows.More = more || pages.more()
				online := open.engine.States()[accounts.ID(filter.Account)].Status == provider.Online
				note := load.note(online, "Offline: only mail stored on this computer", "Loading older mail…", "This folder couldn't be loaded from the server")
				if note != "" {
					rows.List = append(rows.List, server.Row{ID: "folder", Value: protocol.FolderNote{ID: "folder", Note: note}})
				}
			}
			for _, c := range list {
				row := listRow(c)
				rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
			}
			return rows, err
		}}, nil
	})
}

// knownFolder refuses a folder that the account doesn't have.
func knownFolder(ctx context.Context, open *opened, account int64, folder string) error {
	all, err := open.cache.Folders(ctx, account)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(f provider.Folder) bool { return string(f.ID) == folder }) {
		return &protocol.Error{Kind: protocol.NotFound, Text: "There is no such folder"}
	}
	return nil
}

func listRow(c cache.Conversation) protocol.ListRow {
	row := protocol.ListRow{
		ID:      "c" + strconv.FormatInt(c.ID, 10),
		Order:   fmt.Sprintf("%015d.%012d", max(c.Newest, 0), c.ID),
		Account: strconv.FormatInt(c.Account, 10),
		Senders: []protocol.Sender{},
		Subject: c.Subject,
		Time:    c.Newest,
		Unread:  c.Unread,
		New:     c.New,
	}
	for _, s := range c.Senders {
		row.Senders = append(row.Senders, protocol.Sender{Name: s.Name, Own: s.Own})
	}
	return row
}
