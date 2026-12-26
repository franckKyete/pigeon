// SPDX-License-Identifier: GPL-3.0-only
// The red top of the card.

import QtQuick
import "Theme.js" as Theme

Item {
    id: header

    property alias title: title.text
    // The search field takes the title's place, and a cross that of the glass.
    property bool searching: false

    signal searchClicked
    signal closeClicked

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

        visible: !header.searching
        x: 16
        anchors.verticalCenter: parent.verticalCenter
        font.pixelSize: 16
        font.weight: Font.DemiBold
        // Up to the icon.
        width: Math.min(implicitWidth, parent.width - x - 48)

        MouseArea {
            anchors.fill: parent
            anchors.margins: -8
            onClicked: title.parent.clicked()
        }
    }

    // Icons are drawn as shapes, so that no icon font is needed.
    Item {
        anchors.right: parent.right
        anchors.rightMargin: 4
        anchors.verticalCenter: parent.verticalCenter
        width: 40
        height: 40

        // The magnifying glass.
        Rectangle {
            visible: !header.searching
            x: 12
            y: 12
            width: 13
            height: 13
            radius: 6.5
            color: "transparent"
            border.width: 2
            border.color: Theme.text
        }

        Rectangle {
            visible: !header.searching
            x: 22
            y: 25
            width: 8
            height: 2
            rotation: 45
            color: Theme.text
        }

        // The cross.
        Repeater {
            model: [45, -45]

            Rectangle {
                required property int modelData

                visible: header.searching
                anchors.centerIn: parent
                width: 16
                height: 2
                rotation: modelData
                color: Theme.text
            }
        }

        MouseArea {
            anchors.fill: parent
            onClicked: header.searching ? header.closeClicked() : header.searchClicked()
        }
    }
}
