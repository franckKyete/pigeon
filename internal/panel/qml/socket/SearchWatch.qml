// SPDX-License-Identifier: GPL-3.0-only
// The watch "search": what is typed, and what it finds here and, after Enter, on
// the servers.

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
    // What the servers were last asked for, and how often it was asked again.
    property string submitted
    property int attempt: 0
    property string note
    property string partial
    property string working
    property bool retryable: false
    property bool answered: false

    // Asks the servers too, or again.
    function ask() {
        if (!wanted)
            return;
        if (submitted === wanted)
            attempt++;
        else
            submitted = wanted;
    }

    function loadMore() {
        // Not while the last page is still on its way.
        // Several messages of a server can be one conversation, so fewer rows
        // than the limit can have more behind them.
        const asked = submitted === wanted && !working;
        if (more && answered && (found.length >= limit || asked) && limit < most)
            limit = Math.min(limit + page, most);
    }

    name: "search"
    fields: ({
            "query": wanted,
            "limit": limit,
            "servers": submitted !== "" && submitted === wanted,
            "retry": attempt
        })

    onWantedChanged: {
        submitted = "";
        attempt = 0;
        working = "";
        retryable = false;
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
        working = head.working ?? "";
        retryable = head.retry === true;
        answered = true;
    }
    onProblemChanged: if (problem)
        found = []
}
