// SPDX-License-Identifier: GPL-3.0-only
// What pigeond asks before something risky, over the whole card. Its words can
// hold a link's address, which a stranger wrote.

import QtQuick
import "Theme.js" as Theme

Item {
    id: question

    property alias text: words.text
    property alias yes: agree.text

    signal answered(bool yes)

    // Nothing behind it can be clicked.
    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        onWheel: wheel => wheel.accepted = true
    }

    Rectangle {
        anchors.fill: parent
        color: "#c0000000"
        radius: Theme.radius
    }

    Rectangle {
        anchors.centerIn: parent
        width: Math.min(parent.width - 40, 440)
        height: column.height + 32
        radius: 8
        color: Theme.selected
        border.color: "#3a3737"

        Column {
            id: column

            x: 16
            y: 16
            width: parent.width - 32
            spacing: 14

            Flickable {
                width: parent.width
                height: Math.min(words.implicitHeight, 320)
                contentHeight: words.implicitHeight
                clip: true
                boundsBehavior: Flickable.StopAtBounds

                Label {
                    id: words

                    width: parent.width
                    wrapMode: Text.WrapAtWordBoundaryOrAnywhere
                    maximumLineCount: 1000
                }
            }

            Row {
                spacing: 10

                TextButton {
                    id: agree

                    color: Theme.action
                    onClicked: question.answered(true)
                }

                TextButton {
                    text: "Cancel"
                    onClicked: question.answered(false)
                }
            }
        }
    }
}
