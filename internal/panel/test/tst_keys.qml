// SPDX-License-Identifier: GPL-3.0-only
// The list's keys for moving.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Keys"

        function test_moving() {
            daemon.set("list", MadeUp.many(40));
            daemon.open();
            const page = Math.floor(inbox.view.height / inbox.rowHeight);
            const half = Math.floor(page / 2);
            const steps = [["j", Qt.Key_J, 0, 1], ["Down", Qt.Key_Down, 0, 2], ["k", Qt.Key_K, 0, 1], ["Up", Qt.Key_Up, 0, 0], ["Up at the top", Qt.Key_Up, 0, 0], ["Ctrl+d", Qt.Key_D, Qt.ControlModifier, half], ["Ctrl+u", Qt.Key_U, Qt.ControlModifier, 0], ["PgDn", Qt.Key_PageDown, 0, page], ["PgUp", Qt.Key_PageUp, 0, 0], ["G", Qt.Key_G, Qt.ShiftModifier, 39], ["j at the bottom", Qt.Key_J, 0, 39], ["g", Qt.Key_G, 0, 0]];
            for (const [name, key, modifiers, row] of steps) {
                keyClick(key, modifiers);
                compare(inbox.current, row, name);
                // The selected row is in view.
                const top = row * inbox.rowHeight - (inbox.view.contentY - inbox.view.originY);
                verify(top >= 0 && top + inbox.rowHeight <= inbox.view.height + 0.5, name + " leaves the row at " + top);
            }
        }

        function test_other_keys_do_nothing() {
            openWithMail();
            for (const [key, modifiers] of [[Qt.Key_A, 0], [Qt.Key_D, 0], [Qt.Key_J, Qt.ControlModifier], [Qt.Key_Q, Qt.AltModifier]])
                keyClick(key, modifiers);
            verify(app.open);
            compare(inbox.current, 0);
            compare(daemon.requests.length, 1); // panel.opened
        }

        function test_click_opens() {
            openWithMail();
            mouseClick(inbox, 100, inbox.rowHeight * 1.5);
            compare(inbox.selected, "c2");
            compare(daemon.watching.conversation.conversation, "c2");
            verify(app.open);
        }
    }
}
