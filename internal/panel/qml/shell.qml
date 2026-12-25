// SPDX-License-Identifier: GPL-3.0-only
// What pigeond starts Quickshell with. Everything else is in the files beside
// this one.

import Quickshell

ShellRoot {
    Layers {
        id: layers
    }

    Transport {
        session: layers.app.session
        path: Quickshell.env("PIGEON_SOCKET")
    }
}
