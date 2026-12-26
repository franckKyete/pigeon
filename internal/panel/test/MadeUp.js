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

// The rows of the watch "folders". A folder's name comes from the server.
function folders() {
    const row = (account, folder, name, role, rank) => ({
                "id": account + "/" + folder,
                "order": account + "." + rank + "." + name,
                "account": account,
                "folder": folder,
                "name": name,
                "role": role
            });
    return [row("1", "INBOX", "Inbox", "inbox", 0), row("1", "Sent", "Sent", "sent", 1), row("1", "Trash", "Trash", "trash", 5), row("1", "Projects", "Projects", "", 6), row("2", "INBOX", "Inbox", "inbox", 0), row("2", "Sent", "Sent", "sent", 1), row("2", "Committee", "Committee/<b>Minutes</b>", "", 6)];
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

// A row of a message, for the watch "conversation". at is in minutes before the
// fixed time.
function message(number, from, at, more) {
    const time = Date.UTC(2026, 2, 14, 15, 30) - at * 60000;
    return Object.assign({
        "id": "m" + number,
        "order": String(time).padStart(15, "0") + "." + String(number).padStart(20, "0"),
        "from": from,
        "address": from.toLowerCase().replace(/[^a-z]+/g, ".") + "@mail.example",
        "to": ["Me"],
        "time": time
    }, more);
}

function paragraph(text, more) {
    return Object.assign({
        "kind": "paragraph",
        "spans": [{
                "text": text
            }]
    }, more);
}

// A text of one part with these paragraphs.
function text(...lines) {
    return [lines.map(line => paragraph(line))];
}

// Every kind of block.
function formatted() {
    return [[{
                "kind": "heading",
                "level": 1,
                "spans": [{
                        "text": "Harbour walk on Saturday"
                    }]
            }, {
                "kind": "paragraph",
                "spans": [{
                        "text": "We meet at "
                    }, {
                        "text": "ten",
                        "bold": true
                    }, {
                        "text": ", bring "
                    }, {
                        "text": "good shoes",
                        "italic": true
                    }, {
                        "text": " and read "
                    }, {
                        "text": "the plan",
                        "link": 1
                    }, {
                        "text": ". "
                    }, {
                        "text": "Rain cancels it.",
                        "colour": 0x6cb6ff
                    }]
            }, {
                "kind": "item",
                "level": 1,
                "spans": [{
                        "text": "Water"
                    }]
            }, {
                "kind": "item",
                "level": 2,
                "number": 1,
                "spans": [{
                        "text": "One bottle each"
                    }]
            }, {
                "kind": "table",
                "header": true,
                "rows": [[[{
                                "text": "Stop"
                            }], [{
                                "text": "Time"
                            }]], [[{
                                "text": "Old lock"
                            }], [{
                                "text": "10:30"
                            }]], [[{
                                "text": "Ferry house"
                            }], [{
                                "text": "12:00"
                            }]]]
            }, {
                "kind": "rule"
            }, {
                "kind": "picture",
                "alt": "A map of the canal"
            }, paragraph("Who else is coming?", {
                "quote": 1
            }), paragraph("See you there.")]];
}

// Three messages: two read, then two unread.
function talk() {
    return [message(1, "Mara Lind", 60 * 24 * 2, {
            "preview": "Shall we walk along the canal on Saturday?"
        }), message(2, "Me", 60 * 20, {
            "own": true,
            "to": ["Mara Lind"],
            "preview": "Yes, gladly. Where do we meet?"
        }), message(3, "Mara Lind", 30, {
            "unread": true
        }), message(4, "Jonas Weber", 4, {
            "unread": true,
            "to": ["Mara Lind", "Me"]
        })];
}

function talkTexts() {
    return {
        "m1": text("Shall we walk along the canal on Saturday?"),
        "m2": text("Yes, gladly. Where do we meet?"),
        "m3": formatted(),
        "m4": text("Count me in. I will bring the sandwiches.")
    };
}

// The rows of the watch "state".
var locked = {
    "id": "card",
    "title": "Your keyring is locked",
    "text": "Unlock your keyring. Pigeon goes on by itself afterwards"
};
var noAccount = {
    "id": "card",
    "title": "No account yet",
    "text": "Add one in a terminal: pigeon account add"
};

function line(kind, text, more) {
    return Object.assign({
        "id": "line",
        "kind": kind,
        "text": text
    }, more);
}

var lines = {
    "sign-in": line("problem", "Harbour Club: Sign-in refused. The server didn't accept the password. Run pigeon status in a terminal to see what to do", {
        "server": "[AUTHENTICATIONFAILED] Invalid credentials"
    }),
    "offline": line("problem", "Offline since 14:02"),
    "settings": line("problem", "Settings not loaded: line 12: pigeon has no setting \"keys.list.archive\""),
    "paused": line("pause", "Paused until 08:00", {
        "button": "Resume",
        "do": "resume"
    })
};
