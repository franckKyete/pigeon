// SPDX-License-Identifier: GPL-3.0-only
// The watch "list": the inbox, with new mail first, or one folder.

import QtQuick

Watch {
    id: list

    readonly property int page: 50
    // pigeond lists no more than this at once. Further back, the rows move on.
    readonly property int most: 1000
    readonly property int step: 500
    // What is listed, set all at once so that pigeond is never asked for half of
    // it: the folder or "inbox", the account or "" for all, how many rows and how
    // many are left out before them.
    property var view: ({
            "folder": "inbox",
            "account": "",
            "limit": page,
            "skip": 0
        })
    readonly property var sorted: rows.filter(row => row.id !== "folder").sort((a, b) => (b.new === true) - (a.new === true) || (a.order < b.order ? 1 : a.order > b.order ? -1 : 0))
    // What is missing from a folder, or still on its way.
    readonly property string note: rows.find(row => row.id === "folder")?.note ?? ""

    function ask(changes) {
        view = Object.assign({}, view, changes);
    }

    // Shows another folder or another account.
    function show(folder, account) {
        if (folder === view.folder && account === view.account)
            return;
        byId = new Map();
        rows = [];
        loaded = false;
        more = false;
        ask({
            "folder": folder,
            "account": account,
            "limit": page,
            "skip": 0
        });
    }

    function loadMore() {
        // Not while the last page is still on its way.
        if (!more || sorted.length < view.limit)
            return;
        if (view.limit < most)
            ask({
                "limit": Math.min(view.limit + page, most)
            });
        else
            ask({
                "skip": view.skip + step
            });
    }

    function loadEarlier() {
        // Not while the rows moved to are still on their way.
        if (view.skip > 0 && loaded)
            ask({
                "skip": Math.max(0, view.skip - step)
            });
    }

    function reset() {
        if (view.limit !== page || view.skip)
            ask({
                "limit": page,
                "skip": 0
            });
    }

    name: "list"
    fields: {
        const fields = {
            "folder": view.folder,
            "limit": view.limit
        };
        if (view.folder === "inbox")
            fields["new"] = true;
        if (view.account)
            fields["account"] = view.account;
        if (view.skip)
            fields["skip"] = view.skip;
        return fields;
    }
}
