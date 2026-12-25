// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
)

// unsafe means that a connection isn't encrypted, or not provably with the right
// server, and that the user hasn't accepted exactly this.
type unsafe struct {
	question string
	accept   string // what to remember after a yes
}

func (e *unsafe) Error() string { return e.question }

// What the user accepted is remembered together with the server, so that it says
// nothing about another one.
func noEncryption(s Server) string { return s.address() + " none" }
func thisCertificate(s Server, c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return s.address() + " sha256:" + hex.EncodeToString(sum[:])
}

// connect opens a connection that is encrypted, or as unsafe as the user has
// accepted. Nothing secret is sent before. Closing the connection when ctx ends
// is left to the caller.
func (p protocol) connect(ctx context.Context, s Server, accepted string) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.address())
	if err != nil {
		return nil, unreachable(s, err)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	safe, err := p.secure(ctx, conn, s, accepted)
	if !stop() && err == nil {
		err = unreachable(s, ctx.Err())
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return safe, nil
}

func (p protocol) secure(ctx context.Context, conn net.Conn, s Server, accepted string) (net.Conn, error) {
	if s.StartTLS {
		offered, err := p.upgrade(&lineConn{conn})
		if err != nil {
			return nil, unreachable(s, err)
		}
		if !offered {
			if accepted != noEncryption(s) {
				return nil, &unsafe{
					question: fmt.Sprintf("%s doesn't encrypt the connection. Anyone on the way can read your password and your mail.", s.Host),
					accept:   noEncryption(s),
				}
			}
			return &greeted{Conn: conn, greeting: []byte(p.greeting)}, nil
		}
	}
	secured := tls.Client(conn, tlsConfig(s, accepted))
	if err := secured.HandshakeContext(ctx); err != nil {
		var u *unsafe
		if errors.As(err, &u) {
			return nil, u
		}
		return nil, unreachable(s, err)
	}
	if s.StartTLS {
		return &greeted{Conn: secured, greeting: []byte(p.greeting)}, nil
	}
	return secured, nil
}

func tlsConfig(s Server, accepted string) *tls.Config {
	return &tls.Config{
		ServerName: s.Host,
		// The library's own check can't accept a single known certificate, so
		// verify does all of it.
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			return verify(state, s, accepted)
		},
	}
}

func verify(state tls.ConnectionState, s Server, accepted string) error {
	leaf := state.PeerCertificates[0]
	between := x509.NewCertPool()
	for _, c := range state.PeerCertificates[1:] {
		between.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: s.Host, Intermediates: between})
	// Accepting no encryption at all covers a doubtful certificate too.
	if err == nil || accepted == thisCertificate(s, leaf) || accepted == noEncryption(s) {
		return nil
	}
	sum := sha256.Sum256(leaf.Raw)
	return &unsafe{
		question: fmt.Sprintf("The certificate of %s can't be verified: %s. Someone else could be pretending to be this server. Its fingerprint is %s.", s.Host, whyNot(err), fingerprint(sum[:])),
		accept:   thisCertificate(s, leaf),
	}
}

func whyNot(err error) string {
	var name x509.HostnameError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &name):
		return "it belongs to another name"
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "it has expired or isn't valid yet"
	}
	return "it wasn't issued by an authority that this computer trusts"
}

// fingerprint groups the digits, so that people can compare them.
func fingerprint(sum []byte) string {
	digits := strings.ToUpper(hex.EncodeToString(sum))
	var groups []string
	for i := 0; i < len(digits); i += 4 {
		groups = append(groups, digits[i:i+4])
	}
	return strings.Join(groups, " ")
}

func unreachable(s Server, err error) error {
	text := fmt.Sprintf("Can't connect to %s", s.address())
	var dns *net.DNSError
	var record tls.RecordHeaderError
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		text = fmt.Sprintf("There is no server called %s", s.Host)
	case errors.As(err, &record):
		text = fmt.Sprintf("%s doesn't start with encryption on this port. Try %s%s", s.address(), startTLSPrefix, s.address())
	case errors.Is(err, context.DeadlineExceeded):
		text = fmt.Sprintf("%s doesn't answer", s.address())
	}
	return &provider.Failure{Err: errors.Join(provider.ErrOffline, err), Text: text}
}
