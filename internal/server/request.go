// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/franckKyete/pigeon/internal/protocol"
)

// Access says who may make a request. The zero value is deliberately no level,
// so that a request without one is noticed.
type Access int

const (
	// Command is what the pigeon command, and any other program, may ask.
	Command Access = iota + 1
	// All is for the user's own tools once they are switched on.
	All
	// Panel is for the panel only.
	Panel
)

func (a Access) String() string {
	switch a {
	case Command:
		return "command"
	case All:
		return "all"
	case Panel:
		return "panel"
	}
	return "none"
}

// Request is one thing that clients can ask for.
type Request struct {
	Name   string
	Access Access
	handle func(ctx context.Context, fields json.RawMessage) (any, error)
}

// NoFields is for requests that have none of their own.
type NoFields struct{}

// Define describes a request. T holds its fields, and any other field is refused.
func Define[T any](name string, access Access, handle func(context.Context, T) (any, error)) Request {
	return Request{name, access, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var fields T
		if err := decodeStrict(raw, &fields); err != nil {
			return nil, err
		}
		return handle(ctx, fields)
	}}
}

func decodeStrict(raw []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		// The error would quote what the client sent.
		return &protocol.Error{Kind: protocol.BadRequest, Text: "The request has a field that pigeon doesn't know, or a value of the wrong type"}
	}
	return nil
}

// envelope is what every request has in common.
type envelope struct {
	id     int64
	do     string
	fields json.RawMessage // the rest
}

var errNotRequest = &protocol.Error{Kind: protocol.BadRequest, Text: `A request is one line of JSON with a whole number "id" and a text "do"`}

func parse(line []byte) (envelope, error) {
	var e envelope
	var all map[string]json.RawMessage
	d := json.NewDecoder(bytes.NewReader(line))
	if err := d.Decode(&all); err != nil || all == nil {
		return e, errNotRequest
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return e, errNotRequest
	}
	if json.Unmarshal(all["id"], &e.id) != nil || json.Unmarshal(all["do"], &e.do) != nil || e.do == "" {
		return e, errNotRequest
	}
	delete(all, "id")
	delete(all, "do")
	fields, err := json.Marshal(all)
	e.fields = fields
	return e, err
}

// table holds the requests by name.
func table(requests []Request) (map[string]Request, error) {
	t := make(map[string]Request, len(requests))
	for _, r := range requests {
		if r.Access < Command || r.Access > Panel {
			return nil, fmt.Errorf("request %q has no access level", r.Name)
		}
		if _, twice := t[r.Name]; twice || r.Name == "" {
			return nil, fmt.Errorf("request name %q is empty or used twice", r.Name)
		}
		t[r.Name] = r
	}
	return t, nil
}
