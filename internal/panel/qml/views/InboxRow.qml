// SPDX-License-Identifier: GPL-3.0-only
// One conversation in the list: sender and time above, subject and account
// below.

import QtQuick
import "Theme.js" as Theme

Item {
    id: row

    required property string from
    required property string subject
    required property string time
    required property string account
    required property bool unread
    // The line "Earlier" is above this row.
    required property bool earlier
    property bool selected: false
    readonly property int lineHeight: 30

    signal clicked

    EarlierLine {
        visible: row.earlier
        width: parent.width
        height: row.lineHeight
    }

    Rectangle {
        y: row.earlier ? row.lineHeight : 0
        width: parent.width
        height: parent.height - y
        color: row.selected ? Theme.selected : "transparent"

        Rectangle {
            visible: row.unread
            x: 10
            y: 15
            width: 8
            height: 8
            radius: 4
            color: Theme.unread
        }

        Label {
            id: from

            x: 26
            y: 10
            width: time.x - x - 10
            text: row.from
            font.weight: row.unread ? Font.DemiBold : Font.Normal
        }

        Label {
            id: time

            anchors.right: parent.right
            anchors.rightMargin: 14
            anchors.baseline: from.baseline
            text: row.time
            color: Theme.secondary
            font.pixelSize: 11
        }

        Label {
            id: subject

            x: 26
            y: 31
            width: (account.visible ? account.x - 10 : parent.width - 14) - x
            text: row.subject
            color: row.unread ? Theme.text : Theme.secondary
        }

        Label {
            id: account

            visible: text !== ""
            anchors.right: parent.right
            anchors.rightMargin: 14
            anchors.baseline: subject.baseline
            width: Math.min(implicitWidth, 110)
            text: row.account
            color: Theme.secondary
            font.pixelSize: 11
        }

        MouseArea {
            anchors.fill: parent
            onClicked: row.clicked()
        }
    }
}
