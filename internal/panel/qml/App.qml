// SPDX-License-Identifier: GPL-3.0-only
// The panel without its window: the card, what it asks pigeond, and whether it
// is open.

import QtQuick
import "socket"
import "views"

FocusScope {
    id: app

    property alias session: session
    property alias version: session.version
    property alias card: card
    property bool open: false
    // Which opening or closing this is, as pigeond counts them.
    property real serial: 0
    // pigeond hasn't heard yet that the panel is on screen.
    property bool unreported: false
    // Tests fix the time.
    property var clock: () => new Date()

    signal opening

    // The panel is visible now.
    function onScreen() {
        if (!open || !unreported)
            return;
        unreported = false;
        panel.opened(serial);
    }

    // The user closes it.
    function close() {
        if (!open)
            return;
        open = false;
        panel.closed(serial);
        list.reset();
    }

    // pigeond wants it open or closed.
    function asked(wanted, number) {
        if (number === serial) {
            // Told again, such as after a lost connection: what was said may
            // not have arrived.
            if (wanted && !open)
                panel.closed(serial);
            else if (wanted && !unreported)
                panel.opened(serial);
            return;
        }
        serial = number;
        if (wanted) {
            card.now = clock();
            card.reset();
            open = true;
            unreported = true;
            opening();
        } else {
            open = false;
            unreported = false;
            list.reset();
        }
    }

    Session {
        id: session
    }

    PanelWatch {
        id: panel

        session: session
        onAsked: (wanted, number) => app.asked(wanted, number)
    }

    ListWatch {
        id: list

        session: session
    }

    AccountsWatch {
        id: accounts

        session: session
    }

    Timer {
        interval: 30000
        running: app.open
        repeat: true
        onTriggered: card.now = app.clock()
    }

    Card {
        id: card

        anchors.fill: parent
        focus: true
        now: app.clock()
        rows: list.sorted
        accounts: accounts.rows
        problem: list.problem
        listed: list.loaded
        onCloseRequested: app.close()
        onMoreWanted: list.loadMore()
    }
}
