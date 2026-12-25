// SPDX-License-Identifier: GPL-3.0-only
// Something that pigeond keeps telling about: first all of it, then what
// changed.

import QtQuick

QtObject {
    id: watch

    required property var session
    required property string name
    property var fields: ({})
    property var rows: []
    property bool loaded: false
    property bool more: false
    property string problem
    property int number: 0
    property var byId: new Map()

    signal updated

    // Asking again with the same number replaces the watch.
    function start() {
        number = number || session.number();
        session.byNumber[number] = watch;
        session.send(Object.assign({
            "id": number,
            "watch": name
        }, fields));
    }

    function take(message) {
        if (message.all !== undefined) {
            byId = new Map(message.all.map(row => [row.id, row]));
        } else {
            for (const row of message.set ?? [])
                byId.set(row.id, row);
            for (const id of message.remove ?? [])
                byId.delete(id);
        }
        loaded = true;
        more = message.more === true;
        problem = "";
        rows = Array.from(byId.values());
        updated();
    }

    function failed(error) {
        loaded = false;
        more = false;
        problem = error.text;
        byId = new Map();
        rows = [];
        again.restart();
    }

    onFieldsChanged: if (number)
        start()
    Component.onCompleted: session.add(watch)

    // Such as while the keyring is locked.
    property Timer again: Timer {
        interval: 2000
        onTriggered: watch.start()
    }
}
