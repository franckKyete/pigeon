// SPDX-License-Identifier: GPL-3.0-only
// The pictures of the open conversation, asked for with
// "message.show_pictures". pigeond loads them and says where its own copies are.

import QtQuick

QtObject {
    id: pictures

    required property var session
    required property var texts
    // Messages whose pictures inside them wait to be asked for, one at a time.
    property var queue: []
    property bool running: false
    property int round: 0

    // pigeond wants a yes first.
    signal asked(var question, var again)
    signal said(string words)

    property Connections cleared: Connections {
        target: pictures.texts

        function onCleared() {
            pictures.round++;
            pictures.queue = [];
            pictures.running = false;
        }
    }

    property Connections lost: Connections {
        target: pictures.session

        // pigeond removes the copies with the connection.
        function onReadyChanged() {
            if (pictures.session.ready)
                return;
            pictures.round++;
            pictures.queue = [];
            pictures.running = false;
            for (const state of pictures.texts.states.values()) {
                state.pictures = {};
                state.insideAsked = false;
                state.webLoading = false;
                state.webShown = false;
            }
        }
    }

    function take(state, answer) {
        const all = Object.assign({}, state.pictures);
        for (const one of answer.pictures)
            all[one.picture] = one;
        state.pictures = all;
    }

    function send(key, from, more, done) {
        const asked = round;
        session.ask("message.show_pictures", Object.assign({
            "message": key,
            "from": from
        }, more), (ok, error, question) => {
            if (asked === pictures.round)
                done(ok, error, question);
        });
    }

    // The pictures inside a message that appear by themselves.
    function inside(key) {
        const state = texts.of(key);
        if (state.insideAsked || !session.ready)
            return;
        state.insideAsked = true;
        queue.push(key);
        next();
    }

    function next() {
        if (running || !queue.length)
            return;
        const key = queue.shift();
        const state = texts.of(key);
        running = true;
        send(key, "email", {}, (ok, error) => {
            running = false;
            if (error)
                state.insideAsked = false;
            else
                take(state, ok);
            next();
        });
    }

    // Once back online, what wasn't available is asked for again.
    function retry() {
        for (const [key, state] of texts.states) {
            if (Object.values(state.pictures).some(p => p.state === "failed")) {
                state.insideAsked = false;
                inside(key);
            }
        }
    }

    // One large picture inside a message, on a click.
    function one(key, picture) {
        const state = texts.of(key);
        send(key, "email", {
            "picture": picture
        }, (ok, error) => {
            if (error)
                said(error.text);
            else
                take(state, ok);
        });
    }

    // Those from the internet. Each time pigeond asks first.
    function web(key, confirm) {
        const state = texts.of(key);
        state.webLoading = confirm !== undefined;
        send(key, "web", confirm ? {
            "confirm": confirm
        } : {}, (ok, error, question) => {
            state.webLoading = false;
            if (question)
                asked(question, again => web(key, again));
            else if (error)
                said(error.text);
            else {
                take(state, ok);
                state.webShown = true;
            }
        });
    }
}
