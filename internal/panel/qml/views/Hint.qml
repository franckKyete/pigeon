// SPDX-License-Identifier: GPL-3.0-only
// A short message of pigeon's own at the bottom of the card.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    property alias text: words.text

    visible: text !== ""
    implicitHeight: words.implicitHeight + 20
    radius: 8
    color: Theme.selected
    border.color: "#3a3737"

    Label {
        id: words

        anchors.centerIn: parent
        width: parent.width - 24
        font.pixelSize: 12
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        maximumLineCount: 6
    }
}
