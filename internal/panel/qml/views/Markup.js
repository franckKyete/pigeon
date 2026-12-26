// SPDX-License-Identifier: GPL-3.0-only
// The one way from a stranger's text to anything but plain text. Qt's own
// styled text can load pictures and follow addresses, so every character of the
// sender is escaped, and only bold, italics, a checked colour and a link's
// number are added.

.pragma library

function escape(text) {
    return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/\r/g, "")
    // Spaces and line ends as they are written.
    .replace(/\t/g, "    ").replace(/  /g, " &nbsp;").replace(/\n /g, "\n&nbsp;").replace(/\n/g, "<br>");
}

function number(value, most) {
    return Number.isInteger(value) && value > 0 && value <= most ? value : 0;
}

// styled says whether spans need more than plain text.
function styled(spans) {
    return spans.some(s => s.bold || s.italic || s.link || s.colour);
}

function plain(spans) {
    return spans.map(s => String(s.text)).join("");
}

// markup is the styled text of spans. The words of the selected link are in
// pigeon's red.
function markup(spans, selected) {
    let out = "";
    for (let i = 0; i < spans.length; i++) {
        const span = spans[i];
        let text = escape(span.text);
        if (i === 0 && text.startsWith(" "))
            text = "&nbsp;" + text.slice(1);
        const link = number(span.link, 1000000);
        const colour = link && link === selected ? 0xec5a60 : number(span.colour, 0xffffff);
        if (colour)
            text = "<font color=\"#" + colour.toString(16).padStart(6, "0") + "\">" + text + "</font>";
        if (span.italic)
            text = "<i>" + text + "</i>";
        if (span.bold)
            text = "<b>" + text + "</b>";
        if (link)
            text = "<a href=\"" + link + "\">" + text + "</a>";
        out += text;
    }
    return out;
}
