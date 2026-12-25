// SPDX-License-Identifier: GPL-3.0-only
// What the panel keeps about one message of the open conversation.

import QtQuick

QtObject {
    // Unfolded, so that its text is shown.
    property bool open: false
    property bool quoteShown: false
    // "": not asked for, "waiting", "done" or "failed".
    property string status
    property var blocks: []
    // How many parts the text has, and how many are here.
    property int parts: 0
    property int loaded: 0
    property int quoted: 0
    property bool unreadable: false
    property string error
}
