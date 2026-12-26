// SPDX-License-Identifier: GPL-3.0-only
// The card: the header and the inbox, and left of them the open conversation.

import QtQuick
import "Theme.js" as Theme
import "ListKeys.js" as ListKeys
import "ConversationKeys.js" as ConversationKeys

FocusScope {
    id: card

    property var rows: []
    property var accounts: []
    property var now: new Date()
    property string problem
    // The inbox has arrived.
    property bool listed: false
    property alias inbox: inbox
    // A conversation is open. The list keeps its width.
    property bool reading: false
    property alias conversation: conversation

    signal closeRequested
    signal moreWanted
    signal openRequested(string key)
    signal backRequested
    // The user wants the full client. With the list alone, that is the selected
    // conversation.
    signal fullClientRequested
    // Pigeon's own short message at the bottom, or "".
    property string hint
    // What has to be answered first: {text, yes}, or null.
    property var question: null

    signal answered(bool yes)
    signal openLinkRequested(var link)
    signal copyLinkRequested(var link)

    function reset() {
        inbox.reset();
    }

    // The next or the previous conversation of the list.
    function step(by) {
        const before = inbox.selected;
        inbox.select(inbox.current + by);
        if (inbox.selected !== before)
            openRequested(inbox.selected);
    }

    implicitWidth: 388
    implicitHeight: 624

    Keys.onPressed: event => {
        // While a question is open, the keys only answer it.
        if (question) {
            event.accepted = true;
            if (event.isAutoRepeat)
                return;
            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                card.answered(true);
            else if (event.key === Qt.Key_Escape || event.text === "q")
                card.answered(false);
            return;
        }
        const action = (reading ? ConversationKeys : ListKeys).action(event);
        if (!action)
            return;
        event.accepted = true;
        if (["fullClient", "openLink", "copyLink"].includes(action) && event.isAutoRepeat)
            return;
        if (action === "close")
            card.closeRequested();
        else if (action === "back")
            card.backRequested();
        else if (action === "nextConversation")
            card.step(1);
        else if (action === "previousConversation")
            card.step(-1);
        else if (action === "fullClient")
            card.fullClientRequested();
        else if (action === "openLink")
            card.openLinkRequested(conversation.pointed);
        else if (action === "copyLink")
            card.copyLinkRequested(conversation.pointed);
        else if (reading)
            conversation.act(action);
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

        anchors.right: parent.right
        width: Math.min(388, parent.width)
        title: "Inbox"
    }

    Conversation {
        id: conversation

        visible: card.reading
        anchors {
            top: parent.top
            bottom: parent.bottom
            left: parent.left
            right: header.left
        }
        now: card.now
    }

    Rectangle {
        visible: card.reading
        anchors.right: header.left
        width: 1
        height: parent.height
        color: Theme.selected
    }

    InboxList {
        id: inbox

        anchors {
            top: header.bottom
            bottom: parent.bottom
            left: header.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        rows: card.rows
        accounts: card.accounts
        now: card.now
        onMoreWanted: card.moreWanted()
        onOpened: key => card.openRequested(key)
    }

    Notice {
        anchors.fill: inbox
        visible: title !== ""
        title: card.problem || (!card.listed || card.rows.length ? "" : card.accounts.length ? "No mail in the inbox" : "No account yet")
        text: !card.problem && !card.accounts.length ? "Add one in a terminal: pigeon account add" : ""
    }

    Hint {
        anchors {
            left: parent.left
            right: parent.right
            bottom: parent.bottom
            margins: 10
        }
        text: card.hint
    }

    Question {
        anchors.fill: parent
        visible: card.question !== null
        text: card.question?.text ?? ""
        yes: card.question?.yes ?? ""
        onAnswered: yes => card.answered(yes)
    }

    // The outline, over everything.
    Rectangle {
        anchors.fill: parent
        color: "transparent"
        radius: Theme.radius
        border.color: Theme.selected
    }
}
