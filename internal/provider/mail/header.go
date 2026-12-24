// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	_ "github.com/emersion/go-message/charset" // reads old character sets
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"

	"github.com/franckKyete/pigeon/internal/provider"
)

// headerPart is what pigeon fetches of every message. Peek keeps it unread. The
// limit is for senders who write megabytes into a header.
var headerPart = &imap.FetchItemBodySection{
	Specifier: imap.PartSpecifierHeader,
	HeaderFields: []string{
		"Message-ID", "In-Reply-To", "References", "Date", "From", "To", "Cc", "Bcc", "Reply-To", "Subject",
		"Delivered-To", "List-ID", "List-Unsubscribe", "Precedence", "Auto-Submitted",
	},
	Partial: &imap.SectionPartial{Size: 128 << 10},
	Peek:    true,
}

const (
	// maxReferences keeps a message from being tied to endless others.
	maxReferences = 100
	maxPeople     = 500
)

// readHeader turns a header into a message. Nothing in it is trusted, and
// nothing makes it fail: what can't be read stays empty.
func readHeader(raw []byte, arrived time.Time, size int64) provider.Message {
	parsed, _ := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(append(slices.Clone(raw), "\r\n\r\n"...))))
	var h mail.Header
	h.Header.Header = parsed

	m := provider.Message{
		From:       first(people(h, "From")),
		To:         people(h, "To"),
		Cc:         people(h, "Cc"),
		Bcc:        people(h, "Bcc"),
		ReplyTo:    people(h, "Reply-To"),
		ReceivedAs: strings.Trim(strings.TrimSpace(h.Get("Delivered-To")), "<>"),
		CanLeave:   h.Has("List-Unsubscribe"),
		Sent:       sentTime(h, arrived),
	}
	m.Subject, _ = h.Text("Subject")
	m.Bulk = m.CanLeave || h.Has("List-ID") || isAutomatic(h)
	if ids := messageIDs(h.Get("Message-ID")); len(ids) > 0 {
		m.Global = ids[0]
	}
	m.References = messageIDs(h.Get("References"))
	if n := len(m.References); n > maxReferences {
		// The first one ties a long conversation together.
		m.References = append(m.References[:1:1], m.References[n-maxReferences+1:]...)
	}
	if answered := messageIDs(h.Get("In-Reply-To")); len(answered) > 0 && !slices.Contains(m.References, answered[0]) {
		m.References = append(m.References, answered[0])
	}
	m.ID = identity(m, h.Get("Date"), raw, size)
	return m
}

// identity is the same for every copy of a message, in any folder and under any
// number. The Message-ID alone isn't enough: some programs repeat it, and a
// stranger can copy one to hide an email. Without a Message-ID, the whole header
// and the size have to do.
func identity(m provider.Message, date string, raw []byte, size int64) provider.MessageID {
	var sum [sha256.Size]byte
	if m.Global != "" {
		sum = sha256.Sum256([]byte(strings.Join([]string{"id", m.Global, strings.ToLower(m.From.Address), date}, "\x00")))
	} else {
		sum = sha256.Sum256(slices.Concat([]byte("header\x00"), raw, []byte{0}, []byte(time.Duration(size).String())))
	}
	return provider.MessageID(base64.RawURLEncoding.EncodeToString(sum[:15]))
}

// sentTime is the date in the message, unless that is missing or lies: nothing
// was sent after it arrived.
func sentTime(h mail.Header, arrived time.Time) time.Time {
	date, err := h.Date()
	if err != nil || date.Unix() <= 0 || !arrived.IsZero() && date.After(arrived) {
		return arrived
	}
	return date
}

func isAutomatic(h mail.Header) bool {
	switch strings.ToLower(strings.TrimSpace(h.Get("Precedence"))) {
	case "bulk", "list", "junk":
		return true
	}
	automatic := strings.ToLower(strings.TrimSpace(h.Get("Auto-Submitted")))
	return automatic != "" && automatic != "no"
}

func people(h mail.Header, field string) []provider.Person {
	list, err := h.AddressList(field)
	if err != nil {
		// Better the text as it is than nobody.
		if text, _ := h.Text(field); strings.TrimSpace(text) != "" {
			return []provider.Person{{Name: strings.TrimSpace(text)}}
		}
		return nil
	}
	var all []provider.Person
	for _, a := range list[:min(len(list), maxPeople)] {
		all = append(all, provider.Person{Name: a.Name, Address: a.Address})
	}
	return all
}

func first(list []provider.Person) provider.Person {
	if len(list) == 0 {
		return provider.Person{}
	}
	return list[0]
}

// messageIDs finds the IDs in a field, also if something else is between them.
func messageIDs(field string) []string {
	var ids []string
	seen := map[string]bool{}
	for {
		_, rest, ok := strings.Cut(field, "<")
		if !ok {
			return ids
		}
		id, after, ok := strings.Cut(rest, ">")
		if !ok {
			return ids
		}
		if id = strings.Join(strings.Fields(id), ""); id != "" && len(id) < 1000 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		field = after
	}
}
