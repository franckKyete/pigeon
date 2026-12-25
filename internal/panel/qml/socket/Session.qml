// SPDX-License-Identifier: GPL-3.0-only
// One connection's worth of the format: the hello, the numbers of requests and
// who gets which line.

import QtQuick

QtObject {
    id: session

    property string version
    property bool ready: false
    property var watches: []
    property var byNumber: ({})
    property int last: 0

    // A line for pigeond.
    signal out(string line)

    function connected() {
        out(JSON.stringify({
            "hello": 0,
            "version": version
        }));
    }

    // What the watches showed stays until the new state arrives.
    function disconnected() {
        ready = false;
        byNumber = {};
    }

    function receive(line) {
        let message;
        try {
            message = JSON.parse(line);
        } catch (e) {
            return;
        }
        if (message.hello !== undefined) {
            ready = !message.error;
            if (ready) {
                for (const watch of watches)
                    watch.start();
            }
            return;
        }
        const watch = byNumber[message.watch ?? message.id];
        if (!watch)
            return;
        if (message.watch !== undefined)
            watch.take(message);
        else if (message.error)
            watch.failed(message.error);
    }

    function add(watch) {
        watches.push(watch);
        if (ready)
            watch.start();
    }

    function number() {
        return ++last;
    }

    function send(message) {
        if (ready)
            out(JSON.stringify(message));
    }

    function ask(request, fields) {
        send(Object.assign({
            "id": number(),
            "do": request
        }, fields));
    }
}
