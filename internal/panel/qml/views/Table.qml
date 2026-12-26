// SPDX-License-Identifier: GPL-3.0-only
// A table with data. One that is too wide becomes one group of lines per row.

import QtQuick
import "Theme.js" as Theme
import "Markup.js" as Markup

Item {
    id: table

    property var rows: []
    property bool header: false
    property var links: null
    readonly property int gap: 16
    // What each column needs so that no cell wraps.
    readonly property var columns: {
        const widths = [];
        for (const row of rows) {
            for (let i = 0; i < row.length && i < 40; i++) {
                let widest = 0;
                for (const line of Markup.plain(row[i]).slice(0, 500).split("\n"))
                    widest = Math.max(widest, measure.advanceWidth(line));
                widths[i] = Math.max(widths[i] ?? 0, Math.ceil(widest * 1.08) + 2);
            }
        }
        return widths;
    }
    readonly property bool wide: rows.some(r => r.length > 40) || columns.reduce((a, b) => a + b + gap, -gap) > width

    implicitHeight: body.implicitHeight

    function bold(cell) {
        return cell.map(s => Object.assign({}, s, {
                "bold": true
            }));
    }

    // One row of a table that is too wide: its cells below each other, each
    // with the column's name.
    function lines(row) {
        const names = header && rows.length > 1 ? rows[0] : [];
        return row.map((cell, i) => {
            const name = names[i] ? Markup.plain(names[i]) : "";
            return name ? [
                {
                    "text": name + ": "
                }
            ].concat(cell) : cell;
        }).filter(cell => Markup.plain(cell) !== "");
    }

    FontMetrics {
        id: measure

        font.family: Theme.font
        font.pixelSize: 13
    }

    Column {
        id: body

        width: parent.width
        spacing: table.wide ? 10 : 4

        Repeater {
            model: table.wide && table.header && table.rows.length > 1 ? table.rows.slice(1) : table.rows

            delegate: Column {
                id: line

                required property var modelData
                required property int index
                readonly property bool head: !table.wide && table.header && index === 0

                width: body.width
                spacing: 2

                Row {
                    visible: !table.wide
                    spacing: table.gap

                    Repeater {
                        model: table.wide ? [] : line.modelData

                        delegate: Spans {
                            required property var modelData
                            required property int index

                            width: table.columns[index] ?? 0
                            spans: line.head ? table.bold(modelData) : modelData
                            links: table.links
                        }
                    }
                }

                Repeater {
                    model: table.wide ? table.lines(line.modelData) : []

                    delegate: Spans {
                        required property var modelData

                        width: line.width
                        spans: modelData
                        links: table.links
                    }
                }

                Rectangle {
                    visible: line.head || table.wide
                    width: parent.width
                    height: 1
                    color: Theme.selected
                }
            }
        }
    }
}
