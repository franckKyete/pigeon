// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

const (
	maxQuote = 8
	maxDepth = 6 // of lists
	// tinyEm of the usual 16 px is under a pixel.
	tinyEm = 0.06
	// white is what an email is written on unless it says otherwise.
	white    = 0xffffff
	linkBlue = 0x0000ee
)

// state is what an element passes on to what is inside it.
type state struct {
	element *element

	bold, italic, pre bool
	colour            uint32 // of the text, if set
	coloured          bool
	alpha             float64 // of the text
	paper             uint32  // behind the text
	picturedPaper     bool    // there is a picture behind the text
	noSize, invisible bool

	link             *openLink
	kind             provider.BlockKind
	level            int
	quote            int
	item             *item
	signature, attri bool
}

func initial() state {
	return state{alpha: 1, paper: white}
}

type item struct {
	number int
	begun  bool // its first block is made
}

type walker struct {
	email   Email
	forward bool
	styles  sheet
	doc     document

	para     writer
	block    piece // what the paragraph being written will be
	begun    bool  // block says what it is
	of       *item // the list item that it starts
	cell     bool  // inside a table: blocks are only lines
	pictures int
	quoting  bool // Outlook's mark was passed: the rest is quoted

	complex map[*html.Node]bool // tables that hold more than lines of text
	numbers map[*html.Node]int  // of the items of numbered lists
}

func (w *walker) children(n *html.Node, s state) error {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			w.write(c.Data, s)
		case html.ElementNode:
			if err := w.visit(c, s); err != nil {
				return err
			}
		}
	}
	return nil
}

// seen is whether text in this state could be read.
func (s state) seen() bool {
	if s.noSize || s.invisible {
		return false
	}
	if s.picturedPaper {
		return true // it may well be a headline on the picture
	}
	ink := uint32(0)
	if s.coloured {
		ink = s.colour
	}
	if s.link != nil && !s.coloured {
		ink = linkBlue
	}
	return s.alpha > 0.05 && blocks.Contrast(blend(ink, s.paper, s.alpha), s.paper) >= 1.2
}

func blend(ink, paper uint32, alpha float64) uint32 {
	var out uint32
	for _, shift := range []int{16, 8, 0} {
		v := alpha*float64(ink>>shift&0xff) + (1-alpha)*float64(paper>>shift&0xff)
		out |= uint32(v+0.5) << shift
	}
	return out
}

func (w *walker) write(data string, s state) {
	if s.link != nil && s.link.ended {
		s.link = nil
	}
	clean := text.Clean(data)
	if !s.seen() {
		w.doc.dropped = w.doc.dropped || strings.TrimSpace(clean) != ""
		return
	}
	style := provider.Span{Bold: s.bold, Italic: s.italic}
	if s.link != nil {
		style.Link = s.link.number
		if strings.TrimSpace(clean) != "" || s.link.words.Len() > 0 {
			s.link.hear(clean)
		}
	} else if s.coloured {
		style.Colour = provider.Colour{RGB: s.colour, Set: true}
	}
	w.para.add(clean, style, s.pre, w.split)
	if !w.begun && (len(w.para.spans) > 0 || w.para.text.Len() > 0) {
		w.begin(s)
	}
}

// begin notes what the paragraph will be, with its first text.
func (w *walker) begin(s state) {
	w.begun, w.of = true, nil
	w.block = piece{Block: provider.Block{Kind: s.kind, Level: s.level, Quote: w.quoteOf(s)}, signature: s.signature, attribution: s.attri}
	if s.kind == provider.ListItem && s.item != nil {
		if s.item.begun {
			w.block.Kind, w.block.Level = provider.Paragraph, 0
		} else {
			w.block.Number, w.of = s.item.number, s.item
		}
	}
}

func (w *walker) flush() {
	// A cell is one piece of text, whatever wants to end it: taking the spans
	// here would lose them.
	if w.cell {
		w.para.newline(1)
		return
	}
	spans := w.para.take()
	block, of := w.block, w.of
	w.block, w.of, w.begun = piece{}, nil, false
	if len(spans) == 0 {
		return
	}
	if of != nil {
		of.begun = true
	}
	block.Spans = spans
	w.doc.pieces = append(w.doc.pieces, block)
}

// split ends a paragraph at an empty line, unless there are too many already.
func (w *walker) split() {
	if len(w.doc.pieces) < maxParagraphs {
		w.flush()
	}
}

// boundary ends a line, or with hard a paragraph, around a block element. Inside
// a table cell or a list item all of them are lines.
func (w *walker) boundary(s state, hard bool) {
	if hard && !w.cell && s.kind != provider.ListItem {
		w.flush()
		return
	}
	w.para.newline(1)
}

