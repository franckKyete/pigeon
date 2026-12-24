// SPDX-License-Identifier: GPL-3.0-only

package protocol

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// Client is one connection to the daemon, used by one goroutine at a time.
type Client struct {
	// Daemon is what the daemon said about itself.
	Daemon Hello
	// Patience is how long one answer may take.
	Patience time.Duration

	conn  net.Conn
	lines *bufio.Reader
	next  int64
}

// Dial connects and says hello. A daemon that speaks another format is
// reported in Daemon.Error, not as a failure to connect.
func Dial(socket, version string) (*Client, error) {
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		return nil, err
	}
	c := &Client{Patience: 15 * time.Second, conn: conn, lines: bufio.NewReader(conn)}
	if err := c.hello(version); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) hello(version string) error {
	c.conn.SetDeadline(time.Now().Add(c.Patience))
	if err := c.send(NewHello(version)); err != nil {
		return err
	}
	if err := c.receive(&c.Daemon); err != nil {
		return err
	}
	if c.Daemon.Hello == nil {
		return errors.New("the program on pigeon's socket doesn't speak its format")
	}
	return nil
}

// Close ends the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Ask sends a request and waits for its answer. fields is a struct or map with
// the request's own fields, or nil. ok receives the answer, unless it is nil.
func (c *Client) Ask(do string, fields, ok any) error {
	line, err := toMap(fields)
	if err != nil {
		return err
	}
	c.next++
	line["id"] = c.next
	line["do"] = do
	c.conn.SetDeadline(time.Now().Add(c.Patience))
	if err := c.send(line); err != nil {
		return err
	}
	var r Reply
	if err := c.receive(&r); err != nil {
		return err
	}
	switch {
	case r.Error != nil:
		return r.Error
	case r.ID != c.next:
		return fmt.Errorf("got answer %d to request %d", r.ID, c.next)
	case ok == nil:
		return nil
	}
	return json.Unmarshal(r.OK, ok)
}

func (c *Client) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = c.conn.Write(append(b, '\n'))
	return err
}

func (c *Client) receive(v any) error {
	line, err := c.lines.ReadBytes('\n')
	if err != nil {
		return err
	}
	return json.Unmarshal(line, v)
}

func toMap(fields any) (map[string]any, error) {
	line := map[string]any{}
	if fields == nil {
		return line, nil
	}
	b, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return line, json.Unmarshal(b, &line)
}
