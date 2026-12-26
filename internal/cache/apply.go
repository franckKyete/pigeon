// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
	"github.com/franckKyete/pigeon/internal/weak"
)

// Apply stores a batch and its position together, or nothing at all. own is the
// account's address, which tells the user's own messages. arrived is how many
// messages came into the inbox that were never there before and count as new.
func (c *Cache) Apply(ctx context.Context, account int64, own string, b provider.Batch) (arrived int, err error) {
	if weak.Without(weak.Together) {
		if _, err := c.db.ExecContext(ctx, `UPDATE accounts SET position = ? WHERE id = ?`, []byte(b.Position), account); err != nil {
			return 0, err
		}
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	w := writer{ctx: ctx, tx: tx, account: account, own: own, initial: b.Initial, touched: map[int64]bool{}}
	if err := w.write(b); err != nil {
		return 0, err
	}
	crashstep.At(crashstep.BatchHalf)
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if len(b.Messages)+len(b.Updates)+len(b.Removed)+len(b.Folders) > 0 || b.Initial && b.Complete {
		c.Changed.Send()
	}
	return w.arrived, nil
}

// writer stores one batch.
type writer struct {
	ctx     context.Context
	tx      *sql.Tx
	account int64
	own     string
	initial bool
	arrived int
	touched map[int64]bool // conversations to work out again
}

func (w *writer) write(b provider.Batch) error {
	result, err := w.tx.ExecContext(w.ctx, `UPDATE accounts SET position = coalesce(?, x''), settled = settled OR ? WHERE id = ?`, []byte(b.Position), b.Complete, w.account)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrGone, err)
	}
	if b.Folders != nil {
		if err := w.folders(b.Folders); err != nil {
			return err
		}
	}
	if err := w.rename(b.Updates); err != nil {
		return err
	}
	for _, m := range b.Messages {
		if err := w.message(m); err != nil {
			return err
		}
	}
	for _, u := range b.Updates {
		if err := w.update(u); err != nil {
			return err
		}
	}
	for _, id := range b.Removed {
		if err := w.remove(id); err != nil {
			return err
		}
	}
	if b.Initial && b.Complete {
		// Everything in the inbox is here now. What arrived earlier and isn't, has
		// left it. That matters after the mail was downloaded again.
		err := w.exec(`UPDATE arrivals SET over = 1 WHERE account = ?1 AND over = 0
			AND id NOT IN (SELECT id FROM messages WHERE account = ?1 AND inbox)`, w.account)
		if err != nil {
			return err
		}
	}
	return w.settle()
}

func (w *writer) exec(query string, args ...any) error {
	_, err := w.tx.ExecContext(w.ctx, query, args...)
	return err
}

func (w *writer) folders(all []provider.Folder) error {
	if err := w.exec(`DELETE FROM folders WHERE account = ?`, w.account); err != nil {
		return err
	}
	for _, f := range all {
		if err := w.exec(`INSERT INTO folders VALUES (?, ?, ?, ?)`, w.account, f.ID, text.Line(f.Name), f.Role); err != nil {
			return err
		}
	}
	return nil
}

