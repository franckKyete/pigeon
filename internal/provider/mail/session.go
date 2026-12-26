// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"io"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
)

// session is one signed-in connection to a receiving server. It can only read.
type session struct {
	client *imapclient.Client
	conn   *patient
	caps   imap.CapSet
	stop   func() bool // no longer close the connection when the context ends

	// The folder that the extra connection has open.
	folder   provider.FolderID
	validity uint32
}

// openSession connects and signs in, once the gate lets it. The connection closes
// when ctx ends. yield is nil for a connection that syncs. Another one gives its
// sign-in up for those, by calling yield, which has to end ctx.
func openSession(ctx context.Context, a account, g *gate, options *imapclient.Options, yield func()) (*session, error) {
	conn, err := dial(ctx, a)
	if err != nil {
		return nil, err
	}
	s := &session{conn: conn}
	s.stop = context.AfterFunc(ctx, func() { conn.Close() })
	signIn := func(sending func() error) error {
		return s.conn.await(signInTime, func() (err error) {
			s.client, err = signInReceiving(s.conn, a, options, sending)
			return err
		})
	}
	if yield == nil {
		err = g.signIn(ctx, func() error { return signIn(nil) })
	} else {
		err = g.signInBehind(ctx, yield, signIn)
	}
	if err != nil {
		s.close()
		return nil, err
	}
	s.caps = s.client.Caps()
	logs.Step(ctx, "signed in", logs.Count("features", len(s.caps)))
	return s, nil
}

// dial connects to the receiving server.
func dial(ctx context.Context, a account) (*patient, error) {
	limited, cancel := context.WithTimeout(ctx, clock.Real(connectTime))
	defer cancel()
	conn, err := receiving.connect(limited, a.receiving, a.receivingAccepted)
	if err != nil {
		return nil, err
	}
	logs.Step(ctx, "connected")
	return &patient{Conn: conn}, nil
}

// connectTime is how long connecting may take, including the encryption.
const connectTime = 15 * time.Second

func (s *session) close() {
	s.stop()
	s.conn.Close()
}

// watch lets the server report changes in the open folder while wait runs. wait
// gets a channel that closes if the connection does.
func (s *session) watch(wait func(lost <-chan struct{}) error) error {
	if !s.caps.Has(imap.CapIdle) {
		return wait(s.client.Closed())
	}
	var idling *imapclient.IdleCommand
	err := s.conn.await(replyTime, func() (err error) {
		idling, err = s.client.Idle()
		return err
	})
	if err != nil {
		return err
	}
	if err := wait(s.client.Closed()); err != nil {
		return err
	}
	return s.conn.await(replyTime, func() error {
		if err := idling.Close(); err != nil {
			return err
		}
		return idling.Wait()
	})
}

func (s *session) folders() (list []*imap.ListData, err error) {
	var options *imap.ListOptions
	// Many servers send the marks without being asked, but not all do.
	if s.caps.Has(imap.CapSpecialUse) && s.caps.Has(imap.CapListExtended) {
		options = &imap.ListOptions{ReturnSpecialUse: true}
	}
	err = s.conn.await(longTime, func() (err error) {
		list, err = s.client.List("", "*", options).Collect()
		return err
	})
	return list, err
}

// examine opens a folder for reading only.
func (s *session) examine(folder provider.FolderID) (data *imap.SelectData, err error) {
	options := &imap.SelectOptions{ReadOnly: true, CondStore: s.caps.Has(imap.CapCondStore)}
	err = s.conn.await(replyTime, func() (err error) {
		data, err = s.client.Select(string(folder), options).Wait()
		return err
	})
	return data, err
}

// present returns the numbers of all messages in the open folder that aren't
// about to be expunged, and that arrived on or after the day of since.
func (s *session) present(since time.Time) (uids []imap.UID, err error) {
	criteria := &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted}, Since: since}
	err = s.conn.await(longTime, func() error {
		data, err := s.client.UIDSearch(criteria, nil).Wait()
		if err == nil {
			uids = data.AllUIDs()
		}
		return err
	})
	return uids, err
}

// fetched is what the server says about one message.
type fetched struct {
	uid     imap.UID
	flags   []imap.Flag
	arrived time.Time
	size    int64
	header  []byte // nil if it didn't come
}

func (s *session) fetch(which imap.UIDSet, options *imap.FetchOptions) (all []fetched, err error) {
	err = s.conn.await(longTime, func() error {
		answers := s.client.Fetch(which, options)
		for answer := answers.Next(); answer != nil; answer = answers.Next() {
			one, err := readAnswer(answer)
			if err != nil {
				return err
			}
			all = append(all, one)
		}
		return answers.Close()
	})
	return all, err
}

// readAnswer does what the library's Collect does, except after a lost
// connection. The library would then read the same text again, while its other
// half already reads on.
func readAnswer(answer *imapclient.FetchMessageData) (one fetched, err error) {
	for item := answer.Next(); item != nil; item = answer.Next() {
		switch item := item.(type) {
		case imapclient.FetchItemDataUID:
			one.uid = item.UID
		case imapclient.FetchItemDataFlags:
			one.flags = item.Flags
		case imapclient.FetchItemDataInternalDate:
			one.arrived = item.Time
		case imapclient.FetchItemDataRFC822Size:
			one.size = item.Size
		case imapclient.FetchItemDataBodySection:
			if item.Literal == nil {
				one.header = []byte{} // it has none
				continue
			}
			one.header, err = readLiteral(item.Literal, maxEncoded)
			if err != nil {
				return one, err
			}
		}
	}
	return one, nil
}

// readLiteral reads a text of a message. A server that sends more than was asked
// for only has the start of it kept.
func readLiteral(l imap.LiteralReader, limit int64) ([]byte, error) {
	text, err := io.ReadAll(io.LimitReader(l, limit))
	var rest int64
	if err == nil {
		rest, err = io.Copy(io.Discard, l)
	}
	if err == nil && int64(len(text))+rest < l.Size() {
		err = io.ErrUnexpectedEOF // the connection was lost
	}
	return text, err
}

// headers fetches what a list needs, without marking anything as read.
func (s *session) headers(uids []imap.UID) ([]fetched, error) {
	return s.fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID: true, Flags: true, InternalDate: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{headerPart},
	})
}

// flags fetches the flags of all messages, or of those changed since a point in
// the folder's history if that isn't 0.
func (s *session) flags(changedSince uint64) ([]fetched, error) {
	var all imap.UIDSet
	all.AddRange(1, 0)
	return s.fetch(all, &imap.FetchOptions{UID: true, Flags: true, ChangedSince: changedSince})
}
