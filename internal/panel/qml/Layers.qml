// SPDX-License-Identifier: GPL-3.0-only
// The window: two layers of the desktop. Only this file and Transport.qml need
// Quickshell, so everything else can be tested without a desktop.

import QtQuick
import Quickshell
import Quickshell.Wayland

Scope {
    id: layers

    readonly property App app: content

    // An invisible layer over everything, also the bar. A click on it closes the
    // panel, and doesn't reach what is behind.
    PanelWindow {
        id: catcher

        visible: content.open
        anchors {
            top: true
            bottom: true
            left: true
            right: true
        }
        exclusionMode: ExclusionMode.Ignore
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "pigeon-catcher"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.None

        MouseArea {
            anchors.fill: parent
            acceptedButtons: Qt.AllButtons
            onPressed: content.close()
        }
    }

    // The card, under the bar at the top right, with the keyboard.
    PanelWindow {
        id: side

        // Only once the catcher is there, so that the card is above it.
        visible: content.open && catcher.backingWindowVisible
        anchors {
            top: true
            bottom: true
            right: true
        }
        margins {
            top: 10
            right: 10
            bottom: 10
        }
        implicitWidth: Math.min(388, (screen ? screen.width : 408) - 20)
        // Keeps clear of the bar, and reserves no room of its own.
        exclusionMode: ExclusionMode.Normal
        exclusiveZone: 0
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "pigeon-panel"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive
        // Below the card, clicks go on to the catcher.
        mask: Region {
            item: content
        }

        onVisibleChanged: if (visible)
            content.forceActiveFocus()

        App {
            id: content

            width: parent.width
            height: Math.min(624, parent.height)
            version: Quickshell.env("PIGEON_VERSION") ?? ""

            // Asked to open while it is open already: it is on screen.
            onOpening: if (side.backingWindowVisible)
                content.onScreen()
        }

        Connections {
            target: content.Window.window

            function onFrameSwapped() {
                content.onScreen();
            }
        }
    }
}
