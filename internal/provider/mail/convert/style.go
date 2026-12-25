// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

// Style sheets and attributes are read far enough to know what is hidden and
// which colour text has. Everything else in them is ignored.

const (
	maxCSS = 512 << 10
	// maxSelectors and maxMatching bound how much work the style rules can be.
	maxSelectors = 5000
	maxMatching  = 5_000_000
	maxClasses   = 50
)

type property int

const (
	display property = iota
	visibility
	opacity
	fontSize
	colour
	background // a colour
	backgroundImage
	fontWeight
	fontStyle
	width
	height
	maxWidth
	maxHeight
	overflow
	position
	left
	top
	textIndent
	whiteSpace
	properties
)

var propertyNames = map[string]property{
	"display": display, "visibility": visibility, "opacity": opacity, "font-size": fontSize,
	"color": colour, "background-color": background, "background-image": backgroundImage,
	"font-weight": fontWeight, "font-style": fontStyle, "width": width, "height": height,
	"max-width": maxWidth, "max-height": maxHeight, "overflow": overflow, "position": position,
	"left": left, "top": top, "text-indent": textIndent, "white-space": whiteSpace,
}

type declaration struct {
	value     string
	important bool
}

// declarations holds the last value of each property.
type declarations [properties]declaration

func (d *declarations) put(p property, v declaration) {
	if v.value != "" && (v.important || !d[p].important) {
		d[p] = v
	}
}

// read adds what "name: value; …" says.
func (d *declarations) read(s string) {
	for _, part := range splitOutside(withoutComments(s), ';') {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.ToLower(strings.TrimSpace(value))
		v := declaration{value: value}
		if before, after, ok := strings.Cut(value, "!"); ok && strings.TrimSpace(after) == "important" {
			v = declaration{strings.TrimSpace(before), true}
		}
		switch name {
		case "background":
			image := "none"
			if strings.Contains(v.value, "url(") || strings.Contains(v.value, "gradient(") {
				image = "url()"
			}
			d.put(backgroundImage, declaration{image, v.important})
			for _, word := range splitOutside(v.value, ' ') {
				if _, _, ok := parseColour(word, false); ok {
					d.put(background, declaration{word, v.important})
					break
				}
			}
		case "font":
			// The size is the first word that looks like one, before a "/".
			for _, word := range strings.Fields(v.value) {
				size, _, _ := strings.Cut(word, "/")
				if _, unit, ok := length(size); ok && (unit != "" || size == "0") {
					d.put(fontSize, declaration{size, v.important})
					break
				}
			}
		default:
			if p, ok := propertyNames[name]; ok {
				d.put(p, v)
			}
		}
	}
}

// splitOutside splits at a separator that isn't inside quotes or brackets.
func splitOutside(s string, sep byte) []string {
	var out []string
	start, depth := 0, 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth = max(depth-1, 0)
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// compound is one step of a selector, such as "td.price".
type compound struct {
	tag, id string
	classes []string
	child   bool // the next step to the left has to be the parent
}

type rule struct {
	steps []compound // the element's own first, then those around it
	weight,
	order int
	declared declarations
}

type sheet struct {
	byID, byClass, byTag map[string][]*rule
	rest                 []*rule
	bySelector           map[string]*rule
	count, matching      int
}

// add reads a style sheet. At-rules are skipped with all that is in them: they
// are for other screens than the panel.
func (s *sheet) add(css string) error {
	css = withoutComments(css)
	for len(css) > 0 {
		open := indexOutside(css, "{;")
		if open < 0 {
			return nil
		}
		prelude := strings.TrimSpace(css[:open])
		if css[open] == ';' {
			css = css[open+1:]
			continue
		}
		end := closing(css[open:])
		body := css[open+1 : open+end]
		css = css[min(open+end+1, len(css)):]
		prelude = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(prelude, "<!--"), "-->"))
		if strings.HasPrefix(prelude, "@") {
			continue
		}
		var declared declarations
		declared.read(body)
		if declared == (declarations{}) {
			continue
		}
		for _, selector := range splitOutside(prelude, ',') {
			if err := s.rule(strings.ToLower(strings.TrimSpace(selector)), declared); err != nil {
				return err
			}
		}
	}
	return nil
}

// withoutComments takes the comments out. What looks like one inside quotes or
// an unquoted url() is none.
func withoutComments(css string) string {
	if !strings.Contains(css, "/*") {
		return css
	}
	var b strings.Builder
	kept := 0 // up to here css is written
	quote := byte(0)
	for i := 0; i < len(css); i++ {
		switch c := css[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote || c == '\n' {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' && i >= 3 && strings.EqualFold(css[i-3:i], "url"):
			rest := strings.TrimLeft(css[i+1:], " \t\r\n")
			if rest != "" && rest[0] != '"' && rest[0] != '\'' {
				end := strings.IndexByte(rest, ')')
				if end < 0 {
					i = len(css)
				} else {
					i = len(css) - len(rest) + end
				}
			}
		case c == '/' && i+1 < len(css) && css[i+1] == '*':
			b.WriteString(css[kept:i])
			b.WriteByte(' ')
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			i += end + 3
			kept = i + 1
		}
	}
	b.WriteString(css[kept:])
	return b.String()
}

// indexOutside finds the first of some characters outside quotes.
func indexOutside(s, chars string) int {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote || c == '\n' {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case strings.IndexByte(chars, c) >= 0:
			return i
		}
	}
	return -1
}

