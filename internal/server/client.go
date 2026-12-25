// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/protocol"
)

const (
	helloTime = 10 * time.Second
	// stuckTime is how long a client may leave its answers unread.
	stuckTime = 30 * time.Second
	// atOnce is how many requests of one client run at the same time. Further
	// ones wait in the socket.
	atOnce = 16
)

var errNotAllowed = &protocol.Error{Kind: protocol.NotAllowed, Text: "This program isn't allowed to ask for that"}

var errTooLong = &protocol.Error{Kind: protocol.TooLarge, Text: "The line is longer than 4 MB"}

type client struct {
	server *Server
	conn   net.Conn
	access Access

	questions questions
	writing   sync.Mutex
}

func newClient(s *Server, conn net.Conn, access Access) *client {
	return &client{server: s, conn: conn, access: access}
}

func (c *client) run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Closing is what ends a blocked read.
	defer context.AfterFunc(ctx, func() { c.conn.Close() })()
	defer c.conn.Close()

	lines := bufio.NewScanner(c.conn)
	lines.Buffer(make([]byte, 0, 4096), protocol.MaxRequest+1)

	c.conn.SetReadDeadline(time.Now().Add(helloTime))
	if !c.hello(lines) {
		return
	}
	c.conn.SetReadDeadline(time.Time{})

	// A client may close its side after asking, and still read the answers.
	var running sync.WaitGroup
	defer running.Wait()
	free := make(chan struct{}, atOnce)
	watching, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	var watches atomic.Int32
	// The running watches by their id, to end one that is replaced.
	ends := map[int64]func(){}
	for lines.Scan() {
		request, err := parse(lines.Bytes())
		if err != nil {
			c.answer(request, nil, err)
			continue
		}
		if request.watch != "" {
			// A watch with the id of a running one takes its place. The old one
			// sends nothing after this.
			if end := ends[request.id]; end != nil {
				end()
				delete(ends, request.id)
			}
			if watches.Load() >= maxWatches {
				c.answer(request, nil, &protocol.Error{Kind: protocol.TooLarge, Text: "This program watches too many things at once"})
				continue
			}
			running.Add(1)
			watches.Add(1)
			one, stop := context.WithCancel(watching)
			done := make(chan struct{})
			ends[request.id] = func() {
				stop()
				<-done
			}
			logs.Go(func() {
				defer running.Done()
				defer close(done)
				defer watches.Add(-1)
				defer stop()
				c.runWatch(one, request)
			})
			continue
		}
		free <- struct{}{}
		running.Add(1)
		logs.Go(func() {
			defer func() { <-free; running.Done() }()
			ok, err := c.do(ctx, request)
			c.answer(request, ok, err)
		})
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		c.answer(envelope{}, nil, errTooLong)
	}
}

// hello exchanges the first lines and says whether both sides fit together.
func (c *client) hello(lines *bufio.Scanner) bool {
	ours := protocol.NewHello(c.server.version)
	refuse := func(err *protocol.Error) bool {
		ours.Error = err
		c.send(ours)
		return false
	}
	if !lines.Scan() {
		if errors.Is(lines.Err(), bufio.ErrTooLong) {
			return refuse(errTooLong)
		}
		return false
	}
	// The number comes first, because another format may have other fields.
	var number struct {
		Hello *int `json:"hello"`
	}
	if json.Unmarshal(lines.Bytes(), &number) == nil && number.Hello != nil && *number.Hello != protocol.Format {
		return refuse(&protocol.Error{Kind: protocol.NotSupported, Text: fmt.Sprintf("This pigeon speaks format number %d", protocol.Format)})
	}
	var theirs struct {
		Hello   *int   `json:"hello"`
		Version string `json:"version"`
	}
	if decodeStrict(lines.Bytes(), &theirs) != nil || theirs.Hello == nil || theirs.Version == "" {
		return refuse(&protocol.Error{Kind: protocol.BadRequest, Text: `The first line has to be {"hello": 0, "version": "…"}`})
	}
	if theirs.Version != c.server.version {
		logs.Info("a client has another version")
	}
	ours.Access = c.access.String()
	return c.send(ours)
}

func (c *client) do(ctx context.Context, e envelope) (any, error) {
	r, known := c.server.requests[e.do]
	if !known {
		return nil, &protocol.Error{Kind: protocol.UnknownRequest, Text: "Pigeon doesn't know this request"}
	}
	if r.Access > c.access {
		return nil, errNotAllowed
	}
	ctx, err := c.questions.begin(ctx, e)
	if err != nil {
		return nil, err
	}
	return r.handle(ctx, e.fields)
}

// answer sends the result of a request.
func (c *client) answer(to envelope, ok any, err error) {
	var q asked
	if errors.As(err, &q) {
		c.send(protocol.Reply{ID: to.id, Confirm: &q.Confirm})
		return
	}
	if err != nil {
		var known *protocol.Error
		if !errors.As(err, &known) {
			logs.Warn("a request failed", logs.OwnName(c.server.requests[to.do].Name), logs.Err(err))
			known = &protocol.Error{Kind: protocol.Failed, Text: "Something went wrong in pigeon"}
		}
		c.send(protocol.Reply{ID: to.id, Error: known})
		return
	}
	if ok == nil {
		ok = struct{}{}
	}
	b, err := encode(ok)
	if err == nil && len(b) > protocol.MaxReply-100 {
		err = &protocol.Error{Kind: protocol.TooLarge, Text: "The answer is too long for one line"}
	}
	if err != nil {
		c.answer(to, nil, err)
		return
	}
	c.send(protocol.Reply{ID: to.id, OK: b})
}

// encode writes a value as JSON. Unlike json.Marshal it leaves "<", ">" and "&"
// as they are: six bytes for each would let a text of nothing else burst the
// longest line.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	w := json.NewEncoder(&b)
	w.SetEscapeHTML(false)
	err := w.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}

// send writes one line. A client that doesn't read is disconnected.
func (c *client) send(v any) bool {
	b, err := encode(v)
	if err != nil {
		logs.Warn("an answer could not be written", logs.Err(err))
		return false
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(stuckTime))
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		c.conn.Close()
		return false
	}
	return true
}
