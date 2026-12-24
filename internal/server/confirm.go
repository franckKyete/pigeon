// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json/v2"
	"slices"
	"sync"

	"github.com/franckKyete/pigeon/internal/protocol"
)

// maxQuestions is how many unanswered questions one client can have. Older ones
// are forgotten.
const maxQuestions = 16

// questions remembers what one client was asked. They end with its connection.
type questions struct {
	mu   sync.Mutex
	open []question
}

// question belongs to exactly one request. texts holds what the user has seen:
// the questions already answered with yes, and the newest one.
type question struct {
	key     string
	request [sha256.Size]byte
	texts   []string
}

// asked is an error that carries a question to the client.
type asked struct{ protocol.Confirm }

func (asked) Error() string { return "the user has to confirm this first" }

type confirming struct {
	questions *questions
	request   [sha256.Size]byte
	accepted  []string // what the request's key says yes to
}

type confirmingKey struct{}

// Confirm asks the user a question before something risky. It returns nil only
// if this very request has been confirmed with this very text. Its error goes
// back to the client, so handlers return it as it is.
func Confirm(ctx context.Context, text, yes string) error {
	c := ctx.Value(confirmingKey{}).(*confirming)
	if slices.Contains(c.accepted, text) {
		return nil
	}
	q := question{key: rand.Text(), request: c.request, texts: append(slices.Clone(c.accepted), text)}
	c.questions.mu.Lock()
	defer c.questions.mu.Unlock()
	if len(c.questions.open) >= maxQuestions {
		c.questions.open = c.questions.open[1:]
	}
	c.questions.open = append(c.questions.open, q)
	return asked{protocol.Confirm{Key: q.key, Text: text, Yes: yes}}
}

// begin prepares a request for Confirm. Its key, if it has one, is used up.
func (q *questions) begin(ctx context.Context, e envelope) (context.Context, error) {
	c := &confirming{questions: q}
	// The fields may hold a password, so only their sum is kept.
	sum, err := json.Marshal([]string{e.do, string(e.fields)})
	if err != nil {
		return nil, err
	}
	c.request = sha256.Sum256(sum)
	if e.confirm != "" {
		q.mu.Lock()
		defer q.mu.Unlock()
		i := slices.IndexFunc(q.open, func(o question) bool { return o.key == e.confirm && o.request == c.request })
		if i < 0 {
			return nil, &protocol.Error{Kind: protocol.Changed, Text: "This question was already answered, or belongs to another request"}
		}
		c.accepted = q.open[i].texts
		q.open = slices.Delete(q.open, i, i+1)
	}
	return context.WithValue(ctx, confirmingKey{}, c), nil
}
