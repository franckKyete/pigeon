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

// ErrDeclined means that the user didn't say yes to a question.
var ErrDeclined = errors.New("not confirmed")

// Ask sends a request and waits for its answer. fields is a struct or map with
// the request's own fields, or nil. ok receives the answer, unless it is nil. A
// question from the daemon counts as declined.
func (c *Client) Ask(do string, fields, ok any) error {
	return c.AskUser(do, fields, ok, func(Confirm) bool { return false })
}

// AskUser is Ask for requests that can lead to a question.
func (c *Client) AskUser(do string, fields, ok any, answer func(Confirm) bool) error {
	line, err := toMap(fields)
	if err != nil {
		return err
	}
	line["do"] = do
	for {
		var r Reply
		if err := c.request(line, &r); err != nil {
			return err
		}
		switch {
		case r.Error != nil:
			return r.Error
		case r.ID != c.next:
			return fmt.Errorf("got answer %d to request %d", r.ID, c.next)
		case r.Confirm != nil:
			if !answer(*r.Confirm) {
				return ErrDeclined
			}
			line["confirm"] = r.Confirm.Key
			continue
		case ok == nil:
			return nil
		}
		return json.Unmarshal(r.OK, ok)
	}
}

// Look returns the whole state of something that can be watched, once. all
// receives its rows. The connection can't be used for anything else afterwards.
func (c *Client) Look(watch string, fields, all any) (more bool, err error) {
	line, err := toMap(fields)
	if err != nil {
		return false, err
	}
	line["watch"] = watch
	var r struct {
		Watched
		Error *Error `json:"error"`
	}
	if err := c.request(line, &r); err != nil {
		return false, err
	}
	if r.Error != nil {
		return false, r.Error
	}
	b, err := json.Marshal(r.All)
	if err != nil {
		return false, err
	}
	return r.More, json.Unmarshal(b, all)
}

// Follow keeps watching something and calls each for every row that is new or has
// changed. It returns only with an error, which is io.EOF if the daemon stops.
// Rows that are removed aren't reported.
func (c *Client) Follow(watch string, fields any, each func(row Raw) error) error {
	line, err := toMap(fields)
	if err != nil {
		return err
	}
	line["watch"] = watch
	type answer struct {
		Watched
		Error *Error `json:"error"`
	}
	var r answer
	err = c.request(line, &r)
	// From now on, silence only means that nothing changes.
	c.conn.SetDeadline(time.Time{})
	for err == nil {
		if r.Error != nil {
			return r.Error
		}
		rows := r.Set
		if r.All != nil {
			rows = *r.All
		}
		for _, row := range rows {
			if err := each(row); err != nil {
				return err
			}
		}
		r = answer{}
		err = c.receive(&r)
	}
	return err
}

func (c *Client) request(line map[string]any, answer any) error {
	c.next++
	line["id"] = c.next
	c.conn.SetDeadline(time.Now().Add(c.Patience))
	if err := c.send(line); err != nil {
		return err
	}
	return c.receive(answer)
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
