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
            "accounts": []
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
    // The answer to "conversation.open_full_client": {result, reason}, {error}
    // or "hold".
    property var handOff: ({
            "result": "real"
        })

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
                "note": found?.note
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
                "unreadable": text?.unreadable === true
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

    function setOpen(open) {
        set("panel", [
            {
                "id": "panel",
                "open": open,
                "serial": ++serial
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
