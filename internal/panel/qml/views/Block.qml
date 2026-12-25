// SPDX-License-Identifier: GPL-3.0-only
// One block of a text, in pigeon's own style.

import QtQuick
import "Theme.js" as Theme

Item {
    id: block

    required property var content
    readonly property string kind: content.kind
    readonly property int quote: Math.max(0, Math.min(content.quote ?? 0, 4))
    readonly property int indent: quote * 12 + (kind === "item" ? Math.max(0, Math.min((content.level ?? 1) - 1, 5)) * 18 : 0)

    implicitHeight: loader.implicitHeight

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
            color: block.quote ? Theme.secondary : Theme.text
        }
    }

    Component {
        id: heading

        Spans {
            width: loader.width
            spans: block.content.spans ?? []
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
        }
    }

    // Nothing is loaded: only what describes the picture, in its frame.
    Component {
        id: picture

        Item {
            implicitHeight: frame.height

            Rectangle {
                id: frame

                width: Math.min(parent.width, Math.max(160, alt.implicitWidth + 24))
                height: alt.height + 20
                color: "transparent"
                border.color: "#3c3838"
                radius: 4

                Label {
                    id: alt

                    x: 12
                    y: 10
                    width: parent.width - 24
                    text: block.content.alt ? "Picture: " + block.content.alt : "Picture"
                    color: Theme.secondary
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                }
            }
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
