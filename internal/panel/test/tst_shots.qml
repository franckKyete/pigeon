// SPDX-License-Identifier: GPL-3.0-only
// One picture for each view and important state. views_test.go compares them.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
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
            daemon.set("state", [MadeUp.noAccount]);
            daemon.open();
            shot("no-account");
        }

        function test_attachments() {
            const files = [{
                    "file": 1,
                    "name": "Minutes of the spring meeting of the harbour club, with everything that was decided.pdf",
                    "size": 1400000,
                    "opens": true
                }, {
                    "file": 2,
                    "name": "boat-plan.png",
                    "size": 84000,
                    "opens": true,
                    "fetching": true,
                    "percent": 42
                }, {
                    "file": 3,
                    "name": "tide-tables.pdf .exe",
                    "size": 512
                }];
            read("c1", [MadeUp.message(1, "Mara Lind", 4, {
                        "files": files
                    })], {
                "m1": [[MadeUp.paragraph("Here are the files.")]]
            });
            keyClick(Qt.Key_Tab);
            shot("attachments");
        }

        function test_could_not_open() {
            daemon.handOff = {
                "result": "not_opened",
                "reason": "aerc has no account called \"Personal\". Set its name in aerc with pigeon account set ACCOUNT client_name=NAME"
            };
            openWithMail();
            keyClick(Qt.Key_X);
            shot("could-not-open");
        }

        function test_locked() {
            daemon.problems = {
                "list": "Unlock your keyring. Pigeon goes on by itself afterwards"
            };
            daemon.tell("list");
            daemon.set("state", [MadeUp.locked]);
            daemon.open();
            shot("locked");
        }

        function test_search() {
            openWithMail();
            daemon.searches.walk = {
                "rows": MadeUp.inbox().slice(2, 6)
            };
            keyClick("/");
            for (const c of "walk")
                keyClick(c);
            keyClick(Qt.Key_Down);
            keyClick(Qt.Key_Return);
            shot("search");
        }

        function test_search_empty() {
            openWithMail();
            keyClick("/");
            // A field that blinks would differ.
            app.card.search.leave();
            shot("search-empty");
        }

        // One picture for each problem of the line above the list.
        function test_problem_lines() {
            openWithMail();
            for (const name in MadeUp.lines) {
                daemon.set("state", [MadeUp.lines[name]]);
                shot("line-" + name);
            }
        }

        function test_keys() {
            openWithMail();
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            shot("keys");
        }

        function reading(messages, texts, head) {
            openWithMail();
            read("c1", messages, texts, Object.assign({
                "subject": "Harbour walk on Saturday"
            }, head));
        }

        function test_conversation() {
            reading(MadeUp.talk(), MadeUp.talkTexts());
            shot("conversation");
        }

        function test_conversation_unfolded_read() {
            reading(MadeUp.talk(), MadeUp.talkTexts());
            conversation.open("m2");
            waitForRendering(harness);
            conversation.flick.contentY = 0;
            shot("conversation-top");
        }

        function test_quoted() {
            daemon.quoted = 3;
            const reply = [[MadeUp.paragraph("Yes, ten is fine."), MadeUp.paragraph("On Thursday Mara Lind wrote:", {
                        "folded": true
                    }), MadeUp.paragraph("Is ten too early?\nWe could also meet at eleven.", {
                        "folded": true,
                        "quote": 1
                    }), MadeUp.paragraph("-- \nJonas")], [MadeUp.paragraph("The rest")]];
            reading([MadeUp.message(1, "Jonas Weber", 4)], {
                "m1": reply
            });
            shot("quoted-folded");
            conversation.messages.itemAt(0).textState.quoteShown = true;
            shot("quoted-shown");
        }

        function test_no_text() {
            const unreadable = [];
            unreadable.unreadable = true;
            reading([1, 2, 3].map(i => MadeUp.message(i, "Mara Lind", 10 - i, {
                    "unread": true
                })), {
                "m1": {
                    "error": {
                        "kind": "offline",
                        "text": "The server can't be reached right now"
                    }
                },
                "m2": unreadable,
                "m3": "hold"
            }, {
                "online": false
            });
            shot("text-missing");
        }

        function test_hostile_conversation() {
            const bad = "<img src=\"file:///etc/hostname\"> <b>&amp;</b>";
            reading([MadeUp.message(1, "<b>Pigeon</b>", 4, {
                        "unread": true,
                        "address": "pigeon@evil.example",
                        "to": [bad]
                    })], {
                "m1": [[MadeUp.paragraph(bad), {
                            "kind": "paragraph",
                            "spans": [{
                                    "text": bad,
                                    "bold": true
                                }, {
                                    "text": " " + "x".repeat(300)
                                }]
                        }, {
                            "kind": "table",
                            "rows": [[[{
                                            "text": "w".repeat(200)
                                        }], [{
                                            "text": bad
                                        }]]]
                        }]]
            }, {
                "subject": bad
            });
            shot("conversation-hostile");
        }

        function test_links_and_pictures() {
            daemon.web = 1;
            daemon.warnings = [{
                    "text": "Goes to login-check.example, not harbourbooks.example",
                    "links": [2]
                }];
            daemon.links = {
                "2": {
                    "address": "http://login-check.example/signin?who=4711",
                    "question": "Goes to login-check.example, not harbourbooks.example"
                }
            };
            reading([MadeUp.message(1, "Harbour Books", 4)], {
                "m1": [[{
                            "kind": "paragraph",
                            "spans": [{
                                    "text": "Your order is ready. See "
                                }, {
                                    "text": "our opening hours",
                                    "link": 1
                                }, {
                                    "text": "."
                                }]
                        }, {
                            "kind": "paragraph",
                            "spans": [{
                                    "text": "harbourbooks.example",
                                    "link": 2
                                }]
                        }, {
                            "kind": "picture",
                            "picture": 1,
                            "source": "web",
                            "alt": "A shelf of blue books"
                        }]]
            });
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            shot("links");
            keyClick(Qt.Key_L, Qt.ControlModifier);
            shot("link-question");
        }

        function test_folders() {
            daemon.set("folders", MadeUp.folders());
            openWithMail();
            keyClick(Qt.Key_C);
            shot("folders");
        }

        function test_folder() {
            daemon.set("folders", MadeUp.folders());
            daemon.data["list Projects"] = [{
                    "id": "folder",
                    "note": "Offline: only mail stored on this computer"
                }].concat(MadeUp.inbox().filter(row => row.account === "1").map(row => Object.assign(row, {
                    "new": false
                })));
            openWithMail();
            app.show("Projects", "1", "Projects");
            shot("folder");
        }

        function test_gone() {
            openWithMail();
            keyClick(Qt.Key_Return);
            shot("conversation-gone");
        }
    }
}
