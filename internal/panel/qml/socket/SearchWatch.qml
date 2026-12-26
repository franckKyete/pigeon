// SPDX-License-Identifier: GPL-3.0-only
// The watch "search": what is typed, and what it finds.

import QtQuick

Watch {
    id: search

    // What to search for, or "" for nothing.
    property string wanted
    readonly property int page: 50
    // pigeond lists no more than this.
    readonly property int most: 1000
    property int limit: page
    // The results, newest first. Those of the query before stay until the ones
    // of this query arrive, so that the list doesn't flicker while typing.
    property var found: []
    property string note
    property string partial
    property bool answered: false

    function loadMore() {
        // Not while the last page is still on its way.
        if (more && answered && found.length >= limit && limit < most)
            limit = Math.min(limit + page, most);
    }

    name: "search"
    fields: ({
            "query": wanted,
            "limit": limit
        })

    onWantedChanged: {
        limit = page;
        problem = "";
        note = "";
        partial = "";
        answered = false;
        if (!wanted)
            found = [];
    }
    onUpdated: {
        const head = rows.find(r => r.id === "search");
        if (!wanted || head?.asked !== wanted)
            return;
        found = rows.filter(r => r.id !== "search").sort((a, b) => a.order < b.order ? 1 : a.order > b.order ? -1 : 0);
        note = head.note ?? "";
        partial = head.partial ?? "";
        answered = true;
    }
    onProblemChanged: if (problem)
        found = []
}
