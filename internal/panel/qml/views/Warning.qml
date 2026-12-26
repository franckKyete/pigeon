// SPDX-License-Identifier: GPL-3.0-only
// A warning of pigeon's own inside an email: a filled row with a drawn sign and
// words, which nothing that a sender writes can look like.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: warning

    property alias text: words.text

    implicitHeight: words.implicitHeight + 12
    radius: 4
    color: Theme.problem

    Rectangle {
        x: 8
        y: 7
        width: 14
        height: 14
        radius: 7
        color: Theme.card

        Rectangle {
            x: 6
            y: 3
            width: 2
            height: 5
            color: Theme.problem
        }

        Rectangle {
            x: 6
            y: 9
            width: 2
            height: 2
            color: Theme.problem
        }
    }

    Label {
        id: words

        x: 30
        y: 6
        width: parent.width - 38
        color: Theme.card
        font.pixelSize: 12
        font.weight: Font.DemiBold
        wrapMode: Text.WrapAtWordBoundaryOrAnywhere
        maximumLineCount: 4
    }
}
