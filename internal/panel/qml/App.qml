// SPDX-License-Identifier: GPL-3.0-only
// The panel without its window: the card, what it asks pigeond, and whether it
// is open.

import QtQuick
import "socket"
import "views"

FocusScope {
    id: app

    property alias session: session
    property alias version: session.version
    property alias card: card
    property bool open: false
    // Which opening or closing this is, as pigeond counts them.
    property real serial: 0
    // pigeond hasn't heard yet that the panel is on screen.
    property bool unreported: false
    // Tests fix the time.
    property var clock: () => new Date()
    // How wide the card wants to be: it unfolds for a conversation.
    readonly property int wantedWidth: card.reading ? 976 : 388

    // What is listed: the inbox, or a folder of an account.
    property var place: ({
            "folder": "inbox",
            "account": "",
            "name": "Inbox"
        })
    // The account whose inbox is shown alone, or "" for all.
    property string filter

    signal opening

    function show(folder, account, name) {
        fold();
        place = {
            "folder": folder,
            "account": account,
            "name": name
        };
        thread.folder = folder === "inbox" ? "" : folder;
        card.inbox.reset();
        list.show(folder, folder === "inbox" ? filter : account);
    }

    // Shows one account, or all of them again.
    function showAccount(account) {
        filter = account;
        if (place.folder !== "inbox" && account && place.account !== account)
            show("inbox", "", "Inbox");
        else
            show(place.folder, place.account, place.name);
    }

    // The filter is forgotten when the panel closes, so no mail stays hidden.
    function forget() {
        filter = "";
        show("inbox", "", "Inbox");
        card.reset();
    }

    // The panel is visible now.
    function onScreen() {
        if (!open || !unreported)
            return;
        unreported = false;
        panel.opened(serial);
    }

    // The user closes it.
    function close() {
        if (!open)
            return;
        open = false;
        panel.closed(serial);
        forget();
        list.reset();
    }

    // Shows a conversation left of the list, or another one there.
    function read(key) {
        if (key === thread.wanted || key === thread.last)
            return;
        card.conversation.clear();
        thread.wanted = key;
    }

    // Back to the list alone.
    function fold() {
        thread.wanted = "";
        card.conversation.clear();
    }

    // pigeond wants it open or closed.
    function asked(wanted, number) {
        if (number === serial) {
            // Told again, such as after a lost connection: what was said may
            // not have arrived.
            if (wanted && !open)
                panel.closed(serial);
            else if (wanted && !unreported)
                panel.opened(serial);
            return;
        }
        serial = number;
        if (wanted) {
            card.now = clock();
            forget();
            open = true;
            unreported = true;
            opening();
        } else {
            open = false;
            unreported = false;
            forget();
            list.reset();
        }
    }

    Session {
        id: session
    }

    PanelWatch {
        id: panel

        session: session
        onAsked: (wanted, number) => app.asked(wanted, number)
    }

    ListWatch {
        id: list

        session: session
    }

    AccountsWatch {
        id: accounts

        session: session
    }

    FoldersWatch {
        id: folders

        session: session
    }

    ConversationWatch {
        id: thread

        session: session
        // Joined with another one: the list's row is that one now.
        onLastChanged: if (last && last !== wanted)
            card.inbox.follow(last)
    }

    Texts {
        id: texts

        session: session
    }

    Timer {
        interval: 30000
        running: app.open
        repeat: true
        onTriggered: card.now = app.clock()
    }

    Card {
        id: card

        anchors.fill: parent
        focus: true
        now: app.clock()
        rows: list.sorted
        folders: folders.sorted
        filter: app.filter
        folder: app.place.folder
        folderAccount: app.place.account
        folderName: app.place.name
        note: list.note
        skipped: list.view.skip > 0
        onFolderRequested: (folder, account, name) => app.show(folder, account, name)
        onAccountRequested: account => app.showAccount(account)
        onEarlierWanted: list.loadEarlier()
        accounts: accounts.rows
        problem: list.problem
        listed: list.loaded
        reading: thread.wanted !== ""
        conversation.rows: thread.messages
        conversation.head: thread.head
        conversation.cut: thread.head !== null && thread.more
        conversation.problem: thread.problem
        conversation.texts: texts
        onOpenRequested: key => app.read(key)
        onBackRequested: app.fold()
        onCloseRequested: app.close()
        onMoreWanted: list.loadMore()
    }
}
