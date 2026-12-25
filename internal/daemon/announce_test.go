// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/cache"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestEmailText(t *testing.T) {
	anna, subject := testkit.Marker("anna"), testkit.Marker("subject")
	letter := func(account int64, name, subject string) cache.Letter {
		return cache.Letter{Ref: cache.Ref{Account: account}, Name: name, Address: anna + "@else.example", Subject: subject}
	}
	two := map[int64]string{1: "Personal", 2: "Work"}
	one := letter(1, anna, subject)
	for name, c := range map[string]struct {
		letters     []cache.Letter
		names       map[int64]string
		title, text string
	}{
		"one":              {[]cache.Letter{one}, nil, anna, subject},
		"one of two":       {[]cache.Letter{letter(2, anna, subject)}, two, anna, subject + "\nWork"},
		"nothing in it":    {[]cache.Letter{letter(1, "", "")}, nil, anna + "@else.example", "(no subject)"},
		"no sender either": {[]cache.Letter{{}}, nil, "Unknown sender", "(no subject)"},
		"two":              {[]cache.Letter{one, one}, two, "2 new emails", anna + ": " + subject + "\n" + anna + ": " + subject},
		"five":             {[]cache.Letter{letter(1, "a", "1"), letter(2, "b", "2"), letter(1, "c", "3"), one, one}, two, "5 new emails", "a: 1\nb: 2\nc: 3\nand 2 more"},
		"long":             {[]cache.Letter{letter(1, strings.Repeat("ä", 101), strings.Repeat("ö", 100))}, nil, strings.Repeat("ä", 100) + "…", strings.Repeat("ö", 100)},
	} {
		if title, text := emailText(c.letters, c.names, time.Time{}); title != c.title || text != c.text {
			t.Errorf("%s: got %q, %q", name, title, text)
		}
	}
}
