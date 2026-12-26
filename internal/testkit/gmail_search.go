// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"regexp"
	"strings"
	"time"
)

var (
	askSearch = regexp.MustCompile(`^(\S+) UID SEARCH X-GM-RAW "(.*)"\r\n$`)
	// A group in braces, a filter with a quoted value, or anything up to a space.
	searchPart = regexp.MustCompile(`\{[^}]*\}|[^\s"]*"[^"]*"|\S+`)
)

func unquote(s string) string { return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s) }

// searchKeys writes Gmail's search as a standard one. ok is false for what the
// pretend Gmail doesn't know.
func searchKeys(query string) (keys string, ok bool) {
	var all []string
	either := false
	for _, part := range searchPart.FindAllString(query, -1) {
		if part == "OR" && len(all) > 0 {
			either = true
			continue
		}
		key, ok := searchKey(part)
		if !ok {
			return "", false
		}
		if either {
			all[len(all)-1], either = "OR "+all[len(all)-1]+" "+key, false
			continue
		}
		all = append(all, key)
	}
	return strings.Join(all, " "), len(all) > 0 && !either
}

func searchKey(part string) (string, bool) {
	if rest, ok := strings.CutPrefix(part, "-"); ok {
		key, ok := searchKey(rest)
		return "NOT " + key, ok
	}
	if inside, ok := strings.CutPrefix(part, "{"); ok {
		var key string
		for _, one := range searchPart.FindAllString(strings.TrimSuffix(inside, "}"), -1) {
			next, ok := searchKey(one)
			if !ok {
				return "", false
			}
			if key != "" {
				next = "OR " + key + " " + next
			}
			key = next
		}
		return key, key != ""
	}
	name, value, filter := strings.Cut(part, ":")
	if !filter || strings.HasPrefix(part, `"`) {
		name, value = "", part
	}
	value = `"` + strings.Trim(value, `"`) + `"`
	bare := strings.Trim(value, `"`)
	switch name {
	case "", "filename":
		return "TEXT " + value, true
	case "from", "to", "cc", "bcc", "subject":
		return strings.ToUpper(name) + " " + value, true
	case "after", "before":
		day, err := time.Parse("2006/01/02", bare)
		return map[string]string{"after": "SENTSINCE ", "before": "SENTBEFORE "}[name] + day.Format("2-Jan-2006"), err == nil
	case "is":
		key, ok := map[string]string{"unread": "UNSEEN", "starred": "FLAGGED"}[bare]
		return key, ok
	case "has":
		return `TEXT "Content-Disposition: attachment"`, bare == "attachment"
	}
	return "", false
}
