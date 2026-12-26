// SPDX-License-Identifier: GPL-3.0-only
// The folders, the account filter and the older messages of a conversation.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Folders"

        readonly property var card: app?.card

        function opened() {
            daemon.set("folders", MadeUp.folders());
            openWithMail();
        }

        // The words of what the menu offers.
        function offered() {
            return card.menu.entries.map(e => e.label);
        }

        // Moves to an entry of the menu and takes it.
        function choose(label) {
            const wanted = offered().lastIndexOf(label);
            verify(wanted >= 0, label + " in " + offered());
            // Bounded, so that a key that does nothing fails the test.
            for (let i = 0; i < card.menu.entries.length && card.menu.current !== wanted; i++)
                keyClick(card.menu.current < wanted ? Qt.Key_J : Qt.Key_K);
            compare(card.menu.current, wanted);
            keyClick(Qt.Key_Return);
        }

        function test_c_and_the_heading_show_them() {
            opened();
            keyClick(Qt.Key_C);
            verify(card.choosing);
            compare(offered(), ["Inbox", "Accounts", "All accounts", "Personal", "Harbour Club", "Folders of Personal", "Sent", "Trash", "Projects", "Folders of Harbour Club", "Sent", "Committee/<b>Minutes</b>"]);
            verify(texts().includes("Committee/<b>Minutes</b>"));
            // One step back: the list, not closed.
            keyClick(Qt.Key_Escape);
            verify(!card.choosing);
            verify(app.open);
            waitForRendering(harness);
            mouseClick(harness, harness.width - 360, 24);
            verify(card.choosing);
            mouseClick(harness, harness.width - 360, 24);
            verify(!card.choosing);
        }

        function test_one_account_has_no_filter() {
            daemon.set("folders", MadeUp.folders());
            daemon.set("accounts", [MadeUp.accounts[0]]);
            daemon.open();
            keyClick(Qt.Key_C);
            compare(offered(), ["Inbox", "Folders", "Sent", "Trash", "Projects"]);
        }

        function test_a_folder_is_listed() {
            opened();
            daemon.data["list Projects"] = [MadeUp.row("p1", ["Ada"], "Plans", 5)];
            keyClick(Qt.Key_C);
            choose("Projects");
            verify(!card.choosing);
            compare(daemon.watching.list.folder, "Projects");
            compare(daemon.watching.list.account, "1");
            compare(daemon.watching.list["new"], undefined);
            compare(drawn(), ["p1"]);
            verify(texts().includes("Projects · Personal"));
            // Its conversations are asked for with the folder.
            keyClick(Qt.Key_Return);
            compare(daemon.watching.conversation.folder, "Projects");
            // From there too, and leaving ends the conversation.
            keyClick(Qt.Key_C);
            verify(card.choosing);
            choose("Inbox");
            compare(daemon.watching.list.folder, "inbox");
            compare(daemon.watching.conversation.conversation, "");
            compare(drawn().length, 7);
        }

        function test_what_is_missing_is_said() {
            opened();
            daemon.data["list Trash"] = [{
                    "id": "folder",
                    "note": "Loading older mail…"
                }];
            app.show("Trash", "1", "Trash");
            compare(drawn(), []);
            verify(texts().includes("Loading older mail…"));
            verify(!texts().includes("Nothing in this folder"));
            daemon.set("list Trash", []);
            daemon.data["list Trash"] = [];
            daemon.tell("list");
            verify(texts().includes("Nothing in this folder"));
        }

        function test_the_filter_is_forgotten_on_closing() {
            opened();
            keyClick(Qt.Key_C);
            choose("Harbour Club");
            compare(daemon.watching.list.account, "2");
            compare(daemon.watching.list.folder, "inbox");
            verify(texts().includes("Inbox · Harbour Club"));
            compare(inbox.view.model.get(0).account, "");
            keyClick(Qt.Key_C);
            verify(!offered().includes("Folders of Personal"));
            keyClick(Qt.Key_Escape);
            keyClick(Qt.Key_Escape);
            verify(!app.open);
            compare(daemon.watching.list.account, undefined);
            daemon.open();
            verify(texts().includes("Inbox"));
        }

        function test_another_account_leaves_its_folder() {
            opened();
            app.show("Projects", "1", "Projects");
            app.showAccount("2");
            compare(daemon.watching.list.folder, "inbox");
            compare(daemon.watching.list.account, "2");
        }

        function test_a_long_folder_moves_on() {
            opened();
            const rows = [];
            for (let i = 0; i < 1600; i++)
                rows.push(MadeUp.row("r" + String(i).padStart(4, "0"), ["Ada"], "Subject " + i, i + 1, {}));
            daemon.data["list Sent"] = rows;
            app.show("Sent", "1", "Sent");
            for (let i = 0; i < 25 && !daemon.watching.list.skip; i++)
                keyClick(Qt.Key_G, Qt.ShiftModifier);
            compare(daemon.watching.list.limit, 1000);
            compare(daemon.watching.list.skip, 500);
            compare(drawn()[0], "r0500");
            // And back.
            keyClick(Qt.Key_G);
            compare(daemon.watching.list.skip, undefined);
            compare(drawn()[0], "r0000");
        }

        function test_older_messages_on_their_way() {
            opened();
            read("c1", [MadeUp.message(1, "Mara Lind", 3)], {
                "m1": [[MadeUp.paragraph("Hello")]]
            }, {
                "missing": "Looking for older messages…"
            });
            verify(texts().includes("Looking for older messages…"));
            daemon.setConversation("c1", {
                "messages": [MadeUp.message(2, "Jonas Weber", 90), MadeUp.message(1, "Mara Lind", 3)]
            });
            verify(!texts().includes("Looking for older messages…"));
            compare(conversation.messages.count, 2);
        }
    }
}
