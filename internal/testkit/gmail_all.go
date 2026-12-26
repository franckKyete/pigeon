// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// gather makes All Mail hold what the other folders hold, as Gmail's does (rules
// 10 to 12). It copies what is missing, so that what leaves a folder stays
// there. It looks whenever All Mail is opened, and knows messages by their
// Message-ID.
func (g *Gmail) gather(user string) {
	g.gathering.Lock()
	defer g.gathering.Unlock()
	c, err := imapclient.DialInsecure(g.Dovecot.Plain, nil)
	if err != nil {
		return
	}
	defer c.Close()
	if c.Login(user, Password).Wait() != nil {
		return // a test with another password
	}
	list, err := c.List("", "*", nil).Collect()
	if err != nil {
		return
	}
	// The Message-IDs of a folder, which stays open, with their numbers and flags.
	look := func(folder string) map[string]*imapclient.FetchMessageBuffer {
		all := map[string]*imapclient.FetchMessageBuffer{}
		data, err := c.Select(folder, nil).Wait()
		if err != nil || data.NumMessages == 0 {
			return all
		}
		var every imap.UIDSet
		every.AddRange(1, 0)
		found, err := c.Fetch(every, &imap.FetchOptions{UID: true, Flags: true, Envelope: true}).Collect()
		if err != nil {
			return all
		}
		for _, m := range found {
			if m.Envelope != nil && m.Envelope.MessageID != "" {
				all[m.Envelope.MessageID] = m
			}
		}
		return all
	}
	gone := map[string]bool{}
	for _, folder := range []string{GmailSpam, GmailTrash} {
		for id := range look(folder) {
			gone[id] = true
		}
	}
	have := map[string]bool{}
	seen := map[string]bool{} // read, in the folder it was copied from
	for id := range look(GmailAll) {
		have[id] = true
	}
	for _, l := range list {
		if l.Mailbox == GmailAll || l.Mailbox == GmailSpam || l.Mailbox == GmailTrash || strings.HasSuffix(l.Mailbox, "[Gmail]") {
			continue
		}
		var missing imap.UIDSet
		for id, m := range look(l.Mailbox) {
			seen[id] = hasSeen(m.Flags)
			if !have[id] && !gone[id] {
				have[id] = true
				missing.AddNum(m.UID)
			}
		}
		if len(missing) > 0 {
			c.Copy(missing, GmailAll).Wait()
		}
	}
	var out imap.UIDSet
	for id, m := range look(GmailAll) {
		if gone[id] {
			out.AddNum(m.UID)
			continue
		}
		if read, elsewhere := seen[id]; elsewhere && read != hasSeen(m.Flags) {
			op := imap.StoreFlagsDel
			if read {
				op = imap.StoreFlagsAdd
			}
			c.Store(imap.UIDSetNum(m.UID), &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
		}
	}
	if len(out) > 0 {
		c.Store(out, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()
		c.Expunge().Close()
	}
}

func hasSeen(flags []imap.Flag) bool {
	for _, f := range flags {
		if f == imap.FlagSeen {
			return true
		}
	}
	return false
}
