// SPDX-License-Identifier: GPL-3.0-only
// The one line above the list: what is wrong, or that popups are paused, with at
// most one button. A problem is amber, with an icon and words.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: line

    // The row "line" of the watch "state", or null.
    property var row: null
    readonly property bool problem: row?.kind === "problem"

    signal pressed(string request)

    visible: row !== null
    implicitHeight: visible ? Math.max(34, words.height + 14) : 0
    color: Theme.card

    // The icons are drawn as shapes: a triangle for a problem, two bars for a
    // pause.
    Item {
        id: icon

        x: 14
        anchors.verticalCenter: parent.verticalCenter
        width: 14
        height: 14

        // The triangle, a line at a time.
        Repeater {
            model: line.problem ? 13 : 0

            delegate: Rectangle {
                required property int index

                x: 7 - width / 2
                y: index
                width: 2 * Math.ceil((index + 1) / 2)
                height: 1
                color: Theme.problem
            }
        }

        // Its exclamation mark.
        Rectangle {
            visible: line.problem
            x: 6
            y: 4
            width: 2
            height: 5
            color: Theme.card
        }

        Rectangle {
            visible: line.problem
            x: 6
            y: 10
            width: 2
            height: 2
            color: Theme.card
        }

        Repeater {
            model: line.problem ? 0 : 2

            delegate: Rectangle {
                required property int index

                x: 2 + 7 * index
                y: 1
                width: 3
                height: 12
                color: Theme.secondary
            }
        }
    }

    // The words can quote a server or the settings file.
    Column {
        id: words

        x: 36
        width: (button.visible ? button.x - 8 : line.width - 14) - x
        anchors.verticalCenter: parent.verticalCenter

        Label {
            width: parent.width
            text: line.row?.text ?? ""
            color: line.problem ? Theme.problem : Theme.text
            font.pixelSize: 12
            wrapMode: Text.Wrap
            maximumLineCount: 3
        }

        Label {
            width: parent.width
            visible: text !== ""
            text: line.row?.server ?? ""
            color: Theme.secondary
            font.pixelSize: 11
        }
    }

    TextButton {
        id: button

        visible: text !== ""
        anchors.right: parent.right
        anchors.rightMargin: 12
        anchors.verticalCenter: parent.verticalCenter
        text: line.row?.button ?? ""
        onClicked: line.pressed(line.row.do)
    }
}
