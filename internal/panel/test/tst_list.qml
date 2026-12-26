// SPDX-License-Identifier: GPL-3.0-only
// What the list shows, and that it stays right.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "List"

        function test_both_accounts_with_new_mail_above() {
            openWithMail();
            compare(drawn(), ["c1", "c2", "c3", "c4", "c5", "c6", "c7"]);
            const model = inbox.view.model;
            for (let i = 0; i < model.count; i++)
                compare(model.get(i).earlier, i === 2, "row " + i);
            compare(model.get(0).account, "Personal");
            compare(model.get(1).account, "Harbour Club");
            verify(texts().includes("Earlier"));
            verify(texts().includes("Jonas Weber, me, Priya Nair"));
        }

        function test_no_line_without_new_mail_or_without_old() {
            daemon.set("list", MadeUp.many(3));
            daemon.open();
            verify(!texts().includes("Earlier"));
            daemon.set("list", [MadeUp.row("a", ["A"], "a", 1, {
                    "new": true
                })]);
            verify(!texts().includes("Earlier"));
        }

        function test_one_account_is_not_named() {
            daemon.set("accounts", [MadeUp.accounts[0]]);
            daemon.set("list", MadeUp.many(1));
            daemon.open();
            verify(!texts().includes("Personal"));
        }

        function test_times() {
            openWithMail();
            const model = inbox.view.model;
            compare(model.get(0).time, "15:26");
            compare(model.get(3).time, "13 Mar");
            compare(model.get(6).time, "14 Nov 2025");
        }

        function test_changes_live() {
            openWithMail();
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_J);
            compare(inbox.selected, "c3");
            const late = MadeUp.row("c8", ["Ada"], "Just now", 1, {
                "new": true,
                "unread": true
            });
            daemon.change("list", [late], ["c2"]);
            compare(drawn(), ["c8", "c1", "c3", "c4", "c5", "c6", "c7"]);
            compare(inbox.selected, "c3");
            compare(inbox.current, 2);
            // The selected one goes: the next one in its place is selected.
            daemon.change("list", [], ["c3"]);
            compare(inbox.selected, "c4");
            // An answer moves a conversation up.
            daemon.change("list", [MadeUp.row("c7", ["Green Grocer"], "Re: This week's box", 0, {
                    "new": true
                })], []);
            compare(drawn(), ["c7", "c8", "c1", "c4", "c5", "c6"]);
        }

        function test_new_mail_is_in_view_at_the_top() {
            daemon.set("list", MadeUp.many(30));
            daemon.open();
            daemon.change("list", [MadeUp.row("z", ["Ada"], "Just now", 0, {})], []);
            compare(drawn()[0], "z");
            verify(inbox.view.atYBeginning);
        }

        function test_loads_more_on_scrolling() {
            daemon.set("list", MadeUp.many(120));
            daemon.open();
            compare(inbox.count, 50);
            keyClick(Qt.Key_G, Qt.ShiftModifier);
            compare(daemon.watching.list.limit, 100);
            compare(inbox.count, 100);
            // With the wheel, too.
            inbox.view.positionViewAtEnd();
            tryCompare(inbox, "count", 120);
            keyClick(Qt.Key_G, Qt.ShiftModifier);
            compare(daemon.watching.list.limit, 150);
            compare(inbox.current, 119);
            keyClick(Qt.Key_Escape);
            compare(daemon.watching.list.limit, 50);
        }

        function test_complete_again_after_a_lost_connection() {
            openWithMail();
            daemon.drop();
            compare(inbox.count, 7); // what was there stays
            daemon.data.list = MadeUp.inbox().slice(1).concat([MadeUp.row("c9", ["Ada"], "While away", 60 * 24 * 200, {})]);
            daemon.connect();
            compare(drawn(), ["c2", "c3", "c4", "c5", "c6", "c7", "c9"]);
            compare(daemon.watching.panel.watch, "panel");
        }

        function test_what_the_card_says_instead() {
            daemon.open();
            // Without an account the card says so, from the watch "state".
            verify(!texts().includes("No mail in the inbox"));
            daemon.set("accounts", MadeUp.accounts);
            verify(texts().includes("No mail in the inbox"));
            daemon.problems = {
                "list": "Unlock your keyring. Pigeon goes on by itself afterwards"
            };
            daemon.tell("list");
            verify(texts().includes("Unlock your keyring. Pigeon goes on by itself afterwards"));
            // It asks again by itself.
            daemon.problems = {};
            daemon.data.list = MadeUp.many(2);
            tryCompare(inbox, "count", 2, 5000);
            verify(!texts().some(t => t.startsWith("Unlock")));
        }
    }
}
