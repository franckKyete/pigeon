// SPDX-License-Identifier: GPL-3.0-only
// The links and pictures of an open email.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Links"

        // A committed picture of pigeon's tests stands for a copy of pigeond's.
        readonly property string file: Qt.resolvedUrl("shots/empty.png").toString().slice(7)

        function linked(text, link) {
            return {
                "kind": "paragraph",
                "spans": [{
                        "text": text,
                        "link": link
                    }]
            };
        }

        function picture(number, source, more) {
            return Object.assign({
                "kind": "picture",
                "picture": number,
                "source": source,
                "alt": "Map " + number
            }, more);
        }

        function show(blocks) {
            read("c1", [MadeUp.message(1, "Ada", 1)], {
                "m1": [blocks]
            });
            waitForRendering(harness);
        }

        function drawnText(start) {
            return all(harness.app).find(i => i.textFormat !== undefined && i.visible && String(i.text).startsWith(start));
        }

        function frames() {
            return all(conversation).filter(i => i.shownWidth !== undefined);
        }

        function test_pointing_shows_the_address() {
            show([linked("Our opening hours, which are long", 1)]);
            const words = drawnText("<a href=\"1\">");
            mouseMove(words, 10, 8);
            tryVerify(() => drawnText("https://link1.example/"));
            compare(asked("link.address").length, 1);
            mouseMove(words, 10, 200);
            tryVerify(() => !drawnText("https://link1.example/"));
        }

        function test_select_open_and_copy() {
            show([linked("one", 1), MadeUp.paragraph("between"), linked("two", 2), {
                    "kind": "table",
                    "rows": [[[{
                                    "text": "three",
                                    "link": 3
                                }]]]
                }]);
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(app.card.hint, "Select a link with Tab first");
            compare(asked("link.open"), []);
            keyClick(Qt.Key_Tab);
            tryVerify(() => drawnText("https://link1.example/"));
            // Its words are marked.
            verify(drawnText("<a href=\"1\"><font color=\"#ec5a60\">one"));
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            tryVerify(() => drawnText("https://link3.example/"));
            keyClick(Qt.Key_Tab);
            compare(conversation.selected.link, 1);
            keyClick(Qt.Key_Backtab, Qt.ShiftModifier);
            compare(conversation.selected.link, 3);
            keyClick(Qt.Key_Y, Qt.ControlModifier);
            compare(app.card.hint, "Address copied");
            verify(app.open);
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open").map(r => r.link), [3]);
            // The panel makes room for the browser.
            verify(!app.open);
        }

        function item(label) {
            return all(harness.app).find(i => i.textFormat !== undefined && i.visible && i.text === label);
        }

        function downTo(one) {
            return one.mapToItem(harness, 0, 0).y;
        }

        // The mouse rests on one link while another is selected with the keys.
        function test_the_keys_act_on_the_latest_link() {
            show([linked("one", 1), MadeUp.paragraph("between"), linked("two", 2)]);
            mouseMove(drawnText("<a href=\"1\">"), 5, 8);
            tryVerify(() => item("https://link1.example/"));
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            tryVerify(() => item("https://link2.example/"));
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open").map(r => r.link), [2]);
        }

        function test_pointing_after_selecting_acts_on_the_pointed_link() {
            show([linked("one", 1), MadeUp.paragraph("between"), linked("two", 2)]);
            keyClick(Qt.Key_Tab);
            mouseMove(drawnText("<a href=\"2\">"), 5, 8);
            tryVerify(() => item("https://link2.example/"));
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open").map(r => r.link), [2]);
        }

        // Selecting scrolls, so that another link comes to lie under the mouse,
        // which hasn't moved.
        function test_scrolling_under_a_resting_mouse_keeps_the_selection() {
            show(Array.from({
                    "length": 80
                }, (_, i) => linked("link number " + (i + 1), i + 1)));
            conversation.flick.contentY = 0;
            waitForRendering(harness);
            mouseMove(conversation, 30, 200);
            tryVerify(() => conversation.hovered !== null);
            for (let i = 0; i < 60; i++)
                keyClick(Qt.Key_Tab);
            verify(conversation.flick.contentY > 0);
            wait(100);
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open").map(r => r.link), [60]);
        }

        // What pigeon says doesn't hide the address, and no list hides it.
        function test_what_pigeon_says_stays_clear_of_the_address() {
            show([linked("one", 1)]);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Y, Qt.ControlModifier);
            tryVerify(() => item("Address copied"));
            waitForRendering(harness);
            const said = item("Address copied").parent;
            const address = item("https://link1.example/");
            verify(downTo(said) + said.height <= downTo(address), "it covers the address");
            keyClick(Qt.Key_Question, Qt.ShiftModifier);
            const order = Array.from(app.card.children);
            verify(order.indexOf(said) > order.indexOf(app.card.help), "it is under the keys");
            verify(order.indexOf(said) > order.indexOf(app.card.menu), "it is under the folders");
        }

        function test_folding_a_message_drops_its_link() {
            show([linked("one", 1)]);
            keyClick(Qt.Key_Tab);
            tryVerify(() => item("https://link1.example/"));
            mouseClick(conversation.item("m1"), 100, 20);
            compare(unfolded(), []);
            verify(!item("https://link1.example/"));
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open"), []);
            compare(app.card.hint, "Select a link with Tab first");
        }

        // Who is asked is said first, so that a long address can't hide it.
        function test_a_long_address_says_its_site_first() {
            const address = "https://harbourbooks.example" + "-a".repeat(600) + "@evil.example/";
            daemon.links = {
                "1": {
                    "address": address,
                    "site": "evil.example"
                }
            };
            show([linked("one", 1)]);
            keyClick(Qt.Key_Tab);
            tryVerify(() => item("evil.example"));
            waitForRendering(harness);
            const whole = item(address);
            verify(downTo(item("evil.example")) < downTo(whole));
            verify(downTo(whole) + whole.height <= harness.height);
        }

        function test_a_suspicious_link_is_asked_about() {
            daemon.links = {
                "1": {
                    "address": "http://login-check.example/",
                    "question": "Goes to login-check.example, not harbourbooks.example"
                }
            };
            daemon.warnings = [{
                    "text": "Goes to login-check.example, not harbourbooks.example",
                    "links": [1]
                }];
            show([linked("harbourbooks.example", 1), linked("fine", 2)]);
            // One row, below its paragraph.
            const rows = all(conversation).filter(i => i.visible && i.text === "Goes to login-check.example, not harbourbooks.example");
            verify(rows.length > 0);
            verify(rows[0].mapToItem(conversation, 0, 0).y > drawnText("<a href=\"1\">").mapToItem(conversation, 0, 0).y);
            verify(rows[0].mapToItem(conversation, 0, 0).y < drawnText("<a href=\"2\">").mapToItem(conversation, 0, 0).y);

            const click = () => mouseClick(drawnText("<a href=\"1\">"), 10, 8);
            click();
            verify(app.card.question);
            verify(drawnText("Goes to login-check.example, not harbourbooks.example\n\nhttp://login-check.example/"));
            // The keys only answer it.
            keyClick(Qt.Key_J);
            keyClick(Qt.Key_X);
            compare(asked("conversation.open_full_client"), []);
            keyClick(Qt.Key_Escape);
            verify(!app.card.question);
            compare(harness.width, 976);
            compare(asked("link.open").length, 1);
            click();
            mouseClick(drawnText("Cancel"));
            verify(!app.card.question);
            click();
            keyClick(Qt.Key_Return);
            const sent = asked("link.open");
            compare(sent.length, 4);
            compare(sent[3].confirm, "key-" + sent[2].id);
            verify(!app.open);
        }

        function test_a_refused_link_says_why() {
            daemon.links = {
                "1": {
                    "address": "mailto:ada@fernmail.example",
                    "error": {
                        "kind": "not_supported",
                        "text": "No email links yet"
                    }
                }
            };
            show([linked("write to us", 1)]);
            mouseClick(drawnText("<a href=\"1\">"), 10, 8);
            compare(app.card.hint, "No email links yet");
            verify(app.open);
        }

        function test_pictures_inside_appear_by_themselves() {
            daemon.pictures = {
                "email": [{
                        "picture": 1,
                        "path": file,
                        "width": 388,
                        "height": 624
                    }, {
                        "picture": 2,
                        "state": "large",
                        "asked": {
                            "state": "",
                            "path": file,
                            "width": 388,
                            "height": 624
                        }
                    }, {
                        "picture": 3,
                        "state": "failed"
                    }]
            };
            show([picture(1, "email", {
                        "width": 100
                    }), picture(2, "email"), picture(3, "email")]);
            compare(asked("message.show_pictures").map(r => [r.from, r.picture]), [["email", undefined]]);
            const first = frames()[0];
            tryVerify(() => first.there);
            compare(first.shownWidth, 100);
            verify(drawnText("Picture not available: Map 3"));
            mouseClick(drawnText("Show picture"));
            compare(asked("message.show_pictures")[1].picture, 2);
            tryVerify(() => frames()[1].there);
            // No question for what is in the email already.
            verify(!app.card.question);
        }

        function test_pictures_from_the_web_are_asked_about_each_time() {
            daemon.web = 1;
            daemon.pictures = {
                "web": [{
                        "picture": 1,
                        "path": file,
                        "width": 100,
                        "height": 160
                    }]
            };
            show([picture(1, "web")]);
            compare(asked("message.show_pictures"), []);
            verify(!frames()[0].there);
            mouseClick(drawnText("Show pictures"));
            verify(app.card.question);
            keyClick(Qt.Key_Escape);
            verify(!frames()[0].there);
            mouseClick(drawnText("Show pictures"));
            keyClick(Qt.Key_Return);
            tryVerify(() => frames()[0].there);
            verify(!drawnText("Show pictures"));
            // Nothing is remembered.
            keyClick(Qt.Key_Escape);
            inbox.opened("c1");
            waitForRendering(harness);
            verify(!frames()[0].there);
            verify(drawnText("Show pictures"));
        }

        function test_a_linked_picture_opens_its_link() {
            show([picture(1, "web", {
                        "link": 4
                    })]);
            mouseClick(frames()[0], 20, 10);
            compare(asked("link.open").map(r => r.link), [4]);
        }
    }
}
