// SPDX-License-Identifier: GPL-3.0-only
// An open conversation.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Reading"

        // Many unread messages, each a few lines long.
        function unreadOnes(n) {
            const messages = [];
            const texts = {};
            for (let i = 1; i <= n; i++) {
                messages.push(MadeUp.message(i, "Sender " + i, 1000 - i, {
                        "unread": i > 2
                    }));
                texts["m" + i] = MadeUp.text("One " + i, "Two", "Three", "Four", "Five");
            }
            read("c1", messages, texts);
        }

        function test_enter_unfolds_and_escape_goes_back_step_by_step() {
            openWithMail();
            daemon.conversations.c2 = {
                "messages": [MadeUp.message(1, "Harbour Books", 95)]
            };
            compare(harness.width, 388);
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_Return);
            compare(harness.width, 976);
            compare(daemon.watching.conversation.conversation, "c2");
            compare(unfolded(), ["m1"]);
            // The list keeps its width.
            compare(inbox.width, 388);
            keyClick(Qt.Key_Escape);
            compare(harness.width, 388);
            verify(app.open);
            compare(daemon.watching.conversation.conversation, "");
            keyClick(Qt.Key_Enter);
            keyClick(Qt.Key_Q);
            verify(app.open);
            keyClick(Qt.Key_Q);
            verify(!app.open);
        }

        function test_opens_on_the_list_again() {
            openWithMail();
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            daemon.setOpen(false);
            daemon.open();
            compare(harness.width, 388);
            compare(daemon.watching.conversation.conversation, "");
        }

        function test_opens_at_the_first_unread_with_read_ones_folded() {
            const messages = MadeUp.talk();
            const texts = MadeUp.talkTexts();
            texts.m3 = MadeUp.text(...Array(60).fill("A line"));
            read("c1", messages, texts);
            compare(unfolded(), ["m3", "m4"]);
            compare(at("m3"), 0);
            // Folded ones ask for no text.
            compare(asked("message.text").map(r => r.message), ["m3", "m4"]);
            verify(all(conversation).some(i => i.text === "Shall we walk along the canal on Saturday?"));
        }

        function test_opens_at_the_newest_if_all_are_read() {
            const messages = [1, 2, 3].map(i => MadeUp.message(i, "Ada", 10 - i));
            read("c1", messages, {
                "m3": MadeUp.text(...Array(60).fill("A line"))
            });
            compare(unfolded(), ["m3"]);
            compare(at("m3"), 0);
        }

        function test_next_unread() {
            unreadOnes(8);
            compare(at("m3"), 0);
            verify(texts().includes("5 more unread"));
            keyClick(Qt.Key_N);
            compare(at("m4"), 0);
            verify(texts().includes("4 more unread"));
            // With the mouse too.
            mouseClick(findText("4 more unread"));
            compare(at("m5"), 0);
            for (let i = 0; i < 6; i++)
                keyClick(Qt.Key_N);
            verify(!texts().some(t => t.includes("more unread")));
            compare(conversation.flick.contentY, conversation.furthest());
        }

        function findText(text) {
            return all(harness.app).find(i => i.textFormat !== undefined && i.visible && i.text === text);
        }

        function test_scrolling_keys() {
            unreadOnes(30);
            const flick = conversation.flick;
            waitForRendering(harness);
            const start = flick.contentY;
            const half = flick.height / 2;
            const page = flick.height - 40;
            const steps = [[Qt.Key_J, 0, 60], [Qt.Key_Down, 0, 120], [Qt.Key_K, 0, 60], [Qt.Key_Up, 0, 0], [Qt.Key_D, Qt.ControlModifier, half], [Qt.Key_U, Qt.ControlModifier, 0], [Qt.Key_PageDown, 0, page], [Qt.Key_PageUp, 0, 0]];
            for (const [key, modifiers, moved] of steps) {
                keyClick(key, modifiers);
                fuzzyCompare(flick.contentY - start, moved, 1);
            }
            // The list stays where it was.
            compare(inbox.current, 0);
            mouseWheel(flick, 100, 100, 0, -240);
            tryVerify(() => flick.contentY > start);
        }

        function test_next_and_previous_conversation() {
            openWithMail();
            for (const id of ["c1", "c2"])
                daemon.conversations[id] = {
                    "messages": [MadeUp.message(1, "Ada", 1)]
                };
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_J, Qt.ShiftModifier);
            compare(inbox.selected, "c2");
            compare(daemon.watching.conversation.conversation, "c2");
            keyClick(Qt.Key_K, Qt.ShiftModifier);
            compare(daemon.watching.conversation.conversation, "c1");
            // Nothing above the first one.
            keyClick(Qt.Key_K, Qt.ShiftModifier);
            compare(daemon.watching.conversation.conversation, "c1");
            compare(harness.width, 976);
        }

        function test_click_on_another_row() {
            openWithMail();
            daemon.conversations.c1 = {
                "messages": [MadeUp.message(1, "Ada", 1)]
            };
            daemon.conversations.c2 = {
                "messages": [MadeUp.message(2, "Priya", 1)]
            };
            keyClick(Qt.Key_Return);
            mouseClick(inbox, 100, inbox.rowHeight * 1.5);
            compare(daemon.watching.conversation.conversation, "c2");
            tryCompare(conversation.messages, "count", 1);
            compare(unfolded(), ["m2"]);
        }

        function test_unfold_and_fold_by_click() {
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            conversation.flick.contentY = 0;
            waitForRendering(harness);
            const first = conversation.item("m1");
            mouseClick(first, 100, 20);
            compare(unfolded(), ["m1", "m3", "m4"]);
            verify(texts().includes("Shall we walk along the canal on Saturday?"));
            verify(texts().includes("mara.lind@mail.example"));
            mouseClick(first, 100, 20);
            compare(unfolded(), ["m3", "m4"]);
        }

        function test_quoted_text() {
            daemon.quoted = 2;
            read("c1", [MadeUp.message(1, "Ada", 1)], {
                "m1": [[MadeUp.paragraph("Yes."), MadeUp.paragraph("On Monday you wrote:", {
                            "folded": true
                        }), MadeUp.paragraph("Coming?", {
                            "folded": true,
                            "quote": 1
                        }), MadeUp.paragraph("-- Ada")]]
            });
            verify(texts().includes("-- Ada"));
            verify(!texts().includes("Coming?"));
            waitForRendering(harness);
            mouseClick(findText("Show quoted text, 2 lines"));
            verify(texts().includes("Coming?"));
            verify(!texts().some(t => t.startsWith("Show quoted")));
        }

        function test_show_more() {
            read("c1", [MadeUp.message(1, "Ada", 1)], {
                "m1": [[MadeUp.paragraph("The first part")], [MadeUp.paragraph("The second part")]]
            });
            verify(texts().includes("The first part"));
            verify(!texts().includes("The second part"));
            waitForRendering(harness);
            mouseClick(findText("Show more"));
            compare(asked("message.text")[1].part, 1);
            verify(texts().includes("The first part"));
            verify(texts().includes("The second part"));
            verify(!texts().includes("Show more"));
        }

        function test_what_there_is_instead_of_a_text() {
            const unreadable = [];
            unreadable.unreadable = true;
            read("c1", [1, 2, 3, 4].map(i => MadeUp.message(i, "Ada", 10 - i, {
                    "unread": true
                })), {
                "m1": unreadable,
                "m2": [],
                "m3": {
                    "error": {
                        "kind": "offline",
                        "text": "The server can't be reached right now"
                    }
                },
                "m4": "hold"
            }, {
                "online": false
            });
            tryVerify(() => texts().includes("Loading…"));
            verify(texts().includes("This email can't be shown as text"));
            verify(texts().includes("No text"));
            verify(texts().includes("This text isn't available. The server can't be reached right now"));
            // Back online it is asked for again.
            daemon.texts.m3 = MadeUp.text("Here after all");
            daemon.setConversation("c1", {
                "head": {
                    "online": true
                },
                "messages": daemon.conversations.c1.messages
            });
            verify(texts().includes("Here after all"));
        }

        function test_two_texts_at_once_and_again_after_a_lost_connection() {
            const messages = [1, 2, 3, 4].map(i => MadeUp.message(i, "Ada", 10 - i, {
                    "unread": true
                }));
            read("c1", messages, {
                "m1": "hold",
                "m2": "hold",
                "m3": "hold",
                "m4": "hold"
            });
            compare(asked("message.text").map(r => r.message), ["m1", "m2"]);
            daemon.drop();
            daemon.texts = {
                "m1": MadeUp.text("one"),
                "m2": MadeUp.text("two"),
                "m3": MadeUp.text("three"),
                "m4": MadeUp.text("four")
            };
            daemon.connect();
            for (const word of ["one", "two", "three", "four"])
                verify(texts().includes(word), word);
        }

        function test_an_arrival_moves_nothing() {
            unreadOnes(8);
            keyClick(Qt.Key_N);
            keyClick(Qt.Key_J);
            const before = at("m4");
            const messages = daemon.conversations.c1.messages;
            // A newer one below, and one that turns out to be older above.
            daemon.texts.m20 = MadeUp.text(...Array(30).fill("New"));
            daemon.texts.m21 = MadeUp.text(...Array(30).fill("Old"));
            daemon.setConversation("c1", {
                "messages": messages.concat([MadeUp.message(20, "Late", 1, {
                            "unread": true
                        }), MadeUp.message(21, "Early", 5000, {
                            "unread": true
                        })])
            });
            compare(conversation.messages.count, 10);
            tryVerify(() => !app.card.conversation.texts.busy);
            compare(at("m4"), before);
        }

        // Where the end kept the view from going further down, what is on screen
        // stays too.
        function test_an_arrival_moves_nothing_at_the_end() {
            const messages = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12].map(i => MadeUp.message(i, "Ada", 100 - i));
            const brief = MadeUp.text("Short");
            read("c1", messages, {
                "m12": brief
            });
            const before = at("m12");
            verify(before > 100);
            daemon.texts.m13 = MadeUp.text(...Array(30).fill("New"));
            daemon.setConversation("c1", {
                "messages": messages.concat([MadeUp.message(13, "Late", 1, {
                            "unread": true
                        })])
            });
            compare(at("m12"), before);
        }

        function test_a_text_that_loads_above_moves_nothing() {
            const messages = [1, 2, 3].map(i => MadeUp.message(i, "Ada", 10 - i, {
                    "unread": i === 3
                }));
            read("c1", messages, {
                "m1": "hold",
                "m3": MadeUp.text(...Array(60).fill("A line"))
            });
            compare(at("m3"), 0);
            conversation.open("m1");
            const held = daemon.held.pop();
            daemon.say({
                "id": held.id,
                "ok": {
                    "part": 0,
                    "parts": 1,
                    "blocks": Array(20).fill(MadeUp.paragraph("Above"))
                }
            });
            verify(texts().includes("Above"));
            compare(at("m3"), 0);
        }

        // Regrouped: what was joined is followed, and the list's row with it.
        function test_joined_with_another_conversation() {
            openWithMail();
            daemon.conversations.c2 = {
                "messages": [MadeUp.message(1, "Ada", 1)]
            };
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_K, Qt.ShiftModifier);
            keyClick(Qt.Key_J, Qt.ShiftModifier);
            daemon.setConversation("c2", {
                "head": {
                    "conversation": "c3"
                },
                "messages": [MadeUp.message(1, "Ada", 1)]
            });
            compare(inbox.selected, "c3");
            compare(conversation.messages.count, 1);
            // After a lost connection the old one is gone.
            daemon.conversations = {
                "c3": {
                    "messages": [MadeUp.message(1, "Ada", 1), MadeUp.message(2, "Priya", 0)]
                }
            };
            daemon.drop();
            daemon.connect();
            tryCompare(conversation.messages, "count", 2);
            compare(daemon.watching.conversation.conversation, "c3");
        }

        function test_reading_marks_nothing_and_other_keys_do_nothing() {
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            for (const [key, modifiers] of [[Qt.Key_A, 0], [Qt.Key_A, Qt.ShiftModifier], [Qt.Key_D, Qt.ShiftModifier], [Qt.Key_U, Qt.ShiftModifier], [Qt.Key_R, 0], [Qt.Key_F, 0], [Qt.Key_X, 0], [Qt.Key_G, 0], [Qt.Key_Return, 0]])
                keyClick(key, modifiers);
            compare(harness.width, 976);
            compare(daemon.requests.filter(r => r.do !== "message.text" && !r.do.startsWith("panel.")), []);
            compare(conversation.messages.itemAt(2).unread, true);
        }

        // Deleted elsewhere, or dropped from a conversation too long for a line:
        // the next one stays where it is on screen, or else the one before.
        function test_the_message_at_the_top_goes() {
            unreadOnes(12);
            keyClick(Qt.Key_N);
            keyClick(Qt.Key_J);
            compare(conversation.anchor, "m4");
            const next = at("m5");
            const messages = daemon.conversations.c1.messages;
            daemon.setConversation("c1", {
                "messages": messages.filter(m => m.id !== "m4")
            });
            compare(at("m5"), next);
            // The last one goes, with nothing after it.
            conversation.jump("m12");
            conversation.flick.contentY = conversation.item("m12").y + 10;
            conversation.capture();
            const before = at("m11");
            daemon.setConversation("c1", {
                "messages": messages.filter(m => m.id !== "m4" && m.id !== "m12")
            });
            compare(at("m11"), Math.max(before, conversation.item("m11").y - conversation.furthest()));
        }

        // A thread of very many unread messages asks for few texts.
        function test_only_some_unfold_by_themselves() {
            unreadOnes(40);
            compare(unfolded().length, 20);
            compare(unfolded()[0], "m3");
            compare(asked("message.text").length, 20);
            daemon.setConversation("c1", {
                "messages": daemon.conversations.c1.messages.concat([MadeUp.message(50, "Late", 1, {
                            "unread": true
                        })])
            });
            compare(unfolded().length, 20);
            // Going on unfolds the next.
            for (let i = 0; i < 40; i++)
                keyClick(Qt.Key_N);
            compare(unfolded().length, 39);
        }

        // The list may hear of a regrouping before the conversation does, or
        // after it.
        function test_the_row_of_a_joined_conversation_data() {
            return [{
                    "tag": "list first",
                    "listFirst": true
                }, {
                    "tag": "conversation first",
                    "listFirst": false
                }];
        }

        function test_the_row_of_a_joined_conversation(data) {
            openWithMail();
            daemon.conversations.c2 = {
                "messages": [MadeUp.message(1, "Ada", 1)]
            };
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_Return);
            // c2 is joined with c6, further down.
            const regroup = () => daemon.change("list", [], ["c2"]);
            const follow = () => daemon.setConversation("c2", {
                    "head": {
                        "conversation": "c6"
                    },
                    "messages": [MadeUp.message(1, "Ada", 1)]
                });
            (data.listFirst ? regroup : follow)();
            (data.listFirst ? follow : regroup)();
            compare(inbox.selected, "c6");
            compare(drawn()[inbox.current], "c6");
            daemon.conversations.c7 = {
                "messages": [MadeUp.message(2, "Ada", 1)]
            };
            keyClick(Qt.Key_J, Qt.ShiftModifier);
            compare(daemon.watching.conversation.conversation, "c7");
        }

        function test_says_when_older_messages_are_left_out() {
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            verify(!texts().includes("Older messages aren't shown"));
            daemon.conversations.c1.more = true;
            daemon.tell("conversation");
            conversation.flick.contentY = 0;
            verify(all(conversation).some(i => i.visible && i.text === "Older messages aren't shown"));
        }

        function test_a_conversation_that_is_gone() {
            openWithMail();
            keyClick(Qt.Key_Return);
            verify(texts().includes("This conversation is gone"));
            keyClick(Qt.Key_Escape);
            compare(harness.width, 388);
        }
    }
}
