// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/protocol"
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
		if f.Folder != "inbox" {
			return server.Live{}, &protocol.Error{Kind: protocol.NotSupported, Text: "Only the inbox can be listed so far"}
		}
		if f.Limit < 1 || f.Limit > maxList {
			return server.Live{}, &protocol.Error{Kind: protocol.BadRequest, Text: fmt.Sprintf("The limit has to be between 1 and %d", maxList)}
		}
		filter := cache.Filter{Unread: f.Unread, Limit: f.Limit}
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
		signals := []*signal.Signal{&open.cache.Changed}
		if f.New {
			signals = append(signals, &open.marks.Changed)
		}
		changed, stop := signal.Listen(signals...)
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			if f.New {
				fresh, err := open.marks.Fresh(ctx)
				if err != nil {
					return server.Rows{}, err
				}
				filter.New = fresh
			}
			list, more, err := open.cache.List(ctx, filter)
			rows := server.Rows{More: more}
			for _, c := range list {
				row := listRow(c)
				rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
			}
			return rows, err
		}}, nil
	})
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
