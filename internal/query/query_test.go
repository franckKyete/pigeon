// SPDX-License-Identifier: GPL-3.0-only

package query

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
)

func day(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

func TestParse(t *testing.T) {
	for typed, want := range map[string]provider.Query{
		``:                                    {},
		`  canal   walk `:                     {Words: `canal walk`},
		`"canal walk" boat`:                   {Words: `"canal walk" boat`},
		`“canal walk”boat`:                    {Words: `"canal walk" boat`},
		`from:mara FROM:"Jonas Weber" to:me`:  {From: `mara "Jonas Weber"`, To: `me`},
		`subject:walk is:unread`:              {Subject: `walk`, UnreadOnly: true},
		`from: to: is: before:`:               {},
		`after:2026-03-01 before:2026/4/2`:    {After: day(2026, 3, 1), Before: day(2026, 4, 2)},
		`after:2026-01-01 after:2026-02-01`:   {After: day(2026, 2, 1)},
		`before:2026-03-01 before:2026-02-01`: {Before: day(2026, 2, 1)},
		`re: 12:30 https://shop.example`:      {Words: `re: 12:30 https://shop.example`},
		`"from:mara"`:                         {Words: `"from:mara"`},
		`filename:pdf has:attachment walk`:    {Words: `walk`, Extra: []string{`filename:pdf`, `has:attachment`}},
		`is:starred -boat walk OR swim`:       {Extra: []string{`is:starred`, `-boat`, `walk OR swim`}},
		`a from:mara OR from:jo OR b c`:       {Words: `a c`, Extra: []string{`from:mara OR from:jo OR b`}},
		`OR walk`:                             {Words: `walk`, Extra: []string{`OR`}},
		`"this OR that"`:                      {Words: `"this OR that"`},
		"a\x00b\tc":                           {Words: `a b c`},
	} {
		got, err := Parse(typed, time.UTC)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v %v, want %+v", typed, got, err, want)
		}
	}
	for typed, want := range map[string]error{
		`before:soon`:                 ErrDate,
		`after:2026-13-01`:            ErrDate,
		strings.Repeat("a", 1001):     ErrTooLong,
		strings.Repeat("a ", 33):      ErrTooLong,
		strings.Repeat(`"a" `, 33):    ErrTooLong,
		strings.Repeat("from:a ", 33): ErrTooLong,
	} {
		if _, err := Parse(typed, time.UTC); !errors.Is(err, want) {
			t.Errorf("%.20q: %v, want %v", typed, err, want)
		}
	}
}

func TestTerms(t *testing.T) {
	for field, want := range map[string][]Term{
		`a ca`:                {{"a", false}, {"ca", true}},
		`"canal walk" "cana`:  {{"canal walk", false}, {"cana", true}},
		`mara@mail.example`:   {{"mara@mail.example", true}},
		`mara@m`:              {{"mara@m", false}},
		`& - * "" "`:          nil,
		"e\u0301 e\u0301t":    {{"e\u0301", false}, {"e\u0301t", true}},
		`AND NOT NEAR( col^ `: {{"AND", true}, {"NOT", true}, {"NEAR(", true}, {"col^", true}},
	} {
		if got := Terms(field); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", field, got, want)
		}
	}
}
