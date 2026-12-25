// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"net"

	"github.com/emersion/go-imap/v2"
)

// Kind is what makes the servers of one provider different from others.
type Kind struct {
	// Name is the provider's.
	Name string
	// Refused tells the user more after a refused sign-in.
	Refused string
	// Passing recognises the words of a refused sign-in that says nothing about
	// the password. It may be nil.
	Passing func(words string) bool
	// AlwaysEncrypted is set if the user can't accept an unsafe connection.
	AlwaysEncrypted bool
	// AllIsArchive is set if archived mail is in the folder with all mail.
	AllIsArchive bool
	// Threads signs in on a second connection that knows the server's own
	// conversations. Without it, messages are grouped by their headers.
	Threads func(conn net.Conn, user, password string) (Threads, error)
}

// Threads finds the server's own conversations.
type Threads interface {
	// Of returns the conversations of messages in a folder. Those that the
	// server says nothing about are missing. validity is the folder's numbering
	// that uids belong to.
	Of(folder string, validity uint32, uids []imap.UID) (map[imap.UID]uint64, error)
	// Alive asks the server for any reply.
	Alive() error
}

// The providers that share this package.
const (
	Ordinary = "imap"
	Gmail    = "gmail"
)

// kindOf says which provider a server belongs to, by what it announces.
func kindOf(caps imap.CapSet) string {
	if caps.Has("X-GM-EXT-1") {
		return Gmail
	}
	return Ordinary
}

// explain adds what helps the user of this kind of server.
func (k Kind) explain(text string) string {
	if k.Refused == "" {
		return text
	}
	return text + ". " + k.Refused
}

// threadSession is a signed-in connection for the server's own conversations.
type threadSession struct {
	threads Threads
	conn    *patient
	stop    func() bool
}

func openThreads(ctx context.Context, a account, g *gate) (*threadSession, error) {
	conn, err := dial(ctx, a)
	if err != nil {
		return nil, err
	}
	s := &threadSession{conn: conn, stop: context.AfterFunc(ctx, func() { conn.Close() })}
	err = g.signIn(ctx, func() error {
		err := conn.await(signInTime, func() (err error) {
			s.threads, err = a.kind.Threads(&guard{Conn: conn}, a.user, a.password)
			return err
		})
		if err != nil {
			return imapProblem(a, err)
		}
		return nil
	})
	if err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *threadSession) close() {
	s.stop()
	s.conn.Close()
}
