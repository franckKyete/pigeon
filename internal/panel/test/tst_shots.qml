// SPDX-License-Identifier: GPL-3.0-only
// One picture for each view and important state. views_test.go compares them.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 388
    height: 624

    PanelCase {
        name: "Shots"

        function shot(name) {
            waitForRendering(harness);
            grabImage(harness).save(name + ".png");
        }

        function test_list() {
            openWithMail();
            shot("list");
        }

        function test_list_moved() {
            daemon.set("accounts", [MadeUp.accounts[0]]);
            daemon.set("list", MadeUp.many(40));
            daemon.open();
            keyClick(Qt.Key_PageDown);
            keyClick(Qt.Key_PageDown);
            shot("list-moved");
        }

        function test_hostile() {
            // Without other scripts: only Inter is there when pictures are drawn.
            daemon.set("list", MadeUp.hostile().filter(row => row.id !== "h4"));
            daemon.open();
            shot("list-hostile");
        }

        function test_empty() {
            daemon.set("accounts", MadeUp.accounts);
            daemon.open();
            shot("empty");
        }

        function test_no_account() {
            daemon.open();
            shot("no-account");
        }

        function test_locked() {
            daemon.problems = {
                "list": "Unlock your keyring. Pigeon goes on by itself afterwards"
            };
            daemon.tell("list");
            daemon.open();
            shot("locked");
        }
    }
}
