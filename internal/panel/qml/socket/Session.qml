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
    // What to do with the answers to requests, by their numbers.
    property var waiting: ({})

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
        waiting = {};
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
        if (message.watch === undefined && waiting[message.id]) {
            const done = waiting[message.id];
            delete waiting[message.id];
            done(message.ok, message.error, message.confirm);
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

    // done, if given, is called with the answer, the error or the question that
    // has to be answered first.
    function ask(request, fields, done) {
        const id = number();
        if (done && ready)
            waiting[id] = done;
        send(Object.assign({
            "id": id,
            "do": request
        }, fields));
    }
}
