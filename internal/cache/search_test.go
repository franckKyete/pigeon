// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/query"
)

// search returns the subjects of what is found for a query as typed.
func search(t *testing.T, c *Cache, typed string) []string {
	t.Helper()
	q, err := query.Parse(typed, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := c.Search(t.Context(), q, nil, 100)
	if err != nil {
		t.Fatalf("%q: %v", typed, err)
	}
	return subjects(list)
}

func finds(t *testing.T, c *Cache, typed string, want ...string) {
	t.Helper()
	if got := search(t, c, typed); !slices.Equal(got, want) {
		t.Errorf("%q finds %q, want %q", typed, got, want)
	}
}

func body(text string) func(*provider.Message) {
	return func(m *provider.Message) { m.Body = &provider.Body{Text: text, Converter: 1} }
}

func subject(s string) func(*provider.Message) {
	return func(m *provider.Message) { m.Subject = s }
}

// day is a message of this many days after the first made-up one.
const day = 24 * 60

func mail(t *testing.T) *Cache {
	t.Helper()
	c := open(t)
	apply(t, c, provider.Batch{Folders: folders(), Messages: []provider.Message{
		message("walk", "a", day, subject("Canal walk"), body("We meet at the café. Bring boots."), func(m *provider.Message) {
			m.From = provider.Person{Name: "Mara Lind", Address: "mara@harbour.example"}
			m.To = []provider.Person{{Name: "Jonas Weber", Address: "jonas@weber.example"}}
			m.Cc = []provider.Person{{Address: "priya@nair.example"}}
			m.Read = true
		}),
		message("order", "b", 2*day, subject("Your order"), body("The boots have left.")),
		message("reply", "a", 3*day, subject("Re: Canal walk"), body("The cafe opens at ten."), func(m *provider.Message) { m.Read = true }),
	}})
	return c
}

func TestSearch(t *testing.T) {
	c := mail(t)
	for typed, want := range map[string][]string{
		"boots": {"Your order", "Re: Canal walk"}, // the newest match first
		// With and without accents, both ways.
		"café": {"Re: Canal walk"}, "CAFE": {"Re: Canal walk"}, "cafe\u0301": {"Re: Canal walk"},
		// Beginnings of words from two letters on, but not from one.
		"bo": {"Your order", "Re: Canal walk"}, "o": nil, "oots": nil, "ca wa": {"Re: Canal walk"},
		// Subject, sender, recipients and text.
		"order": {"Your order"}, "mara": {"Re: Canal walk"}, "harbour.example": {"Re: Canal walk"},
		"jonas": {"Re: Canal walk"}, "priya@nair.example": {"Re: Canal walk"}, "left": {"Your order"},
		"from:mara": {"Re: Canal walk"}, "from:jonas": nil, `from:"mara lind"`: {"Re: Canal walk"},
		"to:jonas": {"Re: Canal walk"}, "to:priya": {"Re: Canal walk"}, "to:mara": nil,
		"subject:canal": {"Re: Canal walk"}, "subject:boots": nil,
		"from:ann boots": {"Your order"},
		`"bring boots"`:  {"Re: Canal walk"}, `"boots bring"`: nil, `"brin"`: nil,
		"is:unread": {"Your order"}, "is:unread boots": {"Your order"}, "is:unread café": nil,
		"after:1970-01-03": {"Re: Canal walk", "Your order"}, "before:1970-01-03": {"Re: Canal walk"},
		"boots before:1970-01-03": {"Re: Canal walk"}, "after:1970-01-04 boots": nil,
		"after:1970-01-03 before:1970-01-04": {"Your order"},
		// Nothing to look for, or only a server could.
		"": nil, "&": nil, "from:@": nil, "from:@ boots": nil, "filename:pdf": nil, "boots has:attachment": nil, "boots -order": nil,
		"boots & left": {"Your order"},
		// Operators of the index are only words.
		"boots OR": nil, "boots AND order": nil, `NEAR(boots left)`: nil, "sender:mara": nil, `boots"`: {"Your order", "Re: Canal walk"},
		"(boots) ^ * + :": {"Your order", "Re: Canal walk"},
	} {
		if got := search(t, c, typed); !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", typed, got, want)
		}
	}
}

