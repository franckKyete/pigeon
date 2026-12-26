// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
)

// maxOriginal is above what mail servers accept for one message.
const maxOriginal = 64 << 20

// Original fetches the complete message over the extra connection, without
// marking it as read. It needs Sync to be running.
func (a *Account) Original(ctx context.Context, m provider.MessageID) (io.ReadCloser, error) {
	var raw []byte
	err := a.use(ctx, func(s *session) (err error) {
		for _, at := range a.places.spots(m) {
			raw, err = s.original(at)
			if !errors.Is(err, errNotThere) {
				return err
			}
		}
		return errNotThere
	})
	if err != nil {
		return nil, err
	}
	if len(raw) > maxOriginal {
		return nil, provider.ErrTooLarge
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}

// original fetches the message at a place, up to one byte more than is accepted.
func (s *session) original(at spot) (raw []byte, err error) {
	// Opened again, as it may have changed since.
	if _, err := s.reopen(at.folder, true); err != nil {
		return nil, err
	}
	if s.validity != at.validity {
		return nil, errNotThere
	}
	whole := &imap.FetchItemBodySection{Partial: &imap.SectionPartial{Size: maxOriginal + 1}, Peek: true}
	err = s.conn.await(longTime, func() error {
		answers := s.client.Fetch(imap.UIDSetNum(at.uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{whole}})
		for answer := answers.Next(); answer != nil; answer = answers.Next() {
			one, got, err := readParts(answer, maxOriginal+1)
			if err != nil {
				return err
			}
			if got == at.uid && len(one.parts[""]) > 0 {
				raw = one.parts[""]
			}
		}
		return answers.Close()
	})
	// A message that is just being deleted comes out empty.
	if err == nil && len(raw) == 0 {
		err = errNotThere
	}
	return raw, err
}
