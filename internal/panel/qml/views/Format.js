// SPDX-License-Identifier: GPL-3.0-only
// How the panel writes things.

.pragma library

var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

// time shows as much of a time as is needed to tell it from now.
function time(millis, now) {
    const t = new Date(millis);
    if (t.toDateString() === now.toDateString())
        return String(t.getHours()).padStart(2, "0") + ":" + String(t.getMinutes()).padStart(2, "0");
    const day = t.getDate() + " " + months[t.getMonth()];
    return t.getFullYear() === now.getFullYear() ? day : day + " " + t.getFullYear();
}

function senders(all) {
    return all.map(s => s.own ? "me" : s.name).join(", ") || "Unknown sender";
}

// size writes a number of bytes as people say it.
function size(bytes) {
    if (bytes < 1000)
        return bytes + " B";
    const units = ["kB", "MB", "GB"];
    let n = bytes / 1000;
    let i = 0;
    while (n >= 999.5 && i < units.length - 1) {
        n /= 1000;
        i++;
    }
    return (n < 9.95 ? n.toFixed(1) : String(Math.round(n))) + " " + units[i];
}
