// SPDX-License-Identifier: GPL-3.0-only
// Handing an email to the full client.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "FullClient"

        function handed() {
            return asked("conversation.open_full_client").map(r => r.conversation);
        }

        function says(words) {
            return texts().some(t => t === words);
        }

        function test_x_in_the_list_hands_over_the_selected_one() {
            openWithMail();
            keyClick(Qt.Key_J);
            daemon.handOff = "hold";
            keyClick(Qt.Key_X);
            compare(handed(), ["c2"]);
            verify(says("Opening in aerc…"));
            // The answer is waited for: another press asks nothing.
            keyClick(Qt.Key_X);
            compare(handed().length, 1);
            verify(app.open);
        }

        function test_without_a_selection_it_is_the_first_row() {
            openWithMail();
            keyClick(Qt.Key_X);
            compare(handed(), ["c1"]);
        }

        function test_the_panel_makes_room_once_it_is_open() {
            for (const result of ["real", "copy", "unknown"]) {
                daemon.handOff = {
                    "result": result
                };
                openWithMail();
                keyClick(Qt.Key_X);
                verify(!app.open, result);
                compare(asked("panel.closed").length > 0, true);
            }
        }

        function test_x_in_a_conversation() {
            openWithMail();
            read("c2", [MadeUp.message(1, "Harbour Books", 95)]);
            keyClick(Qt.Key_X);
            compare(handed(), ["c2"]);
            verify(!app.open);
        }

        function test_the_reason_is_shown_if_it_failed() {
            openWithMail();
            daemon.handOff = {
                "result": "not_opened",
                "reason": "aerc doesn't answer"
            };
            keyClick(Qt.Key_X);
            verify(app.open);
            verify(says("Couldn't open this email. aerc doesn't answer"));
            daemon.handOff = {
                "error": {
                    "kind": "not_found",
                    "text": "This conversation is gone"
                }
            };
            keyClick(Qt.Key_X);
            verify(says("Couldn't open this email. This conversation is gone"));
            // Gone once the panel is closed and opened again.
            keyClick(Qt.Key_Escape);
            daemon.open();
            verify(!texts().some(t => t.startsWith("Couldn't")));
        }

        function test_a_late_answer_closes_nothing() {
            openWithMail();
            daemon.handOff = "hold";
            keyClick(Qt.Key_X);
            keyClick(Qt.Key_Escape);
            daemon.open();
            verify(!texts().some(t => t.startsWith("Opening")));
            daemon.say({
                "id": daemon.held[0].id,
                "ok": {
                    "result": "real"
                }
            });
            verify(app.open);
        }

        function test_a_lost_connection_stops_the_waiting() {
            openWithMail();
            daemon.handOff = "hold";
            keyClick(Qt.Key_X);
            daemon.drop();
            verify(!texts().some(t => t.startsWith("Opening")));
            daemon.connect();
            daemon.handOff = {
                "result": "real"
            };
            keyClick(Qt.Key_X);
            compare(handed().length, 2);
        }

        function test_the_daemon_names_the_client() {
            openWithMail();
            daemon.set("panel", [
                {
                    "id": "panel",
                    "open": true,
                    "serial": daemon.serial,
                    "client": "your mail program"
                }
            ]);
            daemon.handOff = "hold";
            keyClick(Qt.Key_X);
            verify(says("Opening in your mail program…"));
        }

        function test_nothing_to_hand_over() {
            daemon.open();
            keyClick(Qt.Key_X);
            compare(handed(), []);
        }
    }
}