// rename gives a conversation its new key if all its messages move there and
// nothing is there yet. So it keeps its own ID when the provider regroups it.
func (w *writer) rename(updates []provider.Update) error {
	moving := map[int64]map[provider.ConversationKey]int{}
	for _, u := range updates {
		old, key, err := w.conversationOf(u.ID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && key == u.Conversation {
			continue
		}
		if err != nil {
			return err
		}
		if moving[old] == nil {
			moving[old] = map[provider.ConversationKey]int{}
		}
		moving[old][u.Conversation]++
	}
	// If two conversations move to the same key, the older one keeps its ID.
	for _, old := range slices.Sorted(maps.Keys(moving)) {
		targets := moving[old]
		for key, n := range targets {
			var total, taken int
			err := w.tx.QueryRowContext(w.ctx, `SELECT (SELECT count(*) FROM messages WHERE conversation = ?),
				(SELECT count(*) FROM conversations WHERE account = ? AND key = ?)`, old, w.account, key).Scan(&total, &taken)
			if err != nil {
				return err
			}
			if n == total && taken == 0 {
				if err := w.exec(`UPDATE conversations SET key = ? WHERE id = ?`, key, old); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (w *writer) conversationOf(id provider.MessageID) (conversation int64, key provider.ConversationKey, err error) {
	err = w.tx.QueryRowContext(w.ctx, `SELECT c.id, c.key FROM messages m JOIN conversations c ON c.id = m.conversation
		WHERE m.account = ? AND m.id = ?`, w.account, id).Scan(&conversation, &key)
	return conversation, key, err
}

// conversation returns pigeon's own ID for a provider's key.
func (w *writer) conversation(key provider.ConversationKey) (id int64, err error) {
	err = w.tx.QueryRowContext(w.ctx, `INSERT INTO conversations (account, key) VALUES (?, ?)
		ON CONFLICT (account, key) DO UPDATE SET key = excluded.key RETURNING id`, w.account, key).Scan(&id)
	w.touched[id] = true
	return id, err
}

func (w *writer) message(m provider.Message) error {
	conversation, err := w.conversation(m.Conversation)
	if err != nil {
		return err
	}
	rest, err := json.Marshal(details{
		To: clean(m.To), Cc: clean(m.Cc), Bcc: clean(m.Bcc), ReplyTo: clean(m.ReplyTo), ReceivedAs: m.ReceivedAs,
		Bulk: m.Bulk, CanLeave: m.CanLeave, References: m.References, DraftKey: m.DraftKey,
	})
	if err != nil {
		return err
	}
	from := clean([]provider.Person{m.From})[0]
	own := w.own != "" && strings.EqualFold(from.Address, w.own)
	number, err := w.number(m)
	if err != nil {
		return err
	}
	err = w.exec(`INSERT INTO messages (number, account, id, global, conversation, inbox, own, read, draft, sent, sender_name, sender_address, subject, details)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (account, id) DO UPDATE SET global = excluded.global, own = excluded.own, draft = excluded.draft, sent = excluded.sent,
			sender_name = excluded.sender_name, sender_address = excluded.sender_address, subject = excluded.subject, details = excluded.details`,
		number, w.account, m.ID, m.Global, conversation, m.InInbox, own, m.Read, m.Draft, m.Sent.UnixMilli(), from.Name, from.Address, text.Line(m.Subject), string(rest))
	if err != nil {
		return err
	}
	if m.Body != nil {
		if err := putText(w.ctx, w.tx, number, *m.Body, false); err != nil {
			return err
		}
	}
	return w.update(provider.Update{ID: m.ID, Conversation: m.Conversation, InInbox: m.InInbox, Places: m.Places, Read: m.Read})
}

// secondBits is room for this many messages of the same second.
const secondBits = 22

// firstNumber is the smallest number of a message of a time.
func firstNumber(t time.Time) int64 { return min(max(t.Unix(), 0), 1<<40) << secondBits }

// number returns the number for a message. Numbers sort by date, as the search
// needs them to. An edited message keeps its number if its date is the same, and
// loses its text either way.
func (w *writer) number(m provider.Message) (number int64, err error) {
	first := firstNumber(m.Sent)
	err = w.tx.QueryRowContext(w.ctx, `SELECT number FROM messages WHERE account = ? AND id = ?`, w.account, m.ID).Scan(&number)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return 0, err
	case number>>secondBits == first>>secondBits:
		return number, w.exec(`DELETE FROM texts WHERE message = ?`, number)
	default:
		if err := w.exec(`DELETE FROM messages WHERE number = ?`, number); err != nil {
			return 0, err
		}
	}
	err = w.tx.QueryRowContext(w.ctx, `SELECT coalesce(max(number) + 1, ?1) FROM messages WHERE number >= ?1 AND number < ?1 + ?2`,
		first, 1<<secondBits).Scan(&number)
	return number, err
}

func clean(people []provider.Person) []provider.Person {
	people = slices.Clone(people)
	for i, p := range people {
		people[i] = provider.Person{Name: text.Line(p.Name), Address: text.Line(p.Address)}
	}
	return people
}

func (w *writer) update(u provider.Update) error {
	conversation, err := w.conversation(u.Conversation)
	if err != nil {
		return err
	}
	var number, before int64
	err = w.tx.QueryRowContext(w.ctx, `SELECT number, conversation FROM messages WHERE account = ? AND id = ?`, w.account, u.ID).Scan(&number, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // removed meanwhile
	}
	if err != nil {
		return err
	}
	w.touched[before] = true
	if err := w.exec(`UPDATE messages SET conversation = ?, inbox = ?, read = ? WHERE number = ?`, conversation, u.InInbox, u.Read, number); err != nil {
		return err
	}
	if u.InInbox {
		if err := w.arrive(number); err != nil {
			return err
		}
	}
	if u.Read || !u.InInbox {
		if err := w.over(u.ID); err != nil {
			return err
		}
	}
	if err := w.exec(`DELETE FROM places WHERE message = ?`, number); err != nil {
		return err
	}
	for _, p := range u.Places {
		if err := w.exec(`INSERT INTO places VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, number, p.Folder, p.Ref); err != nil {
			return err
		}
	}
	return nil
}

// arrive notes that a message is in the inbox, and counts it the first time.
func (w *writer) arrive(number int64) error {
	again := `NOTHING`
	if weak.Without(weak.KnownBefore) {
		again = `UPDATE SET new = new + 1`
	}
	var isNew bool
	err := w.tx.QueryRowContext(w.ctx, `INSERT INTO arrivals (account, id, new)
		SELECT account, id, ? AND read = 0 AND own = 0 AND draft = 0 FROM messages WHERE number = ?
		ON CONFLICT DO `+again+` RETURNING new > 0`, !w.initial, number).Scan(&isNew)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // it was here before
	}
	if isNew {
		w.arrived++
	}
	return err
}

// over notes that a message was read or has left the inbox.
func (w *writer) over(id provider.MessageID) error {
	return w.exec(`UPDATE arrivals SET over = 1 WHERE account = ? AND id = ? AND over = 0`, w.account, id)
}

func (w *writer) remove(id provider.MessageID) error {
	conversation, _, err := w.conversationOf(id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	w.touched[conversation] = true
	if err := w.over(id); err != nil {
		return err
	}
	return w.exec(`DELETE FROM messages WHERE account = ? AND id = ?`, w.account, id)
}

// settle works out the state of every conversation that was touched, and deletes
// those without messages.
func (w *writer) settle() error {
	for id := range w.touched {
		// What is only in Trash, Spam or Drafts doesn't count.
		err := w.exec(`UPDATE conversations SET (newest, inbox, unread) = (
				SELECT coalesce(max(sent), 0), coalesce(sum(inbox), 0), coalesce(sum(own = 0 AND read = 0), 0)
				FROM messages m WHERE conversation = ?1 AND `+shownIn("''")+`)
			WHERE id = ?1`, id)
		if err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM conversations WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM messages WHERE conversation = ?1)`, id); err != nil {
			return err
		}
	}
	return nil
}
