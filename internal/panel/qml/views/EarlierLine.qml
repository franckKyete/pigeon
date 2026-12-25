// SPDX-License-Identifier: GPL-3.0-only
// What is above this line is new.

import QtQuick
import "Theme.js" as Theme

Item {
    Label {
        id: word

        x: 14
        anchors.verticalCenter: parent.verticalCenter
        text: "Earlier"
        color: Theme.secondary
        font.pixelSize: 11
        font.weight: Font.DemiBold
    }

    Rectangle {
        anchors.left: word.right
        anchors.leftMargin: 10
        anchors.right: parent.right
        anchors.rightMargin: 14
        anchors.verticalCenter: parent.verticalCenter
        height: 1
        color: Theme.selected
    }
}
