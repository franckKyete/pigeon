// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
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

var errTooLong = &protocol.Error{Kind: protocol.TooLarge, Text: "The line is longer than 4 MB"}

type client struct {
	server *Server
	conn   net.Conn
	access Access

	writing sync.Mutex
}

func newClient(s *Server, conn net.Conn) *client {
	return &client{server: s, conn: conn, access: Command}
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
	for lines.Scan() {
		request, err := parse(lines.Bytes())
		if err != nil {
			c.answer(request.id, nil, err)
			continue
		}
		free <- struct{}{}
		running.Add(1)
		logs.Go(func() {
			defer func() { <-free; running.Done() }()
			ok, err := c.do(ctx, request)
			c.answer(request.id, ok, err)
		})
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		c.answer(0, nil, errTooLong)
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
	var theirs protocol.Hello
	if decodeStrict(lines.Bytes(), &theirs) != nil || theirs.Hello == nil {
		return refuse(&protocol.Error{Kind: protocol.BadRequest, Text: `The first line has to be {"hello": 0, "version": "…"}`})
	}
	if *theirs.Hello != protocol.Format {
		return refuse(&protocol.Error{Kind: protocol.NotSupported, Text: "This pigeon speaks format number 0"})
	}
	if theirs.Version != c.server.version {
		logs.Info("a client has another version", logs.Version(theirs.Version))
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
		return nil, &protocol.Error{Kind: protocol.NotAllowed, Text: "This program isn't allowed to ask for that"}
	}
	return r.handle(ctx, e.fields)
}

// answer sends the result of a request.
func (c *client) answer(id int64, ok any, err error) {
	if err != nil {
		var known *protocol.Error
		if !errors.As(err, &known) {
			logs.Warn("a request failed", logs.Err(err))
			known = &protocol.Error{Kind: protocol.Failed, Text: "Something went wrong in pigeon"}
		}
		c.send(protocol.Reply{ID: id, Error: known})
		return
	}
	if ok == nil {
		ok = struct{}{}
	}
	b, err := json.Marshal(ok)
	if err == nil && len(b) > protocol.MaxReply-100 {
		err = &protocol.Error{Kind: protocol.TooLarge, Text: "The answer is too long for one line"}
	}
	if err != nil {
		c.answer(id, nil, err)
		return
	}
	c.send(protocol.Reply{ID: id, OK: b})
}

// send writes one line. A client that doesn't read is disconnected.
func (c *client) send(v any) bool {
	b, err := json.Marshal(v)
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
