// SPDX-License-Identifier: GPL-3.0-only
// The panel's keys, which follow aerc.

.pragma library

// The table of both views, in the order in which "?" lists them. "name" is what
// the preferences file calls an action, "keys" are its defaults and "fixed" the
// keys that can't be changed. pigeond has the same table, for the file, and a
// test compares them: it reads what is between the brackets as JSON.
var table = [
    {"view": "list", "action": "next", "name": "next", "label": "Next", "keys": ["j"], "fixed": ["Down"]},
    {"view": "list", "action": "previous", "name": "previous", "label": "Previous", "keys": ["k"], "fixed": ["Up"]},
    {"view": "list", "action": "halfDown", "name": "half_down", "label": "Half a page down", "keys": ["Ctrl+d"], "fixed": []},
    {"view": "list", "action": "halfUp", "name": "half_up", "label": "Half a page up", "keys": ["Ctrl+u"], "fixed": []},
    {"view": "list", "action": "pageDown", "name": "page_down", "label": "A page down", "keys": ["PgDn"], "fixed": []},
    {"view": "list", "action": "pageUp", "name": "page_up", "label": "A page up", "keys": ["PgUp"], "fixed": []},
    {"view": "list", "action": "first", "name": "first", "label": "First", "keys": ["g"], "fixed": []},
    {"view": "list", "action": "last", "name": "last", "label": "Last", "keys": ["G"], "fixed": []},
    {"view": "list", "action": "open", "name": "open", "label": "Open", "keys": [], "fixed": ["Enter"]},
    {"view": "list", "action": "back", "name": "back", "label": "Close", "keys": ["q"], "fixed": ["Esc"]},
    {"view": "list", "action": "search", "name": "search", "label": "Search all mail", "keys": ["/"], "fixed": []},
    {"view": "list", "action": "nextResult", "name": "next_result", "label": "Next search result", "keys": ["n"], "fixed": []},
    {"view": "list", "action": "previousResult", "name": "previous_result", "label": "Previous search result", "keys": ["N"], "fixed": []},
    {"view": "list", "action": "folders", "name": "folders", "label": "Folders and accounts", "keys": ["c"], "fixed": []},
    {"view": "list", "action": "fullClient", "name": "full_client", "label": "Open in the full client", "keys": ["x"], "fixed": []},
    {"view": "list", "action": "help", "name": "help", "label": "Show the keys", "keys": [], "fixed": ["?"]},
    {"view": "email", "action": "down", "name": "down", "label": "Scroll down", "keys": ["j"], "fixed": ["Down"]},
    {"view": "email", "action": "up", "name": "up", "label": "Scroll up", "keys": ["k"], "fixed": ["Up"]},
    {"view": "email", "action": "halfDown", "name": "half_down", "label": "Half a page down", "keys": ["Ctrl+d"], "fixed": []},
    {"view": "email", "action": "halfUp", "name": "half_up", "label": "Half a page up", "keys": ["Ctrl+u"], "fixed": []},
    {"view": "email", "action": "pageDown", "name": "page_down", "label": "A page down", "keys": ["PgDn"], "fixed": []},
    {"view": "email", "action": "pageUp", "name": "page_up", "label": "A page up", "keys": ["PgUp"], "fixed": []},
    {"view": "email", "action": "nextConversation", "name": "next_conversation", "label": "Next conversation", "keys": ["J"], "fixed": []},
    {"view": "email", "action": "previousConversation", "name": "previous_conversation", "label": "Previous conversation", "keys": ["K"], "fixed": []},
    {"view": "email", "action": "nextUnread", "name": "next_unread", "label": "Next unread message", "keys": ["n"], "fixed": []},
    {"view": "email", "action": "nextLink", "name": "next_link", "label": "Next link", "keys": ["Tab"], "fixed": []},
    {"view": "email", "action": "previousLink", "name": "previous_link", "label": "Previous link", "keys": ["Shift+Tab"], "fixed": []},
    {"view": "email", "action": "openLink", "name": "open_link", "label": "Open the link", "keys": ["Ctrl+l"], "fixed": []},
    {"view": "email", "action": "copyLink", "name": "copy_link", "label": "Copy the link", "keys": ["Ctrl+y"], "fixed": []},
    {"view": "email", "action": "openFile", "name": "open_file", "label": "Open the file", "keys": ["o"], "fixed": []},
    {"view": "email", "action": "saveFile", "name": "save_file", "label": "Save the file", "keys": ["S"], "fixed": []},
    {"view": "email", "action": "back", "name": "back", "label": "Back to the list", "keys": ["q"], "fixed": ["Esc"]},
    {"view": "email", "action": "search", "name": "search", "label": "Search all mail", "keys": ["/"], "fixed": []},
    {"view": "email", "action": "folders", "name": "folders", "label": "Folders and accounts", "keys": ["c"], "fixed": []},
    {"view": "email", "action": "fullClient", "name": "full_client", "label": "Open in the full client", "keys": ["x"], "fixed": []},
    {"view": "email", "action": "help", "name": "help", "label": "Show the keys", "keys": [], "fixed": ["?"]}
];

var words = ({})
words[Qt.Key_Escape] = "Esc";
words[Qt.Key_Return] = "Enter";
words[Qt.Key_Enter] = "Enter";
words[Qt.Key_Up] = "Up";
words[Qt.Key_Down] = "Down";
words[Qt.Key_Left] = "Left";
words[Qt.Key_Right] = "Right";
words[Qt.Key_PageUp] = "PgUp";
words[Qt.Key_PageDown] = "PgDn";
words[Qt.Key_Home] = "Home";
words[Qt.Key_End] = "End";
words[Qt.Key_Space] = "Space";
words[Qt.Key_Tab] = "Tab";
words[Qt.Key_Backtab] = "Shift+Tab";
words[Qt.Key_Backspace] = "Backspace";
words[Qt.Key_Delete] = "Delete";

// pressed names the key of an event as the table writes it.
function pressed(event) {
    if (event.modifiers & (Qt.AltModifier | Qt.MetaModifier))
        return "";
    if (event.modifiers & Qt.ControlModifier)
        return event.key >= Qt.Key_A && event.key <= Qt.Key_Z ? "Ctrl+" + String.fromCharCode(event.key).toLowerCase() : "";
    if (words[event.key])
        return words[event.key];
    // By the letter, so that the keyboard's layout counts. With Shift held it is a
    // capital.
    return event.modifiers & Qt.ShiftModifier ? event.text.toUpperCase() : event.text;
}

// The keys of one action: the fixed ones and those in use. inUse is what pigeond
// says, or null before it has, when the defaults count.
function of(entry, inUse) {
    return (inUse?.[entry.view]?.[entry.name] ?? entry.keys).concat(entry.fixed);
}

// action names what a key does in a view, or nothing.
function action(view, event, inUse) {
    const key = pressed(event);
    if (!key)
        return "";
    return table.find(e => e.view === view && of(e, inUse).includes(key))?.action ?? "";
}
