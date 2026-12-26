// SPDX-License-Identifier: GPL-3.0-only
// The card: the header and the inbox or what a search found, and left of them
// the open conversation.

import QtQuick
import "Theme.js" as Theme
import "Keys.js" as Bindings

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
    // The open conversation, or "".
    property string openKey
    property alias conversation: conversation
    // The search is open, and its results are where the inbox was.
    property bool searching: false
    property alias search: field
    property alias query: field.text
    property alias results: results
    // The conversations found, newest first.
    property var found: []
    // They are what the query finds, and not of one before it.
    property bool foundAnswered: false
    property string searchProblem
    // What is still looked for or missing from the results, and whether asking
    // again may bring more.
    property string searchPartial
    property bool searchRetry: false
    property bool searchWorking: false
    property bool searchSkipped: false
    // The list that is shown.
    readonly property var listing: searching ? results : inbox

    // The keys that pigeond says are in use, or null.
    property var keys: null
    // The row "card" and the row "line" of the watch "state", or null.
    property var full: null
    property var line: null
    // The keys are shown over the list.
    property bool helping: false
    property alias help: help

    signal pressed(string request)

    signal closeRequested
    signal moreWanted
    signal openRequested(string key)
    signal backRequested
    signal moreResultsWanted
    // Enter in the search, or "Retry": the servers are to be asked.
    signal serversWanted
    signal earlierWanted
    signal folderRequested(string folder, string account, string name)
    signal accountRequested(string account)

    function showKeys(on) {
        choosing = false;
        helping = on;
        if (on)
            help.reset();
    }

    function choose(on) {
        helping = false;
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
    // What has to be answered first: {text, yes}, or null.
    property var question: null

    signal answered(bool yes)
    signal openLinkRequested(var link)
    signal copyLinkRequested(var link)
    // {key, file, opens}, or null if there is none.
    signal openFileRequested(var file)
    signal saveFileRequested(var file)

    function reset() {
        choosing = false;
        helping = false;
        inbox.reset();
        endSearch();
    }

    function startSearch() {
        choosing = false;
        helping = false;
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

    // The conversation of the list after or before the open one. Where that one
    // isn't listed, such as after a search, the marked one.
    function step(by) {
        const at = listing.indexOf(openKey);
        listing.select(at < 0 ? listing.current : at + by);
        if (listing.selected && listing.selected !== openKey)
            openRequested(listing.selected);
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
        // Letters never act while a text field has the keyboard.
        if (field.typing)
            return;
        // The folders and the keys are lists, also beside an open conversation.
        // The keys shown are still those of the view below.
        const view = reading && !choosing ? "email" : "list";
        const action = Bindings.action(view, event, card.keys);
        if (!action)
            return;
        event.accepted = true;
        if (["fullClient", "openLink", "copyLink", "openFile", "saveFile"].includes(action) && event.isAutoRepeat)
            return;
        if (card.full) {
            // There is nothing to do but to leave.
            if (action === "back")
                card.closeRequested();
        } else if (helping)
            help.act(action);
        else if (action === "help")
            card.showKeys(true);
        else if (choosing)
            menu.act(action);
        else if (action === "folders")
            card.choose(true);
        else if (action === "back")
            reading ? card.backRequested() : card.searching ? card.endSearch() : card.closeRequested();
        else if (action === "nextConversation")
            card.step(1);
        else if (action === "previousConversation")
            card.step(-1);
        else if (action === "search")
            card.startSearch();
        else if (action === "fullClient")
            card.fullClientRequested();
        else if (action === "openLink")
            card.openLinkRequested(conversation.pointed);
        else if (action === "copyLink")
            card.copyLinkRequested(conversation.pointed);
        else if (action === "openFile")
            card.openFileRequested(conversation.file());
        else if (action === "saveFile")
            card.saveFileRequested(conversation.file());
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

    ProblemLine {
        id: problemLine

        anchors {
            top: header.bottom
            left: header.left
            right: parent.right
        }
        row: card.line
        onPressed: request => card.pressed(request)
    }

    Item {
        id: noteLine

        readonly property string said: card.searching ? card.searchPartial : card.note

        anchors {
            top: problemLine.bottom
            left: header.left
            right: parent.right
        }
        readonly property bool retry: card.searching && card.searchRetry
        height: visible ? Math.max(26, words.height + 10) : 0
        visible: said !== ""

        Rectangle {
            anchors.fill: parent
            color: Theme.list
        }

        // It can name accounts, so it takes more than one line if need be.
        Label {
            id: words

            x: 14
            width: (noteLine.retry ? retryButton.x - 8 : parent.width - 14) - x
            anchors.verticalCenter: parent.verticalCenter
            text: noteLine.said
            color: Theme.secondary
            font.pixelSize: 11
            wrapMode: Text.Wrap
            maximumLineCount: 4
        }

        TextButton {
            id: retryButton

            visible: noteLine.retry
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            text: "Retry"
            onClicked: card.serversWanted()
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
        onSubmitted: {
            results.select(results.current);
            card.serversWanted();
        }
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
        title: card.searchProblem || (field.text.trim() === "" ? "Type to search" : card.foundAnswered && !card.found.length && !card.searchWorking && !card.searchSkipped ? "No results" : "")
        text: !card.searchProblem && field.text.trim() === "" ? "Words, or from: to: subject: before: after: is:unread" : ""
    }

    Notice {
        anchors.fill: inbox
        visible: !card.searching && title !== ""
        title: card.problem || (!card.listed || card.rows.length || card.note ? "" : card.folder !== "inbox" ? "Nothing in this folder" : card.accounts.length ? "No mail in the inbox" : "")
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

    KeyHelp {
        id: help

        visible: card.helping
        anchors {
            top: header.bottom
            bottom: parent.bottom
            left: header.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        view: card.reading ? "email" : "list"
        inUse: card.keys
        onClosed: card.helping = false
    }

    Hint {
        anchors {
            left: parent.left
            right: parent.right
            bottom: parent.bottom
            margins: 10
            // Above the address of a link, which has to stay readable.
            bottomMargin: 10 + (card.reading ? conversation.addressRoom : 0)
        }
        text: card.hint
    }

    FullCard {
        anchors.fill: parent
        row: card.full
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