func TestSearchGivesEachConversationOnce(t *testing.T) {
	c := mail(t)
	q, _ := query.Parse("canal", time.UTC)
	list, more, err := c.Search(t.Context(), q, nil, 1)
	if err != nil || more || len(list) != 1 {
		t.Fatalf("%+v %v %v", list, more, err)
	}
	// The time is that of the newest message that fits.
	if v := list[0]; v.Account != acct || v.Newest != 3*day*60_000 || v.Unread || len(v.Senders) != 2 {
		t.Errorf("%+v", v)
	}
	q, _ = query.Parse("boots", time.UTC)
	if list, more, _ = c.Search(t.Context(), q, nil, 1); !more || len(list) != 1 {
		t.Errorf("one of two: %+v %v", list, more)
	}
}

func TestSearchLeavesOutTrashSpamAndDrafts(t *testing.T) {
	c := open(t)
	all := append(folders(), provider.Folder{ID: "Bin", Name: "Bin", Role: provider.Trash}, provider.Folder{ID: "Junk", Name: "Junk", Role: provider.Spam})
	apply(t, c, provider.Batch{Folders: all, Messages: []provider.Message{
		message("kept", "a", 1),
		message("binned", "b", 2, in("Bin")),
		message("junk", "c", 3, in("Junk")),
		message("draft", "d", 4, func(m *provider.Message) { m.Draft = true }),
		message("both", "e", 5, func(m *provider.Message) {
			m.Places = []provider.Place{{Folder: "Bin", Ref: "1"}, {Folder: "INBOX", Ref: "2"}}
		}),
	}})
	finds(t, c, "about", "about both", "about kept")
	finds(t, c, "is:unread", "about both", "about kept")
}

// The index follows every way in which mail and texts come and go.
func TestSearchIndexFollows(t *testing.T) {
	c := mail(t)
	limits := Limits{Size: 1 << 20}
	edit := message("order", "b", 2*day, subject("Your parcel"))
	apply(t, c, provider.Batch{Messages: []provider.Message{edit}})
	finds(t, c, "order")
	finds(t, c, "parcel", "Your parcel")
	finds(t, c, "left") // an edited message loses its text
	put(t, c, "order", "The hat has left.", false, limits)
	finds(t, c, "hat", "Your parcel")
	put(t, c, "order", "The coat has left.", false, limits)
	finds(t, c, "hat")
	finds(t, c, "coat", "Your parcel")

	// The limits: the text goes, the headers stay.
	if err := c.Prune(t.Context(), Limits{Size: 1 << 20, Since: time.UnixMilli(3 * day * 60_000)}); err != nil {
		t.Fatal(err)
	}
	finds(t, c, "coat")
	finds(t, c, "boots")
	finds(t, c, "parcel", "Your parcel")
	finds(t, c, "cafe", "Re: Canal walk")
	if err := c.Prune(t.Context(), Limits{Size: 1}); err != nil {
		t.Fatal(err)
	}
	finds(t, c, "cafe")
	finds(t, c, "harbour", "Re: Canal walk")

	// A message with another date gets another number.
	apply(t, c, provider.Batch{Messages: []provider.Message{message("order", "b", 9*day, subject("Your parcel"))}})
	finds(t, c, "before:1970-01-05 parcel")
	finds(t, c, "parcel", "Your parcel")
	apply(t, c, provider.Batch{Removed: []provider.MessageID{"order"}})
	finds(t, c, "parcel")
	if err := c.Forget(t.Context(), acct); err != nil {
		t.Fatal(err)
	}
	finds(t, c, "canal")
	var rows int
	if err := c.db.QueryRow(`SELECT count(*) FROM search WHERE search MATCH 'canal OR parcel OR boots'`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d rows are left in the index: %v", rows, err)
	}
}

