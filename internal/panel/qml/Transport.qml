// SPDX-License-Identifier: GPL-3.0-only
// The connection to pigeond. It only carries lines; what they mean is in
// socket/.

import QtQuick
import Quickshell.Io

Item {
    id: transport

    required property var session
    property string path

    Socket {
        id: socket

        path: transport.path
        parser: SplitParser {
            onRead: line => transport.session.receive(line)
        }
        onConnectionStateChanged: {
            if (connected) {
                transport.session.connected();
            } else {
                transport.session.disconnected();
                again.start();
            }
        }
    }

    Timer {
        id: again

        interval: 500
        onTriggered: socket.connected = true
    }

    // Not before the Connections below listen: a local socket can be connected
    // at once.
    Component.onCompleted: socket.connected = true

    Connections {
        target: transport.session

        function onOut(line) {
            socket.write(line + "\n");
            socket.flush();
        }
    }
}
