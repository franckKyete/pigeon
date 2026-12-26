// SPDX-License-Identifier: GPL-3.0-only
// Opening and saving the attachments of the open conversation. pigeond answers
// once that is done, and the rows of the conversation show how far it is. The
// panel only ever sends a file's number.

import QtQuick

QtObject {
    id: files

    required property var session

    signal said(string words)
    signal opened

    function ask(request, key, file, done) {
        session.ask(request, {
            "message": key,
            "file": file
        }, (ok, error) => {
            if (error)
                said(error.text);
            else if (!ok.cancelled)
                done?.(ok);
        });
    }

    function open(key, file) {
        ask("message.open_file", key, file, () => opened());
    }

    function save(key, file) {
        ask("message.save_file", key, file, ok => said("Saved in Downloads as " + ok.name));
    }

    function cancel(key, file) {
        ask("message.cancel_file", key, file);
    }
}
