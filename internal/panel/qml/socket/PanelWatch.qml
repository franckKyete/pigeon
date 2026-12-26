// SPDX-License-Identifier: GPL-3.0-only
// The watch "panel" and the panel's own requests.

import QtQuick

Watch {
    name: "panel"

    signal asked(bool wanted, real serial)

    // What pigeond calls the full client.
    readonly property string client: rows.length ? rows[0].client ?? "aerc" : "aerc"

    function opened(serial) {
        session.ask("panel.opened", {
            "serial": serial
        });
    }

    function closed(serial) {
        session.ask("panel.closed", {
            "serial": serial
        });
    }

    onUpdated: if (rows.length)
        asked(rows[0].open, rows[0].serial)
}
