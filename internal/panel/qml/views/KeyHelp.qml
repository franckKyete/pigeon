// SPDX-License-Identifier: GPL-3.0-only
// The keys that are in use in one view, over the list.

import QtQuick
import "Theme.js" as Theme
import "Keys.js" as Bindings

Rectangle {
    id: help

    // "list" or "email", and the keys that pigeond says are in use.
    property string view: "list"
    property var inUse: null
    readonly property var entries: Bindings.table.filter(e => e.view === view).map(e => ({
                "label": e.label,
                "keys": Bindings.of(e, inUse).join("  ")
            })).filter(e => e.keys !== "")

    signal closed

    function reset() {
        flick.contentY = 0;
    }

    function act(action) {
        const step = action === "next" || action === "down" ? 40 : action === "previous" || action === "up" ? -40 : 0;
        if (step)
            flick.contentY = Math.max(0, Math.min(flick.contentY + step, flick.contentHeight - flick.height));
        else if (action === "back" || action === "help")
            closed();
    }

    color: Theme.list

    // Clicks stay here.
    MouseArea {
        anchors.fill: parent
    }

    Flickable {
        id: flick

        anchors.fill: parent
        clip: true
        contentWidth: width
        contentHeight: column.height + 16
        boundsBehavior: Flickable.StopAtBounds

        Column {
            id: column

            y: 8
            width: flick.width

            Label {
                x: 14
                height: 26
                text: help.view === "list" ? "Keys of the list" : "Keys of an open email"
                color: Theme.secondary
                font.pixelSize: 11
            }

            Repeater {
                model: help.entries

                delegate: Item {
                    required property var modelData

                    width: column.width
                    height: 24

                    Label {
                        x: 14
                        width: Math.min(implicitWidth, parent.width - keys.width - 40)
                        anchors.verticalCenter: parent.verticalCenter
                        text: modelData.label
                    }

                    Label {
                        id: keys

                        anchors.right: parent.right
                        anchors.rightMargin: 14
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, parent.width / 2)
                        text: modelData.keys
                        color: Theme.secondary
                    }
                }
            }
        }
    }
}
