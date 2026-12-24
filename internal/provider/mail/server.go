// SPDX-License-Identifier: GPL-3.0-only

// Package mail is what the mail providers share: finding servers, connecting to
// them safely, and signing in.
package mail

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
)

// protocol is what differs between receiving and sending servers when
// connecting.
type protocol struct {
	name                  string
	tlsPort, startTLSPort int
	upgrade               func(*lineConn) (offered bool, err error)
	greeting              string // repeated for the library after an upgrade
}

var (
	receiving = protocol{"imap", 993, 143, imapUpgrade, "* OK ready\r\n"}
	sending   = protocol{"smtp", 465, 587, smtpUpgrade, "220 ready\r\n"}
)

// Server is one mail server.
type Server struct {
	Host string
	Port int
	// StartTLS means that encryption starts after connecting, not at once.
	StartTLS bool
}

const startTLSPrefix = "starttls://"

// parse reads "host", "host:port" or "starttls://host:port". Without the prefix
// the port tells how encryption starts.
func (p protocol) parse(text string) (Server, error) {
	bad := &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("%q isn't a server. Write it like %s.example.org or %s.example.org:%d", text, p.name, p.name, p.tlsPort)}
	rest, prefixed := strings.CutPrefix(strings.TrimSpace(text), startTLSPrefix)
	s := Server{Host: rest, Port: p.tlsPort, StartTLS: prefixed}
	if prefixed {
		s.Port = p.startTLSPort
	}
	if host, port, err := net.SplitHostPort(rest); err == nil {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return Server{}, bad
		}
		s.Host, s.Port = host, n
		s.StartTLS = prefixed || n == p.startTLSPort
	}
	s.Host = strings.ToLower(strings.TrimSuffix(s.Host, "."))
	if net.ParseIP(s.Host) == nil && !isHostName(s.Host) {
		return Server{}, bad
	}
	return s, nil
}

// format is the shortest text that parse reads as the same server.
func (p protocol) format(s Server) string {
	text := s.address()
	if again, err := p.parse(text); err != nil || again != s {
		return startTLSPrefix + text
	}
	return text
}

func (s Server) address() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

func isHostName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > 63 || strings.Trim(label, "-") != label {
			return false
		}
		for _, r := range label {
			// International names may be typed as they are written.
			if r < 0x80 && r != '-' && r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') {
				return false
			}
		}
	}
	return true
}
