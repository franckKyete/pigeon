// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/mail/convert"
	"github.com/franckKyete/pigeon/internal/weak"
)

const (
	// maxEncoded is how much of one part is fetched, and maxDecoded how much of it
	// is read. Both are far above what the converter shows, so it can still tell
	// that a part is too large.
	maxEncoded  = 16 << 20
	maxDecoded  = 16 << 20
	maxCalendar = 1 << 20
	// maxParts and maxTexts keep a message of endless parts from taking forever.
	maxParts = 1000
	maxTexts = 20
)

// errNotThere means that the server no longer has the message where it was.
var errNotThere = logs.Known(errors.New("the server doesn't have the message there"))

// Body fetches the text of a message over the extra connection, without marking
// it as read. It needs Sync to be running.
func (a *Account) Body(ctx context.Context, m provider.MessageID) (body provider.Body, err error) {
	err = a.use(ctx, func(s *session) error {
		for _, at := range a.places.spots(m) {
			body, err = s.body(at)
			if err != nil && s.conn.broken() {
				// A server that hangs or ends the connection at one message, again
				// and again, must not keep the others from being fetched.
				if a.extra.lost[m]++; a.extra.lost[m] >= maxLost {
					return errTooMuchTrouble
				}
			}
			if !errors.Is(err, errNotThere) {
				return err
			}
		}
		return errNotThere
	})
	if errors.Is(err, errTooMuchTrouble) {
		return provider.Body{}, &provider.Failure{Err: errFailed, Text: "This couldn't be fetched from the server"}
	}
	if err != nil {
		return provider.Body{}, err
	}
	return body, nil
}

// maxLost is how often a connection may be lost over one message before it is
// left alone for a while.
const maxLost = 3

var errTooMuchTrouble = logs.Known(errors.New("the connection is lost again and again"))

// reopen opens a folder, unless it is open already. fresh says that it did. A
// server may not tell about mail that came since a folder was opened, so it is
// opened again if a message is missing.
func (s *session) reopen(folder provider.FolderID, always bool) (fresh bool, err error) {
	if s.folder == folder && !always {
		return false, nil
	}
	s.folder = ""
	data, err := s.examine(folder)
	if err != nil {
		return false, err
	}
	s.folder, s.validity = folder, data.UIDValidity
	return true, nil
}

// body fetches the text of the message at a place.
func (s *session) body(at spot) (provider.Body, error) {
	fresh, err := s.reopen(at.folder, false)
	if err != nil {
		return provider.Body{}, err
	}
	body, err := s.bodyInFolder(at)
	if errors.Is(err, errNotThere) && !fresh {
		if _, err := s.reopen(at.folder, true); err != nil {
			return provider.Body{}, err
		}
		body, err = s.bodyInFolder(at)
	}
	return body, err
}

// stillThere is asked for along with everything else. A server answers about a
// message that is just being deleted with empty texts, and without an error.
// Even a message without this field has an empty line here.
var stillThere = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"Content-Type", "Subject"}, Peek: true}

// subject tells the converter whether an email forwards another one.
func subject(header []byte) string {
	return readHeader(header, time.Time{}, 0).Subject
}

// reply is what the server says about one message.
type reply struct {
	structure imap.BodyStructure
	header    []byte
	mime      []byte            // the header of one part
	parts     map[string][]byte // by part number, such as "1.2"
}

func (s *session) message(uid imap.UID, options *imap.FetchOptions) (r reply, err error) {
	options.UID = true
	options.BodySection = append(options.BodySection, stillThere)
	err = s.conn.await(longTime, func() error {
		answers := s.client.Fetch(imap.UIDSetNum(uid), options)
		for answer := answers.Next(); answer != nil; answer = answers.Next() {
			one, got, err := readParts(answer, maxEncoded)
			if err != nil {
				return err
			}
			if got != uid {
				continue // news about another message
			}
			if one.structure != nil {
				r.structure = one.structure
			}
			if one.header != nil {
				r.header, r.mime, r.parts = one.header, one.mime, one.parts
			}
		}
		return answers.Close()
	})
	if err == nil && len(r.header) == 0 && !weak.Without(weak.WholeText) {
		err = errNotThere
	}
	return r, err
}

// readParts reads one answer, and keeps at most limit bytes of each part. Like
// readAnswer, it stops at a lost connection.
func readParts(answer *imapclient.FetchMessageData, limit int64) (r reply, uid imap.UID, err error) {
	r.parts = map[string][]byte{}
	for item := answer.Next(); item != nil; item = answer.Next() {
		switch item := item.(type) {
		case imapclient.FetchItemDataUID:
			uid = item.UID
		case imapclient.FetchItemDataBodyStructure:
			r.structure = item.BodyStructure
		case imapclient.FetchItemDataBodySection:
			text := []byte{}
			if item.Literal != nil {
				text, err = readLiteral(item.Literal, limit)
				if err != nil {
					return r, uid, err
				}
			}
			switch item.Section.Specifier {
			case imap.PartSpecifierHeader:
				r.header = text
			case imap.PartSpecifierMIME:
				r.mime = text
			default:
				r.parts[number(item.Section.Part)] = text
			}
		}
	}
	return r, uid, nil
}

