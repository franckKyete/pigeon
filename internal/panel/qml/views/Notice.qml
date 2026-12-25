// SPDX-License-Identifier: GPL-3.0-only
// What the card says instead of a list.

import QtQuick
import "Theme.js" as Theme

Item {
    id: notice

    property string title
    property string text

    Column {
        anchors.centerIn: parent
        width: parent.width - 48
        spacing: 8

        Label {
            width: parent.width
            text: notice.title
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            maximumLineCount: 6
            font.pixelSize: 14
        }

        Label {
            width: parent.width
            visible: text !== ""
            text: notice.text
            color: Theme.secondary
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            maximumLineCount: 4
        }
    }
}
