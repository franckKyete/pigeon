// SPDX-License-Identifier: GPL-3.0-only

package gmail

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/logs"
)

// client is a small IMAP client for what only Gmail has. It signs in, opens a
// folder for reading, and asks for thread IDs. The mail library does the rest on
// another connection.
type client struct {
	conn    net.Conn
	r       *bufio.Reader
	counter int
	limit   int // of one answer, in bytes
}

var errStrange = logs.Known(errors.New("a server's answer makes no sense"))

const (
	// maxAnswer is far more than one answer here needs.
	maxAnswer = 1 << 20
	// maxFound is room for the numbers of about two million messages that a
	// search found.
	maxFound = 16 << 20
	// maxLines limits all answers to one command.
	maxLines = 100_000
)

func signIn(conn net.Conn, user, password string) (*client, error) {
	c := &client{conn: conn, r: bufio.NewReader(conn), limit: maxAnswer}
	hello, err := c.answer()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(strings.ToUpper(hello), "* OK") {
		return nil, errStrange
	}
	tag := c.tag()
	if err := c.say(tag + " AUTHENTICATE PLAIN"); err != nil {
		return nil, err
	}
	secret := base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00" + password))
	return c, c.finish(tag, func(line string) error {
		if !strings.HasPrefix(line, "+") {
			return nil
		}
		return c.say(secret)
	})
}

var (
	threadPart = regexp.MustCompile(`(?i)[( ]X-GM-THRID ([0-9]+)[) ]`)
	uidPart    = regexp.MustCompile(`(?i)[( ]UID ([0-9]+)[) ]`)
	validity   = regexp.MustCompile(`(?i)\[UIDVALIDITY ([0-9]+)\]`)
)

