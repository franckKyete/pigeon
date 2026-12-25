// SPDX-License-Identifier: GPL-3.0-only
// What strangers wrote is only ever text.

import QtQuick
import "MadeUp.js" as MadeUp

Item {
    width: 388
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
    }
}
