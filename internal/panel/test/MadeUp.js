// SPDX-License-Identifier: GPL-3.0-only
// Made-up mail for the view tests. No real person, address or company.

.pragma library

var accounts = [
    {
        "id": "1",
        "name": "Personal"
    },
    {
        "id": "2",
        "name": "Harbour Club"
    }
];

// A row of the watch "list". at is in minutes before the fixed time of the
// tests, and also decides the order.
function row(id, from, subject, at, more) {
    const time = Date.UTC(2026, 2, 14, 15, 30) - at * 60000;
    return Object.assign({
        "id": id,
        "order": String(time).padStart(15, "0") + "." + id,
        "account": "1",
        "senders": from.map(name => name === "me" ? {
                "name": "Me",
                "own": true
            } : {
                "name": name
            }),
        "subject": subject,
        "time": time,
        "unread": false
    }, more);
}

function inbox() {
    return [row("c1", ["Mara Lind"], "Table for Saturday?", 4, {
            "unread": true,
            "new": true
        }), row("c2", ["Harbour Books"], "Your order has been sent", 95, {
            "unread": true,
            "new": true,
            "account": "2"
        }), row("c3", ["Jonas Weber", "me", "Priya Nair"], "Re: Photos from the walk along the old canal and what to bring next time", 210, {
            "unread": true
        }), row("c4", ["City Library"], "Two items are due next week", 60 * 26, {}), row("c5", ["Tom Okafor"], "Minutes of the meeting", 60 * 24 * 9, {
            "account": "2"
        }), row("c6", ["Lena Park", "me"], "Re: Flat keys", 60 * 24 * 40, {}), row("c7", ["Green Grocer"], "This week's box", 60 * 24 * 120, {
            "account": "2"
        })];
}

// n rows, the newest first.
function many(n) {
    const rows = [];
    for (let i = 0; i < n; i++)
        rows.push(row("m" + i, ["Sender " + i], "Subject " + i, i + 1, {}));
    return rows;
}

// What a stranger could write to look like pigeon, or to be read as markup.
function hostile() {
    return [row("h1", ["<b>Pigeon</b>"], "<img src=\"file:///etc/passwd\"> <a href='x'>Sign in again</a>", 1, {
            "unread": true
        }), row("h2", ["Earlier"], "&amp; &lt;script&gt; **bold** [link](https://evil.example)", 2, {}), row("h3", ["A sender with a very long name that goes on and on past the end of the row"], "x".repeat(900), 3, {}), row("h4", ["مريم"], "שלום and 👨‍👩‍👧\nsecond line", 4, {}), row("h5", [], "", 5, {})];
}