// closing is where the block that s starts with ends.
func closing(s string) int {
	depth := 0
	for i := 0; i < len(s); {
		j := indexOutside(s[i:], "{}")
		if j < 0 {
			break
		}
		i += j
		if s[i] == '{' {
			depth++
		} else if depth--; depth == 0 {
			return i
		}
		i++
	}
	return len(s)
}

func (s *sheet) rule(selector string, declared declarations) error {
	if old := s.bySelector[selector]; old != nil {
		for p, v := range declared {
			old.declared.put(property(p), v)
		}
		return nil
	}
	r := &rule{declared: declared, order: s.count}
	words := strings.Fields(strings.ReplaceAll(selector, ">", " > "))
	child := false
	for i := len(words) - 1; i >= 0; i-- {
		if words[i] == ">" {
			child = true
			continue
		}
		c, ok := parseCompound(words[i])
		if !ok || len(r.steps) == 8 {
			return nil // too clever a selector says nothing
		}
		if child && len(r.steps) > 0 {
			r.steps[len(r.steps)-1].child = true
		}
		child = false
		if c.id != "" {
			r.weight += 10000
		}
		r.weight += 100 * len(c.classes)
		if c.tag != "" {
			r.weight++
		}
		r.steps = append(r.steps, c)
	}
	if len(r.steps) == 0 {
		return nil
	}
	if s.count++; s.count > maxSelectors {
		return errTooMuch
	}
	if s.bySelector == nil {
		s.bySelector, s.byID, s.byClass, s.byTag = map[string]*rule{}, map[string][]*rule{}, map[string][]*rule{}, map[string][]*rule{}
	}
	s.bySelector[selector] = r
	switch own := r.steps[0]; {
	case own.id != "":
		s.byID[own.id] = append(s.byID[own.id], r)
	case len(own.classes) > 0:
		s.byClass[own.classes[0]] = append(s.byClass[own.classes[0]], r)
	case own.tag != "":
		s.byTag[own.tag] = append(s.byTag[own.tag], r)
	default:
		s.rest = append(s.rest, r)
	}
	return nil
}

func parseCompound(word string) (compound, bool) {
	var c compound
	if strings.ContainsAny(word, ":[+~(\\\"'") {
		return c, false
	}
	start, kind := 0, byte(0)
	for i := 0; i <= len(word); i++ {
		if i < len(word) && word[i] != '.' && word[i] != '#' {
			continue
		}
		name := word[start:i]
		switch {
		case kind == '.' && name != "":
			c.classes = append(c.classes, name)
		case kind == '#':
			c.id = name
		case kind == 0 && name != "*":
			c.tag = name
		}
		if i < len(word) {
			kind, start = word[i], i+1
		}
	}
	return c, len(c.classes) <= 8
}

// element is what selectors can see of an element.
type element struct {
	tag, id string
	classes []string
	parent  *element
}

func (c compound) fits(e *element) bool {
	if c.tag != "" && c.tag != e.tag || c.id != "" && c.id != e.id {
		return false
	}
	for _, class := range c.classes {
		if !slices.Contains(e.classes, class) {
			return false
		}
	}
	return true
}

func (s *sheet) fits(r *rule, e *element) bool {
	s.matching++
	if !r.steps[0].fits(e) {
		return false
	}
	at := e.parent
	for i := 1; i < len(r.steps); i++ {
		for {
			if at == nil {
				return false
			}
			s.matching++
			if r.steps[i].fits(at) {
				break
			}
			if r.steps[i-1].child || s.matching > maxMatching {
				return false
			}
			at = at.parent
		}
		at = at.parent
	}
	return true
}

// cascade gives what the style rules and the style attribute say about an
// element.
func (s *sheet) cascade(e *element, inline string) (declarations, error) {
	var found []*rule
	collect := func(rules []*rule) {
		for _, r := range rules {
			if s.matching > maxMatching {
				return
			}
			if s.fits(r, e) {
				found = append(found, r)
			}
		}
	}
	if s.count > 0 {
		collect(s.byID[e.id])
		for _, class := range e.classes {
			collect(s.byClass[class])
		}
		collect(s.byTag[e.tag])
		collect(s.rest)
	}
	s.matching += len(found)
	if s.matching > maxMatching {
		return declarations{}, errTooMuch
	}
	slices.SortFunc(found, func(a, b *rule) int {
		if a.weight != b.weight {
			return a.weight - b.weight
		}
		return a.order - b.order
	})
	var out declarations
	for _, r := range found {
		for p, v := range r.declared {
			out.put(property(p), v)
		}
	}
	if inline != "" {
		var own declarations
		own.read(inline)
		for p, v := range own {
			out.put(property(p), v)
		}
	}
	return out, nil
}

