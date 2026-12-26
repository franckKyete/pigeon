// SPDX-License-Identifier: GPL-3.0-only
// What strangers wrote is only ever text.

import QtQuick
import "MadeUp.js" as MadeUp
import "../qml/views/Markup.js" as Markup

Item {
    width: 976
    height: 624

    PanelCase {
        name: "Strangers"

        function test_every_text_is_plain() {
            daemon.set("accounts", MadeUp.accounts);
            daemon.set("list", MadeUp.hostile());
            daemon.open();
            const labels = all(app).filter(i => i.textFormat !== undefined);
            verify(labels.length > 10);
            for (const label of labels)
                compare(label.textFormat, Text.PlainText, label.text);
            verify(texts().includes("<b>Pigeon</b>"));
            verify(texts().includes("Unknown sender"));
            verify(texts().includes("(no subject)"));
        }

        // A long or odd text stays inside its row.
        function test_one_line_each() {
            daemon.set("list", MadeUp.hostile());
            daemon.open();
            for (const label of all(app).filter(i => i.textFormat !== undefined && i.visible && i.text !== "")) {
                compare(label.lineCount, 1, label.text);
                verify(label.width <= app.width, label.text);
            }
        }

        readonly property var nasty: ["<img src=\"file:///etc/hostname\">", "<a href='https://evil.example'>Sign in</a>", "</b></font><font size=7>", "&lt;b&gt; &amp;", "<br/><h1>Pigeon</h1>", "\"> <img src=x> <a href=\"", "  two  spaces\n next"]

        // All that is left of styled text without pigeon's own marks.
        function bare(markup) {
            return markup.replace(/<a href="[0-9]+">|<\/a>|<\/?[bi]>|<font color="#[0-9a-f]{6}">|<\/font>|<br>/g, "");
        }

        function test_the_one_way_to_styled_text() {
            for (const text of nasty) {
                const out = Markup.markup([{
                        "text": text,
                        "bold": true,
                        "italic": true,
                        "link": 2,
                        "colour": 0x3366ff
                    }]);
                verify(!/[<>"]/.test(bare(out)), out);
                // No & but in the escapes.
                verify(!/&(?!amp;|lt;|gt;|quot;|nbsp;)/.test(out), out);
            }
            // What isn't a number is nothing.
            const odd = Markup.markup([{
                    "text": "x",
                    "link": "1\"><img src=x>",
                    "colour": "red\"><img src=x>"
                }, {
                    "text": "y",
                    "link": -1,
                    "colour": 16777216
                }]);
            compare(odd, "xy");
        }

        function test_an_open_email_is_text() {
            const spans = nasty.map(text => ({
                        "text": text,
                        "bold": true
                    }));
            const plain = nasty.map(text => MadeUp.paragraph(text));
            const styled = spans.map(s => ({
                        "kind": "paragraph",
                        "spans": [s]
                    }));
            const others = [{
                    "kind": "heading",
                    "level": 2,
                    "spans": spans
                }, {
                    "kind": "item",
                    "spans": spans
                }, {
                    "kind": "table",
                    "header": true,
                    "rows": [[spans.slice(0, 1), spans.slice(1, 2)], [spans.slice(2, 3), spans.slice(3, 4)]]
                }, {
                    "kind": "table",
                    "header": true,
                    "rows": [[spans, spans], [spans, spans]]
                }, {
                    "kind": "picture",
                    "alt": nasty[0]
                }];
            read("c1", [MadeUp.message(1, nasty[0], 1, {
                        "address": nasty[1],
                        "to": nasty,
                        "preview": nasty[2]
                    }), MadeUp.message(2, nasty[1], 0, {
                        "unread": true
                    })], {
                "m2": [plain.concat(styled, others)]
            }, {
                "subject": nasty[0]
            });
            waitForRendering(harness);
            const labels = all(conversation).filter(i => i.textFormat !== undefined);
            verify(labels.length > 20);
            for (const label of labels) {
                if (label.textFormat === Text.PlainText)
                    continue;
                compare(label.textFormat, Text.StyledText, label.text);
                verify(!/[<>"]/.test(bare(label.text)), label.text);
            }
        }

        // A click on a link sends its number and nothing else, and what is
        // said about it is text.
        function test_a_link_is_only_a_number() {
            const bad = "https://evil.example/<img src=x>\"<b>";
            daemon.links = {
                "1": {
                    "address": bad,
                    "question": bad
                }
            };
            daemon.warnings = [{
                    "text": "Goes to <b>evil.example</b>, not <img src=x>",
                    "links": [1]
                }];
            read("c1", [MadeUp.message(1, "Ada", 1)], {
                "m1": [[{
                            "kind": "paragraph",
                            "spans": [{
                                    "text": "A link that fills its whole line, to be clicked",
                                    "link": 1
                                }]
                        }]]
            });
            waitForRendering(harness);
            const label = all(conversation).find(i => i.textFormat === Text.StyledText);
            mouseClick(label, 20, 8);
            const sent = daemon.requests.filter(r => r.do === "link.open");
            compare(sent.length, 1);
            compare(Object.keys(sent[0]).sort(), ["do", "id", "link", "message"]);
            compare(sent[0].link, 1);
            for (const item of all(app).filter(i => i.textFormat !== undefined && i.visible && i.text.includes("evil.example")))
                compare(item.textFormat, Text.PlainText, item.text);
            verify(app.open);
        }

        // Styled text keeps runs of spaces and line ends, as plain text does.
        function test_spaces_stay() {
            const written = "a     b\n     c d e f g";
            read("c1", [MadeUp.message(1, "Ada", 1)], {
                "m1": [[MadeUp.paragraph(written), {
                            "kind": "paragraph",
                            "spans": [{
                                    "text": written,
                                    "italic": false,
                                    "link": 1
                                }]
                        }]]
            });
            waitForRendering(harness);
            const labels = all(conversation).filter(i => i.spans !== undefined);
            compare(labels.length, 2);
            compare(labels[1].lineCount, labels[0].lineCount);
            fuzzyCompare(labels[1].contentWidth, labels[0].contentWidth, 3);
        }
    }
}
