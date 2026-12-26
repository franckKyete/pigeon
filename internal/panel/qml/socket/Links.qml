// SPDX-License-Identifier: GPL-3.0-only
// The links of the open conversation, asked about with "link.address" and
// "link.open", and the question that pigeond asks before something risky. The
// panel only ever sends a link's number.

import QtQuick

QtObject {
    id: links

    required property var session
    required property var texts
    // The open question, {text, yes, again}, or null. again sends the request
    // once more, with the key that means yes.
    property var question: null
    // Grows when what was asked no longer matters.
    property int round: 0

    signal said(string words)
    signal opened
    signal copied(string address)

    property Connections lost: Connections {
        target: links.session

        // A key works on the connection that got it only.
        function onReadyChanged() {
            if (!links.session.ready)
                links.drop();
        }
    }

    function drop() {
        round++;
        question = null;
    }

    function ask(confirm, again) {
        question = {
            "text": confirm.text,
            "yes": confirm.yes,
            "again": () => again(confirm.key)
        };
    }

    function answer(yes) {
        const open = question;
        question = null;
        if (yes && open)
            open.again();
    }

    function fields(key, link) {
        return {
            "message": key,
            "link": link
        };
    }

    // Asks for the address, to show it.
    function look(key, link, then) {
        const state = texts.of(key);
        const known = state.addresses[link];
        if (known !== undefined) {
            then?.(known);
            return;
        }
        const asked = round;
        session.ask("link.address", fields(key, link), (ok, error) => {
            if (asked !== links.round || error)
                return;
            // The site first: the address is what shows both.
            const sites = Object.assign({}, state.sites);
            sites[link] = ok.site ?? "";
            state.sites = sites;
            const addresses = Object.assign({}, state.addresses);
            addresses[link] = ok.address;
            state.addresses = addresses;
            then?.(ok.address);
        });
    }

    function copy(key, link) {
        look(key, link, address => copied(address));
    }

    function open(key, link, confirm) {
        const asked = round;
        const request = fields(key, link);
        if (confirm)
            request.confirm = confirm;
        session.ask("link.open", request, (ok, error, question) => {
            if (asked !== links.round)
                return;
            if (question)
                links.ask(question, again => links.open(key, link, again));
            else if (error)
                links.said(error.text);
            else
                links.opened();
        });
    }
}
