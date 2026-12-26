// SPDX-License-Identifier: GPL-3.0-only
// A quiet button inside an email, with pigeon's own words.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: button

    property alias text: label.text

    signal clicked

    implicitWidth: label.implicitWidth + 24
    implicitHeight: 28
    radius: 6
    color: area.containsMouse ? "#2c2a2a" : Theme.selected

    Label {
        id: label

        anchors.centerIn: parent
        font.pixelSize: 12
    }

    MouseArea {
        id: area

        anchors.fill: parent
        hoverEnabled: true
        onClicked: button.clicked()
    }
}
