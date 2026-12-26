// SPDX-License-Identifier: GPL-3.0-only

// What opening and saving attachments share. A file is fetched only when one of
// the two is asked for.

package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"

	"github.com/franckKyete/pigeon/internal/accounts"
	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/files"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

// maxFiles is how many files of one message are listed, so that the rows of a
// conversation stay small.
const maxFiles = 50

var errNoFile = &protocol.Error{Kind: protocol.NotFound, Text: "This file is gone"}

type fileKey struct {
	message int64
	file    int
}

type transfer struct {
	cancel context.CancelFunc
	// asked is set once the user has cancelled it.
	asked       bool
	size, got   int64
	percentSaid int
}

// transfers are the files that are on their way. The zero value is ready to use.
type transfers struct {
	// Changed is sent when one starts, gets further or ends.
	Changed signal.Signal

	mu      sync.Mutex
	running map[fileKey]*transfer
}

// rows lists the files of a message, and how far each is.
func (t *transfers) rows(m cache.Message) (rows []protocol.File) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, a := range m.Files {
		if a.Inline || len(rows) == maxFiles {
			continue
		}
		name := files.Name(a.Name, a.Type)
		row := protocol.File{File: i + 1, Name: name, Size: a.Size, Opens: files.Opens(name)}
		if one := t.running[fileKey{m.Number, i + 1}]; one != nil {
			row.Fetching, row.Percent = true, one.percentSaid
		}
		rows = append(rows, row)
	}
	return rows
}

func (t *transfers) start(k fileKey, one *transfer) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running[k] != nil {
		return false
	}
	if t.running == nil {
		t.running = map[fileKey]*transfer{}
	}
	t.running[k] = one
	t.Changed.Send()
	return true
}

func (t *transfers) end(k fileKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.running, k)
	t.Changed.Send()
}

func (t *transfers) stop(k fileKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if one := t.running[k]; one != nil {
		one.asked = true
		one.cancel()
	}
}

func (t *transfers) askedFor(one *transfer) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return one.asked
}

// add notes that more of a file is here.
func (t *transfers) add(one *transfer, n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	one.got += int64(n)
	// The size is about right, so it never says that all is there.
	if percent := int(min(99, 100*one.got/max(one.size, 1))); percent != one.percentSaid {
		one.percentSaid = percent
		t.Changed.Send()
	}
}

// counted writes a file and counts it.
type counted struct {
	to   io.Writer
	all  *transfers
	one  *transfer
	fail error // of writing, not of fetching
}

func (c *counted) Write(p []byte) (int, error) {
	n, err := c.to.Write(p)
	c.all.add(c.one, n)
	c.fail = err
	return n, err
}

// wanted is the file that a request names.
type wanted struct {
	// of tells it from every other attachment, whatever its name.
	of   string
	name string
	size int64
	fill func(io.Writer) error // fetches it into a writer
}

// withFile gives use the file that was named, to write it somewhere. The user
// can cancel it. If leaving is set, leaving the conversation does too: what is
// to be opened must not pop up later, but what is being saved goes on.
func (d *Daemon) withFile(ctx context.Context, f protocol.FileFields, leaving bool,
	use func(ctx context.Context, w wanted) (protocol.FileDone, error)) (any, error) {
	open, err := d.data.get()
	if err != nil {
		return nil, err
	}
	m, err := messageText(ctx, open, f.Message)
	if err != nil {
		return nil, err
	}
	if f.File < 1 || f.File > len(m.body.Attachments) {
		return nil, errNoFile
	}
	a := m.body.Attachments[f.File-1]

	// The pictures' views say which conversations are watched.
	if held, err := d.pictures.Of(m.number); err == nil && leaving {
		var done context.CancelFunc
		ctx, done = held.While(ctx)
		defer done()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	k, one := fileKey{m.number, f.File}, &transfer{cancel: cancel, size: a.Size}
	if !d.transfers.start(k, one) {
		return nil, &protocol.Error{Kind: protocol.Changed, Text: "This file is being fetched already"}
	}
	defer d.transfers.end(k)

	of := accountFiles(m.account) + fmt.Sprintf("%s\x00%s", m.id, a.Part)
	answer, err := use(ctx, wanted{of, files.Name(a.Name, a.Type), a.Size, func(to io.Writer) error {
		r, err := open.engine.Attachment(ctx, m.account, m.id, a.Part)
		if err != nil {
			return err
		}
		defer r.Close()
		w := &counted{to: to, all: &d.transfers, one: one}
		_, err = io.Copy(w, r)
		if err == nil {
			err = ctx.Err()
		}
		return err
	}})
	switch {
	case err == nil:
		return answer, nil
	case ctx.Err() != nil:
		// A message that was deleted ends the watch of a conversation too, and
		// that must not look like the user's own wish.
		if _, _, gone := open.cache.MessageAt(context.WithoutCancel(ctx), m.number); !d.transfers.askedFor(one) && errors.Is(gone, cache.ErrNoMessage) {
			return nil, &protocol.Error{Kind: protocol.NotFound, Text: "This file is no longer on the server"}
		}
		return protocol.FileDone{Cancelled: true}, nil
	}
	return nil, fileError(err)
}

// accountFiles is how the names of an account's attachments start, among the
// opened files.
func accountFiles(id accounts.ID) string { return fmt.Sprintf("%d\x00", id) }

// fileError says why a file wasn't opened or saved. Errors of the file system
// name the file, so only their kind is logged.
func fileError(err error) error {
	var known *protocol.Error
	var f *provider.Failure
	var path *os.PathError
	switch {
	case errors.As(err, &known):
		return known
	case errors.Is(err, files.ErrProgram):
		return &protocol.Error{Kind: protocol.NotAllowed, Text: "Pigeon doesn't open this kind of file, as it may run as a program. Save it instead"}
	case errors.Is(err, files.ErrNotMemory):
		return &protocol.Error{Kind: protocol.NotSupported, Text: "Pigeon's folder for opened files isn't kept in memory, so the file isn't written to disk. Save it instead"}
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return &protocol.Error{Kind: protocol.Failed, Text: "There isn't enough room for this file"}
	case errors.As(err, &f):
		return forClients(err)
	case errors.Is(err, provider.ErrOffline):
		return &protocol.Error{Kind: protocol.Offline, Text: "The server can't be reached right now"}
	case errors.Is(err, provider.ErrSignIn):
		return &protocol.Error{Kind: protocol.SignIn, Text: "The sign-in was refused"}
	case errors.Is(err, provider.ErrTooLarge):
		return &protocol.Error{Kind: protocol.TooLarge, Text: "This file is too large"}
	}
	logs.Warn("a file couldn't be written or fetched", logs.Err(err))
	if errors.As(err, &path) {
		return &protocol.Error{Kind: protocol.Failed, Text: "The file couldn't be written"}
	}
	return &protocol.Error{Kind: protocol.Failed, Text: "This file couldn't be fetched"}
}
