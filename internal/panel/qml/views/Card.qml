// SPDX-License-Identifier: GPL-3.0-only
// The card: the header and the inbox or what a search found, and left of them
// the open conversation.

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
    property alias menu: menu
    // The folders are shown over the list.
    property bool choosing: false
    property var folders: []
    // The account that is shown alone, or "".
    property string filter
    // The folder that is listed or "inbox", its account and its name.
    property string folder: "inbox"
    property string folderAccount
    property string folderName
    // What is missing from the folder.
    property string note
    // There are rows before the first one that is listed.
    property bool skipped: false
    // A conversation is open. The list keeps its width.
    property bool reading: false
    property alias conversation: conversation
    // The search is open, and its results are where the inbox was.
    property bool searching: false
    property alias search: field
    property alias query: field.text
    property alias results: results
    // The conversations found, newest first.
    property var found: []
    // They are what the query finds, and not of one before it.
    property bool answered: false
    property string searchProblem
    // The list that is shown.
    readonly property var listing: searching ? results : inbox

    signal closeRequested
    signal moreWanted
    signal openRequested(string key)
    signal backRequested
    signal moreResultsWanted
    signal earlierWanted
    signal folderRequested(string folder, string account, string name)
    signal accountRequested(string account)

    function choose(on) {
        choosing = on;
        if (on) {
            endSearch();
            menu.reset();
        }
    }
    // The user wants the full client. With the list alone, that is the selected
    // conversation.
    signal fullClientRequested
    // Pigeon's own short message at the bottom, or "".
    property string hint

    function reset() {
        choosing = false;
        inbox.reset();
        endSearch();
    }

    function startSearch() {
        choosing = false;
        if (reading)
            backRequested();
        searching = true;
        field.edit();
    }

    function endSearch() {
        field.leave();
        field.text = "";
        results.reset();
        searching = false;
    }

    // The next or the previous conversation of the list.
    function step(by) {
        const before = listing.selected;
        listing.select(listing.current + by);
        if (listing.selected !== before)
            openRequested(listing.selected);
    }

    implicitWidth: 388
    implicitHeight: 624

    Keys.onPressed: event => {
        // Letters never act while a text field has the keyboard.
        if (field.typing)
            return;
        // The folders are a list, also beside an open conversation.
        const action = (reading && !choosing ? ConversationKeys : ListKeys).action(event);
        if (!action)
            return;
        event.accepted = true;
        if (action === "fullClient" && event.isAutoRepeat)
            return;
        if (choosing)
            menu.act(action);
        else if (action === "folders")
            card.choose(true);
        else if (action === "close" && card.searching)
            card.endSearch();
        else if (action === "close")
            card.closeRequested();
        else if (action === "back")
            card.backRequested();
        else if (action === "nextConversation")
            card.step(1);
        else if (action === "previousConversation")
            card.step(-1);
        else if (action === "search")
            card.startSearch();
        else if (action === "fullClient")
            card.fullClientRequested();
        else if (reading)
            conversation.act(action);
        else if (action === "nextResult" || action === "previousResult") {
            if (card.searching)
                results.act(action === "nextResult" ? "next" : "previous");
        } else
            listing.act(action);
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
        title: {
            const name = card.folder === "inbox" ? "Inbox" : card.folderName;
            const id = card.folder === "inbox" ? card.filter : card.folderAccount;
            const account = card.accounts.length > 1 ? card.accounts.find(a => a.id === id)?.name : "";
            return account ? name + " · " + account : name;
        }
        onClicked: card.choose(!card.choosing)
        searching: card.searching
        onSearchClicked: card.startSearch()
        onCloseClicked: card.endSearch()
    }

    Item {
        id: noteLine

        anchors {
            top: header.bottom
            left: header.left
            right: parent.right
        }
        height: visible ? 26 : 0
        visible: !card.searching && card.note !== ""

        Rectangle {
            anchors.fill: parent
            color: Theme.list
        }

        Label {
            x: 14
            width: parent.width - 28
            anchors.verticalCenter: parent.verticalCenter
            text: card.note
            color: Theme.secondary
            font.pixelSize: 11
        }
    }

    SearchField {
        id: field

        visible: card.searching
        anchors {
            left: header.left
            right: header.right
            verticalCenter: header.verticalCenter
            leftMargin: 12
            rightMargin: 48
        }
        onTypingChanged: if (typing && card.reading)
            card.backRequested()
        onSubmitted: results.select(results.current)
        onCancelled: card.endSearch()
        onMoved: action => results.act(action)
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

        visible: !card.searching
        anchors {
            top: noteLine.bottom
            bottom: parent.bottom
            left: header.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        rows: card.rows
        // Where only one account is shown, the rows don't name it.
        accounts: card.filter || card.folder !== "inbox" ? [] : card.accounts
        skipped: card.skipped
        onEarlierWanted: card.earlierWanted()
        now: card.now
        onMoreWanted: card.moreWanted()
        onOpened: key => card.openRequested(key)
    }

    InboxList {
        id: results

        visible: card.searching
        anchors.fill: inbox
        rows: card.found
        accounts: card.accounts
        now: card.now
        onMoreWanted: card.moreResultsWanted()
        onOpened: key => {
            field.leave();
            card.openRequested(key);
        }
    }

    Notice {
        anchors.fill: results
        visible: card.searching && title !== ""
        title: card.searchProblem || (field.text.trim() === "" ? "Type to search" : card.answered && !card.found.length ? "No results" : "")
        text: !card.searchProblem && field.text.trim() === "" ? "Words, or from: to: subject: before: after: is:unread" : ""
    }

    Notice {
        anchors.fill: inbox
        visible: !card.searching && title !== ""
        title: card.problem || (!card.listed || card.rows.length || card.note ? "" : card.folder !== "inbox" ? "Nothing in this folder" : card.accounts.length ? "No mail in the inbox" : "No account yet")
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

    FolderMenu {
        id: menu

        visible: card.choosing
        anchors {
            top: header.bottom
            bottom: parent.bottom
            left: header.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        folders: card.folders
        accounts: card.accounts
        filter: card.filter
        folder: card.folder
        account: card.folderAccount
        onFolderChosen: (folder, account, name) => {
            card.choosing = false;
            card.folderRequested(folder, account, name);
        }
        onAccountChosen: account => {
            card.choosing = false;
            card.accountRequested(account);
        }
        onClosed: card.choosing = false
    }

    // The outline, over everything.
    Rectangle {
        anchors.fill: parent
        color: "transparent"
        radius: Theme.radius
        border.color: Theme.selected
    }
}
