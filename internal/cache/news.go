// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Point is a moment in the arrivals of one cache. A new cache starts again, so a
// point of another one means nothing in it.
type Point struct {
	Cache  string
	Number int64
}

// Ref names a message of an account.
type Ref struct {
	Account int64
	Message provider.MessageID
}

// News says what has happened in the inboxes since a point.
type News struct {
	Now   Point
	Fresh []Ref // arrived since, and still new
	Over  []Ref // those asked about that were read or have left the inbox
}

// News looks for messages that arrived after a point, and what became of those
// that are marked as new.
func (c *Cache) News(ctx context.Context, since Point, marked []Ref) (n News, err error) {
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return n, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT value, (SELECT coalesce(max(number), 0) FROM arrivals) FROM facts WHERE name = 'this cache'`).
		Scan(&n.Now.Cache, &n.Now.Number)
	if err != nil {
		return n, err
	}
	if since.Cache != n.Now.Cache {
		since.Number = 0
	}
	read := func(rows *sql.Rows) (r Ref, err error) { return r, rows.Scan(&r.Account, &r.Message) }
	n.Fresh, err = collect(ctx, tx, read, `SELECT account, id FROM arrivals WHERE number > ? AND new > 0 AND over = 0 ORDER BY number`, since.Number)
	if err != nil || len(marked) == 0 {
		return n, err
	}
	asked := make([][2]any, len(marked))
	for i, r := range marked {
		asked[i] = [2]any{r.Account, r.Message}
	}
	list, err := json.Marshal(asked)
	if err != nil {
		return n, err
	}
	n.Over, err = collect(ctx, tx, read, `SELECT m.account, m.id
		FROM (SELECT value ->> 0 AS account, value ->> 1 AS id FROM json_each(?)) m
		LEFT JOIN arrivals a ON a.account = m.account AND a.id = m.id
		WHERE coalesce(a.over, (SELECT settled FROM accounts WHERE id = m.account), 0)`, string(list))
	return n, err
}
