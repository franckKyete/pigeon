// SPDX-License-Identifier: GPL-3.0-only
// The folders and the account filter, over the list.

import QtQuick
import "Theme.js" as Theme

Rectangle {
    id: menu

    property var folders: []
    property var accounts: []
    // The account that is shown, or "" for all.
    property string filter
    // The folder that is shown, and its account.
    property string folder: "inbox"
    property string account
    property int current: 0

    signal folderChosen(string folder, string account, string name)
    signal accountChosen(string account)
    signal closed

    // What can be chosen, with the headings between.
    readonly property var entries: {
        const all = [
            {
                "kind": "folder",
                "label": "Inbox",
                "folder": "inbox",
                "account": "",
                "on": folder === "inbox"
            }
        ];
        const several = accounts.length > 1;
        if (several) {
            all.push({
                "kind": "heading",
                "label": "Accounts"
            });
            for (const a of [
                    {
                        "id": "",
                        "name": "All accounts"
                    }
                ].concat(accounts))
                all.push({
                    "kind": "account",
                    "label": a.name,
                    "account": a.id,
                    "on": filter === a.id
                });
        }
        for (const a of accounts) {
            // The inbox of one account is the inbox filtered by it.
            const own = folders.filter(f => f.account === a.id && f.role !== "inbox");
            if (filter && filter !== a.id || !own.length)
                continue;
            all.push({
                "kind": "heading",
                "label": several ? "Folders of " + a.name : "Folders"
            });
            for (const f of own)
                all.push({
                    "kind": "folder",
                    "label": f.name,
                    "folder": f.folder,
                    "account": f.account,
                    "on": folder === f.folder && account === f.account
                });
        }
        return all;
    }

    function choosable(index) {
        return index >= 0 && index < entries.length && entries[index].kind !== "heading";
    }

    function move(from, by) {
        for (let i = from + by; i >= 0 && i < entries.length; i += by) {
            if (choosable(i)) {
                current = i;
                view.positionViewAtIndex(i, ListView.Contain);
                return;
            }
        }
    }

    function choose(index) {
        if (!choosable(index))
            return;
        const entry = entries[index];
        if (entry.kind === "account")
            accountChosen(entry.account);
        else
            folderChosen(entry.folder, entry.account, entry.label);
    }

    // Starts at what is shown.
    function reset() {
        current = Math.max(0, entries.findIndex(e => e.kind === "folder" && e.on));
        view.positionViewAtIndex(current, ListView.Contain);
    }

    function act(action) {
        switch (action) {
        case "next":
            return move(current, 1);
        case "previous":
            return move(current, -1);
        case "first":
            return move(-1, 1);
        case "last":
            return move(entries.length, -1);
        case "open":
            return choose(current);
        case "close":
        case "folders":
            return closed();
        }
    }

    color: Theme.list

    // Clicks stay here.
    MouseArea {
        anchors.fill: parent
    }

    ListView {
        id: view

        anchors.fill: parent
        clip: true
        model: menu.entries.length
        boundsBehavior: Flickable.StopAtBounds

        delegate: Rectangle {
            id: row

            required property int index
            readonly property var entry: menu.entries[index] ?? ({})
            readonly property bool heading: entry.kind === "heading"

            width: ListView.view.width
            height: heading ? 34 : 30
            color: index === menu.current && !heading ? Theme.selected : "transparent"

            Rectangle {
                visible: row.entry.on === true
                x: 10
                y: 11
                width: 8
                height: 8
                radius: 4
                color: Theme.text
            }

            // Folder names come from the server.
            Label {
                x: row.heading ? 14 : 26
                width: parent.width - x - 14
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 7
                text: row.entry.label ?? ""
                color: row.heading ? Theme.secondary : Theme.text
                font.pixelSize: row.heading ? 11 : 13
            }

            MouseArea {
                anchors.fill: parent
                onClicked: menu.choose(row.index)
            }
        }
    }
}
