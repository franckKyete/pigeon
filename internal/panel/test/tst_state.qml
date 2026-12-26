// SPDX-License-Identifier: GPL-3.0-only
// The card and the line that say what is wrong, the keys in use, and where the
// panel is.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "State"

        function test_a_full_card() {
            openWithMail();
            daemon.set("state", [MadeUp.locked]);
            verify(texts().includes("Your keyring is locked"));
            verify(texts().includes("Unlock your keyring. Pigeon goes on by itself afterwards"));
            // It lies over everything.
            mouseClick(harness, harness.width - 100, 80);
            verify(!app.card.reading);
            // Only leaving does something.
            for (const key of [Qt.Key_J, Qt.Key_C, Qt.Key_X, Qt.Key_Return])
                keyClick(key);
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            compare(inbox.current, 0);
            compare(daemon.requests.length, 1); // panel.opened
            verify(!app.card.choosing && !app.card.helping && !app.card.reading);
            keyClick(Qt.Key_Escape);
            verify(!app.open);
        }

        function test_a_full_card_closes_the_conversation() {
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            verify(app.card.reading);
            daemon.set("state", [MadeUp.noAccount]);
            verify(!app.card.reading);
            daemon.set("state", []);
            verify(!texts().includes("No account yet"));
        }

        function test_the_line() {
            openWithMail();
            const top = inbox.mapToItem(harness, 0, 0).y;
            daemon.set("state", [MadeUp.lines["sign-in"]]);
            verify(texts().includes(MadeUp.lines["sign-in"].text));
            verify(texts().includes("[AUTHENTICATIONFAILED] Invalid credentials"));
            verify(inbox.mapToItem(harness, 0, 0).y > top, "the line isn't above the list");
            daemon.set("state", []);
            waitForRendering(harness);
            compare(inbox.mapToItem(harness, 0, 0).y, top);
        }

        function test_its_button() {
            openWithMail();
            daemon.set("state", [MadeUp.lines.paused]);
            const button = all(app).find(i => i.text === "Resume" && i.clicked !== undefined);
            waitForRendering(harness);
            mouseClick(button);
            compare(asked("resume").length, 1);
        }

        function test_the_line_is_text() {
            openWithMail();
            const bad = "<img src=\"file:///etc/hostname\"> <b>x</b>";
            daemon.set("state", [MadeUp.line("problem", bad, {
                        "server": bad
                    })]);
            compare(texts().filter(t => t === bad).length, 2);
        }

        function test_own_keys() {
            daemon.set("state", [{
                        "id": "keys",
                        "list": {
                            "next": ["n"],
                            "back": []
                        },
                        "email": {}
                    }]);
            openWithMail();
            keyClick(Qt.Key_J);
            compare(inbox.current, 0); // replaced
            keyClick(Qt.Key_N);
            compare(inbox.current, 1);
            keyClick(Qt.Key_Down); // can't be changed
            compare(inbox.current, 2);
            keyClick(Qt.Key_Q);
            verify(app.open); // removed
            keyClick(Qt.Key_Escape);
            verify(!app.open);
        }

        // The keys that "?" lists, beside their labels.
        function listed() {
            const found = {};
            const list = app.card.help.entries;
            for (const one of list)
                found[one.label] = one.keys;
            return found;
        }

        function test_shows_the_keys_in_use() {
            daemon.set("state", [{
                        "id": "keys",
                        "list": {
                            "next": ["n", "Ctrl+n"],
                            "folders": []
                        },
                        "email": {}
                    }]);
            openWithMail();
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            verify(app.card.helping);
            compare(listed()["Next"], "n  Ctrl+n  Down");
            compare(listed()["Previous"], "k  Up");
            compare(listed()["Folders and accounts"], undefined);
            verify(texts().includes("n  Ctrl+n  Down"));
            // The list behind doesn't move.
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_Return);
            compare(inbox.current, 0);
            verify(!app.card.reading);
            keyClick(Qt.Key_Escape);
            verify(!app.card.helping && app.open);
        }

        function test_shows_the_keys_of_an_open_email() {
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            compare(listed()["Next conversation"], "J");
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            verify(!app.card.helping && app.card.reading);
        }

        function test_says_where_it_is() {
            daemon.set("folders", MadeUp.folders());
            daemon.data["list Committee"] = MadeUp.inbox();
            openWithMail();
            wait(0);
            compare(asked("panel.place").length, 0); // at the start
            app.showAccount("2");
            app.show("Committee", "2", "Committee");
            keyClick(Qt.Key_Return);
            tryVerify(() => asked("panel.place").length > 0);
            const last = asked("panel.place").pop();
            compare(last.serial, daemon.serial);
            compare([last.folder, last.account, last.name, last.filter], ["Committee", "2", "Committee", "2"]);
            compare(last.conversation, "c1");
            const before = asked("panel.place").length;
            keyClick(Qt.Key_Escape);
            tryVerify(() => asked("panel.place").length > before);
            const back = asked("panel.place").pop();
            compare(back.conversation, "");
            verify(back.number > last.number);
        }

        // As after a crash, or a popup's "Open".
        function test_opens_at_a_place() {
            daemon.set("folders", MadeUp.folders());
            daemon.set("accounts", MadeUp.accounts);
            daemon.set("list", MadeUp.inbox());
            daemon.data["list Committee"] = MadeUp.inbox().slice(1, 3);
            daemon.conversations["c3"] = {
                "messages": MadeUp.talk()
            };
            daemon.setOpen(true, {
                "folder": "Committee",
                "account": "2",
                "name": "Committee",
                "filter": "2",
                "conversation": "c3"
            });
            app.onScreen();
            compare(daemon.watching.list.folder, "Committee");
            compare(app.filter, "2");
            compare(daemon.watching.conversation.conversation, "c3");
            compare(daemon.watching.conversation.folder, "Committee");
            verify(app.card.reading);
            compare(inbox.selected, "c3");
            compare(asked("panel.opened").length, 1);
        }

        function test_drops_a_removed_account_data() {
            return [
                {
                    "tag": "filter",
                    "at": {
                        "filter": "2"
                    }
                },
                {
                    "tag": "folder",
                    "at": {
                        "folder": "Committee",
                        "account": "2",
                        "name": "Committee"
                    }
                }
            ];
        }

        // An account that is gone is neither filtered by nor listed, whether it
        // goes while the panel is open or was gone when the panel comes back.
        function test_drops_a_removed_account(data) {
            const left = [MadeUp.accounts[0]];
            function usual() {
                compare(app.filter, "");
                compare(daemon.watching.list.folder, "inbox");
                compare(daemon.watching.list.account, undefined);
            }
            daemon.set("accounts", MadeUp.accounts);
            daemon.setOpen(true, data.at);
            app.onScreen();
            compare(app.filter || app.place.account, "2");
            daemon.set("accounts", left);
            usual();
            // Gone before the panel is told where it was.
            daemon.setOpen(true, data.at);
            usual();
            // And the accounts arrive after that.
            harness.destroy();
            init();
            daemon.problems = {
                "accounts": "Pigeon is still starting"
            };
            daemon.tell("accounts");
            daemon.setOpen(true, data.at);
            daemon.problems = {};
            daemon.set("accounts", left);
            usual();
        }

        function test_opens_at_a_conversation_of_the_inbox() {
            openWithMail();
            keyClick(Qt.Key_Escape);
            daemon.conversations["c2"] = {
                "messages": MadeUp.talk()
            };
            daemon.setOpen(true, {
                "conversation": "c2"
            });
            verify(app.card.reading);
            compare(inbox.selected, "c2");
            compare(daemon.watching.list.folder, "inbox");
            // And the next opening shows the list.
            keyClick(Qt.Key_Escape);
            keyClick(Qt.Key_Escape);
            daemon.open();
            verify(!app.card.reading);
        }
    }
}
