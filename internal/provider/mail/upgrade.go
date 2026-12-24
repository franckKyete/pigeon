// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"errors"
	"io"
	"net"
	"strings"
)

// The libraries can start encryption by themselves, but then nothing can sit
// between them and the encrypted connection, as the read-only guard has to. So
// this file does the few steps before it.

var errNoUpgrade = errors.New("the server's first lines make no sense")

// lineConn reads single lines and never more than asked for, so that nothing
// that was sent unencrypted is mistaken for encrypted data later.
type lineConn struct{ net.Conn }

func (c *lineConn) line() (string, error) {
	var line []byte
	b := make([]byte, 1)
	for len(line) < 8192 {
		if _, err := io.ReadFull(c.Conn, b); err != nil {
			return "", err
		}
		if b[0] == '\n' {
			return strings.TrimSuffix(string(line), "\r"), nil
		}
		line = append(line, b[0])
	}
	return "", errNoUpgrade
}

// until reads lines up to the first one for which last is true.
func (c *lineConn) until(last func(string) bool) ([]string, error) {
	var all []string
	for len(all) < 100 {
		l, err := c.line()
		if err != nil {
			return nil, err
		}
		all = append(all, l)
		if last(l) {
			return all, nil
		}
	}
	return nil, errNoUpgrade
}

func (c *lineConn) say(line string) error {
	_, err := io.WriteString(c.Conn, line+"\r\n")
	return err
}

func imapUpgrade(c *lineConn) (offered bool, err error) {
	hello, err := c.line()
	if err != nil {
		return false, err
	}
	// "* PREAUTH" would mean being signed in before any encryption.
	if !strings.HasPrefix(strings.ToUpper(hello), "* OK") {
		return false, errNoUpgrade
	}
	ask := func(tag, command string) ([]string, error) {
		if err := c.say(tag + " " + command); err != nil {
			return nil, err
		}
		return c.until(func(l string) bool { return strings.HasPrefix(l, tag+" ") })
	}
	lines, err := ask("p1", "CAPABILITY")
	if err != nil {
		return false, err
	}
	for _, l := range lines {
		offered = offered || hasWord(l, "STARTTLS")
	}
	if !offered {
		return false, nil
	}
	lines, err = ask("p2", "STARTTLS")
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(strings.ToUpper(lines[len(lines)-1]), "P2 OK") {
		return false, errNoUpgrade
	}
	return true, nil
}

func smtpUpgrade(c *lineConn) (offered bool, err error) {
	// An answer of several lines has a "-" after the number in all but the last.
	read := func(code string) ([]string, error) {
		lines, err := c.until(func(l string) bool { return len(l) < 4 || l[3] != '-' })
		if err == nil && !strings.HasPrefix(lines[len(lines)-1], code) {
			err = errNoUpgrade
		}
		return lines, err
	}
	if _, err := read("220"); err != nil {
		return false, err
	}
	if err := c.say("EHLO localhost"); err != nil {
		return false, err
	}
	lines, err := read("250")
	if err != nil {
		return false, err
	}
	for _, l := range lines {
		offered = offered || len(l) > 4 && strings.EqualFold(strings.TrimSpace(l[4:]), "STARTTLS")
	}
	if !offered {
		return false, nil
	}
	if err := c.say("STARTTLS"); err != nil {
		return false, err
	}
	_, err = read("220")
	return err == nil, err
}

func hasWord(line, word string) bool {
	for _, w := range strings.Fields(line) {
		if strings.EqualFold(w, word) {
			return true
		}
	}
	return false
}

// greeted gives a library the greeting it waits for, which was already read.
type greeted struct {
	net.Conn
	greeting []byte
}

func (g *greeted) Read(p []byte) (int, error) {
	if len(g.greeting) > 0 {
		n := copy(p, g.greeting)
		g.greeting = g.greeting[n:]
		return n, nil
	}
	return g.Conn.Read(p)
}
