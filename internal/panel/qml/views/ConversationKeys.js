// SPDX-License-Identifier: GPL-3.0-only
// The keys of an open conversation, which follow aerc.

.pragma library

// action names what a key does in an open conversation, or nothing.
function action(event) {
    if (event.modifiers & (Qt.AltModifier | Qt.MetaModifier))
        return "";
    if (event.modifiers & Qt.ControlModifier)
        return event.key === Qt.Key_D ? "halfDown" : event.key === Qt.Key_U ? "halfUp" : "";
    switch (event.key) {
    case Qt.Key_Escape:
        return "back";
    case Qt.Key_Down:
        return "down";
    case Qt.Key_Up:
        return "up";
    case Qt.Key_PageDown:
        return "pageDown";
    case Qt.Key_PageUp:
        return "pageUp";
    }
    const letter = event.modifiers & Qt.ShiftModifier ? event.text.toUpperCase() : event.text;
    return {
        "q": "back",
        "c": "folders",
        "j": "down",
        "k": "up",
        "J": "nextConversation",
        "K": "previousConversation",
        "n": "nextUnread",
        "/": "search",
        "x": "fullClient"
    }[letter] ?? "";
}
