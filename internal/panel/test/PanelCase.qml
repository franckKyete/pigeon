// SPDX-License-Identifier: GPL-3.0-only
// The base of the view tests: each test gets a new panel and pretend pigeond.

import QtQuick
import QtTest
import "MadeUp.js" as MadeUp

TestCase {
    id: base

    property var harness
    readonly property var app: harness?.app
    readonly property var daemon: harness?.daemon
    readonly property var inbox: harness?.app.card.inbox

    property Component make: Component {
        Harness {}
    }

    when: windowShown

    function init() {
        harness = createTemporaryObject(make, base.parent);
        verify(harness);
    }

    // Two accounts with a little mail, and the panel open.
    function openWithMail() {
        daemon.set("accounts", MadeUp.accounts);
        daemon.set("list", MadeUp.inbox());
        daemon.open();
    }

    // The keys of the rows as they are drawn, from the top.
    function drawn() {
        const keys = [];
        for (let i = 0; i < inbox.view.model.count; i++)
            keys.push(inbox.view.model.get(i).key);
        return keys;
    }

    // Every item under one, also those inside the list.
    function all(item) {
        let found = [item];
        for (let i = 0; i < item.children.length; i++)
            found = found.concat(all(item.children[i]));
        return found;
    }

    // The texts that are on screen.
    function texts() {
        return all(harness.app).filter(i => i.textFormat !== undefined && i.visible && i.text !== "").map(i => i.text);
    }

    // The requests of one kind.
    function asked(request) {
        return daemon.requests.filter(r => r.do === request);
    }
}
