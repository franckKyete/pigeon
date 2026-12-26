// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/query"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
)

// maxQuery is how long a search can be, in bytes. It is sent back with the
// results.
const maxQuery = 4000

// searchWatch shows what a search finds on this computer, and finds it again as
// mail changes.
func (d *Daemon) searchWatch() server.Watch {
	return server.DefineWatch("search", server.All, func(ctx context.Context, f protocol.SearchFields) (server.Live, error) {
		if f.Query == "" {
			return server.Live{Stop: func() {}, Read: func(context.Context) (server.Rows, error) { return server.Rows{}, nil }}, nil
		}
		open, err := d.data.get()
		if err != nil {
			return server.Live{}, err
		}
		if len(f.Query) > maxQuery {
			return server.Live{}, &protocol.Error{Kind: protocol.TooLarge, Text: "This search is too long"}
		}
		if f.Limit < 1 || f.Limit > maxList {
			return server.Live{}, &protocol.Error{Kind: protocol.BadRequest, Text: fmt.Sprintf("The limit has to be between 1 and %d", maxList)}
		}
		q, problem := query.Parse(f.Query, time.Local)
		head := protocol.SearchRow{ID: "search", Asked: f.Query, Note: searchNote(q.Extra, problem)}
		changed, stop := signal.Listen(&open.cache.Changed, &open.cache.Texts)
		return server.Live{Changed: changed, Stop: stop, Read: func(ctx context.Context) (server.Rows, error) {
			head := head
			filling, err := open.cache.Filling(ctx)
			if err != nil {
				return server.Rows{}, err
			}
			if filling && head.Note == "" {
				head.Partial = "Older mail is still being indexed for search"
			}
			rows := server.Rows{List: []server.Row{{ID: head.ID, Value: head}}}
			if head.Note != "" {
				return rows, nil
			}
			list, more, err := open.cache.Search(ctx, q, f.Limit)
			if ctx.Err() != nil {
				return server.Rows{}, ctx.Err() // another search took its place
			}
			rows.More = more
			for _, c := range list {
				row := listRow(c)
				rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
			}
			return rows, err
		}}, nil
	})
}

// searchNote says why nothing was searched, if so. problem is what query.Parse
// said, and extra are the filters that only a server knows.
func searchNote(extra []string, problem error) string {
	switch {
	case errors.Is(problem, query.ErrTooLong):
		return "This search is too long"
	case errors.Is(problem, query.ErrDate):
		return "Write a date after before: and after:, such as 2026-03-14"
	case len(extra) > 0:
		return "Nothing was searched: pigeon doesn't know " + strings.Join(extra, " ") + " on this computer"
	}
	return ""
}
