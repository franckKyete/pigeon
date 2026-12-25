// SPDX-License-Identifier: GPL-3.0-only
// The closed panel: the header and the inbox.

import QtQuick
import "Theme.js" as Theme
import "ListKeys.js" as ListKeys

FocusScope {
    id: card

    property var rows: []
    property var accounts: []
    property var now: new Date()
    property string problem
    // The inbox has arrived.
    property bool listed: false
    property alias inbox: inbox

    signal closeRequested
    signal moreWanted

    function reset() {
        inbox.reset();
    }

    implicitWidth: 388
    implicitHeight: 624

    Keys.onPressed: event => {
        const action = ListKeys.action(event);
        if (!action)
            return;
        event.accepted = true;
        if (action === "close")
            card.closeRequested();
        else
            inbox.act(action);
    }

    // Clicks on the card stay on it.
    MouseArea {
        anchors.fill: parent
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.card
        radius: Theme.radius
    }

    Header {
        id: header

        width: parent.width
        title: "Inbox"
    }

    InboxList {
        id: inbox

        anchors {
            top: header.bottom
            bottom: parent.bottom
            left: parent.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        rows: card.rows
        accounts: card.accounts
        now: card.now
        onMoreWanted: card.moreWanted()
    }

    Notice {
        anchors.fill: inbox
        visible: title !== ""
        title: card.problem || (!card.listed || card.rows.length ? "" : card.accounts.length ? "No mail in the inbox" : "No account yet")
        text: !card.problem && !card.accounts.length ? "Add one in a terminal: pigeon account add" : ""
    }

    // The outline, over everything.
    Rectangle {
        anchors.fill: parent
        color: "transparent"
        radius: Theme.radius
        border.color: Theme.selected
    }
}