var skipped = map[string]bool{
	"head": true, "x-template": true, "x-svg": true, "x-math": true, "x-select": true, "button": true,
	"input": true, "option": true, "optgroup": true, "datalist": true, "canvas": true, "audio": true,
	"video": true, "map": true, "meta": true, "link": true, "base": true, "progress": true, "meter": true,
}

var hardBlocks = map[string]bool{
	"p": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true,
	"ol": true, "li": true, "table": true, "tr": true, "td": true, "th": true, "blockquote": true,
	"pre": true, "caption": true, "body": true,
}

var softBlocks = map[string]bool{
	"address": true, "article": true, "aside": true, "center": true, "dd": true, "details": true,
	"dir": true, "div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "header": true, "main": true, "menu": true,
	"nav": true, "section": true, "summary": true, "tbody": true, "thead": true, "tfoot": true,
}

// enter works out the state inside an element. ok is false if nothing inside it
// can be seen.
func (w *walker) enter(n *html.Node, s state) (state, declarations, bool, error) {
	tag := n.Data
	if rest, ok := strings.CutPrefix(tag, "x-"); ok && renamed[rest] {
		tag = rest
	}
	e := &element{tag: tag, id: strings.ToLower(attr(n, "id")), parent: s.element}
	if class := attr(n, "class"); class != "" {
		e.classes = strings.Fields(strings.ToLower(class))
		slices.Sort(e.classes)
		e.classes = slices.Compact(e.classes)
		e.classes = e.classes[:min(len(e.classes), maxClasses)]
	}
	s.element = e
	d, err := w.styles.cascade(e, attr(n, "style"))
	if err != nil {
		return s, d, false, err
	}
	val := func(p property) string { return d[p].value }

	// What hides an element and all inside it.
	clipped := strings.HasPrefix(val(overflow), "hidden")
	offscreen := func(p property) bool {
		v, _, ok := length(val(p))
		return ok && v <= -999
	}
	if val(display) == "none" || has(n, "hidden") ||
		val(opacity) != "" && faint(val(opacity)) ||
		clipped && (noSize(val(height)) || noSize(val(width)) || noSize(val(maxHeight)) || noSize(val(maxWidth))) ||
		(val(position) == "absolute" || val(position) == "fixed") && (offscreen(left) || offscreen(top)) ||
		offscreen(textIndent) {
		return s, d, false, nil
	}

	switch val(visibility) {
	case "hidden", "collapse":
		s.invisible = true
	case "visible":
		s.invisible = false
	}
	if size := val(fontSize); size != "" {
		v, unit, ok := length(size)
		switch {
		case ok && (unit == "em" || unit == "ex"):
			s.noSize = s.noSize || v <= tinyEm
		case ok && unit == "%":
			s.noSize = s.noSize || v <= tinyEm*100
		case ok && unit == "rem":
			s.noSize = v <= tinyEm
		case ok:
			s.noSize = noSize(size)
		case size != "inherit":
			s.noSize = false
		}
	}

	// Colours: old attributes first, the style wins.
	if tag == "a" && has(n, "href") {
		s.coloured, s.alpha = false, 1
	}
	ink := func(v string, old bool) {
		if rgb, alpha, ok := parseColour(v, old); ok {
			s.colour, s.alpha, s.coloured = rgb, alpha, true
		}
	}
	if tag == "font" || tag == "body" {
		ink(attr(n, map[string]string{"font": "color", "body": "text"}[tag]), true)
	}
	ink(val(colour), false)
	paper := func(v string, old bool) {
		if rgb, alpha, ok := parseColour(v, old); ok && alpha > 0 {
			s.paper, s.picturedPaper = blend(rgb, s.paper, alpha), false
		}
	}
	paper(attr(n, "bgcolor"), true)
	paper(val(background), false)
	if image := val(backgroundImage); has(n, "background") || image != "" && image != "none" {
		s.picturedPaper = true
	}

	switch tag {
	case "b", "strong":
		s.bold = true
	case "i", "em", "cite", "var", "dfn":
		s.italic = true
	case "pre":
		s.pre = true
	}
	switch weight := val(fontWeight); {
	case weight == "bold" || weight == "bolder" || len(weight) == 3 && weight >= "600":
		s.bold = true
	case weight == "normal" || len(weight) == 3 && weight < "600":
		s.bold = false
	}
	switch val(fontStyle) {
	case "italic", "oblique":
		s.italic = true
	case "normal":
		s.italic = false
	}
	if v := val(whiteSpace); strings.HasPrefix(v, "pre") {
		s.pre = true
	}

	// Marks of signatures and quotes that mail programs leave.
	for _, class := range e.classes {
		switch class {
		case "gmail_signature", "gmail_signature_prefix", "moz-signature", "protonmail_signature_block":
			s.signature = true
		case "gmail_attr", "moz-cite-prefix":
			s.attri = true
		case "yahoo_quoted":
			s.quote = max(s.quote, 1)
		}
	}
	switch e.id {
	case "signature", "ms-outlook-mobile-signature":
		s.signature = true
	case "divrplyfwdmsg", "x_divrplyfwdmsg", "appendonsend":
		if !w.forward && s.quote == 0 {
			w.flush()
			w.quoting = true
		}
	}
	return s, d, true, nil
}

