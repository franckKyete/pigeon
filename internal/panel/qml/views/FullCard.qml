// SPDX-License-Identifier: GPL-3.0-only
// What fills the whole card while there is no mail to show, such as with a
// locked keyring. It names what to do.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: full

    // The row "card" of the watch "state", or null.
    property var row: null

    visible: row !== null
    color: Theme.card
    radius: Theme.radius

    // Clicks stay here.
    MouseArea {
        anchors.fill: parent
    }

    Notice {
        anchors.fill: parent
        title: full.row?.title ?? ""
        text: full.row?.text ?? ""
    }
}
