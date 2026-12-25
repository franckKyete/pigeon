// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Letter is what a popup says about a message.
type Letter struct {
	Ref
	Name, Address string // of the sender
	Subject       string
}

// Letters returns messages, the newest first. Those that are gone are missing.
func (c *Cache) Letters(ctx context.Context, which []Ref) ([]Letter, error) {
	list, err := refs(which)
	if err != nil {
		return nil, err
	}
	return collect(ctx, c.db, func(rows *sql.Rows) (l Letter, err error) {
		return l, rows.Scan(&l.Account, &l.Message, &l.Name, &l.Address, &l.Subject)
	}, `SELECT account, id, sender_name, sender_address, subject
		FROM (SELECT value ->> 0 AS a, value ->> 1 AS m FROM json_each(?)) JOIN messages ON account = a AND id = m
		ORDER BY sent DESC, number DESC`, list)
}

// refs hands a list to a query.
func refs(all []Ref) (string, error) {
	pairs := make([][2]any, len(all))
	for i, r := range all {
		pairs[i] = [2]any{r.Account, r.Message}
	}
	list, err := json.Marshal(pairs)
	return string(list), err
}
