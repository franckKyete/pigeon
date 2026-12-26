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

    // Where the user is, which pigeond keeps to come back there after a crash.
    readonly property string here: JSON.stringify({
        "folder": place.folder === "inbox" ? "" : place.folder,
        "account": place.account,
        "name": place.folder === "inbox" ? "" : place.name,
        "filter": filter,
        "conversation": thread.last || thread.wanted
    })
    // How many places were said, and the last.
    property int places: 0
    property string said
    onHereChanged: Qt.callLater(sayPlace)

    function endSearch() {
        card.endSearch();
    }

    function sayPlace() {
        if (!open || here === said || !session.ready)
            return;
        said = here;
        panel.moved(serial, ++places, JSON.parse(here));
    }

    // Goes where pigeond wants an opening panel to be: to a popup's
    // conversation, or to where it was when it crashed.
    function restore(at) {
        filter = at.filter ?? "";
        if (at.folder)
            show(at.folder, at.account ?? "", at.name ?? "");
        else
            show("inbox", "", "Inbox");
        dropRemoved();
        if (at.conversation) {
            card.inbox.follow(at.conversation);
            read(at.conversation);
        }
    }

    // Neither filters by an account that is gone, nor lists a folder of one.
    function dropRemoved() {
        if (!accounts.loaded)
            return;
        const gone = id => id !== "" && !accounts.rows.some(a => a.id === id);
        const folderGone = place.folder !== "inbox" && gone(place.account);
        if (gone(filter))
            filter = "";
        else if (!folderGone)
            return;
        if (folderGone)
            show("inbox", "", "Inbox");
        else
            show(place.folder, place.account, place.name);
    }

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

    // Says something of pigeon's own for a while.
    function tell(words) {
        card.hint = words;
        forget.restart();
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
            app.tell("Couldn't open this email. " + (error ? error.text : ok.reason));
        });
    }

    function unhand() {
        handing = false;
        forget.stop();
        card.hint = "";
        links.drop();
    }

    // Shows a conversation left of the list, or another one there.
    function read(key) {
        if (key === thread.wanted || key === thread.last)
            return;
        links.drop();
        card.conversation.clear();
        // What a search found is read as from the inbox, whatever is listed.
        thread.folder = card.searching || place.folder === "inbox" ? "" : place.folder;
        thread.wanted = key;
    }

    // Back to the list alone.
    function fold() {
        thread.wanted = "";
        links.drop();
        card.conversation.clear();
    }

    // pigeond wants it open or closed.
    function asked(wanted, number, at) {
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
            said = here;
            open = true;
            unreported = true;
            if (at)
                restore(at);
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
        onAsked: (wanted, number, at) => app.asked(wanted, number, at)
    }

    ListWatch {
        id: list

        session: session
    }

    StateWatch {
        id: state

        session: session
        // The mail is gone from view, so nothing stays open beside it.
        onCardChanged: if (card) {
            app.fold();
            app.endSearch();
            card.showKeys(false);
        }
    }

    AccountsWatch {
        id: accounts

        session: session
        onUpdated: app.dropRemoved()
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

    Links {
        id: links

        session: session
        texts: texts
        onSaid: words => app.tell(words)
        // The panel would cover the browser.
        onOpened: app.close()
        onCopied: address => {
            clipboard.text = address;
            clipboard.selectAll();
            clipboard.copy();
            app.tell("Address copied");
        }
    }

    Files {
        id: files

        session: session
        onSaid: words => app.tell(words)
        // The panel would cover the program that shows the file.
        onOpened: app.close()
    }

    function openFile(file) {
        if (!file)
            tell("There is no file here");
        else if (!file.opens)
            tell("Pigeon doesn't open this kind of file. Save it instead");
        else
            files.open(file.key, file.file);
    }

    Pictures {
        id: pictures

        session: session
        texts: texts
        onAsked: (question, again) => links.ask(question, again)
        onSaid: words => app.tell(words)
    }

    // Only to copy an address.
    TextEdit {
        id: clipboard

        visible: false
        textFormat: TextEdit.PlainText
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
        keys: state.keys
        full: state.card
        line: state.line
        onPressed: request => state.press(request)
        listed: list.loaded
        reading: thread.wanted !== ""
        openKey: thread.wanted ? thread.last || thread.wanted : ""
        conversation.rows: thread.messages
        conversation.head: thread.head
        conversation.cut: thread.head !== null && thread.more
        conversation.problem: thread.problem
        conversation.texts: texts
        found: search.found
        foundAnswered: search.answered
        searchPartial: [search.working, search.note, search.partial].filter(s => s !== "").join(" · ")
        searchProblem: search.problem
        searchRetry: search.retryable && !search.working
        searchWorking: search.working !== ""
        searchSkipped: search.note !== ""
        onServersWanted: search.ask()
        onMoreResultsWanted: search.loadMore()
        onOpenRequested: key => app.read(key)
        onBackRequested: app.fold()
        onFullClientRequested: app.handOver()
        onCloseRequested: app.close()
        onMoreWanted: list.loadMore()
        question: links.question
        onAnswered: yes => links.answer(yes)
        onOpenLinkRequested: link => link ? links.open(link.key, link.link) : app.tell("Select a link with Tab first")
        onCopyLinkRequested: link => link ? links.copy(link.key, link.link) : app.tell("Select a link with Tab first")
        onOpenFileRequested: file => app.openFile(file)
        onSaveFileRequested: file => file ? files.save(file.key, file.file) : app.tell("There is no file here")
        conversation.onOpenFileWanted: (key, file) => files.open(key, file)
        conversation.onSaveFileWanted: (key, file) => files.save(key, file)
        conversation.onCancelFileWanted: (key, file) => files.cancel(key, file)
        conversation.onLinkClicked: (key, link) => links.open(key, link)
        conversation.onPointedChanged: if (card.conversation.pointed)
            links.look(card.conversation.pointed.key, card.conversation.pointed.link)
        conversation.onInsideWanted: key => pictures.inside(key)
        conversation.onPictureWanted: (key, picture) => pictures.one(key, picture)
        conversation.onWebWanted: key => pictures.web(key)
        conversation.onBackOnline: pictures.retry()
    }
}
