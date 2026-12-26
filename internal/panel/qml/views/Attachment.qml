// SPDX-License-Identifier: GPL-3.0-only
// One file of an email. Its name was written by the sender, and is only ever
// shown as plain text, with its ending always in sight.

import QtQuick
import "Theme.js" as Theme
import "Format.js" as Format

Rectangle {
    id: row

    // {file, name, size, opens, fetching, percent}
    required property var content
    property bool selected: false

    signal openWanted
    signal saveWanted
    signal cancelWanted

    implicitHeight: 46
    radius: 6
    color: "transparent"
    border.color: selected ? Theme.unread : "#3c3838"

    Column {
        x: 10
        anchors.verticalCenter: parent.verticalCenter
        width: buttons.x - x - 8
        spacing: 2

        Label {
            width: parent.width
            text: row.content.name
            elide: Text.ElideMiddle
        }

        Label {
            width: parent.width
            text: Format.size(row.content.size) + (row.content.fetching ? " · Fetching… " + (row.content.percent ?? 0) + "%" : "")
            color: Theme.secondary
            font.pixelSize: 11
        }
    }

    Row {
        id: buttons

        anchors.right: parent.right
        anchors.rightMargin: 9
        anchors.verticalCenter: parent.verticalCenter
        spacing: 6

        TextButton {
            visible: !row.content.fetching && row.content.opens === true
            text: "Open"
            onClicked: row.openWanted()
        }

        TextButton {
            visible: !row.content.fetching
            text: "Save"
            onClicked: row.saveWanted()
        }

        TextButton {
            visible: row.content.fetching === true
            text: "Cancel"
            onClicked: row.cancelWanted()
        }
    }
}