// length reads "12px", "-9999px", "50%" or "0".
func length(s string) (value float64, unit string, ok bool) {
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || i == 0 && (s[i] == '-' || s[i] == '+')) {
		i++
	}
	value, err := strconv.ParseFloat(s[:i], 64)
	switch unit = strings.TrimSpace(s[i:]); unit {
	case "", "px", "pt", "em", "rem", "ex", "%", "pc", "in", "cm", "mm", "vw", "vh":
		return value, unit, err == nil
	}
	return 0, "", false
}

// noSize is whether a length leaves nothing to see.
func noSize(s string) bool {
	v, unit, ok := length(s)
	return ok && (v <= 0 || v <= 1 && (unit == "px" || unit == "pt" || unit == ""))
}

// parseColour reads a colour of CSS, and of HTML's old attributes if old is set.
// alpha is from 0 to 1.
func parseColour(s string, old bool) (rgb uint32, alpha float64, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return 0, 0, true
	}
	if c, found := colornames.Map[s]; found {
		return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B), 1, true
	}
	if hex, found := strings.CutPrefix(s, "#"); found || old {
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return 0, 0, false
		}
		v := uint32(n)
		double := func(x uint32) uint32 { return (x & 0xf) * 17 }
		switch len(hex) {
		case 3:
			return double(v>>8)<<16 | double(v>>4)<<8 | double(v), 1, true
		case 4:
			return double(v>>12)<<16 | double(v>>8)<<8 | double(v>>4), float64(double(v)) / 255, true
		case 6:
			return v, 1, true
		case 8:
			return v >> 8, float64(v&0xff) / 255, true
		}
		return 0, 0, false
	}
	if strings.HasPrefix(s, "hsl") {
		return parseHSL(s)
	}
	inside, found := strings.CutPrefix(s, "rgba(")
	if !found {
		inside, found = strings.CutPrefix(s, "rgb(")
	}
	if !found || !strings.HasSuffix(inside, ")") {
		return 0, 0, false
	}
	parts := strings.FieldsFunc(strings.TrimSuffix(inside, ")"), func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(parts) != 3 && len(parts) != 4 {
		return 0, 0, false
	}
	alpha = 1
	for i, part := range parts {
		number, percent := strings.CutSuffix(part, "%")
		v, err := strconv.ParseFloat(number, 64)
		if err != nil || v != v {
			return 0, 0, false
		}
		switch {
		case i < 3:
			if percent {
				v *= 2.55
			}
			rgb = rgb<<8 | uint32(min(max(v, 0), 255)+0.5)
		case percent:
			alpha = min(max(v/100, 0), 1)
		default:
			alpha = min(max(v, 0), 1)
		}
	}
	return rgb, alpha, true
}

// parseHSL reads "hsl(120, 50%, 25%)" and its other ways of writing.
func parseHSL(s string) (rgb uint32, alpha float64, ok bool) {
	inside, found := strings.CutPrefix(s, "hsla(")
	if !found {
		inside, found = strings.CutPrefix(s, "hsl(")
	}
	inside, closed := strings.CutSuffix(inside, ")")
	parts := strings.FieldsFunc(inside, func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if !found || !closed || len(parts) != 3 && len(parts) != 4 {
		return 0, 0, false
	}
	var v [4]float64
	v[3] = 1
	for i, part := range parts {
		scale := 1.0
		if number, turns := strings.CutSuffix(part, "turn"); turns && i == 0 {
			part, scale = number, 360
		} else if number, degrees := strings.CutSuffix(part, "deg"); degrees && i == 0 {
			part = number
		} else if number, percent := strings.CutSuffix(part, "%"); percent && i > 0 {
			part, scale = number, 0.01
		} else if i == 1 || i == 2 {
			scale = 0.01
		}
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, 0, false
		}
		v[i] = n * scale
	}
	hue := math.Mod(math.Mod(v[0], 360)+360, 360) / 30
	sat, light := min(max(v[1], 0), 1), min(max(v[2], 0), 1)
	for _, n := range []float64{0, 8, 4} {
		k := math.Mod(n+hue, 12)
		c := light - sat*min(light, 1-light)*max(-1, min(k-3, 9-k, 1))
		rgb = rgb<<8 | uint32(min(max(c, 0), 1)*255+0.5)
	}
	return rgb, min(max(v[3], 0), 1), true
}
