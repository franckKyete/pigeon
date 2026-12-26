// SPDX-License-Identifier: GPL-3.0-only
// A paragraph of a sender's text, wrapped to its width.

import QtQuick
import "Theme.js" as Theme
import "Markup.js" as Markup

Text {
    id: text

    property var spans: []
    // What knows about links: {selected, clickLink, hoverLink}, or nothing.
    property var links: null
    readonly property bool styled: Markup.styled(spans)

    textFormat: styled ? Text.StyledText : Text.PlainText
    text: styled ? Markup.markup(spans, links ? links.selected : 0) : Markup.plain(spans)
    // Only the number that pigeon has written comes back.
    onLinkActivated: link => links?.clickLink(Number(link))
    onLinkHovered: link => links?.hoverLink(Number(link))
    color: Theme.text
    linkColor: Theme.text
    horizontalAlignment: Text.AlignLeft
    wrapMode: Text.Wrap
    font.family: Theme.font
    font.pixelSize: 13
    lineHeight: 1.15

    HoverHandler {
        cursorShape: text.hoveredLink ? Qt.PointingHandCursor : Qt.ArrowCursor
    }
}
