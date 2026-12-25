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
            "accounts": []
        })
    // A watch that answers with an error, and its words.
    property var problems: ({})
    property int serial: 0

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
        const rows = data[name];
        const cut = request.limit !== undefined && rows.length > request.limit;
        say({
            "watch": request.id,
            "all": cut ? rows.slice(0, request.limit) : rows,
            "more": cut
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
