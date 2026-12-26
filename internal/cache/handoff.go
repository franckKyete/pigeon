// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"errors"

	"github.com/franckKyete/pigeon/internal/provider"
)

// HandOff is what another program needs to find a message.
type HandOff struct {
	Account int64
	ID      provider.MessageID
	Global  string // its Message-ID
	// Folders are where it is, without repeats.
	Folders []provider.Folder
}

// HandOff returns what is needed to hand a message over.
func (c *Cache) HandOff(ctx context.Context, number int64) (h HandOff, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT account, id, global FROM messages WHERE number = ?`, number).Scan(&h.Account, &h.ID, &h.Global)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNoMessage
	}
	if err != nil {
		return h, err
	}
	h.Folders, err = collect(ctx, c.db, func(rows *sql.Rows) (f provider.Folder, err error) {
		return f, rows.Scan(&f.ID, &f.Name, &f.Role)
	}, `SELECT DISTINCT f.id, f.name, f.role FROM places p JOIN folders f ON f.account = ? AND f.id = p.folder
		WHERE p.message = ? ORDER BY f.name`, h.Account, number)
	return h, err
}
