// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"fmt"
	"net/url"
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
		to, _, _ := strings.Cut(rest, "?")
		if decoded, err := url.PathUnescape(to); err == nil {
			to = decoded
		}
		if at := strings.LastIndexByte(to, '@'); at >= 0 {
			site, _, _ := strings.Cut(to[at+1:], ",")
			var ok bool
			if l.Site, ok = siteName(site); !ok {
				return link{}, false
			}
		}
		l.mail = true
		l.URL = visible(s)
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
		if l.Site, ok = siteName(withoutPort(authority)); !ok {
			return link{}, false
		}
		l.URL = visible(scheme + "://" + path + rest[query:])
	default:
		return link{}, false
	}
	return l, true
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

// judge says why a link is suspicious, given the words that lead there.
func (l *link) judge(words string) {
	named := ""
	for _, host := range namedSites(words) {
		if registrable(host) != registrable(l.Site) {
			named = host
			break
		}
	}
	switch {
	case l.userName:
		l.Suspicious = provider.HasUserName
	case !l.mail && isNumber(l.Site):
		l.Suspicious = provider.BareNumber
	case named != "":
		l.Suspicious, l.Named = provider.LooksElsewhere, named
	case mixesAlphabets(l.Site):
		l.Suspicious = provider.MixedAlphabets
	}
}

// Endings that are countries too, but mostly name files.
var fileEndings = []string{"md", "mov", "pl", "py", "rs", "sh", "so", "zip"}

// namedSites finds what looks like web addresses in the words of a link, and
// returns their sites.
func namedSites(words string) []string {
	var out []string
	// Invisible marks must not keep an address from being recognised.
	words = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, words)
	for _, word := range strings.FieldsFunc(words, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("()<>\"'«»‹›“”‘’,;|", r)
	}) {
		word = strings.TrimRight(word, ".:!?]}")
		word = strings.TrimLeft(word, "[{")
		lower := strings.ToLower(word)
		written := false // it says that it is an address
		if rest, ok := strings.CutPrefix(lower, "https://"); ok {
			lower, written = rest, true
		} else if rest, ok := strings.CutPrefix(lower, "http://"); ok {
			lower, written = rest, true
		}
		host, path := lower, ""
		if i := strings.IndexAny(lower, "/?#\\"); i >= 0 {
			host, path = lower[:i], lower[i:]
		}
		if at := strings.LastIndexByte(host, '@'); at >= 0 {
			if !written {
				continue // an email address, not a web address
			}
			host = host[at+1:]
		}
		host = withoutPort(host)
		written = written || strings.HasPrefix(host, "www.") || len(path) > 1
		site, ok := siteName(host)
		if !ok || !strings.Contains(site, ".") {
			continue
		}
		if !written {
			suffix, icann := publicsuffix.PublicSuffix(site)
			// ".example" is nobody's, but it reads like an address.
			if !icann && !strings.HasSuffix(site, ".example") {
				_, icann = publicsuffix.PublicSuffix(site[strings.LastIndexByte(site, '.')+1:])
			}
			if !icann || suffix == site || slices.Contains(fileEndings, suffix) || !isHostName(host) {
				continue
			}
		}
		out = append(out, site)
		if len(out) == 20 {
			break
		}
	}
	return out
}

func isHostName(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '-' && r != '.' && r != '。' && r != '．'
	}) && !strings.Contains(s, "..")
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
