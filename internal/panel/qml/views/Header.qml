// SPDX-License-Identifier: GPL-3.0-only
// The red top of the card.

import QtQuick
import "Theme.js" as Theme

Item {
    property alias title: title.text

    // The title was clicked: it opens the folders.
    signal clicked

    implicitHeight: 48

    Rectangle {
        width: parent.width
        height: parent.height
        color: Theme.header
        radius: Theme.radius
    }

    // Square at the bottom.
    Rectangle {
        y: Theme.radius
        width: parent.width
        height: parent.height - Theme.radius
        color: Theme.header
    }

    Label {
        id: title

        x: 16
        anchors.verticalCenter: parent.verticalCenter
        font.pixelSize: 16
        font.weight: Font.DemiBold
        width: Math.min(implicitWidth, parent.width - 32)

        MouseArea {
            anchors.fill: parent
            anchors.margins: -8
            onClicked: title.parent.clicked()
        }
    }
}
