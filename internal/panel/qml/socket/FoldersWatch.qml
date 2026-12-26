// SPDX-License-Identifier: GPL-3.0-only
// The watch "folders": those of every account.

import QtQuick

Watch {
    readonly property var sorted: rows.slice().sort((a, b) => a.order < b.order ? -1 : a.order > b.order ? 1 : 0)

    name: "folders"
}
