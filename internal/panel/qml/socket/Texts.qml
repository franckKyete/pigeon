// SPDX-License-Identifier: GPL-3.0-only
// The texts of the open conversation, asked for with "message.text".

import QtQuick

QtObject {
    id: texts

    required property var session
    // Asked for at once. More would keep other requests waiting.
    readonly property int most: 2
    property var states: new Map()
    property var queue: []
    property var running: new Set()
    // Grows with each conversation, so that late answers are dropped.
    property int round: 0
    readonly property alias busy: state.busy

    property QtObject state: QtObject {
        id: state

        property bool busy: false
    }

    // Another conversation: what was asked about the last one is dropped.
    signal cleared

    property Component make: Component {
        MessageState {}
    }

    property Connections lost: Connections {
        target: texts.session

        // What was asked for on the old connection is asked for again.
        function onReadyChanged() {
            if (!texts.session.ready) {
                texts.queue = Array.from(texts.running).concat(texts.queue);
                texts.running.clear();
            } else {
                texts.next();
            }
        }
    }

    function reset() {
        round++;
        for (const one of states.values())
            one.destroy();
        states = new Map();
        queue = [];
        running.clear();
        state.busy = false;
        cleared();
    }

    function of(id) {
        let one = states.get(id);
        if (!one) {
            one = make.createObject(texts);
            states.set(id, one);
        }
        return one;
    }

    // Asks for the next part of a message's text, unless it is on its way or
    // nothing is left.
    function want(id) {
        const one = of(id);
        if (one.status === "waiting" || one.status === "done" && one.loaded >= one.parts)
            return;
        one.status = "waiting";
        one.error = "";
        queue.push(id);
        next();
    }

    // Tries again what couldn't be fetched.
    function retry() {
        for (const [id, one] of states) {
            if (one.status === "failed" && one.open)
                want(id);
        }
    }

    function next() {
        while (session.ready && running.size < most && queue.length)
            ask(queue.shift());
        state.busy = running.size > 0 || queue.length > 0;
    }

    function ask(id) {
        const one = of(id);
        const asked = round;
        running.add(id);
        session.ask("message.text", {
            "message": id,
            "part": one.loaded
        }, (ok, error) => {
            if (asked !== texts.round)
                return;
            texts.running.delete(id);
            if (error) {
                one.status = "failed";
                one.error = error.text;
            } else {
                one.blocks = one.blocks.concat(ok.blocks);
                one.parts = ok.parts;
                one.loaded = Math.min(one.loaded + 1, ok.parts);
                one.quoted = ok.quoted ?? 0;
                one.web = ok.web ?? 0;
                const warnings = Object.assign({}, one.warnings);
                for (const warning of ok.warnings ?? []) {
                    for (const link of warning.links)
                        warnings[link] = warning.text;
                }
                one.warnings = warnings;
                one.unreadable = ok.unreadable === true;
                one.status = "done";
            }
            texts.next();
        });
    }
}