func faint(v string) bool {
	number, percent := strings.CutSuffix(v, "%")
	n, err := strconv.ParseFloat(number, 64)
	if percent {
		n /= 100
	}
	return err == nil && n <= 0.05
}

func (w *walker) visit(n *html.Node, outer state) error {
	if skipped[n.Data] {
		return nil
	}
	if n.Data == linkEnd {
		if outer.link != nil {
			outer.link.ended = true
		}
		return nil
	}
	if outer.link != nil && outer.link.ended {
		outer.link = nil
	}
	s, d, ok, err := w.enter(n, outer)
	if err != nil {
		return err
	}
	if !ok {
		w.doc.dropped = w.doc.dropped || hasWords(n)
		return nil
	}
	tag := s.element.tag
	// What stands on lines of its own doesn't run together for who judges a
	// link's words either.
	if s.link != nil && (tag == "br" || hardBlocks[tag] || softBlocks[tag]) {
		s.link.hear(" ")
		defer s.link.hear(" ")
	}
	switch tag {
	case "br":
		w.para.br()
		return nil
	case "img":
		w.picture(n, d, s)
		return nil
	case "hr":
		if !w.cell && s.seen() {
			w.flush()
			w.doc.pieces = append(w.doc.pieces, piece{Block: provider.Block{Kind: provider.Rule, Quote: w.quoteOf(s)}, signature: s.signature})
		}
		return nil
	case "a":
		return w.anchor(n, s)
	case "table":
		if !w.cell && w.isData(n) {
			return w.table(n, s)
		}
	case "td", "th":
		w.para.space = true
	}

	// Where a quote, a signature or the line before a quote starts or ends, a
	// paragraph does too.
	hard := hardBlocks[tag] || s.quote != outer.quote || s.signature != outer.signature || s.attri != outer.attri
	soft := softBlocks[tag]
	switch d[display].value {
	case "block", "table", "flex", "list-item", "table-row":
		soft = true
	}
	if !hard && !soft {
		return w.children(n, s)
	}

	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		s.kind, s.level = provider.Heading, min(int(tag[1]-'0'), 3)
	case "blockquote":
		s.quote = min(s.quote+1, maxQuote)
		s.attri = false
	case "ul", "ol", "menu":
		s.level, s.kind, s.item = min(listDepth(s.element)+1, maxDepth), provider.Paragraph, nil
		hard = true
	case "li":
		s.kind = provider.ListItem
		s.level = max(min(listDepth(s.element), maxDepth), 1)
		s.item = &item{number: w.number(n)}
	}
	if tag == "li" || tag == "ul" || tag == "ol" {
		// Lists always break the paragraph before them.
		if w.cell {
			w.para.newline(1)
		} else {
			w.flush()
		}
		if tag == "li" && w.cell {
			w.para.add("• ", provider.Span{}, false, w.split)
		}
	} else {
		w.boundary(outer, hard)
	}
	if err := w.children(n, s); err != nil {
		return err
	}
	w.boundary(outer, hard)
	return nil
}

func (w *walker) quoteOf(s state) int {
	if w.quoting {
		return max(s.quote, 1)
	}
	return s.quote
}

func listDepth(e *element) int {
	n := 0
	for p := e.parent; p != nil; p = p.parent {
		if p.tag == "ul" || p.tag == "ol" || p.tag == "menu" {
			n++
		}
	}
	return n
}

// number is what a list item counts as, or 0 for a bullet. A list is counted
// once, when its first item asks.
func (w *walker) number(li *html.Node) int {
	list := li.Parent
	if list == nil || list.Data != "ol" {
		return 0
	}
	if n, ok := w.numbers[li]; ok {
		return n
	}
	given := func(n *html.Node, key string, otherwise int) int {
		if s := attr(n, key); s != "" {
			if v, err := strconv.Atoi(s); err == nil && v > 0 && v < 1_000_000 {
				return v
			}
		}
		return otherwise
	}
	next := given(list, "start", 1)
	for c := list.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "li" {
			w.numbers[c] = given(c, "value", next)
			next = w.numbers[c] + 1
		}
	}
	return w.numbers[li]
}

func hasWords(n *html.Node) bool {
	for c := range n.Descendants() {
		if c.Type == html.TextNode && strings.TrimSpace(text.Clean(c.Data)) != "" {
			return true
		}
	}
	return false
}
