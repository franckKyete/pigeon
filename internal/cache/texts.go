// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

// Limits say which texts are kept. The headers aren't affected.
type Limits struct {
	Since time.Time // the age limit: older texts are only kept when asked for
	Size  int64     // of all texts together, in bytes
}

// PutText stores the text of a message. asked says that someone asked for it, so
// that it is kept until the next start even if it is old. If the message is gone,
// nothing happens. full says that texts had to go to make room, so that what
// Wanted returned before may not be wanted any more.
func (c *Cache) PutText(ctx context.Context, account int64, id provider.MessageID, body provider.Body, asked bool, l Limits) (full bool, err error) {
	crashstep.At(crashstep.TextFetched)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var number int64
	err = tx.QueryRowContext(ctx, `SELECT number FROM messages WHERE account = ? AND id = ?`, account, id).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := putText(ctx, tx, number, body, asked); err != nil {
		return false, err
	}
	if full, err = evict(ctx, tx, l.Size); err != nil {
		return false, err
	}
	crashstep.At(crashstep.TextHalf)
	if err := tx.Commit(); err != nil {
		return false, err
	}
	crashstep.At(crashstep.TextStored)
	c.Texts.Send()
	return full, nil
}

func putText(ctx context.Context, tx *sql.Tx, number int64, body provider.Body, asked bool) error {
	plain := body.Text
	body.Text = ""
	// What a sender calls a file is only ever text.
	body.Attachments = slices.Clone(body.Attachments)
	for i := range body.Attachments {
		body.Attachments[i].Name = text.Line(body.Attachments[i].Name)
		body.Attachments[i].Type = text.Line(body.Attachments[i].Type)
	}
	rest, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO texts VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (message) DO UPDATE SET converter = excluded.converter, size = excluded.size,
			asked = max(asked, excluded.asked), plain = excluded.plain, body = excluded.body`,
		number, body.Converter, len(plain)+len(rest), asked, plain, string(rest))
	return err
}

// Text returns the stored text of a message, and whether there is one.
func (c *Cache) Text(ctx context.Context, account int64, id provider.MessageID) (body provider.Body, stored bool, err error) {
	var plain string
	var rest []byte
	err = c.db.QueryRowContext(ctx, `SELECT t.plain, t.body FROM messages m JOIN texts t ON t.message = m.number
		WHERE m.account = ? AND m.id = ?`, account, id).Scan(&plain, &rest)
	if errors.Is(err, sql.ErrNoRows) {
		return body, false, nil
	}
	if err != nil {
		return body, false, err
	}
	err = json.Unmarshal(rest, &body)
	body.Text = plain
	return body, err == nil, err
}

// Wanted returns messages of the inbox and of sent mail whose text should be
// stored and isn't, the newest first. converter is the version that stored texts
// should have been made with. It leaves out those in skip, and returns at most n.
func (c *Cache) Wanted(ctx context.Context, account int64, converter int, l Limits, skip map[provider.MessageID]bool, n int) ([]provider.MessageID, error) {
	full, err := floor(ctx, c.db, l.Size)
	if err != nil {
		return nil, err
	}
	found, err := collect(ctx, c.db, func(rows *sql.Rows) (id provider.MessageID, err error) {
		return id, rows.Scan(&id)
	}, `SELECT m.id FROM messages m LEFT JOIN texts t ON t.message = m.number
		WHERE m.account = ?1 AND m.number >= ?2 AND (t.message IS NULL OR t.converter NOT IN (0, ?3))
			AND (m.inbox OR EXISTS (SELECT 1 FROM places p JOIN folders f ON f.account = m.account AND f.id = p.folder
				WHERE p.message = m.number AND f.role IN (?4, ?5)))
		ORDER BY m.number DESC LIMIT ?6`,
		account, max(firstNumber(l.Since), full+1), converter, provider.Inbox, provider.Sent, n+len(skip))
	if err != nil {
		return nil, err
	}
	var all []provider.MessageID
	for _, id := range found {
		if !skip[id] && len(all) < n {
			all = append(all, id)
		}
	}
	return all, nil
}

// The facts about the size limit: the number of the newest message whose text had
// to go for it, so that it isn't fetched again and again, and the limit then.
const (
	floorFact = "texts floor"
	limitFact = "texts limit"
	// highFact is how large all texts were at most since then.
	highFact = "texts high"
)

// floor is the number up to which there is no room for texts, or -1, as 0 is the
// number of a message without a date. A higher limit makes room again.
func floor(ctx context.Context, q rower, size int64) (floor int64, err error) {
	var limit int64
	err = q.QueryRowContext(ctx, `SELECT f.value, l.value FROM facts f, facts l WHERE f.name = ? AND l.name = ?`, floorFact, limitFact).
		Scan(&floor, &limit)
	if errors.Is(err, sql.ErrNoRows) || err == nil && size > limit {
		return -1, nil
	}
	return floor, err
}

type rower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// removedAtOnce is how many texts, or conversations, go in one statement or
// transaction. Each text is also taken out of the search index, and SQLite holds
// in memory all that one statement changes. There is only so much of it, and more
// ends the program.
const removedAtOnce = 100

// evictedFirst is the order in which texts go when there are too many: the
// oldest first, and those that were asked for only once no others are left.
const evictedFirst = `asked, message`

// evict removes texts until the rest fits into the limit, and says whether it had
// to. It removes at most removedAtOnce: Prune does the rest.
func evict(ctx context.Context, tx *sql.Tx, size int64) (bool, error) {
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(size), 0) FROM texts`).Scan(&total); err != nil {
		return false, err
	}
	if total <= size {
		return false, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT message, size FROM texts ORDER BY `+evictedFirst)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var newest int64 // of those that go
	n := 0
	for ; n < removedAtOnce && total > size && rows.Next(); n++ {
		var number, one int64
		if err := rows.Scan(&number, &one); err != nil {
			return false, err
		}
		newest = max(newest, number)
		total -= one
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM texts WHERE message IN
		(SELECT message FROM texts ORDER BY `+evictedFirst+` LIMIT ?)`, n); err != nil {
		return false, err
	}
	// It never comes down by itself: an old text that someone asked for doesn't
	// make room for those between it and the newer ones.
	before, err := floor(ctx, tx, size)
	if err != nil {
		return false, err
	}
	for name, value := range map[string]int64{floorFact: max(before, newest), limitFact: size, highFact: total} {
		if err := setFact(ctx, tx, name, value); err != nil {
			return false, err
		}
	}
	return true, nil
}