// A search reads while mail is stored, and mail is stored while a search reads.
func TestSearchAndSavingDontWait(t *testing.T) {
	c := mail(t)
	soon, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	q, _ := query.Parse("boots", time.UTC)

	writing, err := c.db.BeginTx(soon, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writing.Exec(`UPDATE messages SET subject = 'half written'`); err != nil {
		t.Fatal(err)
	}
	list, _, err := c.Search(soon, q, nil, 10)
	if err != nil || !slices.Equal(subjects(list), []string{"Your order", "Re: Canal walk"}) {
		t.Errorf("while mail is stored: %v %v", subjects(list), err)
	}
	if err := writing.Rollback(); err != nil {
		t.Fatal(err)
	}

	statement, args, _ := searchStatement(q)
	reading, err := c.db.BeginTx(soon, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer reading.Rollback()
	rows, err := reading.QueryContext(soon, statement, args...)
	if err != nil || !rows.Next() {
		t.Fatal("no row", err)
	}
	defer rows.Close()
	if _, err := c.Apply(soon, acct, me, provider.Batch{Messages: []provider.Message{message("new", "n", 4*day, body("new boots"))}}); err != nil {
		t.Error("while a search reads:", err)
	}
}

func TestSearchCanBeGivenUp(t *testing.T) {
	c := mail(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	q, _ := query.Parse("boots", time.UTC)
	if _, _, err := c.Search(ctx, q, nil, 10); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// Whatever is typed gives results or a message of the query package, never an
// error of the database.
func FuzzSearch(f *testing.F) {
	for _, s := range []string{`"`, `""`, `a"b`, `from:"`, `from:*`, `NEAR/2`, `a AND (b OR c)`, `{sender}: x`, `-`, `^a`, `a*`, `col : x`,
		"e\u0301", "\x00", "\xff", `before:99999-1-1`, `after:0000-01-01`, `before:1900-01-01`, "日本語", "👍", "a.b@c", "'; DROP TABLE messages;--",
		strings.Repeat(`a.`, 400)} {
		f.Add(s)
	}
	c := open(f)
	f.Fuzz(func(t *testing.T, typed string) {
		q, err := query.Parse(typed, time.UTC)
		if err != nil {
			if !errors.Is(err, query.ErrDate) && !errors.Is(err, query.ErrTooLong) {
				t.Fatal(err)
			}
			return
		}
		if _, _, err := c.Search(context.Background(), q, nil, 10); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
	})
}

// Removing goes a few at a time, and still takes everything.
func TestRemovingMoreThanAtOnce(t *testing.T) {
	c := open(t)
	var all []provider.Message
	for i := range 2*removedAtOnce + 50 {
		id := strconv.Itoa(i)
		all = append(all, message(id, id, i+1, body("the boots")))
	}
	apply(t, c, provider.Batch{Folders: folders(), Messages: all})
	count := func(table string) (n int) {
		t.Helper()
		if err := c.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// By age: all but the newest ten.
	since := Limits{Size: 1 << 30, Since: time.UnixMilli(int64(len(all)-9) * 60_000)}
	if err := c.Prune(t.Context(), since); err != nil {
		t.Fatal(err)
	}
	if n := count(`texts`); n != 10 {
		t.Errorf("%d texts are left of the age limit", n)
	}
	// By size: all.
	apply(t, c, provider.Batch{Messages: all})
	if err := c.Prune(t.Context(), Limits{Size: 1}); err != nil {
		t.Fatal(err)
	}
	if n := count(`texts`); n != 0 {
		t.Errorf("%d texts are left of the size limit", n)
	}
	if got := search(t, c, "boots"); len(got) != 0 {
		t.Errorf("%d are still found by their text", len(got))
	}
	if err := c.Forget(t.Context(), acct); err != nil {
		t.Fatal(err)
	}
	if n := count(`messages`) + count(`conversations`); n != 0 {
		t.Errorf("%d rows are left of the account", n)
	}
}

// What only the servers have found stands among what was found here, by date.
func TestSearchMergesWhatServersFound(t *testing.T) {
	c := mail(t)
	// Neither has the word on this computer.
	apply(t, c, provider.Batch{Messages: []provider.Message{
		message("oldest", "c", day/2), message("between", "d", day+day/2), message("newest", "e", 4*day),
	}})
	var servers []Ref
	for _, id := range []provider.MessageID{"between", "oldest", "newest"} {
		servers = append(servers, Ref{Account: acct, Message: id})
	}
	q, err := query.Parse("boots", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{"about newest", "Your order", "about between", "Re: Canal walk", "about oldest"}
	for _, limit := range []int{10, 3} {
		list, more, err := c.Search(t.Context(), q, servers, limit)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := subjects(list), all[:min(limit, len(all))]; !slices.Equal(got, want) || more != (limit < len(all)) {
			t.Errorf("with %d rows it finds %q, more %v", limit, got, more)
		}
	}
}

// Few messages are unread, so they are read from their index, and not looked for
// among all the others.
func TestUnreadAloneUsesItsIndex(t *testing.T) {
	c := open(t)
	statement, args, ok := searchStatement(provider.Query{UnreadOnly: true})
	if !ok {
		t.Fatal("nothing to search")
	}
	plan, err := collect(t.Context(), c.db, func(rows *sql.Rows) (step string, err error) {
		var id, parent, unused int
		return step, rows.Scan(&id, &parent, &unused, &step)
	}, `EXPLAIN QUERY PLAN `+statement, args...)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(plan, func(step string) bool { return strings.Contains(step, "unread_messages") }) {
		t.Errorf("plan: %q", plan)
	}
}
