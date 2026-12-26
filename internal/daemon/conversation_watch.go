// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/text"
)

const (
	// maxRecipients and previewLength keep a row small: everything in it is
	// written by strangers, and all rows together have to fit on one line.
	maxRecipients = 20
	previewLength = 120
)

var errNoConversation = &protocol.Error{Kind: protocol.NotFound, Text: "This conversation is gone"}

// conversationWatch shows one conversation. It follows it when it is joined with
// another one.
func (d *Daemon) conversationWatch() server.Watch {
	return server.DefineWatch("conversation", server.All, func(ctx context.Context, f protocol.ConversationFields) (server.Live, error) {
		if f.Conversation == "" {
			return server.Live{Stop: func() {}, Read: func(context.Context) (server.Rows, error) { return server.Rows{}, nil }}, nil
		}
		open, err := d.data.get()
		if err != nil {
			return server.Live{}, err
		}
		number, ok := numberOf("c", f.Conversation)
		if !ok {
			return server.Live{}, errNoConversation
		}
		reading := cache.Reading{Conversation: number, Folder: provider.FolderID(f.Folder)}
		older := &loading{}
		changed, stop := signal.Listen(&open.cache.Changed, &open.engine.Changed, &older.Changed, &d.transfers.Changed, &open.cache.FilesStored)
		view := d.pictures.View()
		end := func() {
			stop()
			view.Close()
		}
		// What is stored is shown at once. ctx ends when the client leaves.
		logs.Go(func() { complete(ctx, open, older, number) })
		return server.Live{Changed: changed, Stop: end, Read: func(ctx context.Context) (server.Rows, error) {
			thread, err := open.cache.Read(ctx, reading)
			if errors.Is(err, cache.ErrNoMessage) {
				return server.Rows{}, errNoConversation
			}
			if err != nil {
				return server.Rows{}, err
			}
			reading = thread.Reading
			head := protocol.ConversationRow{
				ID: "conversation", Asked: f.Conversation,
				Conversation: "c" + strconv.FormatInt(reading.Conversation, 10),
				Account:      strconv.FormatInt(reading.Account, 10),
				Online:       open.engine.States()[accounts.ID(reading.Account)].Status == provider.Online,
			}
			head.Missing = older.note(head.Online, "Offline: older messages may be missing", "Looking for older messages…", "Some older messages couldn't be fetched")
			if len(thread.Messages) > 0 {
				head.Subject = thread.Messages[0].Subject
			}
			// The newest first: if they don't all fit, the oldest are left out.
			rows := server.Rows{List: []server.Row{{ID: head.ID, Value: head}}}
			numbers := make([]int64, len(thread.Messages))
			for i, m := range thread.Messages {
				numbers[i] = m.Number
			}
			// Their pictures can be loaded from now on.
			view.Show(numbers)
			for _, m := range thread.Messages {
				row := messageRow(m)
				row.Files = d.transfers.rows(m)
				rows.List = append(rows.List, server.Row{ID: row.ID, Value: row})
			}
			return rows, nil
		}}, nil
	})
}

func messageRow(m cache.Message) protocol.MessageRow {
	row := protocol.MessageRow{
		ID:      "m" + strconv.FormatInt(m.Number, 10),
		Order:   fmt.Sprintf("%015d.%020d", max(m.Sent, 0), m.Number),
		From:    called(m.From),
		Address: m.From.Address,
		Own:     m.Own,
		Time:    m.Sent,
		Unread:  !m.Read && !m.Own,
		Preview: preview(m.Start),
	}
	for _, p := range m.To[:min(len(m.To), maxRecipients)] {
		row.To = append(row.To, called(p))
	}
	if len(m.To) > maxRecipients {
		row.To = append(row.To, fmt.Sprintf("%d more", len(m.To)-maxRecipients))
	}
	return row
}

func called(p provider.Person) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Address
}

// preview is the start of a text on one line, without quoted lines.
func preview(start string) string {
	var own []string
	for line := range strings.SplitSeq(start, "\n") {
		if !strings.HasPrefix(line, ">") {
			own = append(own, line)
		}
	}
	line := []rune(text.Line(strings.Join(own, " ")))
	return string(line[:min(len(line), previewLength)])
}

// numberOf reads an ID that pigeon has made of a letter and a number.
func numberOf(letter, id string) (int64, bool) {
	digits, ok := strings.CutPrefix(id, letter)
	n, err := strconv.ParseInt(digits, 10, 64)
	return n, ok && err == nil
}
