// SPDX-License-Identifier: GPL-3.0-only
// The search: typing, its results, and the keys.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Search"

        readonly property var results: harness?.app.card.results
        readonly property var field: harness?.app.card.search

        function type(text) {
            for (const c of text)
                keyClick(c);
        }

        function found() {
            const keys = [];
            for (let i = 0; i < results.view.model.count; i++)
                keys.push(results.view.model.get(i).key);
            return keys;
        }

        // The panel with mail, searching for "walk".
        function searchWalk(rows) {
            openWithMail();
            daemon.searches.walk = {
                "rows": rows ?? MadeUp.inbox().slice(2, 5)
            };
            keyClick("/");
            type("walk");
        }

        // The selected row of the results is on screen.
        function inView() {
            waitForRendering(harness);
            const row = results.view.itemAtIndex(results.current);
            return row !== null && row.y >= results.view.contentY && row.y + row.height <= results.view.contentY + results.view.height + 0.5;
        }

        // A search looks everywhere, so what it finds isn't read as part of the
        // folder that was listed.
        function test_results_are_not_read_from_the_folder() {
            openWithMail();
            app.show("Trash", "1", "Trash");
            daemon.searches.walk = {
                "rows": MadeUp.inbox().slice(2, 5)
            };
            keyClick("/");
            type("walk");
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Return);
            compare(daemon.watching.conversation.conversation, "c3");
            compare(daemon.watching.conversation.folder, undefined);
        }

        // Its keys can be changed like the others.
        function test_the_keys_of_the_preferences() {
            openWithMail();
            daemon.set("state", [{
                        "id": "keys",
                        "list": {
                            "search": ["s"],
                            "next_result": ["m"]
                        },
                        "email": {}
                    }]);
            keyClick("/");
            verify(!app.card.searching);
            daemon.searches.walk = {
                "rows": MadeUp.inbox().slice(2, 5)
            };
            keyClick("s");
            verify(app.card.searching);
            type("walk");
            keyClick(Qt.Key_Return);
            keyClick("n");
            compare(results.selected, "c3");
            keyClick("m");
            compare(results.selected, "c4");
        }

        // Nor are the keys or the folders still there once the card is gone.
        function test_a_card_closes_the_keys_and_the_folders() {
            openWithMail();
            for (const open of [() => keyClick(Qt.Key_Question, Qt.ShiftModifier), () => keyClick("c")]) {
                open();
                verify(app.card.help.visible || app.card.menu.visible);
                daemon.set("state", [MadeUp.locked]);
                daemon.set("state", []);
                verify(!app.card.help.visible);
                verify(!app.card.menu.visible);
            }
        }

        // A card over the whole panel hides the mail, the results too.
        function test_a_card_ends_the_search() {
            searchWalk();
            daemon.set("state", [MadeUp.locked]);
            verify(!app.card.searching);
            compare(found(), []);
            keyClick(Qt.Key_Escape);
            verify(!app.open);
        }

        // A long name of a folder stops before the icon.
        function test_a_long_title_stays_clear_of_the_icon() {
            openWithMail();
            const name = "Minutes and plans of the harbour club ".repeat(3);
            app.show("Projects", "1", name);
            waitForRendering(harness);
            const title = all(app.card).find(i => i.textFormat !== undefined && i.visible && String(i.text).startsWith(name));
            verify(title.mapToItem(app.card, title.width, 0).x <= app.card.width - 44);
        }

        function test_says_that_mail_is_missing() {
            openWithMail();
            daemon.searches.walk = {
                "rows": MadeUp.inbox().slice(2, 5),
                "partial": "Older mail is still being indexed for search"
            };
            keyClick("/");
            type("walk");
            verify(texts().includes("Older mail is still being indexed for search"));
            compare(found(), ["c3", "c4", "c5"]);
            keyClick(Qt.Key_Escape);
            verify(!texts().includes("Older mail is still being indexed for search"));
        }

        function test_results_while_typing() {
            openWithMail();
            compare(daemon.watching.search.query, "");
            keyClick("/");
            verify(app.card.searching);
            compare(field.text, "");
            verify(texts().includes("Type to search"));
            daemon.searches.w = {
                "rows": MadeUp.inbox().slice(0, 3)
            };
            daemon.searches.wa = {
                "rows": MadeUp.inbox().slice(1, 2)
            };
            type("w");
            compare(daemon.watching.search.query, "w");
            compare(found(), ["c1", "c2", "c3"]);
            type("a");
            compare(found(), ["c2"]);
            verify(!inbox.visible);
            // Each with its account.
            verify(texts().includes("Harbour Club"));
        }

        function test_letters_only_write() {
            openWithMail();
            keyClick("/");
            type("jkqgGnN/");
            compare(field.text, "jkqgGnN/");
            verify(app.open);
            verify(app.card.searching);
            compare(results.current, 0);
        }

        function test_one_step_back() {
            searchWalk();
            keyClick(Qt.Key_Return);
            compare(results.selected, "c3");
            verify(!field.typing);
            keyClick(Qt.Key_Return);
            compare(daemon.watching.conversation.conversation, "c3");
            // Out of the conversation, the search, and the panel.
            keyClick(Qt.Key_Escape);
            verify(!app.card.reading);
            verify(app.card.searching);
            keyClick(Qt.Key_Escape);
            verify(!app.card.searching);
            verify(inbox.visible);
            compare(daemon.watching.search.query, "");
            verify(app.open);
            keyClick(Qt.Key_Escape);
            verify(!app.open);
        }

        function test_escape_while_typing() {
            searchWalk();
            keyClick(Qt.Key_Escape);
            verify(!app.card.searching);
            verify(app.open);
            keyClick("j");
            compare(inbox.current, 1);
        }

        function test_next_and_previous_result() {
            searchWalk();
            keyClick(Qt.Key_Down);
            compare(results.selected, "c4");
            verify(field.typing);
            keyClick(Qt.Key_Return);
            compare(results.selected, "c4");
            keyClick("n");
            compare(results.selected, "c5");
            keyClick("n");
            compare(results.selected, "c5");
            keyClick("N");
            compare(results.selected, "c4");
            keyClick("j");
            compare(results.selected, "c5");
            keyClick("k");
            compare(results.selected, "c4");
            compare(inbox.current, 0);
        }

        function test_conversations_of_the_results() {
            searchWalk();
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Return);
            keyClick("J");
            compare(daemon.watching.conversation.conversation, "c4");
            compare(results.selected, "c4");
            keyClick("K");
            compare(daemon.watching.conversation.conversation, "c3");
            compare(inbox.current, 0);
        }

        // The search ends and the conversation stays: stepping goes on from it,
        // not from the row that was marked before.
        function test_next_conversation_after_the_search_data() {
            return [{
                    "tag": "folders",
                    "cross": false
                }, {
                    "tag": "cross",
                    "cross": true
                }];
        }

        function test_next_conversation_after_the_search(data) {
            searchWalk();
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Return);
            if (data.cross) {
                mouseClick(app.card, app.card.width - 24, 24);
            } else {
                keyClick("c");
                keyClick(Qt.Key_Escape);
            }
            verify(!app.card.searching);
            compare(daemon.watching.conversation.conversation, "c3");
            keyClick("J");
            compare(daemon.watching.conversation.conversation, "c4");
            compare(inbox.selected, "c4");
            keyClick("K");
            keyClick("K");
            compare(daemon.watching.conversation.conversation, "c2");
        }

        function test_click_opens_a_result() {
            searchWalk();
            waitForRendering(harness);
            mouseClick(results, 100, results.rowHeight * 1.5);
            compare(daemon.watching.conversation.conversation, "c4");
            verify(!field.typing);
        }

        function test_slash_from_a_conversation() {
            openWithMail();
            read("c1", MadeUp.talk(), MadeUp.talkTexts());
            keyClick("/");
            verify(app.card.searching);
            verify(field.typing);
            verify(!app.card.reading);
        }

        function test_selected_row_stays_and_stays_in_view() {
            const rows = MadeUp.many(60);
            searchWalk(rows.slice(5));
            keyClick(Qt.Key_Return);
            for (let i = 0; i < 9; i++)
                keyClick("j");
            const selected = results.selected;
            verify(inView());
            // Newer mail that fits arrives above.
            daemon.setSearch("walk", {
                "rows": rows
            });
            compare(results.selected, selected);
            compare(results.current, 14);
            verify(inView());
        }

        function test_more_as_you_scroll() {
            searchWalk(MadeUp.many(120));
            compare(found().length, 50);
            keyClick(Qt.Key_Return);
            keyClick("G");
            compare(daemon.watching.search.limit, 100);
            compare(found().length, 100);
        }

        function test_old_results_stay_until_the_new_ones() {
            searchWalk();
            daemon.searches.walks = "hold";
            type("s");
            compare(found(), ["c3", "c4", "c5"]);
            verify(!texts().includes("No results"));
        }

        function test_nothing_found_and_notes() {
            searchWalk([]);
            verify(texts().includes("No results"));
            daemon.searches.walkx = {
                "note": "Nothing was searched: <b>x</b>"
            };
            type("x");
            verify(texts().includes("Nothing was searched: <b>x</b>"));
        }

        function test_closing_forgets_the_search() {
            searchWalk();
            app.close();
            verify(!app.card.searching);
            compare(daemon.watching.search.query, "");
            daemon.open();
            verify(inbox.visible);
            keyClick("j");
            compare(inbox.current, 1);
        }

        function test_full_client_takes_the_selected_result() {
            searchWalk();
            keyClick(Qt.Key_Down);
            keyClick(Qt.Key_Return);
            keyClick("x");
            compare(asked("conversation.open_full_client")[0].conversation, "c4");
        }

        function test_header_icons() {
            openWithMail();
            mouseClick(app.card, app.card.width - 24, 24);
            verify(app.card.searching);
            verify(field.typing);
            mouseClick(app.card, app.card.width - 24, 24);
            verify(!app.card.searching);
        }

        // Typing searches this computer only, Enter asks the servers too.
        function test_enter_asks_the_servers() {
            searchWalk();
            compare(daemon.watching.search.servers, false);
            keyClick(Qt.Key_Return);
            compare(daemon.watching.search.servers, true);
            compare(daemon.watching.search.retry, 0);
            // Writing more is a new search.
            keyClick("/");
            keyClick("x");
            compare(daemon.watching.search.servers, false);
        }

        function test_retry() {
            openWithMail();
            daemon.searches.walk = {
                "rows": MadeUp.inbox().slice(2, 5),
                "note": "Not searched: Harbour Club (offline)",
                "retry": true
            };
            keyClick("/");
            type("walk");
            keyClick(Qt.Key_Return);
            verify(texts().includes("Not searched: Harbour Club (offline)"));
            waitForRendering(harness);
            const button = all(app.card).find(item => item.text === "Retry" && item.visible && item.clicked !== undefined);
            mouseClick(button);
            compare(daemon.watching.search.retry, 1);
            // Enter once more does the same.
            keyClick("/");
            keyClick(Qt.Key_Return);
            compare(daemon.watching.search.retry, 2);
        }

        // Nothing is said to be missing before the servers have answered.
        function test_searching_the_servers() {
            openWithMail();
            daemon.searches.walk = {
                "rows": [],
                "working": "Searching Harbour Club…"
            };
            keyClick("/");
            type("walk");
            keyClick(Qt.Key_Return);
            verify(texts().includes("Searching Harbour Club…"));
            verify(!texts().includes("No results"));
        }

        // Newer results of a server arrive above the selected one, which stays.
        function test_server_results_slot_in() {
            const rows = MadeUp.many(40);
            searchWalk(rows.slice(20));
            keyClick(Qt.Key_Return);
            keyClick("j");
            const selected = results.selected;
            daemon.setSearch("walk", {
                "rows": rows
            });
            compare(results.selected, selected);
            compare(results.current, 21);
            verify(inView());
        }

        function test_n_does_nothing_in_the_inbox() {
            openWithMail();
            keyClick("n");
            keyClick("N");
            compare(inbox.current, 0);
            compare(daemon.requests.length, 1); // panel.opened
        }
    }
}
