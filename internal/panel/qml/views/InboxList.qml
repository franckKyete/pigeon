// SPDX-License-Identifier: GPL-3.0-only
// The rows of the inbox, and which one is selected.

import QtQuick
import "Theme.js" as Theme
import "Format.js" as Format

Rectangle {
    id: list

    // Sorted, with new mail first.
    property var rows: []
    property var accounts: []
    property var now: new Date()
    property int current: 0
    // The selected conversation, so that it stays selected when others arrive.
    property string selected
    readonly property int rowHeight: 58
    readonly property int count: entries.count
    property alias view: view

    // There are rows before the first one.
    property bool skipped: false

    // The conversation of the row that is marked.
    function selection() {
        return current < entries.count ? entries.get(current).key : "";
    }

    // Where a conversation is listed, or -1.
    function indexOf(key) {
        for (let i = 0; i < entries.count; i++) {
            if (entries.get(i).key === key)
                return i;
        }
        return -1;
    }

    signal moreWanted
    signal earlierWanted
    // The user wants to read a conversation.
    signal opened(string key)

    function reset() {
        selected = "";
        current = 0;
        view.positionViewAtBeginning();
    }

    function select(index) {
        if (!entries.count)
            return;
        current = Math.max(0, Math.min(index, entries.count - 1));
        selected = entries.get(current).key;
        view.forceLayout();
        if (current === 0)
            view.positionViewAtBeginning();
        else
            view.positionViewAtIndex(current, ListView.Contain);
        if (current >= entries.count - 10)
            moreWanted();
        if (current < 10 && skipped)
            earlierWanted();
    }

    function open(index) {
        if (index >= entries.count)
            return;
        select(index);
        opened(selected);
    }

    // The selected conversation is this one now. Its row may arrive later.
    function follow(key) {
        selected = key;
        const at = indexOf(key);
        if (at >= 0)
            current = at;
    }

    function act(action) {
        if (action === "open")
            return open(current);
        const page = Math.max(1, Math.floor(view.height / rowHeight));
        const half = Math.max(1, Math.floor(page / 2));
        select({
            "next": current + 1,
            "previous": current - 1,
            "halfDown": current + half,
            "halfUp": current - half,
            "pageDown": current + page,
            "pageUp": current - page,
            "first": 0,
            "last": entries.count - 1
        }[action]);
    }

    function entry(row, earlier) {
        const names = accounts.length > 1;
        return {
            "key": row.id,
            "from": Format.senders(row.senders),
            "subject": row.subject || "(no subject)",
            "time": Format.time(row.time, now),
            "account": names ? accounts.find(a => a.id === row.account)?.name ?? "" : "",
            "unread": row.unread,
            "earlier": earlier
        };
    }

    // Changes the model row by row, so that the view doesn't jump.
    function sync() {
        const top = view.atYBeginning;
        const before = current;
        const seen = visible && inView(current);
        const wanted = rows.map((row, i) => entry(row, i > 0 && !row.new && rows[i - 1].new === true));
        const keep = new Set(wanted.map(w => w.key));
        for (let i = entries.count - 1; i >= 0; i--) {
            if (!keep.has(entries.get(i).key))
                entries.remove(i);
        }
        for (let i = 0; i < wanted.length; i++) {
            let j = i;
            while (j < entries.count && entries.get(j).key !== wanted[i].key)
                j++;
            if (j === entries.count) {
                entries.insert(i, wanted[i]);
            } else {
                if (j !== i)
                    entries.move(j, i, 1);
                entries.set(i, wanted[i]);
            }
        }
        const at = wanted.findIndex(w => w.key === selected);
        current = at >= 0 ? at : Math.max(0, Math.min(current, entries.count - 1));
        if (at < 0 && selected && entries.count)
            selected = entries.get(current).key;
        view.forceLayout();
        // Not where the rows before have just arrived: the view stays.
        if (top && !skipped)
            view.positionViewAtBeginning();
        // A selected row that was in view stays there, whatever arrives above it.
        if (seen && at > before && !inView(current))
            view.positionViewAtIndex(current, ListView.Contain);
    }

    function inView(index) {
        const row = view.itemAtIndex(index);
        return row !== null && row.y >= view.contentY && row.y + row.height <= view.contentY + view.height + 0.5;
    }

    onRowsChanged: sync()
    onAccountsChanged: sync()
    onNowChanged: sync()
    color: Theme.list

    ListModel {
        id: entries
    }

    ListView {
        id: view

        anchors.fill: parent
        clip: true
        model: entries
        boundsBehavior: Flickable.StopAtBounds
        onContentYChanged: {
            if (contentHeight > height && contentY - originY + height > contentHeight - 4 * list.rowHeight)
                list.moreWanted();
            if (list.skipped && moving && contentY - originY < 4 * list.rowHeight)
                list.earlierWanted();
        }

        delegate: InboxRow {
            required property int index
            required property string key

            width: ListView.view.width
            height: list.rowHeight + (earlier ? lineHeight : 0)
            selected: index === list.current
            onClicked: list.open(index)
        }
    }
}
