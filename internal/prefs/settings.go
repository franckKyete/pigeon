// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// setting is everything pigeon knows about one name in the file. The example,
// the defaults and all checks follow from the table.
type setting struct {
	name    string // section and name, such as "storage.max_age"
	initial string // the default, as it is written in the file
	about   string // the comment in the example, if any
	// read checks a value from the file and keeps it. If it is wrong, read says
	// what follows the name, such as "must be between 7d and 3650d".
	read func(p *Prefs, value any) (wrong string)
}

// settings is the table, in the order of the example. The settings of a section
// stand together. A setting is added here by the ticket that uses it, so that
// none is accepted without having an effect.
var settings = append([]setting{
	{
		name:    "storage.max_age",
		initial: `"90d"`,
		about:   "How long mail stays stored on this computer, from 7d to 3650d. What is in the\ninbox stays longer. Nothing is deleted on the server.",
		read:    days(7, 3650, func(p *Prefs) *time.Duration { return &p.MaxAge }),
	},
	{
		name:    "storage.max_size",
		initial: `"500MB"`,
		about:   "How much text of emails stays stored in all, from 50MB to 100GB. The oldest\ngoes first. Headers stay, and a text that is gone is fetched when you open it.",
		read:    size(50, 100_000, func(p *Prefs) *int64 { return &p.MaxSize }),
	},
}, quietHours()...)

func quietHours() []setting {
	var week []setting
	for i := range 7 {
		day := (time.Monday + time.Weekday(i)) % 7
		s := setting{
			name:    "quiet_hours." + strings.ToLower(day.String()),
			initial: `""`,
			read:    span(func(p *Prefs) *Span { return &p.QuietHours[day] }),
		}
		if i == 0 {
			s.about = "When pigeon shows no popups, for example \"22:00-07:00\". A time past midnight\nbelongs to the day it starts on. Empty means never."
		}
		week = append(week, s)
	}
	return week
}

// days reads a number of days, such as "90d".
func days(least, most int, field func(*Prefs) *time.Duration) func(*Prefs, any) string {
	return func(p *Prefs, value any) string {
		text, _ := value.(string)
		number, ok := strings.CutSuffix(text, "d")
		if !ok || number == "" || strings.Trim(number, "0123456789") != "" {
			return `must be a number of days, such as "90d"`
		}
		n, err := strconv.Atoi(number)
		if err != nil || n < least || n > most {
			return fmt.Sprintf("must be between %dd and %dd", least, most)
		}
		*field(p) = time.Duration(n) * 24 * time.Hour
		return ""
	}
}

// size reads a number of megabytes or gigabytes, such as "500MB". least and most
// are megabytes.
func size(least, most int64, field func(*Prefs) *int64) func(*Prefs, any) string {
	return func(p *Prefs, value any) string {
		text, _ := value.(string)
		number, unit := strings.CutSuffix(text, "MB")
		times := int64(1)
		if !unit {
			number, unit = strings.CutSuffix(text, "GB")
			times = 1000
		}
		if !unit || number == "" || strings.Trim(number, "0123456789") != "" {
			return `must be a size, such as "500MB" or "2GB"`
		}
		n, err := strconv.ParseInt(number, 10, 64)
		if err != nil || n > most || n*times < least || n*times > most {
			return fmt.Sprintf("must be between %dMB and %dGB", least, most/1000)
		}
		*field(p) = n * times * 1_000_000
		return ""
	}
}

// span reads a time of the day, such as "22:00-07:00".
func span(field func(*Prefs) *Span) func(*Prefs, any) string {
	return func(p *Prefs, value any) string {
		text, ok := value.(string)
		if ok && text == "" {
			*field(p) = Span{}
			return ""
		}
		start, end, _ := strings.Cut(text, "-")
		from, fromOK := clock(start)
		to, toOK := clock(end)
		switch {
		case end == "24:00":
			to = 24 * 60
		case !toOK:
			fromOK = false
		}
		if !fromOK {
			return `must be a start and an end, such as "22:00-07:00"`
		}
		if from == to {
			return `starts and ends at the same time. A whole day is "00:00-24:00"`
		}
		*field(p) = Span{from, to}
		return ""
	}
}

// clock reads a time such as "07:30" as minutes after midnight.
func clock(text string) (int, bool) {
	t, err := time.Parse("15:04", text)
	return t.Hour()*60 + t.Minute(), err == nil && len(text) == len("15:04")
}
