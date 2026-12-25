// SPDX-License-Identifier: GPL-3.0-only
// A paragraph of a sender's text, wrapped to its width.

import QtQuick
import "Theme.js" as Theme
import "Markup.js" as Markup

Text {
    id: text

    property var spans: []
    readonly property bool styled: Markup.styled(spans)

    textFormat: styled ? Text.StyledText : Text.PlainText
    text: styled ? Markup.markup(spans) : Markup.plain(spans)
    color: Theme.text
    linkColor: Theme.text
    horizontalAlignment: Text.AlignLeft
    wrapMode: Text.Wrap
    font.family: Theme.font
    font.pixelSize: 13
    lineHeight: 1.15
}
