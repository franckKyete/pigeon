// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/query"
)

// Search returns the conversations of all accounts with a message that fits the
// query, each once, the one with the newest such message first. Newest is the
// time of that message. more says that the limit cut the list short.
//
// Messages that are only in Trash or Spam, and drafts, aren't found. A query
// with nothing to look for finds nothing, and so does one with filters in Extra,
// which only a server knows.
func (c *Cache) Search(ctx context.Context, q provider.Query, limit int) (list []Conversation, more bool, err error) {
	statement, args, ok := searchStatement(q)
	if !ok {
		return nil, false, nil
	}
	// Reading only, so that mail is stored meanwhile.
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	found := map[int64]bool{}
	for !more && rows.Next() {
		var v Conversation
		if err := rows.Scan(&v.ID, &v.Newest); err != nil {
			return nil, false, err
		}
		switch {
		case found[v.ID]:
		case len(list) == limit:
			more = true // the rest isn't read
		default:
			found[v.ID] = true
			list = append(list, v)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if err := rows.Close(); err != nil {
		return nil, false, err
	}
	for i := range list {
		v := &list[i]
		if err := tx.QueryRowContext(ctx, `SELECT account, unread > 0 FROM conversations WHERE id = ?`, v.ID).Scan(&v.Account, &v.Unread); err != nil {
			return nil, false, err
		}
		if err := describe(ctx, tx, v); err != nil {
			return nil, false, err
		}
	}
	return list, more, nil
}

// searchStatement returns the statement that lists the messages that fit, newest
// first. Numbers sort by date, so it can be stopped early, and dates are ranges
// of numbers. ok is false if nothing can fit.
func searchStatement(q provider.Query) (statement string, args []any, ok bool) {
	match, ok := matching(q)
	if !ok || len(q.Extra) > 0 || match == "" && !q.UnreadOnly && q.Before.IsZero() && q.After.IsZero() {
		return "", nil, false
	}
	first, end := int64(0), int64(math.MaxInt64)
	if !q.After.IsZero() {
		first = firstNumber(q.After)
	}
	if !q.Before.IsZero() {
		end = firstNumber(q.Before)
	}
	from, number := `messages c`, `c.number`
	where, args := []string{}, []any{}
	if match != "" {
		// CROSS JOIN keeps the index first, which gives its rows in order.
		from, number = `search CROSS JOIN messages c ON c.number = search.rowid`, `search.rowid`
		where, args = append(where, `search MATCH ?`), append(args, match)
	}
	where, args = append(where, number+` >= ? AND `+number+` < ?`, `c.draft = 0`, outsideTrash), append(args, first, end)
	if q.UnreadOnly {
		// As the index of unread messages has it.
		unread := `read = 0 AND own = 0 AND draft = 0`
		where = append(where, `c.read = 0 AND c.own = 0`)
		if match != "" {
			// Few messages are unread and many may have the words, so hits that
			// aren't among them are dropped before their message is read. The
			// plus keeps SQLite from asking the index once for each unread one.
			where = append(where, `+search.rowid IN (SELECT number FROM messages WHERE `+unread+`)`)
		}
	}
	return `SELECT c.conversation, c.sent FROM ` + from + ` WHERE ` + strings.Join(where, ` AND `) + ` ORDER BY ` + number + ` DESC`, args, true
}

// matching writes the words of a query for the search index. Everything typed
// ends up between quotes, so that nothing is taken for an operator. ok is false
// if a filter has nothing to look for, so that it can't be met.
func matching(q provider.Query) (match string, ok bool) {
	var all []string
	for _, field := range []struct{ column, typed string }{
		{"", q.Words}, {"sender", q.From}, {"recipients", q.To}, {"subject", q.Subject},
	} {
		terms := query.Terms(field.typed)
		if len(terms) == 0 && field.typed != "" && (field.column != "" || q.From+q.To+q.Subject == "" && !q.UnreadOnly && q.Before.IsZero() && q.After.IsZero()) {
			return "", false
		}
		for _, t := range terms {
			one := `"` + strings.ReplaceAll(t.Text, `"`, `""`) + `"`
			if t.Prefix {
				one += "*"
			}
			if field.column != "" {
				one = field.column + " : " + one
			}
			all = append(all, one)
		}
	}
	return strings.Join(all, " AND "), true
}
