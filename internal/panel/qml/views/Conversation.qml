// SPDX-License-Identifier: GPL-3.0-only
// The open conversation, left of the list. What the user looks at stays where it
// is, whatever arrives or loads: the view remembers the message at its top, and
// how far into it, and goes back there after every change.

import QtQuick
import "Theme.js" as Theme
import "Format.js" as Format

Item {
    id: view

    // The MessageRows of the watch, the oldest first.
    property var rows: []
    // Its ConversationRow, or null before it has arrived.
    property var head: null
    property string problem
    // There are older messages than the rows hold.
    property bool cut: false
    property var texts
    property var now: new Date()

    // The message at the top of the view, and how far below its start.
    property string anchor
    property real offset: 0
    // The unread message last jumped to.
    property string passed
    property alias flick: flick
    property alias messages: repeater
    readonly property int step: 60
    // How many messages unfold by themselves at most. Thousands of unread ones,
    // each asking for its text, would keep the panel busy for seconds.
    readonly property int most: 20
    // The link that the keys have selected and the one that is pointed at:
    // {key, link}, or null.
    property var selected: null
    property var hovered: null
    // The file that the keys have selected: {key, file}, or null. A link or a
    // file is selected, never both.
    property var selectedFile: null
    // The one whose address is shown, and that the keys open and copy: the one
    // pointed at or selected last.
    readonly property var pointed: hovered ?? selected
    // How much of the bottom the address takes.
    readonly property real addressRoom: box.visible ? box.height + box.anchors.margins : 0

    signal linkClicked(string key, int link)
    signal pictureWanted(string key, int picture)
    signal insideWanted(string key)
    signal webWanted(string key)
    signal openFileWanted(string key, int file)
    signal saveFileWanted(string key, int file)
    signal cancelFileWanted(string key, int file)
    // The server can be reached again.
    signal backOnline

    property bool wasOffline: false
    onHeadChanged: if (head?.online === false) {
        wasOffline = true;
    } else if (head && wasOffline) {
        wasOffline = false;
        backOnline();
    }

    // Where each row is, by its ID.
    property var positions: new Map()
    // Unread messages further down than what is being read.
    readonly property var ahead: {
        const after = Math.max(position(anchor), position(passed));
        return rows.filter((row, i) => row.unread && i > after).map(row => row.id);
    }

    // Another conversation is about to be shown.
    function clear() {
        selected = null;
        selectedFile = null;
        hovered = null;
        wasOffline = false;
        anchor = "";
        passed = "";
        offset = 0;
        entries.clear();
        texts.reset();
        flick.contentY = 0;
    }

    function position(key) {
        return positions.get(key) ?? -1;
    }

    function item(key) {
        for (let i = 0; i < repeater.count; i++) {
            if (repeater.itemAt(i)?.key === key)
                return repeater.itemAt(i);
        }
        return null;
    }

    function furthest() {
        return Math.max(0, column.height - flick.height);
    }

    // Takes note of where the user is.
    function capture() {
        for (let i = 0; i < repeater.count; i++) {
            const one = repeater.itemAt(i);
            if (one.y + one.height > flick.contentY + 1) {
                anchor = one.key;
                offset = flick.contentY - one.y;
                return;
            }
        }
    }

    // Goes back there, after something has changed in size.
    function restore() {
        const one = item(anchor);
        if (!one)
            return;
        flick.contentY = Math.max(0, Math.min(one.y + offset, furthest()));
    }

    function scroll(distance) {
        flick.contentY = Math.max(0, Math.min(flick.contentY + distance, furthest()));
        if (distance < 0)
            passed = "";
        capture();
    }

    function jump(key) {
        passed = key;
        anchor = key;
        offset = 0;
        restore();
    }

    // The links and files of the open messages, from the top.
    function targets() {
        let all = [];
        const place = item => item.mapToItem(flick.contentItem, 0, 0).y;
        for (let i = 0; i < repeater.count; i++) {
            const message = repeater.itemAt(i);
            if (!message.open)
                continue;
            for (const one of message.links()) {
                if (!all.some(a => a.key === message.key && a.link === one.link))
                    all.push({
                        "key": message.key,
                        "link": one.link,
                        "y": place(one.item) + one.at * one.item.height
                    });
            }
            for (const one of message.fileRows())
                all.push({
                    "key": message.key,
                    "file": one.file,
                    "opens": one.opens,
                    "y": place(one.item)
                });
        }
        return all;
    }

    // Selects the next link or file, or with -1 the one before, and brings it
    // into view.
    function stepTarget(by) {
        const all = targets();
        if (!all.length)
            return;
        let at = all.findIndex(a => selected ? a.key === selected.key && a.link === selected.link : a.key === selectedFile?.key && a.file === selectedFile?.file);
        if (at >= 0)
            at = (at + by + all.length) % all.length;
        else if (by > 0)
            at = Math.max(0, all.findIndex(a => a.y >= flick.contentY));
        else
            at = all.reduce((last, a, i) => a.y < flick.contentY + flick.height ? i : last, all.length - 1);
        const next = all[at];
        // Also where the mouse rests on another link.
        hovered = null;
        selected = next.link ? {
            "key": next.key,
            "link": next.link
        } : null;
        selectedFile = next.file ? {
            "key": next.key,
            "file": next.file
        } : null;
        if (next.y < flick.contentY || next.y > flick.contentY + flick.height - 60)
            scroll(next.y - flick.height / 3 - flick.contentY);
    }

    // The file that a key is for: the selected one, or else the first one in
    // view. {key, file, opens}, or null.
    function file() {
        const files = targets().filter(a => a.file);
        return files.find(a => a.key === selectedFile?.key && a.file === selectedFile?.file) ?? files.find(a => a.y >= flick.contentY && a.y < flick.contentY + flick.height) ?? null;
    }

    function act(action) {
        switch (action) {
        case "nextLink":
            return stepTarget(1);
        case "previousLink":
            return stepTarget(-1);
        case "down":
            return scroll(step);
        case "up":
            return scroll(-step);
        case "halfDown":
            return scroll(flick.height / 2);
        case "halfUp":
            return scroll(-flick.height / 2);
        case "pageDown":
            return scroll(flick.height - 40);
        case "pageUp":
            return scroll(40 - flick.height);
        case "nextUnread":
            if (ahead.length) {
                open(ahead[0]);
                jump(ahead[0]);
            }
        }
    }

    function open(key) {
        const state = texts.of(key);
        state.open = true;
        if (state.status === "" || state.status === "failed")
            texts.want(key);
    }

    function toggle(key) {
        const state = texts.of(key);
        if (state.open) {
            state.open = false;
            drop(key);
        } else {
            open(key);
        }
    }

    // What can't be seen any more can't be selected or pointed at.
    function drop(key) {
        if (selected?.key === key)
            selected = null;
        if (selectedFile?.key === key)
            selectedFile = null;
        if (hovered?.key === key)
            hovered = null;
    }

    function entry(row) {
        return {
            "key": row.id,
            "from": row.from || row.address || "Unknown sender",
            "address": row.address ?? "",
            "to": (row.to ?? []).join(", "),
            "time": Format.time(row.time, now),
            "unread": row.unread === true,
            "preview": row.preview ?? "",
            // As JSON, because a list in a ListModel becomes a model of its own.
            "files": JSON.stringify(row.files ?? [])
        };
    }

    // The message to stay at when the one at the top is gone: the next one that
    // is left, or else the one before.
    function neighbour(keep) {
        let at = 0;
        while (at < entries.count && entries.get(at).key !== anchor)
            at++;
        for (let i = at + 1; i < entries.count; i++) {
            if (keep.has(entries.get(i).key))
                return entries.get(i).key;
        }
        for (let i = Math.min(at, entries.count) - 1; i >= 0; i--) {
            if (keep.has(entries.get(i).key))
                return entries.get(i).key;
        }
        return "";
    }

    // Changes the model row by row, so that what is drawn stays.
    function sync() {
        positions = new Map(rows.map((row, i) => [row.id, i]));
        const first = entries.count === 0;
        // Once all is loaded, what is on screen is what has to stay, also where
        // the end of the conversation kept the view from going further down.
        if (!first && !texts.busy)
            capture();
        const wanted = rows.map(entry);
        const keep = new Set(wanted.map(w => w.key));
        // Found before the gone one is removed, and kept where it is on screen.
        if (!first && !keep.has(anchor)) {
            const key = neighbour(keep);
            const one = item(key);
            if (one) {
                anchor = key;
                offset = flick.contentY - one.y;
            }
        }
        for (let i = entries.count - 1; i >= 0; i--) {
            if (!keep.has(entries.get(i).key)) {
                drop(entries.get(i).key);
                entries.remove(i);
            }
        }
        const unread = rows.filter(row => row.unread);
        const added = [];
        // At first those from the first unread on are unfolded.
        const from = first && unread.length ? rows.indexOf(unread[0]) : 0;
        let room = most;
        for (let i = 0; i < entries.count; i++) {
            if (texts.of(entries.get(i).key).open)
                room--;
        }
        for (let i = 0; i < wanted.length; i++) {
            let j = i;
            while (j < entries.count && entries.get(j).key !== wanted[i].key)
                j++;
            if (j === entries.count) {
                // Unread messages are unfolded, and at first the newest if all
                // are read.
                const state = texts.of(wanted[i].key);
                if (!state.status) {
                    state.open = wanted[i].unread && i >= from && room > 0 || first && !unread.length && i === wanted.length - 1;
                    if (state.open)
                        room--;
                }
                entries.insert(i, wanted[i]);
                added.push(wanted[i].key);
            } else {
                if (j !== i)
                    entries.move(j, i, 1);
                entries.set(i, wanted[i]);
            }
        }
        if (!entries.count)
            return;
        if (first || !keep.has(anchor)) {
            const target = first ? (unread[0] ?? rows[rows.length - 1]).id : rows[0].id;
            anchor = target;
            passed = first ? target : "";
            offset = 0;
        }
        // The one the view opens at is fetched first, then those below it.
        const at = Math.max(0, position(anchor));
        for (const key of added.sort((a, b) => (position(a) < at) - (position(b) < at) || position(a) - position(b))) {
            if (texts.of(key).open)
                texts.want(key);
        }
        column.forceLayout();
        restore();
        // Pictures inside the emails are asked for again after a lost connection.
        for (let i = 0; i < repeater.count; i++) {
            if (repeater.itemAt(i).inside)
                insideWanted(repeater.itemAt(i).key);
        }
    }

    onRowsChanged: sync()
    onNowChanged: sync()

    // Back online, what failed is asked for again.
    readonly property bool online: head?.online === true
    onOnlineChanged: if (online)
        texts.retry()

    // Clicks stay here.
    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: top

        width: parent.width
        height: 48

        Label {
            x: 16
            anchors.verticalCenter: parent.verticalCenter
            width: (more.visible ? more.x - 10 : parent.width - 16) - x
            text: view.head ? view.head.subject || "(no subject)" : ""
            font.pixelSize: 16
            font.weight: Font.DemiBold
        }

        TextButton {
            id: more

            visible: view.ahead.length > 0
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            text: view.ahead.length + " more unread"
            onClicked: view.act("nextUnread")
        }
    }

    ListModel {
        id: entries
    }

    Flickable {
        id: flick

        anchors {
            top: top.bottom
            bottom: parent.bottom
            left: parent.left
            right: parent.right
            bottomMargin: Theme.radius
        }
        clip: true
        contentWidth: width
        contentHeight: column.height
        boundsBehavior: Flickable.StopAtBounds
        // By the wheel or a finger.
        onContentYChanged: if (moving) {
            view.capture();
            if (view.position(view.anchor) < view.position(view.passed))
                view.passed = "";
        }
        onHeightChanged: view.restore()

        Column {
            id: column

            width: flick.width
            onPositioningComplete: view.restore()
            onHeightChanged: view.restore()

            Item {
                visible: text.text !== ""
                width: parent.width
                height: 40

                Label {
                    id: text

                    x: 16
                    width: parent.width - 32
                    anchors.verticalCenter: parent.verticalCenter
                    text: view.cut ? "Older messages aren't shown" : view.head?.missing ?? ""
                    color: Theme.secondary
                }
            }

            Repeater {
                id: repeater

                model: entries

                delegate: Message {
                    width: column.width
                    textState: view.texts.of(key)
                    selected: view.selected?.key === key ? view.selected.link : 0
                    selectedFile: view.selectedFile?.key === key ? view.selectedFile.file : 0
                    onOpenFileWanted: file => view.openFileWanted(key, file)
                    onSaveFileWanted: file => view.saveFileWanted(key, file)
                    onCancelFileWanted: file => view.cancelFileWanted(key, file)
                    onLinkClicked: link => view.linkClicked(key, link)
                    onLinkHovered: link => view.hovered = link ? {
                        "key": key,
                        "link": link
                    } : null
                    onPictureWanted: picture => view.pictureWanted(key, picture)
                    onInsideWanted: view.insideWanted(key)
                    onWebWanted: view.webWanted(key)
                    onToggled: {
                        view.capture();
                        view.toggle(key);
                    }
                    onMoreWanted: {
                        view.capture();
                        view.texts.want(key);
                    }
                    onQuoteWanted: {
                        view.capture();
                        textState.quoteShown = true;
                    }
                }
            }
        }
    }

    // The real address of a link. Nothing here takes the pointer, so it can't
    // take the link from under it.
    Rectangle {
        id: box

        visible: address.text !== ""
        anchors {
            left: parent.left
            right: parent.right
            bottom: parent.bottom
            margins: 8
        }
        height: said.implicitHeight + 12
        radius: 6
        color: Theme.selected
        border.color: "#3a3737"

        Column {
            id: said

            x: 8
            y: 6
            width: parent.width - 16

            // Who would be asked, first: a long address can hide it. Its end
            // says whose it is.
            Label {
                visible: text !== "" && address.lineCount > 1
                width: parent.width
                text: view.pointed ? view.texts.of(view.pointed.key).sites[view.pointed.link] ?? "" : ""
                font.pixelSize: 11
                font.weight: Font.DemiBold
                elide: Text.ElideLeft
            }

            Label {
                id: address

                width: parent.width
                text: view.pointed ? view.texts.of(view.pointed.key).addresses[view.pointed.link] ?? "" : ""
                color: Theme.secondary
                font.pixelSize: 11
                wrapMode: Text.WrapAnywhere
                maximumLineCount: 4
            }
        }
    }

    Notice {
        anchors.fill: flick
        visible: title !== ""
        title: view.problem || (view.head && !view.rows.length ? "This conversation is gone" : "")
    }
}