func number(part []int) string {
	var all []string
	for _, n := range part {
		all = append(all, strconv.Itoa(n))
	}
	return strings.Join(all, ".")
}

func (s *session) bodyInFolder(at spot) (provider.Body, error) {
	if s.validity != at.validity {
		return provider.Body{}, errNotThere // numbered anew: the next check finds it
	}
	first, err := s.message(at.uid, &imap.FetchOptions{BodyStructure: &imap.FetchItemBodyStructure{Extended: true}})
	if err != nil {
		return provider.Body{}, err
	}
	if first.structure == nil {
		return provider.Body{}, errNotThere
	}
	layout := readStructure(first.structure)
	wanted := layout.wanted()
	var parts map[string][]byte
	if len(wanted) > 0 {
		options := &imap.FetchOptions{}
		for _, p := range wanted {
			options.BodySection = append(options.BodySection, &imap.FetchItemBodySection{
				Part: p.path, Partial: &imap.SectionPartial{Size: maxEncoded}, Peek: true,
			})
		}
		second, err := s.message(at.uid, options)
		if err != nil {
			return provider.Body{}, err
		}
		for _, p := range wanted {
			if p.size > 0 && len(second.parts[number(p.path)]) == 0 && !weak.Without(weak.WholeText) {
				return provider.Body{}, errNotThere
			}
		}
		parts = second.parts
	}
	return layout.body(parts, subject(first.header)), nil
}

// part is one part of a message that pigeon reads or lists.
type part struct {
	path                        []int
	mediaType, charset, encoded string
	size                        uint32
}

// layout is what the structure of a message says where to find.
type layout struct {
	// html and plain are the parts of the text, in order. Where there is an HTML
	// version, html also holds what only comes as plain text, such as the footer
	// of a mailing list.
	html, plain []part
	calendar    *part
	pictures    map[string]string // from Content-ID to part number
	attachments []provider.Attachment
	encrypted   bool
	parts       int
}

func readStructure(s imap.BodyStructure) *layout {
	l := &layout{pictures: map[string]string{}}
	var path []int
	if _, single := s.(*imap.BodyStructureSinglePart); single {
		path = []int{1}
	}
	l.html, l.plain = l.walk(s, path, false)
	if !slices.ContainsFunc(l.html, func(p part) bool { return p.mediaType == "text/html" }) {
		l.html = nil
	}
	return l
}

// walk returns the parts that make the HTML and the plain version of the text.
func (l *layout) walk(s imap.BodyStructure, path []int, related bool) (html, plain []part) {
	if l.parts++; l.parts > maxParts {
		return nil, nil
	}
	switch s := s.(type) {
	case *imap.BodyStructureSinglePart:
		return l.leaf(s, path, related)
	case *imap.BodyStructureMultiPart:
		kind := strings.ToLower(s.Subtype)
		if kind == "encrypted" {
			l.encrypted = true
		}
		var htmlFound bool
		var all [][2][]part
		for i, child := range s.Children {
			h, p := l.walk(child, append(slices.Clone(path), i+1), kind == "related")
			// Only the first part of these is the text. The others are what it shows,
			// or a signature.
			if i > 0 && (kind == "related" || kind == "signed") {
				continue
			}
			if kind == "alternative" {
				// The last version of each kind is the best one.
				if slices.ContainsFunc(h, func(p part) bool { return p.mediaType == "text/html" }) {
					html = h
				}
				if len(p) > 0 {
					plain = p
				}
				continue
			}
			htmlFound = htmlFound || slices.ContainsFunc(h, func(p part) bool { return p.mediaType == "text/html" })
			all = append(all, [2][]part{h, p})
		}
		if kind == "alternative" {
			if len(html) == 0 {
				html = plain
			}
			return html, plain
		}
		for _, one := range all {
			if htmlFound {
				html = append(html, one[0]...)
			} else {
				html = append(html, one[1]...)
			}
			plain = append(plain, one[1]...)
		}
		return html[:min(len(html), maxTexts)], plain[:min(len(plain), maxTexts)]
	}
	return nil, nil
}

