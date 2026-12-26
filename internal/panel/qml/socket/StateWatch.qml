// SPDX-License-Identifier: GPL-3.0-only
// The watch "state": the keys in use, what fills the card and the line above the
// list.

import QtQuick

Watch {
    name: "state"

    // Each is null if there is no such row.
    readonly property var keys: rows.find(r => r.id === "keys") ?? null
    readonly property var card: rows.find(r => r.id === "card") ?? null
    readonly property var line: rows.find(r => r.id === "line") ?? null

    function press(request) {
        session.ask(request, {});
    }
}
