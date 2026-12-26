// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"strings"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
)

// messageTextRequest gives one part of the text of a message, which is fetched
// now if it isn't stored. It marks nothing as read.
func (d *Daemon) messageTextRequest() server.Request {
	return server.Define("message.text", server.All, func(ctx context.Context, f protocol.TextFields) (any, error) {
		open, err := d.data.get()
		if err != nil {
			return nil, err
		}
		m, err := messageText(ctx, open, f.Message)
		if err != nil {
			return nil, err
		}
		return textPart(m.body, f.Part)
	})
}

var errNoMessage = &protocol.Error{Kind: protocol.NotFound, Text: "This message is gone"}

// message is a message that a client named, with its text.
type message struct {
	number  int64
	account accounts.ID
	id      provider.MessageID
	body    provider.Body
}

// messageText reads the text of a message, which is fetched now if it isn't
// stored.
func messageText(ctx context.Context, open *opened, name string) (m message, err error) {
	number, ok := numberOf("m", name)
	if !ok {
		return m, errNoMessage
	}
	account, id, err := open.cache.MessageAt(ctx, number)
	if errors.Is(err, cache.ErrNoMessage) {
		return m, errNoMessage
	}
	if err != nil {
		return m, err
	}
	m = message{number: number, account: accounts.ID(account), id: id}
	m.body, err = open.engine.Text(ctx, m.account, id)
	if err != nil {
		return m, textError(ctx, err)
	}
	return m, nil
}

func textError(ctx context.Context, err error) error {
	var f *provider.Failure
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &f):
		return forClients(err)
	case errors.Is(err, provider.ErrOffline):
		return &protocol.Error{Kind: protocol.Offline, Text: "The server can't be reached right now"}
	case errors.Is(err, provider.ErrSignIn):
		return &protocol.Error{Kind: protocol.SignIn, Text: "The sign-in was refused"}
	}
	logs.Warn("fetching a text failed", logs.Err(err))
	return &protocol.Error{Kind: protocol.Failed, Text: "This email couldn't be fetched"}
}

// textPart cuts what the panel asked for out of a text.
func textPart(body provider.Body, part int) (protocol.Text, error) {
	list := body.Blocks
	// A service without formatting has only the plain text.
	if len(list) == 0 && body.Text != "" {
		list = []provider.Block{{Spans: []provider.Span{{Text: body.Text}}}}
	}
	parts := blocks.Parts(list)
	t := protocol.Text{Part: part, Parts: len(parts), Blocks: []protocol.Block{}, Unreadable: body.Unreadable}
	if part < 0 || part > 0 && part >= len(parts) {
		return t, &protocol.Error{Kind: protocol.Changed, Text: "The text has changed. Open the conversation again"}
	}
	var folded []provider.Block
	for _, b := range list {
		if b.Folded {
			folded = append(folded, b)
		}
	}
	for line := range strings.SplitSeq(blocks.Plain(folded, nil), "\n") {
		if strings.TrimLeft(line, "> ") != "" {
			t.Quoted++
		}
	}
	for _, p := range picturesOf(list) {
		if pictureSource(p) == protocol.PictureOnWeb {
			t.Web++
		}
	}
	if part < len(parts) {
		pictures := 0
		for _, before := range parts[:part] {
			pictures += len(picturesOf(before))
		}
		for _, b := range parts[part] {
			w := wireBlock(b)
			if b.Picture != nil {
				pictures++
				w.Picture, w.Source = pictures, pictureSource(b.Picture)
			}
			t.Blocks = append(t.Blocks, w)
		}
		t.Warnings = warnings(t.Blocks, body.Links)
	}
	return t, nil
}

var kinds = map[provider.BlockKind]string{
	provider.Paragraph: "paragraph", provider.Heading: "heading", provider.ListItem: "item",
	provider.Table: "table", provider.PictureBlock: "picture", provider.Rule: "rule",
}

// wireBlock is a block as it travels. Addresses of links and pictures stay here.
func wireBlock(b provider.Block) protocol.Block {
	w := protocol.Block{
		Kind: kinds[b.Kind], Level: b.Level, Number: b.Number, Quote: b.Quote, Folded: b.Folded,
		Spans: wireSpans(b.Spans), Header: b.Header,
	}
	for _, row := range b.Rows {
		cells := make([][]protocol.Span, len(row))
		for i, cell := range row {
			cells[i] = wireSpans(cell)
		}
		w.Rows = append(w.Rows, cells)
	}
	if b.Picture != nil {
		w.Alt, w.Link = b.Picture.Alt, b.Picture.Link
		w.Width, w.Height = b.Picture.Width, b.Picture.Height
	}
	return w
}

func wireSpans(spans []provider.Span) []protocol.Span {
	out := make([]protocol.Span, len(spans))
	for i, s := range spans {
		out[i] = protocol.Span{Text: s.Text, Bold: s.Bold, Italic: s.Italic, Link: s.Link}
		if s.Colour.Set {
			out[i].Colour = s.Colour.RGB
		}
	}
	return out
}
