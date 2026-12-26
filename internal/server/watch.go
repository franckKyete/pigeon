// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
)

// maxWatches is how many things one client can watch at the same time.
const maxWatches = 64

// Watch is one thing that clients can keep an eye on.
type Watch struct {
	Name   string
	Access Access
	open   func(ctx context.Context, fields []byte) (Live, error)
}

// Live is the current state of something that is being watched.
type Live struct {
	// Changed gets a value whenever Read may return something new.
	Changed <-chan struct{}
	// Read returns the whole state. Only differences travel to the client.
	Read func(ctx context.Context) (Rows, error)
	// Stop is called at the end.
	Stop func()
}

// Rows is a whole state, in order.
type Rows struct {
	List []Row
	More bool // there are more than the client asked for
}

// Row is one line of a state. Value becomes a JSON object and has to contain the
// same ID as "id".
type Row struct {
	ID    string
	Value any
}

// DefineWatch describes something to watch. T holds the request's fields.
func DefineWatch[T any](name string, access Access, open func(context.Context, T) (Live, error)) Watch {
	return Watch{name, access, func(ctx context.Context, raw []byte) (Live, error) {
		var fields T
		if err := decodeStrict(raw, &fields); err != nil {
			return Live{}, err
		}
		return open(ctx, fields)
	}}
}

type accessKey struct{}

// AccessOf says who opens a watch, for one that gives some clients more than
// others.
func AccessOf(ctx context.Context) Access {
	a, _ := ctx.Value(accessKey{}).(Access)
	return a
}

// watch sends the whole state, and then what changes, until ctx ends. Because it
// reads the state again only after the last line has been written, a slow client
// gets fewer and newer lines, and nothing piles up for it.
func (c *client) watch(ctx context.Context, e envelope) error {
	w, known := c.server.watches[e.watch]
	if !known {
		return &protocol.Error{Kind: protocol.UnknownRequest, Text: "Pigeon has nothing with this name to watch"}
	}
	if w.Access > c.access {
		return errNotAllowed
	}
	live, err := w.open(context.WithValue(ctx, accessKey{}, c.access), e.fields)
	if err != nil {
		return err
	}
	defer live.Stop()

	last, err := c.read(ctx, live)
	if err != nil {
		return err
	}
	if !c.send(protocol.Watched{Watch: e.id, All: last.rows(), More: last.more}) {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-live.Changed:
		}
		now, err := c.read(ctx, live)
		if err != nil {
			return err
		}
		if line, any := now.since(last); any {
			line.Watch = e.id
			if !c.send(line) {
				return nil
			}
		}
		last = now
	}
}

// state is what a client has been told.
type state struct {
	order []string
	byID  map[string][]byte
	more  bool
}

func (c *client) read(ctx context.Context, live Live) (state, error) {
	rows, err := live.Read(ctx)
	if err != nil {
		return state{}, err
	}
	s := state{byID: make(map[string][]byte, len(rows.List)), more: rows.More}
	size := 0
	for _, r := range rows.List {
		// In a fixed order, so that equal rows are recognised.
		b, err := json.Marshal(r.Value, json.Deterministic(true))
		if err != nil {
			return state{}, err
		}
		if size += len(b) + 1; size > protocol.MaxReply-200 {
			s.more = true // the client asks for a smaller part to see the rest
			break
		}
		s.order = append(s.order, r.ID)
		s.byID[r.ID] = b
	}
	return s, nil
}

func (s state) rows() *[]protocol.Raw {
	all := make([]protocol.Raw, len(s.order))
	for i, id := range s.order {
		all[i] = s.byID[id]
	}
	return &all
}

func (s state) since(old state) (line protocol.Watched, any bool) {
	line.More = s.more
	for _, id := range s.order {
		if !bytes.Equal(s.byID[id], old.byID[id]) {
			line.Set = append(line.Set, s.byID[id])
		}
	}
	for _, id := range old.order {
		if _, still := s.byID[id]; !still {
			line.Remove = append(line.Remove, id)
		}
	}
	return line, len(line.Set) > 0 || len(line.Remove) > 0 || s.more != old.more
}

// runWatch answers a watch request. Afterwards the client hears why it ended,
// unless the connection is gone.
func (c *client) runWatch(ctx context.Context, e envelope) {
	err := c.watch(ctx, e)
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	var known *protocol.Error
	if !errors.As(err, &known) {
		logs.Warn("a watch failed", logs.OwnName(c.server.watches[e.watch].Name), logs.Err(err))
	}
	c.answer(e, nil, err)
}
