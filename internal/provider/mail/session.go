// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/provider"
)

// session is one signed-in connection to a receiving server. It can only read.
type session struct {
	client *imapclient.Client
	conn   *patient
	caps   imap.CapSet
	stop   func() bool // no longer close the connection when the context ends
}

// openSession connects and signs in. The connection closes when ctx ends.
func openSession(ctx context.Context, a account, options *imapclient.Options) (*session, error) {
	limited, cancel := context.WithTimeout(ctx, connectTime)
	defer cancel()
	conn, err := receiving.connect(limited, a.receiving, a.receivingAccepted)
	if err != nil {
		return nil, err
	}
	s := &session{conn: &patient{Conn: conn}}
	s.stop = context.AfterFunc(ctx, func() { conn.Close() })
	err = s.conn.await(func() (err error) {
		s.client, err = signInReceiving(s.conn, a.receiving, a.user, a.password, options)
		return err
	})
	if err != nil {
		s.close()
		return nil, err
	}
	s.caps = s.client.Caps()
	return s, nil
}

// connectTime is how long connecting may take, including the encryption.
const connectTime = 15 * time.Second

func (s *session) close() {
	s.stop()
	s.conn.Close()
}

func (s *session) folders() (list []*imap.ListData, err error) {
	var options *imap.ListOptions
	// Many servers send the marks without being asked, but not all do.
	if s.caps.Has(imap.CapSpecialUse) && s.caps.Has(imap.CapListExtended) {
		options = &imap.ListOptions{ReturnSpecialUse: true}
	}
	err = s.conn.await(func() (err error) {
		list, err = s.client.List("", "*", options).Collect()
		return err
	})
	return list, err
}

// examine opens a folder for reading only.
func (s *session) examine(folder provider.FolderID) (data *imap.SelectData, err error) {
	options := &imap.SelectOptions{ReadOnly: true, CondStore: s.caps.Has(imap.CapCondStore)}
	err = s.conn.await(func() (err error) {
		data, err = s.client.Select(string(folder), options).Wait()
		return err
	})
	return data, err
}

// present returns the numbers of all messages in the open folder that aren't
// about to be expunged, and that arrived on or after the day of since.
func (s *session) present(since time.Time) (uids []imap.UID, err error) {
	criteria := &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted}, Since: since}
	err = s.conn.await(func() error {
		data, err := s.client.UIDSearch(criteria, nil).Wait()
		if err == nil {
			uids = data.AllUIDs()
		}
		return err
	})
	return uids, err
}

func (s *session) fetch(which imap.UIDSet, options *imap.FetchOptions) (all []*imapclient.FetchMessageBuffer, err error) {
	err = s.conn.await(func() (err error) {
		all, err = s.client.Fetch(which, options).Collect()
		return err
	})
	return all, err
}

// headers fetches what a list needs, without marking anything as read.
func (s *session) headers(uids []imap.UID) ([]*imapclient.FetchMessageBuffer, error) {
	return s.fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID: true, Flags: true, InternalDate: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{headerPart},
	})
}

// flags fetches the flags of all messages, or of those changed since a point in
// the folder's history if that isn't 0.
func (s *session) flags(changedSince uint64) ([]*imapclient.FetchMessageBuffer, error) {
	var all imap.UIDSet
	all.AddRange(1, 0)
	return s.fetch(all, &imap.FetchOptions{UID: true, Flags: true, ChangedSince: changedSince})
}
