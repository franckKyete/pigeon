// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message/textproto"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Attachment fetches one part of a message, such as a file or a picture, over the
// extra connection, without marking the message as read. It needs Sync to be
// running.
func (a *Account) Attachment(ctx context.Context, m provider.MessageID, name string) (io.ReadCloser, error) {
	path, err := partPath(name)
	if err != nil {
		return nil, err
	}
	var content []byte
	err = a.use(ctx, func(s *session) (err error) {
		for _, at := range a.places.spots(m) {
			content, err = s.attachment(at, path)
			if !errors.Is(err, errNotThere) {
				return err
			}
		}
		return errNotThere
	})
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(content)), nil
}

// partPath reads a part number, such as "1.2".
func partPath(name string) (path []int, err error) {
	for digits := range strings.SplitSeq(name, ".") {
		n, err := strconv.Atoi(digits)
		if err != nil || n < 1 || len(path) == maxParts {
			return nil, errors.New("this is no part of a message")
		}
		path = append(path, n)
	}
	return path, nil
}

func (s *session) attachment(at spot, path []int) ([]byte, error) {
	// Opened again, as it may have changed since.
	if _, err := s.reopen(at.folder, true); err != nil {
		return nil, err
	}
	if s.validity != at.validity {
		return nil, errNotThere
	}
	r, err := s.message(at.uid, &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{
		{Part: path, Specifier: imap.PartSpecifierMIME, Peek: true},
		{Part: path, Partial: &imap.SectionPartial{Size: maxEncoded}, Peek: true},
	}})
	if err != nil {
		return nil, err
	}
	content := r.parts[number(path)]
	// As much as is read of one part: what reaches it may be cut off.
	if len(content) >= maxEncoded {
		return nil, provider.ErrTooLarge
	}
	header, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(r.mime)))
	if err != nil {
		return content, nil
	}
	// Only the transfer encoding is undone, never the character set.
	return decode(part{mediaType: "application/octet-stream", encoded: header.Get("Content-Transfer-Encoding")}, content), nil
}
