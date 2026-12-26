// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/textproto"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
)

const (
	// filePiece is how much of a part is fetched at a time. A large file is never
	// held in memory, and others get the connection between two pieces.
	filePiece = 512 << 10
	// maxFile is how much of one part is fetched in all, encoded. It is far
	// above what mail servers accept, and ends a server that never does.
	maxFile = 1 << 30
)

// Attachment fetches one part of a message, such as a file or a picture, over the
// extra connection, without marking the message as read. It needs Sync to be
// running. The content arrives as it is read, and ctx counts for all of it. A
// read that fails means that what came before it isn't the whole part.
func (a *Account) Attachment(ctx context.Context, m provider.MessageID, name string) (io.ReadCloser, error) {
	path, err := partPath(name)
	if err != nil {
		return nil, err
	}
	f := &fetching{account: a, ctx: ctx, message: m, path: path}
	if err := f.next(); err != nil {
		return nil, err
	}
	encoding := ""
	if header, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(f.mime))); err == nil {
		encoding = header.Get("Content-Transfer-Encoding")
	}
	r, err := decodeFile(encoding, f)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(r), nil
}

// decodeFile undoes the transfer encoding of a file, and never the character
// set. What comes out is the whole file, or a read fails.
func decodeFile(encoding string, f *fetching) (io.Reader, error) {
	encoding = strings.ToLower(strings.TrimSpace(encoding))
	if encoding == "quoted-printable" {
		return &decoded{from: f, body: &quotedPrintable{from: bufio.NewReader(f)}}, nil
	}
	var h message.Header
	h.SetContentType("application/octet-stream", nil)
	h.Set("Content-Transfer-Encoding", encoding)
	// An unknown encoding is left as it is.
	entity, err := message.New(h, f)
	if entity == nil {
		return nil, err
	}
	return &decoded{from: f, body: entity.Body, base64: encoding == "base64"}, nil
}

// fetching reads one part of a message, piece by piece.
type fetching struct {
	account *Account
	ctx     context.Context
	message provider.MessageID
	path    []int

	mime   []byte // the header of the part
	buf    []byte // what is fetched and not yet read
	offset int64
	last   bool  // nothing follows buf
	failed error // the fetch, and not the decoding
}

func (f *fetching) Read(p []byte) (int, error) {
	if f.failed != nil {
		return 0, f.failed
	}
	for len(f.buf) == 0 {
		if f.last {
			return 0, io.EOF
		}
		if err := f.next(); err != nil {
			f.failed = err
			return 0, err
		}
	}
	n := copy(p, f.buf)
	f.buf = f.buf[n:]
	return n, nil
}

// next fetches the piece after what is there.
func (f *fetching) next() error {
	a := f.account
	var content, header []byte
	err := a.use(f.ctx, func(s *session) (err error) {
		for _, at := range a.places.spots(f.message) {
			content, header, err = s.piece(at, f.path, f.offset)
			if !errors.Is(err, errNotThere) {
				return err
			}
		}
		return errNotThere
	})
	if errors.Is(err, errNotThere) {
		return &provider.Failure{Err: errNotThere, Text: "This file is no longer on the server"}
	}
	if err != nil {
		return err
	}
	if f.offset == 0 {
		f.mime = header
	}
	f.buf = content
	f.offset += int64(len(content))
	f.last = len(content) < filePiece
	if f.offset > maxFile {
		return provider.ErrTooLarge
	}
	return nil
}

// errDamaged means that the encoding of a file breaks off in its middle.
var errDamaged = logs.Known(errors.New("the file's encoding is broken"))

// decoded is a part without its transfer encoding.
type decoded struct {
	from   *fetching
	body   io.Reader
	base64 bool
}

func (d *decoded) Read(p []byte) (int, error) {
	n, err := d.body.Read(p)
	switch {
	case d.from.failed != nil:
		return n, d.from.failed
	case err == nil || err == io.EOF:
		return n, err
	case d.base64 && err == io.ErrUnexpectedEOF:
		// Only the last group of four is incomplete, as some programs leave it.
		return n, io.EOF
	}
	// Ending here would pass the start of a file off as all of it.
	return n, &provider.Failure{Err: errDamaged, Text: "This file is damaged in the email"}
}

// quotedPrintable decodes, and leaves what breaks the rules of the encoding as
// it is, so that nothing after it is lost. mime/quotedprintable stops there, and
// at a line of more than 4096 bytes.
type quotedPrintable struct {
	from   *bufio.Reader
	spaces []byte // dropped if the line ends after them
	out    []byte
}

func (q *quotedPrintable) Read(p []byte) (n int, err error) {
	for n < len(p) {
		if len(q.out) > 0 {
			copied := copy(p[n:], q.out)
			q.out, n = q.out[copied:], n+copied
			continue
		}
		c, err := q.from.ReadByte()
		if err != nil {
			return n, err
		}
		switch c {
		case ' ', '\t':
			if q.spaces = append(q.spaces, c); len(q.spaces) > 1000 {
				q.out, q.spaces = q.spaces, nil // longer than any line
			}
		case '\r', '\n':
			q.spaces = q.spaces[:0]
			q.out = append(q.out[:0], c)
		case '=':
			q.out, q.spaces = append(q.spaces, q.escaped()...), nil
		default:
			q.out, q.spaces = append(q.spaces, c), nil
		}
	}
	return n, nil
}

// escaped is what a "=" and what follows it stand for.
func (q *quotedPrintable) escaped() []byte {
	if next, _ := q.from.Peek(2); len(next) == 2 {
		if b, err := hex.DecodeString(string(next)); err == nil {
			q.from.Discard(2)
			return b
		}
	}
	// At the end of a line it only says that the line goes on.
	for length := 1; ; length++ {
		next, _ := q.from.Peek(length)
		if len(next) < length {
			q.from.Discard(len(next))
			return nil
		}
		switch next[length-1] {
		case ' ', '\t', '\r':
		case '\n':
			q.from.Discard(length)
			return nil
		default:
			return []byte("=")
		}
	}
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

// piece fetches the bytes of a part from offset on, and at the start its header.
func (s *session) piece(at spot, path []int, offset int64) (content, header []byte, err error) {
	fresh, err := s.reopen(at.folder, offset == 0) // it may have changed since
	if err != nil {
		return nil, nil, err
	}
	sections := []*imap.FetchItemBodySection{
		{Part: path, Partial: &imap.SectionPartial{Offset: offset, Size: filePiece}, Peek: true},
	}
	if offset == 0 {
		sections = append(sections, &imap.FetchItemBodySection{Part: path, Specifier: imap.PartSpecifierMIME, Peek: true})
	}
	for {
		if s.validity != at.validity {
			return nil, nil, errNotThere
		}
		r, err := s.message(at.uid, &imap.FetchOptions{BodySection: sections})
		if errors.Is(err, errNotThere) && !fresh {
			if fresh, err = s.reopen(at.folder, true); err != nil {
				return nil, nil, err
			}
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		return r.parts[number(path)], r.mime, nil
	}
}
