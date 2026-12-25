// SPDX-License-Identifier: GPL-3.0-only
// One line of text. Much of what the panel shows was written by strangers, so
// text is never read as anything but text.

import QtQuick
import "Theme.js" as Theme

Text {
    textFormat: Text.PlainText
    color: Theme.text
    horizontalAlignment: Text.AlignLeft
    font.family: Theme.font
    font.pixelSize: 13
    elide: Text.ElideRight
    maximumLineCount: 1
}
