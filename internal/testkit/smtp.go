// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

// SendingServer is a pretend sending server. It accepts sign-ins with Password,
// and counts what it is asked to send.
type SendingServer struct {
	// TLS starts encrypted, Plain doesn't and offers to upgrade if it has a
	// certificate.
	TLS, Plain string // host:port

	mu      sync.Mutex
	signIns int
	mails   int
	trouble error
}

// StartSendingServer runs one for a test. Without a certificate nothing is
// encrypted, and TLS is empty.
func StartSendingServer(t testing.TB, c *Certificate) *SendingServer {
	t.Helper()
	s := &SendingServer{}
	server := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return &sendingSession{s}, nil }))
	server.Domain = "localhost"
	server.AllowInsecureAuth = true
	server.ErrorLog = quiet{}
	if c != nil {
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{c.Load(t)}}
	}
	listen := func(encrypted bool) string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := l.Addr().String()
		if encrypted {
			l = tls.NewListener(l, server.TLSConfig)
		}
		go server.Serve(l)
		return address
	}
	s.Plain = listen(false)
	if c != nil {
		s.TLS = listen(true)
	}
	t.Cleanup(func() { server.Close() })
	return s
}

// SignIns is how many sign-ins were accepted.
func (s *SendingServer) SignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// Mails is how often someone started to send a mail.
func (s *SendingServer) Mails() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mails
}

// AnswerSignInsWith makes every sign-in fail with an error.
func (s *SendingServer) AnswerSignInsWith(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trouble = err
}

type sendingSession struct{ s *SendingServer }

func (sendingSession) AuthMechanisms() []string { return []string{sasl.Plain} }

func (x sendingSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, _, password string) error {
		x.s.mu.Lock()
		defer x.s.mu.Unlock()
		if x.s.trouble != nil {
			return x.s.trouble
		}
		if password != Password {
			return &smtp.SMTPError{Code: 535, EnhancedCode: smtp.EnhancedCode{5, 7, 8}, Message: "no such " + Marker("user")}
		}
		x.s.signIns++
		return nil
	}), nil
}

func (x sendingSession) Mail(string, *smtp.MailOptions) error {
	x.s.mu.Lock()
	defer x.s.mu.Unlock()
	x.s.mails++
	return errors.New("this server sends nothing yet")
}

func (sendingSession) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (sendingSession) Data(io.Reader) error                 { return nil }
func (sendingSession) Reset()                               {}
func (sendingSession) Logout() error                        { return nil }

type quiet struct{}

func (quiet) Printf(string, ...any) {}
func (quiet) Println(...any)        {}
