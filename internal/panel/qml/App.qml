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
    // An email is being handed to the full client.
    property bool handing: false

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
    function startOver() {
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
        startOver();
        unhand();
        fold();
        list.reset();
        card.endSearch();
    }

    // Hands the newest email of the open or the selected conversation to the full
    // client. Once it is open there, the panel makes room for it.
    function handOver() {
        const key = thread.wanted ? thread.last || thread.wanted : card.listing.selection();
        if (!key || handing || !session.ready)
            return;
        handing = true;
        forget.stop();
        card.hint = "Opening in " + panel.client + "…";
        const asked = serial;
        session.ask("conversation.open_full_client", {
            "conversation": key
        }, (ok, error) => {
            handing = false;
            // The panel was closed meanwhile.
            if (asked !== serial || !open)
                return;
            if (!error && ok.result !== "not_opened") {
                close();
                return;
            }
            card.hint = "Couldn't open this email. " + (error ? error.text : ok.reason);
            forget.restart();
        });
    }

    function unhand() {
        handing = false;
        forget.stop();
        card.hint = "";
    }

    // Shows a conversation left of the list, or another one there.
    function read(key) {
        if (key === thread.wanted || key === thread.last)
            return;
        card.conversation.clear();
        // What a search found is read as from the inbox, whatever is listed.
        thread.folder = card.searching || place.folder === "inbox" ? "" : place.folder;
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
        unhand();
        if (wanted) {
            card.now = clock();
            startOver();
            open = true;
            unreported = true;
            opening();
        } else {
            open = false;
            unreported = false;
            startOver();
            list.reset();
            card.endSearch();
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
            card.listing.follow(last)
    }

    SearchWatch {
        id: search

        session: session
        wanted: card.searching ? card.query.trim() : ""
        onWantedChanged: card.results.reset()
    }

    Texts {
        id: texts

        session: session
    }

    // A reason stays long enough to be read.
    Timer {
        id: forget

        interval: 15000
        onTriggered: card.hint = ""
    }

    // What was asked on a lost connection is never answered.
    Connections {
        target: session

        function onReadyChanged() {
            if (!session.ready)
                app.unhand();
        }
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
        found: search.found
        answered: search.answered
        searchProblem: search.problem || search.note
        onMoreResultsWanted: search.loadMore()
        onOpenRequested: key => app.read(key)
        onBackRequested: app.fold()
        onFullClientRequested: app.handOver()
        onCloseRequested: app.close()
        onMoreWanted: list.loadMore()
    }
}
