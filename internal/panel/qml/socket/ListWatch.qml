// SPDX-License-Identifier: GPL-3.0-only
// The watch "list": the inbox, with new mail first.

import QtQuick

Watch {
    id: list

    readonly property int page: 50
    // pigeond lists no more than this.
    readonly property int most: 1000
    property int limit: page
    readonly property var sorted: rows.slice().sort((a, b) => (b.new === true) - (a.new === true) || (a.order < b.order ? 1 : a.order > b.order ? -1 : 0))

    function loadMore() {
        // Not while the last page is still on its way.
        if (more && rows.length >= limit && limit < most)
            limit = Math.min(limit + page, most);
    }

    function reset() {
        limit = page;
    }

    name: "list"
    fields: ({
            "folder": "inbox",
            "new": true,
            "limit": limit
        })
}
