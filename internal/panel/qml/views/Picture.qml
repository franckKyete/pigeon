// SPDX-License-Identifier: GPL-3.0-only
// A picture of an email, in a thin frame. The panel opens only pigeond's own
// copy of it; until there is one, the frame holds what describes it.

import QtQuick
import "Theme.js" as Theme

Item {
    id: picture

    required property var content
    // The answer of pigeond about it, or null.
    required property var loaded
    required property var mail

    readonly property bool there: (loaded?.path ?? "").startsWith("/")
    readonly property int link: content.link ?? 0
    readonly property bool marked: link !== 0 && (mail.selected === link || area.containsMouse)
    // As large as the sender says, if that fits.
    readonly property real shownWidth: {
        if (!there)
            return 0;
        const said = content.width || (content.height ? content.height * loaded.width / loaded.height : loaded.width);
        return Math.max(1, Math.min(said, width - 2));
    }

    implicitHeight: frame.height

    Rectangle {
        id: frame

        width: picture.there ? picture.shownWidth + 2 : Math.min(picture.width, Math.max(160, alt.implicitWidth + 24))
        height: picture.there ? image.height + 2 : words.height + 20
        color: "transparent"
        border.color: picture.marked ? Theme.unread : "#3c3838"
        radius: picture.there ? 0 : 4

        Image {
            id: image

            x: 1
            y: 1
            width: picture.shownWidth
            height: picture.there ? Math.round(picture.shownWidth * picture.loaded.height / picture.loaded.width) : 0
            visible: picture.there
            source: picture.there ? "file://" + picture.loaded.path.split("/").map(encodeURIComponent).join("/") : ""
            // It is removed with the conversation, also from memory.
            cache: false
            asynchronous: true
        }

        MouseArea {
            id: area

            anchors.fill: parent
            enabled: picture.link !== 0
            hoverEnabled: enabled
            cursorShape: Qt.PointingHandCursor
            onClicked: picture.mail.clickLink(picture.link)
            onContainsMouseChanged: picture.mail.hoverLink(containsMouse ? picture.link : 0)
        }

        Column {
            id: words

            visible: !picture.there
            x: 12
            y: 10
            width: parent.width - 24
            spacing: 8

            Label {
                id: alt

                width: parent.width
                text: (picture.loaded?.state === "failed" ? "Picture not available" : "Picture") + (picture.content.alt ? ": " + picture.content.alt : "")
                color: Theme.secondary
                wrapMode: Text.Wrap
                maximumLineCount: 3
            }

            TextButton {
                visible: picture.loaded?.state === "large"
                text: "Show picture"
                onClicked: picture.mail.pictureWanted(picture.content.picture)
            }
        }
    }
}
