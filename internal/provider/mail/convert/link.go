// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"fmt"
	"iter"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

const (
	maxURL = 16 << 10
	// maxLinks and maxLinkBytes are far above any real email.
	maxLinks     = 5000
	maxLinkBytes = 2 << 20
)

// link is a link being judged.
type link struct {
	provider.Link
	mail     bool
	userName bool
	others   []string // the sites of a mailto's further recipients
}

// Browsers drop these from anywhere in an address.
var lineEnds = strings.NewReplacer("\t", "", "\n", "", "\r", "")

var names = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(false))

// makeLink reads an address that may be opened: http, https or mailto. It reads
// it as a browser would, so that the site is the one that would really be asked.
func makeLink(raw string) (link, bool) {
	s := strings.TrimFunc(raw, func(r rune) bool { return r <= ' ' })
	s = lineEnds.Replace(s)
	scheme, rest, found := strings.Cut(s, ":")
	if !found || len(s) > maxURL || !utf8.ValidString(s) {
		return link{}, false
	}
	var l link
	switch strings.ToLower(scheme) {
	case "mailto":
		// The recipients are read from the address as it is kept.
		l.URL = mailDomain.ReplaceAllStringFunc(visible(s), technicalDomain)
		_, kept, _ := strings.Cut(l.URL, ":")
		sites, ok := recipientSites(kept)
		if !ok {
			return link{}, false
		}
		if len(sites) > 0 {
			l.Site, l.others = sites[0], sites[1:]
		}
		l.mail = true
	case "http", "https":
		// A browser takes "\" for "/" and any number of slashes for two.
		query := strings.IndexAny(rest, "?#")
		if query < 0 {
			query = len(rest)
		}
		path := strings.TrimLeft(strings.ReplaceAll(rest[:query], `\`, "/"), "/")
		authority := path
		if i := strings.IndexByte(path, '/'); i >= 0 {
			authority = path[:i]
		}
		if at := strings.LastIndexByte(authority, '@'); at >= 0 {
			l.userName = true
			authority = authority[at+1:]
		}
		var ok bool
		host := withoutPort(authority)
		if l.Site, ok = siteName(host); !ok {
			return link{}, false
		}
		// A name that mixes alphabets is kept, shown and opened in its technical
		// form, whatever else is suspicious about the link.
		if mixesAlphabets(l.Site) {
			end := strings.IndexByte(path+"/", '/')
			start := end - len(authority)
			path = path[:start] + l.Site + path[start+len(host):]
		}
		l.URL = visible(scheme + "://" + path + rest[query:])
	default:
		return link{}, false
	}
	return l, true
}

// mailDomain finds what stands behind an "@" in a mailto address.
var mailDomain = regexp.MustCompile(`(?i)(@|%40)((?:[^@,&?#= >%]|%(?:[013-9a-f][0-9a-f]|2[^0c]))+)`)

func technicalDomain(found string) string {
	m := mailDomain.FindStringSubmatch(found)
	if site, ok := siteName(m[2]); ok && mixesAlphabets(site) {
		return m[1] + site
	}
	return found
}

// maxRecipients is far more than a link to write an email has.
const maxRecipients = 50

// recipientSites are the sites of all that a mailto address writes to: those
// before the "?", and those it names as to, cc or bcc.
func recipientSites(rest string) (sites []string, ok bool) {
	first, query, _ := strings.Cut(rest, "?")
	lists := []string{first}
	for field := range strings.SplitSeq(query, "&") {
		name, value, _ := strings.Cut(field, "=")
		switch strings.ToLower(name) {
		case "to", "cc", "bcc":
			lists = append(lists, value)
		}
	}
	for _, list := range lists {
		if decoded, err := url.PathUnescape(list); err == nil {
			list = decoded
		}
		for address := range strings.SplitSeq(list, ",") {
			at := strings.LastIndexByte(address, '@')
			if at < 0 {
				continue
			}
			site, ok := siteName(strings.Trim(address[at+1:], " >"))
			if !ok || len(sites) == maxRecipients {
				return nil, false
			}
			if !slices.Contains(sites, site) {
				sites = append(sites, site)
			}
		}
	}
	return sites, true
}

// visible writes characters that can't be seen, or that turn the reading
// direction around, the way an address writes them.
func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r <= ' ' || r == 0x7f || r > 0x7f && (unicode.Is(unicode.Cf, r) || text.Clean(string(r)) != string(r)) {
			var buf [utf8.UTFMax]byte
			for _, c := range buf[:utf8.EncodeRune(buf[:], r)] {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func withoutPort(authority string) string {
	if strings.HasPrefix(authority, "[") {
		host, _, _ := strings.Cut(authority, "]")
		return host + "]"
	}
	host, _, _ := strings.Cut(authority, ":")
	return host
}

// siteName is a host in its technical form, in lower case.
func siteName(host string) (string, bool) {
	if decoded, err := url.PathUnescape(host); err == nil {
		host = decoded
	}
	if strings.HasPrefix(host, "[") { // an IPv6 address
		inside := strings.TrimSuffix(host[1:], "]")
		if inside == "" || strings.Trim(strings.ToLower(inside), "0123456789abcdef:.") != "" {
			return "", false
		}
		return "[" + strings.ToLower(inside) + "]", true
	}
	if len(host) > 1000 {
		return "", false
	}
	ascii, err := names.ToASCII(host)
	ascii = strings.ToLower(strings.TrimRight(ascii, "."))
	if err != nil || ascii == "" || strings.ContainsFunc(ascii, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || strings.ContainsRune("\"#%/:<>?@[\\]^|`{}", r)
	}) {
		return "", false
	}
	return ascii, true
}

// judge says why a link is suspicious, given words that lead there. It can be
// asked again with further words: what it has found stays.
func (l *link) judge(words string) {
	sites := append([]string{l.Site}, l.others...)
	if l.Named == "" {
		for host := range namedSites(words) {
			named := registrable(host)
			i := slices.IndexFunc(sites, func(site string) bool { return registrable(site) != named })
			if i >= 0 {
				l.Named, l.Site = host, sites[i] // the one it shouldn't go to
				break
			}
		}
	}
	switch {
	case l.userName:
		l.Suspicious, l.Named = provider.HasUserName, ""
	case !l.mail && isNumber(l.Site):
		l.Suspicious, l.Named = provider.BareNumber, ""
	case l.Named != "":
		l.Suspicious = provider.LooksElsewhere
	case slices.ContainsFunc(sites, mixesAlphabets):
		l.Suspicious = provider.MixedAlphabets
	}
}

// Endings that are countries too, but mostly name files.
var fileEndings = []string{"md", "mov", "pl", "py", "rs", "sh", "so", "zip"}

// inHostName is whether a character can be part of a site's name as it is
// written. All others end the name, so that nothing written against it hides it.
func inHostName(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '-' || isDot(r)
}

func isDot(r rune) bool { return r == '.' || r == '。' || r == '．' || r == '｡' }

// namedSites finds what looks like web addresses in the words of a link, and
// yields their sites.
func namedSites(words string) iter.Seq[string] {
	// Invisible characters must not keep an address from being recognised.
	words = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, words)
	return func(yield func(string) bool) {
		for word := range strings.FieldsSeq(words) {
			if !sitesInWord(word, yield) {
				return
			}
		}
	}
}

// sitesInWord looks at what stands between two spaces. What follows an address,
// its path, is not looked into.
func sitesInWord(word string, yield func(string) bool) bool {
	scheme := false // "http:" or "https:" was passed
	for at := 0; at < len(word); {
		start := strings.IndexFunc(word[at:], inHostName)
		if start < 0 {
			return true
		}
		start += at
		end := len(word)
		if i := strings.IndexFunc(word[start:], func(r rune) bool { return !inHostName(r) }); i >= 0 {
			end = start + i
		}
		at = end
		run, before, after := word[start:end], word[:start], word[end:]
		if (strings.EqualFold(run, "http") || strings.EqualFold(run, "https")) && strings.HasPrefix(after, ":") {
			scheme = true
			continue
		}
		// An email address is not a web address.
		if strings.HasPrefix(after, "@") || strings.HasSuffix(before, "@") && !scheme {
			continue
		}
		host := strings.TrimFunc(run, func(r rune) bool { return r == '-' || isDot(r) || unicode.IsMark(r) })
		if !strings.ContainsFunc(host, isDot) {
			continue
		}
		site, ok := siteName(host)
		if !ok || !strings.Contains(site, ".") || strings.Contains(site, "..") {
			continue
		}
		path := len(after) > 1 && (after[0] == '/' || after[0] == '\\')
		if !looksLikeAddress(site, scheme, path) {
			continue
		}
		if !yield(site) {
			return false
		}
		// The rest is where on that site, up to the next thing that can't be in
		// an address.
		if i := strings.IndexFunc(after, func(r rune) bool { return r > 0x7f || strings.ContainsRune("<>\"',;|()[]", r) }); i >= 0 {
			at = end + i
			scheme = false
		} else {
			return true
		}
	}
	return true
}

// looksLikeAddress is whether a dotted name is meant as a site. One written
// with "http:" is; one with "www." or a path is if it ends like a name; a bare
// one has to end like a site that there could be.
func looksLikeAddress(site string, scheme, path bool) bool {
	if scheme {
		return true
	}
	last := site[strings.LastIndexByte(site, '.')+1:]
	if strings.HasPrefix(site, "www.") || path {
		return !isNumber(site) && len(last) > 1 || isNumber(site) && strings.Count(site, ".") == 3
	}
	suffix, icann := publicsuffix.PublicSuffix(site)
	// ".example" is nobody's, but it reads like an address.
	if !icann && last != "example" {
		_, icann = publicsuffix.PublicSuffix(last)
	} else {
		icann = true
	}
	return icann && suffix != site && !slices.Contains(fileEndings, suffix)
}

// registrable is the part of a host that somebody registered: two hosts with the
// same one are the same site.
func registrable(host string) string {
	if site, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return site
	}
	return host
}

// isNumber tells a bare address from a name, as browsers do: by its last label.
func isNumber(site string) bool {
	if strings.HasPrefix(site, "[") {
		return true
	}
	last := site[strings.LastIndexByte(site, '.')+1:]
	if hex, ok := strings.CutPrefix(last, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return last != "" && strings.Trim(last, "0123456789") == ""
}

// Scripts that are written together in one language.
var together = [][]string{
	{"Latin", "Han", "Hiragana", "Katakana"},
	{"Latin", "Han", "Bopomofo"},
	{"Latin", "Han", "Hangul"},
}

func mixesAlphabets(site string) bool {
	if !strings.Contains(site, "xn--") {
		return false
	}
	name, err := names.ToUnicode(site)
	if err != nil {
		return true
	}
	for label := range strings.SplitSeq(name, ".") {
		var scripts []string
		for _, r := range label {
			if !unicode.IsLetter(r) || unicode.In(r, unicode.Common, unicode.Inherited) {
				continue
			}
			for script, table := range unicode.Scripts {
				if unicode.Is(table, r) {
					if !slices.Contains(scripts, script) {
						scripts = append(scripts, script)
					}
					break
				}
			}
		}
		if len(scripts) > 1 && !slices.ContainsFunc(together, func(allowed []string) bool {
			return !slices.ContainsFunc(scripts, func(s string) bool { return !slices.Contains(allowed, s) })
		}) {
			return true
		}
	}
	return false
}

// linkSet numbers links. While an email is read, a span's number points into
// found; numbering then gives the numbers that stay.
type linkSet struct {
	found []provider.Link
	known map[provider.Link]int
	bytes int
	out   []provider.Link
}

// add returns the link's number, or 0 if the email has too many.
func (s *linkSet) add(l provider.Link) int {
	if n, ok := s.known[l]; ok {
		return n
	}
	if len(s.found) >= maxLinks || s.bytes+len(l.URL) > maxLinkBytes {
		return 0
	}
	if s.known == nil {
		s.known = map[provider.Link]int{}
	}
	s.found = append(s.found, l)
	s.bytes += len(l.URL)
	s.known[l] = len(s.found)
	return len(s.found)
}

// set replaces a link that add reserved, once all its words are known.
func (s *linkSet) set(n int, l provider.Link) {
	if n > 0 {
		s.found[n-1] = l
	}
}

// reserve gives a number to a link whose words come next.
func (s *linkSet) reserve(url string) int {
	if len(s.found) >= maxLinks || s.bytes+len(url) > maxLinkBytes {
		return 0
	}
	s.found = append(s.found, provider.Link{})
	s.bytes += len(url)
	return len(s.found)
}

// numbering returns a function from the numbers given so far to those of s.out,
// which holds each link that is asked for once, in that order.
func (s *linkSet) numbering() func(int) int {
	given := map[int]int{}
	same := map[provider.Link]int{}
	return func(n int) int {
		if n == 0 {
			return 0
		}
		if m, ok := given[n]; ok {
			return m
		}
		l := s.found[n-1]
		m, ok := same[l]
		if !ok {
			s.out = append(s.out, l)
			m = len(s.out)
			same[l] = m
		}
		given[n] = m
		return m
	}
}
