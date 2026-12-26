// SPDX-License-Identifier: GPL-3.0-only
// One message of the open conversation: folded to one or two lines, or with its
// text.

import QtQuick
import "Theme.js" as Theme

Item {
    id: message

    required property string key
    required property string from
    required property string address
    required property string to
    required property string time
    required property bool unread
    required property string preview
    // What the panel keeps about it, a MessageState.
    required property var textState
    // Its attachments as JSON, the list of the row.
    required property string files
    readonly property var attached: JSON.parse(files)
    // The number of the file that the keys have selected here, or 0.
    property int selectedFile: 0

    readonly property bool open: textState.open
    // The blocks to draw, and a place for the button where the quoted text is.
    readonly property var entries: {
        const all = textState.blocks;
        if (textState.quoteShown)
            return all;
        const first = all.findIndex(b => b.folded);
        if (first < 0)
            return all;
        return all.slice(0, first).concat([
            {
                "kind": "quote"
            }
        ], all.slice(first).filter(b => !b.folded));
    }

    // The number of the link that the keys have selected here, or 0.
    property int selected: 0
    // It shows pictures that are parts of the email, which appear by themselves.
    readonly property bool inside: open && textState.blocks.some(b => b.source === "email")

    signal toggled
    signal linkClicked(int link)
    // 0 means that none is pointed at any more.
    signal linkHovered(int link)
    signal pictureWanted(int picture)
    signal insideWanted
    signal webWanted
    signal openFileWanted(int file)
    signal saveFileWanted(int file)
    signal cancelFileWanted(int file)

    function clickLink(link) {
        linkClicked(link);
    }

    function hoverLink(link) {
        linkHovered(link);
    }

    onInsideChanged: if (inside)
        insideWanted()
    Component.onCompleted: if (inside)
        insideWanted()

    // The links that are drawn, from the top: {link, item, at}.
    function links() {
        let found = [];
        for (let i = 0; i < blocks.count; i++) {
            const one = blocks.itemAt(i)?.item;
            for (const link of one?.linkNumbers ?? [])
                found.push({
                    "link": link,
                    "item": one,
                    "at": one.where(link)
                });
        }
        return found;
    }
    // The files that are drawn, from the top: {file, item}.
    function fileRows() {
        let found = [];
        for (let i = 0; i < attachments.count; i++) {
            const one = attachments.itemAt(i);
            if (one)
                found.push({
                    "file": one.content.file,
                    "opens": one.content.opens === true,
                    "item": one
                });
        }
        return found;
    }

    signal moreWanted
    signal quoteWanted

    implicitHeight: body.implicitHeight + 24

    Rectangle {
        width: parent.width
        height: 1
        color: Theme.selected
    }

    Column {
        id: body

        x: 16
        y: 12
        width: parent.width - 32
        spacing: 10

        Item {
            width: parent.width
            height: head.height

            Rectangle {
                visible: message.unread
                x: -12
                y: 4
                width: 8
                height: 8
                radius: 4
                color: Theme.unread
            }

            Column {
                id: head

                width: parent.width
                spacing: 3

                Item {
                    width: parent.width
                    height: name.height

                    Label {
                        id: name

                        width: Math.min(implicitWidth, when.x - 10)
                        text: message.from
                        font.weight: message.unread ? Font.DemiBold : Font.Normal
                    }

                    // The real address, so that a name can't pass for another.
                    Label {
                        visible: message.open && message.address !== message.from
                        x: name.width + 8
                        anchors.baseline: name.baseline
                        width: Math.max(0, when.x - 10 - x)
                        text: message.address
                        color: Theme.secondary
                        font.pixelSize: 11
                    }

                    Label {
                        id: when

                        anchors.right: parent.right
                        anchors.baseline: name.baseline
                        text: message.time
                        color: Theme.secondary
                        font.pixelSize: 11
                    }
                }

                Label {
                    visible: text !== ""
                    width: parent.width
                    text: message.open ? (message.to ? "to " + message.to : "") : message.preview
                    color: Theme.secondary
                    font.pixelSize: message.open ? 11 : 13
                }
            }

            MouseArea {
                anchors.fill: parent
                onClicked: message.toggled()
            }
        }

        Column {
            id: words

            visible: message.open
            width: parent.width
            spacing: 9

            // pigeond says what the sender learns before anything is loaded.
            TextButton {
                visible: message.textState.web > 0 && !message.textState.webShown
                text: message.textState.webLoading ? "Loading pictures…" : "Show pictures"
                onClicked: if (!message.textState.webLoading)
                    message.webWanted()
            }

            Repeater {
                id: blocks

                model: message.open ? message.entries : []

                delegate: Loader {
                    id: entry

                    required property var modelData

                    width: words.width
                    sourceComponent: modelData.kind === "quote" ? quote : block

                    Component {
                        id: block

                        Block {
                            width: entry.width
                            content: entry.modelData
                            mail: message
                            kept: message.textState
                        }
                    }

                    Component {
                        id: quote

                        Item {
                            implicitHeight: show.height

                            TextButton {
                                id: show

                                text: "Show quoted text, " + message.textState.quoted + (message.textState.quoted === 1 ? " line" : " lines")
                                onClicked: message.quoteWanted()
                            }
                        }
                    }
                }
            }

            Label {
                visible: text !== ""
                width: parent.width
                text: {
                    const state = message.textState;
                    if (state.status === "waiting")
                        return "Loading…";
                    if (state.status === "failed")
                        return "This text isn't available. " + state.error;
                    if (state.status === "done" && state.unreadable)
                        return "This email can't be shown as text";
                    return state.status === "done" && state.blocks.length === 0 ? "No text" : "";
                }
                color: Theme.secondary
                wrapMode: Text.Wrap
                maximumLineCount: 6
            }

            TextButton {
                visible: message.textState.loaded > 0 && message.textState.loaded < message.textState.parts && message.textState.status !== "waiting"
                text: "Show more"
                onClicked: message.moreWanted()
            }

            Repeater {
                id: attachments

                model: message.open ? message.attached : []

                delegate: Attachment {
                    required property var modelData

                    width: words.width
                    content: modelData
                    selected: message.selectedFile === modelData.file
                    onOpenWanted: message.openFileWanted(modelData.file)
                    onSaveWanted: message.saveFileWanted(modelData.file)
                    onCancelWanted: message.cancelFileWanted(modelData.file)
                }
            }
        }
    }
}