func (l *layout) leaf(s *imap.BodyStructureSinglePart, path []int, related bool) (html, plain []part) {
	p := part{path: path, mediaType: s.MediaType(), charset: s.Params["charset"], encoded: s.Encoding, size: s.Size}
	disposition, name := "", fileName(s)
	if d := s.Disposition(); d != nil {
		disposition = strings.ToLower(d.Value)
	}
	isText := disposition != "attachment" && (p.mediaType == "text/plain" || p.mediaType == "text/html")
	if isText {
		if p.mediaType == "text/html" {
			return []part{p}, nil
		}
		return []part{p}, []part{p}
	}
	calendar := p.mediaType == "text/calendar" || p.mediaType == "application/ics"
	if calendar && l.calendar == nil {
		l.calendar = &p
	}
	id := strings.Trim(s.ID, "<> ")
	inline := id != "" && strings.HasPrefix(p.mediaType, "image/") && (related || disposition != "attachment")
	if inline && l.pictures[id] == "" {
		l.pictures[id] = number(path)
	}
	// An invitation's calendar part without a name is nothing to save.
	if calendar && name == "" && disposition != "attachment" || p.mediaType == "application/pgp-encrypted" {
		return nil, nil
	}
	l.attachments = append(l.attachments, provider.Attachment{
		Part: number(path), Name: name, Type: p.mediaType, Size: decodedSize(s), Inline: inline,
	})
	return nil, nil
}

// decodedSize is about how large a file is once saved.
func decodedSize(s *imap.BodyStructureSinglePart) int64 {
	if strings.EqualFold(s.Encoding, "base64") {
		return int64(s.Size) / 78 * 57 // lines of 76 characters and their ends
	}
	return int64(s.Size)
}

// fileName is what a part says it is called. It is untrusted, and may contain
// anything.
func fileName(s *imap.BodyStructureSinglePart) string {
	var params []map[string]string
	if d := s.Disposition(); d != nil {
		params = append(params, d.Params)
	}
	for i, all := range append(params, s.Params) {
		key := "filename"
		if i == len(params) {
			key = "name"
		}
		if name := all[key]; name != "" {
			return name
		}
		// Long names and other alphabets come in pieces (RFC 2231), which Go can
		// put together.
		header := "attachment"
		for k, v := range all {
			if strings.HasPrefix(k, key+"*") {
				header += "; " + k + `="` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
			}
		}
		if _, joined, err := mime.ParseMediaType(header); err == nil && joined[key] != "" {
			return joined[key]
		}
	}
	return ""
}

// wanted are the parts to fetch.
func (l *layout) wanted() []part {
	var all []part
	seen := map[string]bool{}
	add := func(p part) {
		if !seen[number(p.path)] {
			seen[number(p.path)] = true
			all = append(all, p)
		}
	}
	for _, p := range append(slices.Clone(l.html), l.plain...) {
		add(p)
	}
	if l.calendar != nil {
		add(*l.calendar)
	}
	return all
}

// body converts the fetched parts.
func (l *layout) body(parts map[string][]byte, subject string) provider.Body {
	email := convert.Email{Subject: subject, Pictures: l.pictures}
	for _, p := range l.html {
		text := decode(p, parts[number(p.path)])
		if p.mediaType != "text/html" {
			text = []byte("<pre>" + htmlEscaper.Replace(string(text)) + "</pre>")
		}
		email.HTML = append(email.HTML, text...)
	}
	for i, p := range l.plain {
		if i > 0 {
			email.Plain = append(email.Plain, "\n\n"...)
		}
		email.Plain = append(email.Plain, decode(p, parts[number(p.path)])...)
	}
	body := convert.Body(email)
	body.Attachments = asFiles(l.attachments, body.Blocks)
	if l.calendar != nil {
		text := decode(*l.calendar, parts[number(l.calendar.path)])
		if len(text) <= maxCalendar {
			body.Calendar = text
		}
	}
	body.Unreadable = body.Unreadable || l.encrypted && body.Text == ""
	return body
}

// asFiles lets a picture that no block shows be a file like any other, so that
// it can still be opened and saved.
func asFiles(all []provider.Attachment, blocks []provider.Block) []provider.Attachment {
	shown := map[string]bool{}
	for _, b := range blocks {
		if b.Picture != nil {
			shown[b.Picture.Part] = true
		}
	}
	all = slices.Clone(all)
	for i := range all {
		all[i].Inline = all[i].Inline && shown[all[i].Part]
	}
	return all
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// decode undoes the transfer encoding and, if the part names it, turns the
// character set into UTF-8. What can't be read stays as it is, or is left out.
func decode(p part, raw []byte) []byte {
	var h message.Header
	params := map[string]string{}
	if p.charset != "" {
		params["charset"] = p.charset
	}
	h.SetContentType(p.mediaType, params)
	h.Set("Content-Transfer-Encoding", p.encoded)
	entity, _ := message.New(h, bytes.NewReader(raw))
	if entity == nil {
		return raw
	}
	text, _ := io.ReadAll(io.LimitReader(entity.Body, maxDecoded)) // a broken end is left out
	return text
}
