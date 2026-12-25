// SPDX-License-Identifier: GPL-3.0-only
// Opening and closing.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 388
    height: 624

    PanelCase {
        name: "Open"

        function test_hello_and_watches() {
            compare(daemon.watching.panel.watch, "panel");
            compare(daemon.watching.accounts.watch, "accounts");
            compare(daemon.watching.list.folder, "inbox");
            compare(daemon.watching.list.new, true);
            compare(daemon.watching.list.limit, 50);
            verify(!app.open);
        }

        function test_says_once_when_it_is_on_screen() {
            openWithMail();
            verify(app.open);
            app.onScreen();
            compare(asked("panel.opened").length, 1);
            compare(asked("panel.opened")[0].serial, daemon.serial);
        }

        function test_close_data() {
            return [
                {
                    "tag": "Esc",
                    "key": Qt.Key_Escape
                },
                {
                    "tag": "q",
                    "key": Qt.Key_Q
                }
            ];
        }

        function test_close(data) {
            openWithMail();
            const serial = daemon.serial;
            keyClick(data.key);
            verify(!app.open);
            compare(asked("panel.closed").length, 1);
            compare(asked("panel.closed")[0].serial, serial);
        }

        function test_closed_while_the_connection_is_lost() {
            openWithMail();
            const serial = daemon.serial;
            daemon.drop();
            keyClick(Qt.Key_Escape);
            compare(asked("panel.closed").length, 0);
            daemon.connect();
            verify(!app.open);
            compare(asked("panel.closed").length, 1);
            compare(asked("panel.closed")[0].serial, serial);
        }

        function test_says_again_that_it_is_on_screen_after_a_lost_connection() {
            openWithMail();
            daemon.drop();
            daemon.connect();
            verify(app.open);
            compare(asked("panel.opened").length, 2);
        }

        function test_closed_by_pigeond() {
            openWithMail();
            daemon.setOpen(false);
            verify(!app.open);
            compare(asked("panel.closed").length, 0);
        }

        // Opened again without a close in between: it has to say so again.
        function test_asked_to_open_while_open() {
            openWithMail();
            daemon.open();
            compare(asked("panel.opened").length, 2);
        }

        function test_opens_on_the_top_of_the_list() {
            daemon.set("list", MadeUp.many(40));
            daemon.open();
            keyClick(Qt.Key_G, Qt.ShiftModifier);
            verify(!inbox.view.atYBeginning);
            keyClick(Qt.Key_Escape);
            daemon.open();
            compare(inbox.current, 0);
            verify(inbox.view.atYBeginning);
        }

        function test_card_keeps_the_keyboard_without_a_list() {
            daemon.problems = {
                "list": "Unlock your keyring"
            };
            daemon.tell("list");
            daemon.open();
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_Escape);
            verify(!app.open);
        }
    }
}
