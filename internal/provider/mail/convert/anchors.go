// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	// maxLinkText is how many of a link's words are judged at once.
	maxLinkText = 4000
	// maxAddress is longer than any site's name as it is written.
	maxAddress = 300
)

type openLink struct {
	link
	number int
	words  strings.Builder
	ended  bool // its "</a>" was passed
}

// hear collects the words of a link, to judge it by. Long ones are judged bit by
// bit, and the end of each bit is heard again with the next, so that an address
// across the cut is still found.
func (l *openLink) hear(s string) {
	if l.words.Len() > maxLinkText {
		all := l.words.String()
		l.judge(all)
		tail := len(all) - maxAddress
		for tail < len(all) && !utf8.RuneStart(all[tail]) {
			tail++
		}
		l.words.Reset()
		l.words.WriteString(all[tail:])
	}
	l.words.WriteString(s)
}

func (w *walker) anchor(n *html.Node, s state) error {
	l, ok := makeLink(attr(n, "href"))
	if !ok {
		s.link = nil
		return w.children(n, s)
	}
	open := &openLink{link: l, number: w.doc.links.reserve(l.URL)}
	if open.number == 0 {
		return w.children(n, s)
	}
	s.link = open
	if err := w.children(n, s); err != nil {
		return err
	}
	open.judge(open.words.String())
	w.doc.links.set(open.number, open.Link)
	return nil
}
