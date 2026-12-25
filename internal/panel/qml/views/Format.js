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