func setFact(ctx context.Context, tx *sql.Tx, name string, value int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO facts VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value`,
		name, strconv.FormatInt(value, 10))
	return err
}

// makeRoom forgets the floor once a tenth of the limit is free again, because an
// account was removed or mail deleted. Only then, so that the same texts aren't
// fetched and removed over and over.
func makeRoom(ctx context.Context, tx *sql.Tx, size int64) error {
	var high, total int64
	err := tx.QueryRowContext(ctx, `SELECT value, (SELECT coalesce(sum(size), 0) FROM texts) FROM facts WHERE name = ?`, highFact).
		Scan(&high, &total)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case total > high:
		return setFact(ctx, tx, highFact, total)
	case total > high-size/10:
		return nil
	}
	return forgetFloor(ctx, tx)
}

// Prune removes the texts that are past the limits. It takes them a few at a
// time, so that others can store mail meanwhile.
func (c *Cache) Prune(ctx context.Context, l Limits) error {
	for {
		removed, done, err := c.prune(ctx, l)
		if removed {
			c.Texts.Send()
		}
		if err != nil || done {
			return err
		}
	}
}

// prune removes some of them, and says whether that was all.
func (c *Cache) prune(ctx context.Context, l Limits) (removed, done bool, err error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	old, err := tx.ExecContext(ctx, `DELETE FROM texts WHERE message IN
		(SELECT message FROM texts WHERE message < ? AND asked = 0 ORDER BY message LIMIT ?)`, firstNumber(l.Since), removedAtOnce)
	if err != nil {
		return false, false, err
	}
	n, err := old.RowsAffected()
	if err != nil {
		return false, false, err
	}
	full, err := evict(ctx, tx, l.Size)
	if err != nil {
		return false, false, err
	}
	// evict removes nothing once the rest fits.
	done = n < removedAtOnce && !full
	if done {
		if err := makeRoom(ctx, tx, l.Size); err != nil {
			return false, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	return n > 0 || full, done, nil
}

// Unask is called when pigeon starts: what was asked for before is as old as it
// is. Where there were such texts, newer ones may have made way for them, so
// which fit is found out anew.
func (c *Cache) Unask(ctx context.Context) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE texts SET asked = 0 WHERE asked = 1`)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if err := forgetFloor(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// forgetFloor makes every text wanted again that the limits allow.
func forgetFloor(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM facts WHERE name IN (?, ?, ?)`, floorFact, limitFact, highFact)
	return err
}
