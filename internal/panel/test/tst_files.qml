// SPDX-License-Identifier: GPL-3.0-only
// The attachments of an open email.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Files"

        function file(number, name, more) {
            return Object.assign({
                "file": number,
                "name": name,
                "size": 2000,
                "opens": true
            }, more);
        }

        function show(files, blocks) {
            read("c1", [MadeUp.message(1, "Ada", 1, {
                        "files": files
                    })], {
                "m1": [blocks ?? [MadeUp.paragraph("Here.")]]
            });
            waitForRendering(harness);
        }

        function shown(start) {
            return all(harness.app).filter(i => i.textFormat !== undefined && i.visible && String(i.text).startsWith(start));
        }

        function sent() {
            return daemon.requests.filter(r => String(r.do).endsWith("_file")).map(r => [r.do, r.message, r.file]);
        }

        function test_nothing_is_asked_for_by_itself() {
            show([file(1, "report.pdf")]);
            compare(shown("report.pdf").length, 1);
            compare(shown("2.0 kB").length, 1);
            compare(sent(), []);
        }

        function test_opening_closes_the_panel() {
            show([file(1, "report.pdf")]);
            mouseClick(shown("Open")[0]);
            compare(sent(), [["message.open_file", "m1", 1]]);
            verify(!app.open);
        }

        function test_saving_says_the_name() {
            show([file(1, "report.pdf")]);
            mouseClick(shown("Save")[0]);
            compare(sent(), [["message.save_file", "m1", 1]]);
            compare(app.card.hint, "Saved in Downloads as report (2).pdf");
            verify(app.open);
        }

        function test_a_failure_says_why() {
            daemon.files = {
                "1": {
                    "error": {
                        "kind": "offline",
                        "text": "The server can't be reached right now"
                    }
                }
            };
            show([file(1, "report.pdf")]);
            mouseClick(shown("Open")[0]);
            compare(app.card.hint, "The server can't be reached right now");
            verify(app.open);
        }

        function test_progress_and_cancel() {
            show([file(1, "report.pdf", {
                        "fetching": true,
                        "percent": 40
                    })]);
            compare(shown("2.0 kB · Fetching… 40%").length, 1);
            compare(shown("Save"), []);
            compare(shown("Open"), []);
            mouseClick(shown("Cancel")[0]);
            compare(sent(), [["message.cancel_file", "m1", 1]]);
        }

        function test_what_can_run_has_no_button_to_open_it() {
            show([file(1, "run.sh", {
                        "opens": false
                    })]);
            compare(shown("Open"), []);
            keyClick(Qt.Key_O);
            compare(app.card.hint, "Pigeon doesn't open this kind of file. Save it instead");
            keyClick(Qt.Key_S, Qt.ShiftModifier);
            compare(sent(), [["message.save_file", "m1", 1]]);
        }

        function test_the_keys_take_the_first_or_the_selected_file() {
            show([file(1, "a.pdf"), file(2, "b.pdf")], [{
                    "kind": "paragraph",
                    "spans": [{
                            "text": "a link",
                            "link": 1
                        }]
                }]);
            keyClick(Qt.Key_S, Qt.ShiftModifier);
            compare(sent(), [["message.save_file", "m1", 1]]);
            // Tab goes through the link and then the files, and back around.
            keyClick(Qt.Key_Tab);
            compare(conversation.selected.link, 1);
            keyClick(Qt.Key_Tab);
            compare(conversation.selected, null);
            compare(conversation.selectedFile.file, 1);
            keyClick(Qt.Key_Tab);
            compare(conversation.selectedFile.file, 2);
            keyClick(Qt.Key_L, Qt.ControlModifier);
            compare(asked("link.open"), []);
            keyClick(Qt.Key_S, Qt.ShiftModifier);
            compare(sent()[1], ["message.save_file", "m1", 2]);
            keyClick(Qt.Key_Tab);
            compare(conversation.selectedFile, null);
            compare(conversation.selected.link, 1);
            keyClick(Qt.Key_Backtab, Qt.ShiftModifier);
            keyClick(Qt.Key_O);
            compare(sent()[2], ["message.open_file", "m1", 2]);
        }

        function test_no_file() {
            show([]);
            keyClick(Qt.Key_O);
            compare(app.card.hint, "There is no file here");
            compare(sent(), []);
        }

        function test_a_name_is_only_ever_text() {
            show([file(1, "<img src=x>.pdf")]);
            compare(shown("<img src=x>.pdf")[0].textFormat, Text.PlainText);
        }
    }
}
