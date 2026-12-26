// SPDX-License-Identifier: GPL-3.0-only
// The list's keys, which follow aerc.

.pragma library

// action names what a key does in the list, or nothing.
function action(event) {
    if (event.modifiers & (Qt.AltModifier | Qt.MetaModifier))
        return "";
    if (event.modifiers & Qt.ControlModifier)
        return event.key === Qt.Key_D ? "halfDown" : event.key === Qt.Key_U ? "halfUp" : "";
    switch (event.key) {
    case Qt.Key_Escape:
        return "close";
    case Qt.Key_Return:
    case Qt.Key_Enter:
        return "open";
    case Qt.Key_Down:
        return "next";
    case Qt.Key_Up:
        return "previous";
    case Qt.Key_PageDown:
        return "pageDown";
    case Qt.Key_PageUp:
        return "pageUp";
    }
    // By the letter, so that the keyboard's layout counts. With Shift held it is a
    // capital.
    const letter = event.modifiers & Qt.ShiftModifier ? event.text.toUpperCase() : event.text;
    return {
        "q": "close",
        "c": "folders",
        "j": "next",
        "k": "previous",
        "x": "fullClient",
        "g": "first",
        "G": "last",
        "n": "nextResult",
        "N": "previousResult",
        "/": "search"
    }[letter] ?? "";
}