// Of returns Gmail's thread IDs. A folder that is gone or was numbered anew has
// none.
func (c *client) Of(folder string, numbering uint32, uids []imap.UID) (map[imap.UID]uint64, error) {
	// Each time anew, because an open folder may not show new messages yet.
	var now uint64
	err := c.command("EXAMINE "+quote(encode(folder)), func(line string) error {
		if m := validity.FindStringSubmatch(line); m != nil {
			now, _ = strconv.ParseUint(m[1], 10, 32)
		}
		return nil
	})
	var refusal *imap.Error
	if errors.As(err, &refusal) && refusal.Type == imap.StatusResponseTypeNo || err == nil && uint32(now) != numbering {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	wanted := map[imap.UID]bool{}
	for _, uid := range uids {
		wanted[uid] = true
	}
	threads := map[imap.UID]uint64{}
	err = c.command("UID FETCH "+imap.UIDSetNum(uids...).String()+" (X-GM-THRID)", func(line string) error {
		thread, uid := threadPart.FindStringSubmatch(line), uidPart.FindStringSubmatch(line)
		if thread == nil || uid == nil {
			return nil // it is about something else
		}
		id, err := strconv.ParseUint(thread[1], 10, 64)
		number, err2 := strconv.ParseUint(uid[1], 10, 32)
		if err != nil || err2 != nil {
			return errStrange
		}
		if wanted[imap.UID(number)] {
			threads[imap.UID(number)] = id
		}
		return nil
	})
	if errors.As(err, &refusal) && refusal.Type == imap.StatusResponseTypeNo {
		err = nil // Gmail couldn't read some of them, but the others came
	}
	return threads, err
}

// Search returns what Gmail's search finds in a folder. A folder that is gone
// gives the server's refusal.
func (c *client) Search(folder, query string) (numbering uint32, uids []imap.UID, err error) {
	err = c.command("EXAMINE "+quote(encode(folder)), func(line string) error {
		if m := validity.FindStringSubmatch(line); m != nil {
			n, _ := strconv.ParseUint(m[1], 10, 32)
			numbering = uint32(n)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	// All numbers come on one line.
	c.limit = maxFound
	defer func() { c.limit = maxAnswer }()
	err = c.command("UID SEARCH X-GM-RAW "+quote(query), func(line string) error {
		rest, ok := strings.CutPrefix(line, "* SEARCH")
		if !ok {
			return nil // it is about something else
		}
		for _, word := range strings.Fields(rest) {
			n, err := strconv.ParseUint(word, 10, 32)
			if err != nil {
				return errStrange
			}
			uids = append(uids, imap.UID(n))
		}
		return nil
	})
	return numbering, uids, err
}

// Alive asks for any reply.
func (c *client) Alive() error { return c.command("NOOP", nil) }

func (c *client) tag() string {
	c.counter++
	return "g" + strconv.Itoa(c.counter)
}

func (c *client) say(line string) error {
	_, err := io.WriteString(c.conn, line+"\r\n")
	return err
}

func (c *client) command(text string, each func(line string) error) error {
	tag := c.tag()
	if err := c.say(tag + " " + text); err != nil {
		return err
	}
	return c.finish(tag, each)
}

// finish hands each answer to a function, until the command is done.
func (c *client) finish(tag string, each func(line string) error) error {
	for range maxLines {
		line, err := c.answer()
		if err != nil {
			return err
		}
		if rest, last := strings.CutPrefix(line, tag+" "); last {
			return result(rest)
		}
		if strings.HasPrefix(strings.ToUpper(line), "* BYE") {
			return io.EOF
		}
		if each != nil {
			if err := each(line); err != nil {
				return err
			}
		}
	}
	return errStrange
}

var statusCode = regexp.MustCompile(`^\[([^\] ]+)[^\]]*\] ?`)

// result reads the last line of an answer. The mail library's error type is used,
// so that a refusal means the same on both connections.
func result(line string) error {
	kind, words, _ := strings.Cut(line, " ")
	e := &imap.Error{Type: imap.StatusResponseType(strings.ToUpper(kind))}
	if m := statusCode.FindStringSubmatch(words); m != nil {
		e.Code, words = imap.ResponseCode(strings.ToUpper(m[1])), words[len(m[0]):]
	}
	e.Text = words
	switch e.Type {
	case imap.StatusResponseTypeOK:
		return nil
	case imap.StatusResponseTypeNo, imap.StatusResponseTypeBad:
		return e
	}
	return errStrange
}

var literal = regexp.MustCompile(`\{([0-9]+)\}$`)

// answer reads one line of the server, with the literals in it left out.
func (c *client) answer() (string, error) {
	var all strings.Builder
	for size := 0; ; {
		line, err := c.line(c.limit - size)
		if err != nil {
			return "", err
		}
		size += len(line)
		all.WriteString(line)
		m := literal.FindStringSubmatch(line)
		if m == nil {
			return all.String(), nil
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n > c.limit-size {
			return "", errStrange
		}
		if _, err := io.CopyN(io.Discard, c.r, int64(n)); err != nil {
			return "", err
		}
		size += n
	}
}

func (c *client) line(limit int) (string, error) {
	var line []byte
	for {
		part, err := c.r.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > limit {
			return "", errStrange
		}
		if err == nil {
			return strings.TrimRight(string(line), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
	}
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// encode writes a folder's name as IMAP does: everything but printable ASCII in a
// variant of base64 (RFC 3501, 5.1.3).
func encode(name string) string {
	var b strings.Builder
	var other []rune
	flush := func() {
		if len(other) == 0 {
			return
		}
		var units []byte
		for _, u := range utf16.Encode(other) {
			units = append(units, byte(u>>8), byte(u))
		}
		fmt.Fprintf(&b, "&%s-", strings.ReplaceAll(base64.RawStdEncoding.EncodeToString(units), "/", ","))
		other = nil
	}
	for _, r := range name {
		if r < ' ' || r > '~' {
			other = append(other, r)
			continue
		}
		flush()
		b.WriteRune(r)
		if r == '&' {
			b.WriteByte('-')
		}
	}
	flush()
	return b.String()
}
