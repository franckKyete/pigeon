// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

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
	handle func(ctx context.Context, fields []byte) (any, error)
}

// NoFields is for requests that have none of their own.
type NoFields struct{}

// Define describes a request. T holds its fields, and any other field is refused.
func Define[T any](name string, access Access, handle func(context.Context, T) (any, error)) Request {
	return Request{name, access, func(ctx context.Context, raw []byte) (any, error) {
		var fields T
		if err := decodeStrict(raw, &fields); err != nil {
			return nil, err
		}
		return handle(ctx, fields)
	}}
}

func decodeStrict(raw []byte, into any) error {
	if err := json.Unmarshal(raw, into, json.RejectUnknownMembers(true)); err != nil {
		// The error would quote what the client sent.
		return &protocol.Error{Kind: protocol.BadRequest, Text: "The request has a field that pigeon doesn't know, or a value of the wrong type"}
	}
	return nil
}

// envelope is what every request has in common.
type envelope struct {
	id      int64
	do      string // or
	watch   string
	confirm string // the key of an answered question
	fields  []byte // the rest
}

var errNotRequest = &protocol.Error{Kind: protocol.BadRequest, Text: `A request is one line of JSON with a whole number "id" and a text "do" or "watch"`}

func parse(line []byte) (envelope, error) {
	var e envelope
	var all map[string]jsontext.Value
	if json.Unmarshal(line, &all) != nil {
		return e, errNotRequest
	}
	if all["id"].Kind() != '0' || json.Unmarshal(all["id"], &e.id) != nil {
		return e, errNotRequest
	}
	delete(all, "id")
	for name, into := range map[string]*string{"do": &e.do, "watch": &e.watch, "confirm": &e.confirm} {
		if v, ok := all[name]; ok && (json.Unmarshal(v, into) != nil || *into == "") {
			return e, errNotRequest
		}
		delete(all, name)
	}
	if (e.do == "") == (e.watch == "") {
		return e, errNotRequest
	}
	// In a fixed order, so that the same request is recognised after a question.
	fields, err := json.Marshal(all, json.Deterministic(true))
	e.fields = fields
	return e, err
}

func (r Request) key() (string, Access) { return r.Name, r.Access }
func (w Watch) key() (string, Access)   { return w.Name, w.Access }

// table holds requests or watches by name.
func table[T interface{ key() (string, Access) }](list []T) (map[string]T, error) {
	t := make(map[string]T, len(list))
	for _, r := range list {
		name, access := r.key()
		if access < Command || access > Panel {
			return nil, fmt.Errorf("%q has no access level", name)
		}
		if _, twice := t[name]; twice || name == "" {
			return nil, fmt.Errorf("the name %q is empty or used twice", name)
		}
		t[name] = r
	}
	return t, nil
}
