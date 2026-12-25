// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Mailbox is another device that uses the same mailbox as pigeon, and the
// senders of its mail.
type Mailbox struct {
	Address string

	t       testing.TB
	client  *imapclient.Client
	folder  string
	server  string
	dir     string // where the server keeps it
	counter int
}

// Mail is one made-up email. Empty fields are filled in.
type Mail struct {
	ID         string // without < and >
	From       string
	Subject    string
	References []string
	Date       time.Time
	Read       bool
	Header     string // more header lines, each ending in \r\n
	Body       string // a line of its text, "Hello" and a marker word without it
}

// Mailbox signs in to a mailbox, which is created with the first use.
func (d *Dovecot) Mailbox(t testing.TB, user string) *Mailbox {
	t.Helper()
	address := Marker(user) + "@mail.example"
	m := &Mailbox{Address: address, t: t, server: d.Plain, dir: filepath.Join(d.dir, "mail", strings.ToLower(address))}
	m.signIn()
	t.Cleanup(func() { m.client.Close() })
	return m
}

func (m *Mailbox) signIn() {
	m.t.Helper()
	c, err := imapclient.DialInsecure(m.server, nil)
	m.must(err)
	m.must(c.Login(m.Address, Password).Wait())
	m.client, m.folder = c, ""
}

func (m *Mailbox) must(err error) {
	m.t.Helper()
	if err != nil {
		m.t.Fatalf("the other device: %v", err)
	}
}

// Create adds a folder. The server marks "Sent" for sent mail and "Ablage" as the
// archive.
func (m *Mailbox) Create(folder string) {
	m.t.Helper()
	m.must(m.client.Create(folder, nil).Wait())
}

// Remove deletes a folder with everything in it.
func (m *Mailbox) Remove(folder string) {
	m.t.Helper()
	m.must(m.client.Delete(folder).Wait())
}

// Put stores a mail in a folder and returns its Message-ID.
func (m *Mailbox) Put(folder string, mail Mail) string {
	m.t.Helper()
	m.counter++
	if mail.ID == "" {
		mail.ID = fmt.Sprintf("%s.%d.%d@mail.example", Marker("id"), time.Now().UnixNano(), m.counter)
	}
	if mail.From == "" {
		mail.From = Marker("friend") + " <" + Marker("friend") + "@else.example>"
	}
	if mail.Subject == "" {
		mail.Subject = fmt.Sprintf("%s %d", Marker("subject"), m.counter)
	}
	if mail.Date.IsZero() {
		mail.Date = time.Now()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Message-ID: <%s>\r\nDate: %s\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\n", mail.ID, mail.Date.Format(time.RFC1123Z), mail.From, m.Address, mail.Subject)
	if n := len(mail.References); n > 0 {
		fmt.Fprintf(&b, "References: <%s>\r\nIn-Reply-To: <%s>\r\n", strings.Join(mail.References, "> <"), mail.References[n-1])
	}
	b.WriteString(mail.Header + "\r\n" + cmp.Or(mail.Body, "Hello "+Marker("text")) + "\r\n")
	options := &imap.AppendOptions{Time: mail.Date}
	if mail.Read {
		options.Flags = []imap.Flag{imap.FlagSeen}
	}
	m.PutRaw(folder, b.String(), options)
	return mail.ID
}

// PutRaw stores any bytes as a mail.
func (m *Mailbox) PutRaw(folder, text string, options *imap.AppendOptions) {
	m.t.Helper()
	c := m.client.Append(folder, int64(len(text)), options)
	_, err := c.Write([]byte(text))
	m.must(err)
	m.must(c.Close())
	_, err = c.Wait()
	m.must(err)
}

func (m *Mailbox) open(folder string) {
	m.t.Helper()
	if m.folder != folder {
		_, err := m.client.Select(folder, nil).Wait()
		m.must(err)
		m.folder = folder
	}
	m.must(m.client.Noop().Wait())
}

func (m *Mailbox) find(folder, id string) imap.UIDSet {
	m.t.Helper()
	m.open(folder)
	found, err := m.client.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<" + id + ">"}}}, nil).Wait()
	m.must(err)
	if len(found.AllUIDs()) == 0 {
		m.t.Fatalf("the other device doesn't find %s in %s", id, folder)
	}
	return imap.UIDSetNum(found.AllUIDs()...)
}

// SetRead marks a mail as read or unread.
func (m *Mailbox) SetRead(folder, id string, read bool) {
	m.t.Helper()
	op := imap.StoreFlagsDel
	if read {
		op = imap.StoreFlagsAdd
	}
	m.must(m.client.Store(m.find(folder, id), &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close())
}

// Move moves a mail to another folder.
func (m *Mailbox) Move(from, id, to string) {
	m.t.Helper()
	uids := m.find(from, id)
	_, err := m.client.Copy(uids, to).Wait()
	m.must(err)
	m.expunge(uids)
}

// Copy leaves the original in place.
func (m *Mailbox) Copy(from, id, to string) {
	m.t.Helper()
	_, err := m.client.Copy(m.find(from, id), to).Wait()
	m.must(err)
}

// Delete removes a mail for good.
func (m *Mailbox) Delete(folder, id string) {
	m.t.Helper()
	m.expunge(m.find(folder, id))
}

func (m *Mailbox) expunge(uids imap.UIDSet) {
	m.t.Helper()
	m.must(m.client.Store(uids, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	m.must(m.client.Expunge().Close())
}

// Renumber makes the server forget its numbers for the inbox, so that every mail
// gets a new one.
func (m *Mailbox) Renumber() {
	m.t.Helper()
	m.must(m.client.Logout().Wait())
	time.Sleep(1100 * time.Millisecond) // the new numbering is named after the second
	for _, pattern := range []string{"dovecot-uidlist", "dovecot-uidvalidity*", "dovecot.index*"} {
		files, err := filepath.Glob(filepath.Join(m.dir, pattern))
		m.must(err)
		for _, f := range files {
			// Dovecot replaces them itself while others are signed in.
			if err := os.Remove(f); !os.IsNotExist(err) {
				m.must(err)
			}
		}
	}
	m.signIn()
}

// State is every mail in a folder, by Message-ID, and whether it is read.
func (m *Mailbox) State(folder string) map[string]bool {
	m.t.Helper()
	m.open(folder)
	state := map[string]bool{}
	if m.client.Mailbox().NumMessages == 0 {
		return state
	}
	var all imap.UIDSet
	all.AddRange(1, 0)
	list, err := m.client.Fetch(all, &imap.FetchOptions{UID: true, Flags: true, Envelope: true}).Collect()
	m.must(err)
	for _, one := range list {
		read := false
		for _, f := range one.Flags {
			read = read || f == imap.FlagSeen
		}
		state[one.Envelope.MessageID] = read
	}
	return state
}

// Folders lists the names of all folders.
func (m *Mailbox) Folders() []string {
	m.t.Helper()
	list, err := m.client.List("", "*", nil).Collect()
	m.must(err)
	var names []string
	for _, l := range list {
		names = append(names, l.Mailbox)
	}
	return names
}
