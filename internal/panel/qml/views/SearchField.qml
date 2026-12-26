// SPDX-License-Identifier: GPL-3.0-only
// Where the search is typed, in the header. While it has the keyboard, only the
// keys below do something else than writing.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: field

    property alias text: input.text
    readonly property bool typing: input.focus

    // Enter: the user is done typing and goes to the results.
    signal submitted
    signal cancelled
    // A key that moves in the results while typing.
    signal moved(string action)

    function edit() {
        input.forceActiveFocus();
        input.selectAll();
    }

    // Gives the keyboard back to the card.
    function leave() {
        input.focus = false;
    }

    implicitHeight: 30
    radius: 6
    color: Theme.list

    TextInput {
        id: input

        anchors {
            fill: parent
            leftMargin: 10
            rightMargin: 10
        }
        verticalAlignment: TextInput.AlignVCenter
        clip: true
        maximumLength: 1000
        selectByMouse: true
        color: Theme.text
        selectionColor: Theme.header
        selectedTextColor: Theme.text
        font.family: Theme.font
        font.pixelSize: 13

        Keys.onPressed: event => {
            const move = {
                [Qt.Key_Down]: "next",
                [Qt.Key_Up]: "previous",
                [Qt.Key_PageDown]: "pageDown",
                [Qt.Key_PageUp]: "pageUp"
            }[event.key];
            if (move) {
                field.moved(move);
            } else if (event.key === Qt.Key_Escape) {
                field.cancelled();
            } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
                field.leave();
                field.submitted();
            } else {
                return;
            }
            event.accepted = true;
        }
    }

    Label {
        anchors.fill: input
        verticalAlignment: Text.AlignVCenter
        visible: input.text === ""
        text: "Search all mail"
        color: Theme.secondary
    }
}
