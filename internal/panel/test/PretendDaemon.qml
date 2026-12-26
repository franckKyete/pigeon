// SPDX-License-Identifier: GPL-3.0-only
// A pretend pigeond: it speaks the format with the panel's Session, from data
// that a test sets.

import QtQuick

QtObject {
    id: daemon

    required property var app
    property bool connected: false
    // What the panel asked for, without the watches.
    property var requests: []
    // The newest request for each watch.
    property var watching: ({})
    property var data: ({
            "panel": [],
            "list": [],
            "folders": [],
            "accounts": [],
            "state": []
        })
    // A watch that answers with an error, and its words.
    property var problems: ({})
    property int serial: 0
    // The conversations by their ID, each {head, messages}.
    property var conversations: ({})
    // The texts by the ID of their message: a list of parts, {error} or "hold"
    // for an answer that never comes.
    property var texts: ({})
    property int quoted: 0
    property var held: []
    // What a search finds, by the query: {rows, note}, or "hold" for an answer
    // that never comes.
    property var searches: ({})
    // The links by their number: {address, question, error}. An address alone is
    // a link that opens.
    property var links: ({})
    // The warnings of every text, and how many of its pictures are on the web.
    property var warnings: []
    property int web: 0
    // The answers to "message.show_pictures" by where the pictures are from: a
    // list of them. The web is asked about first.
    property var pictures: ({})
    // The answer to "conversation.open_full_client": {result, reason}, {error}
    // or "hold".
    property var handOff: ({
            "result": "real"
        })

    // The answers to "message.open_file" and "message.save_file" by the file's
    // number: {ok}, {error} or "hold". Without one the file is there at once.
    property var files: ({})

    property Connections lines: Connections {
        target: daemon.app.session

        function onOut(line) {
            daemon.hear(JSON.parse(line));
        }
    }

    function connect() {
        connected = true;
        app.session.connected();
    }

    function drop() {
        connected = false;
        watching = {};
        app.session.disconnected();
    }

    function say(message) {
        app.session.receive(JSON.stringify(message));
    }

    function hear(message) {
        if (!connected)
            return;
        if (message.hello !== undefined) {
            say({
                "hello": 0,
                "version": "test",
                "access": "panel"
            });
        } else if (message.watch !== undefined) {
            watching[message.watch] = message;
            tell(message.watch);
        } else {
            requests.push(message);
            if (message.do === "message.text")
                return answerText(message);
            if (message.do === "conversation.open_full_client")
                return answerHandOff(message);
            if (message.do === "link.address" || message.do === "link.open")
                return answerLink(message);
            if (message.do === "message.open_file" || message.do === "message.save_file")
                return answerFile(message);
            if (message.do === "message.show_pictures")
                return answerPictures(message);
            say({
                "id": message.id,
                "ok": {}
            });
            if (message.do === "panel.closed")
                setOpen(false);
        }
    }

    // All rows of a watch, if the panel has asked for it.
    function tell(name) {
        const request = watching[name];
        if (!request)
            return;
        if (name === "conversation" && !problems[name])
            return tellConversation(request);
        if (name === "search" && !problems[name])
            return tellSearch(request);
        if (problems[name]) {
            say({
                "id": request.id,
                "error": {
                    "kind": "locked",
                    "text": problems[name]
                }
            });
            return;
        }
        // A folder other than the inbox has rows of its own.
        const all = name === "list" && request.folder !== "inbox" ? data["list " + request.folder] ?? [] : data[name];
        const rows = all.slice(request.skip ?? 0);
        const cut = request.limit !== undefined && rows.length > request.limit;
        say({
            "watch": request.id,
            "all": cut ? rows.slice(0, request.limit) : rows,
            "more": cut
        });
    }

    function tellConversation(request) {
        const asked = request.conversation;
        const one = conversations[asked];
        if (asked && !one) {
            say({
                "id": request.id,
                "error": {
                    "kind": "not_found",
                    "text": "This conversation is gone"
                }
            });
            return;
        }
        say({
            "watch": request.id,
            "all": !asked ? [] : [Object.assign({
                    "id": "conversation",
                    "asked": asked,
                    "conversation": asked,
                    "account": "1",
                    "subject": "A subject",
                    "online": true
                }, one.head)].concat(one.messages),
            "more": one?.more === true
        });
    }

    function tellSearch(request) {
        const found = searches[request.query];
        if (found === "hold")
            return;
        const rows = found?.rows ?? [];
        const head = request.query ? [
            {
                "id": "search",
                "asked": request.query,
                "note": found?.note,
                "partial": found?.partial,
                "working": found?.working,
                "retry": found?.retry
            }
        ] : [];
        say({
            "watch": request.id,
            "all": head.concat(rows.slice(0, request.limit)),
            "more": rows.length > request.limit
        });
    }

    // Changes what one query finds, and tells the panel if it searches for it.
    function setSearch(query, found) {
        searches[query] = found;
        if (watching.search?.query === query)
            tell("search");
    }

    // Changes one conversation, and tells the panel if it is the one it reads.
    function setConversation(id, one) {
        conversations[id] = one;
        if (watching.conversation?.conversation === id)
            tell("conversation");
    }

    function answerText(message) {
        const text = texts[message.message];
        if (text === "hold") {
            held.push(message);
            return;
        }
        if (text?.error) {
            say({
                "id": message.id,
                "error": text.error
            });
            return;
        }
        say({
            "id": message.id,
            "ok": {
                "part": message.part,
                "parts": text?.length ?? 0,
                "blocks": text?.[message.part] ?? [],
                "quoted": quoted,
                "warnings": warnings,
                "web": web,
                "unreadable": text?.unreadable === true
            }
        });
    }

    function confirm(message, text, yes) {
        say({
            "id": message.id,
            "confirm": {
                "key": "key-" + message.id,
                "text": text,
                "yes": yes
            }
        });
    }

    function answerLink(message) {
        const link = links[message.link] ?? {};
        const address = link.address ?? "https://link" + message.link + ".example/";
        if (message.do === "link.address")
            say({
                "id": message.id,
                "ok": {
                    "address": address,
                    "site": link.site
                }
            });
        else if (link.error)
            say({
                "id": message.id,
                "error": link.error
            });
        else if (link.question && !message.confirm)
            confirm(message, link.question + "\n\n" + address, "Open anyway");
        else
            say({
                "id": message.id,
                "ok": {}
            });
    }

    function answerFile(message) {
        const answer = files[message.file] ?? {};
        if (answer === "hold") {
            held.push(message);
            return;
        }
        say(answer.error ? {
            "id": message.id,
            "error": answer.error
        } : {
            "id": message.id,
            "ok": answer.ok ?? (message.do === "message.save_file" ? {
                    "name": "report (2).pdf"
                } : {})
        });
    }

    function answerPictures(message) {
        if (message.from === "web" && !message.confirm)
            return confirm(message, "The sender learns that you opened this email.", "Show pictures");
        const all = pictures[message.from] ?? [];
        say({
            "id": message.id,
            "ok": {
                "pictures": message.picture ? all.filter(p => p.picture === message.picture).map(p => Object.assign({}, p, p.asked)) : all
            }
        });
    }

    function answerHandOff(message) {
        if (handOff === "hold") {
            held.push(message);
            return;
        }
        say(handOff.error ? {
            "id": message.id,
            "error": handOff.error
        } : {
            "id": message.id,
            "ok": handOff
        });
    }

    function set(name, rows) {
        data[name] = rows;
        tell(name);
    }

    // Only what changed, as pigeond sends it.
    function change(name, changed, removed) {
        const rows = data[name].filter(r => !removed.includes(r.id) && !changed.some(c => c.id === r.id));
        data[name] = rows.concat(changed);
        say({
            "watch": watching[name].id,
            "set": changed,
            "remove": removed
        });
    }

    function setOpen(open, at) {
        set("panel", [
            {
                "id": "panel",
                "open": open,
                "serial": ++serial,
                "at": at
            }
        ]);
    }

    // The panel is asked to open, and its window shows it.
    function open() {
        setOpen(true);
        app.forceActiveFocus();
        app.onScreen();
    }

    Component.onCompleted: connect()
}
