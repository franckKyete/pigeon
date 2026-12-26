// SPDX-License-Identifier: GPL-3.0-only
// The watch "conversation": the one that is open, or none.

import QtQuick

Watch {
    id: conversation

    // The conversation to show, or "" for none.
    property string wanted
    // The folder it is opened from, or "" for the inbox.
    property string folder
    // What is known of it as a whole, once it has arrived.
    readonly property var head: {
        const row = rows.find(r => r.id === "conversation");
        return row && row.asked === wanted ? row : null;
    }
    // Its messages, the oldest first.
    readonly property var messages: head ? rows.filter(r => r.id !== "conversation").sort((a, b) => a.order < b.order ? -1 : a.order > b.order ? 1 : 0) : []
    // Where its messages were last: after a lost connection, a conversation
    // that was joined with another one has to be asked for by that one.
    property string last

    name: "conversation"
    fields: folder ? ({
            "conversation": wanted,
            "folder": folder
        }) : ({
            "conversation": wanted
        })

    onWantedChanged: {
        last = "";
        problem = "";
    }
    onHeadChanged: if (head)
        last = head.conversation
    onProblemChanged: if (problem && last && last !== wanted)
        wanted = last
}
