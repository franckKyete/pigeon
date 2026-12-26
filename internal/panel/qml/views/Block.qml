// SPDX-License-Identifier: GPL-3.0-only
// One block of a text, in pigeon's own style.

import QtQuick
import "Theme.js" as Theme

Item {
    id: block

    required property var content
    // The Message it belongs to, for its links and pictures, and its state.
    required property var mail
    required property var kept
    readonly property string kind: content.kind
    readonly property int quote: Math.max(0, Math.min(content.quote ?? 0, 4))
    readonly property int indent: quote * 12 + (kind === "item" ? Math.max(0, Math.min((content.level ?? 1) - 1, 5)) * 18 : 0)

    // The numbers of its links, in the order they are read.
    readonly property var linkNumbers: {
        const cells = (content.rows ?? []).reduce((all, row) => all.concat(row), []);
        const spans = [content.spans ?? []].concat(cells).reduce((all, one) => all.concat(one), []);
        const found = spans.map(s => s.link).concat([content.link]);
        return found.filter((n, i) => n && found.indexOf(n) === i);
    }
    // Why they are suspicious, each reason once.
    readonly property var warnings: {
        const found = linkNumbers.map(n => kept.warnings[n]).filter((w, i, all) => w && all.indexOf(w) === i);
        return found.length > 3 ? found.slice(0, 3).concat(["And more suspicious links"]) : found;
    }

    implicitHeight: loader.implicitHeight + (warnings.length ? below.implicitHeight + 6 : 0)

    // How far down its text the link starts, from 0 to 1.
    function where(link) {
        let before = 0;
        let found = -1;
        for (const span of content.spans ?? []) {
            if (span.link === link && found < 0)
                found = before;
            before += String(span.text).length;
        }
        return found < 0 || !before ? 0 : found / before;
    }

    // pigeon's own rows, outside everything the sender wrote.
    Column {
        id: below

        x: block.indent
        y: loader.implicitHeight + 6
        width: block.width - x
        spacing: 4

        Repeater {
            model: block.warnings

            delegate: Warning {
                required property string modelData

                width: below.width
                text: modelData
            }
        }
    }

    // A bar for each level of quoting.
    Repeater {
        model: block.quote

        Rectangle {
            required property int index

            x: index * 12
            width: 2
            height: block.height
            color: "#3c3838"
        }
    }

    Loader {
        id: loader

        x: block.indent
        width: block.width - x
        sourceComponent: block.kind === "heading" ? heading : block.kind === "item" ? item : block.kind === "table" ? table : block.kind === "picture" ? picture : block.kind === "rule" ? rule : paragraph
    }

    Component {
        id: paragraph

        Spans {
            width: loader.width
            spans: block.content.spans ?? []
            links: block.mail
            color: block.quote ? Theme.secondary : Theme.text
        }
    }

    Component {
        id: heading

        Spans {
            width: loader.width
            spans: block.content.spans ?? []
            links: block.mail
            color: block.quote ? Theme.secondary : Theme.text
            font.pixelSize: block.content.level === 1 ? 19 : block.content.level === 2 ? 16 : 14
            font.weight: Font.DemiBold
        }
    }

    Component {
        id: item

        Item {
            implicitHeight: words.implicitHeight

            Label {
                id: mark

                width: Math.max(14, implicitWidth)
                text: block.content.number ? block.content.number + "." : "•"
                color: Theme.secondary
            }

            Spans {
                id: words

                x: mark.width + 6
                width: parent.width - x
                spans: block.content.spans ?? []
                links: block.mail
                color: block.quote ? Theme.secondary : Theme.text
            }
        }
    }

    Component {
        id: table

        Table {
            width: loader.width
            rows: block.content.rows ?? []
            header: block.content.header === true
            links: block.mail
        }
    }

    Component {
        id: picture

        Picture {
            width: loader.width
            content: block.content
            loaded: block.kept.pictures[block.content.picture] ?? null
            mail: block.mail
        }
    }

    Component {
        id: rule

        Item {
            implicitHeight: 9

            Rectangle {
                y: 4
                width: parent.width
                height: 1
                color: "#3c3838"
            }
        }
    }
}
