// SPDX-License-Identifier: GPL-3.0-only
// The panel without a window, with a pretend pigeond behind it, at the size it
// has on a desktop.

import QtQuick
import "../qml"

Item {
    property alias app: content
    property alias daemon: pretend

    // At the right, as on a desktop: it unfolds to the left.
    x: parent ? parent.width - width : 0
    width: content.wantedWidth
    height: 624

    App {
        id: content

        anchors.fill: parent
        version: "test"
        // Always the same moment: a Saturday afternoon.
        clock: () => new Date(Date.UTC(2026, 2, 14, 15, 30))
    }

    PretendDaemon {
        id: pretend

        app: content
    }
}
