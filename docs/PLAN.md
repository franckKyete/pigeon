# Plan

Pigeon is a small mail daemon for Linux desktops with a quick panel. This is the build-ready spec for its email version, milestones M0 to M5. The rules for each area are in [`spec/`](spec/), hard-to-reverse choices are in [`adr/`](adr/), and the words used are in the [glossary](../GLOSSARY.md).

**Status:** planned in full. M1 is done. M2 is built, with automatic tests, but the maintainer has not tried it yet: trying it on their computer and real accounts is [#77](https://github.com/franckKyete/pigeon/issues/77), and M2 is not done before that. The longer trial with real accounts ([#45](https://github.com/franckKyete/pigeon/issues/45)) starts after M2, alongside the next milestone, and no milestone waits for it. What M1 found is in [the notes for M2](notes/m1-for-m2.md), and what building M2 taught is in [the notes for M3](notes/m2-for-m3.md).

## Why

A terminal mail program only shows mail while it is open. Pigeon is light and always running. A tray icon signals new mail and opens a panel for reading, answering and writing, with a way to open the full client. Slack and other services come later, so the core must not be email-only.

## Overview

```
Gmail, IMAP servers  <-- IMAP / SMTP -->  pigeond  <-- socket, JSON -->  Quickshell panel
Calendars  <-- iCal link / CalDAV ----->     |     <-- same socket --->  pigeon (command)
Slack  <-- later ---------------------->     |     <-- same socket --->  your own tools, if allowed
                                             +-- tray icon, popups, encrypted database, keyring
```

| Part | Choice |
|---|---|
| Daemon | `pigeond`, in Go |
| Panel | QML, run by Quickshell. Wayland with layer-shell, Hyprland first |
| Command | `pigeon` |
| Accounts | Several from the start: Gmail and any IMAP server |
| Full client | aerc, or one command of your own |
| Licence | GPL-3.0-only ([#20](https://github.com/franckKyete/pigeon/issues/20)) |

## Principles

1. **One way to call every service.** The core uses the same interfaces for Gmail, IMAP and later Slack, and never checks which one it is. Differences stay inside the provider.
2. **The daemon decides, the panel draws.** Rules, stored data and safety questions are in the daemon.
3. **Never lose mail, never send twice, never delete for good.** The one exception is pigeon's own outdated copies of a draft. When it isn't clear whether something was sent, pigeon asks.
4. **Private by default.** Everything stored is encrypted, nothing in an email is loaded from the internet by itself, and logs never contain mail.
5. **What strangers wrote is only ever text.** It never becomes markup, a command or a file name without being checked.

## The spec

| File | Covers |
|---|---|
| [Contracts](spec/contracts.md) | The Go interfaces for providers, calendars and the outbox |
| [Accounts](spec/accounts.md) | Signing in, passwords, encryption of connections |
| [Mail](spec/mail.md) | Connections, Gmail, conversations, folders, storage, search |
| [New mail](spec/new-mail.md) | Badge, popups, pause, quiet hours, snooze |
| [Reading](spec/reading.md) | HTML, links, pictures, unsubscribe, read state |
| [Writing](spec/writing.md) | Sender, suggestions, replies, attachments, drafts |
| [Sending](spec/sending.md) | Undo, outbox, unconfirmed emails, sent copies |
| [Invitations](spec/invitations.md) | Conflicts, answers, calendars |
| [Panel](spec/panel.md) | Layout, colours, keys, tray icon |
| [Full client](spec/full-client.md) | Opening an email in aerc or another program |
| [Socket](spec/socket.md) | How panel, command and your own tools talk to the daemon |
| [Running](spec/running.md) | Settings, commands, service, install, logs, updates |
| [Testing](spec/testing.md) | Test servers, faults, the real Gmail check |

Tables called "Decided by the maintainer" change only with the maintainer's agreement. The other details follow from them. If building shows that one doesn't work, change it here in the same commit.

## Milestones

Each one ends with something usable. It is done when the automatic tests pass, its checks are done, and every difference is fixed or written into the spec.

### M0: risky parts tried out. Done

A tray click opens a focused panel, mail recovers after sleep, and an email can be handed to aerc. The results are in [#6](https://github.com/franckKyete/pigeon/issues/6), [#7](https://github.com/franckKyete/pigeon/issues/7) and [#9](https://github.com/franckKyete/pigeon/issues/9).

### M1: the daemon, read-only. Done

- **First, before anything is built on them:** measure the encrypted database with 500 MB of made-up mail, including text search. Check whether Quickshell stays the same process after its own crash.
- **Base:** contracts, encrypted storage, keyring, preferences file, logs, socket with format number 0, test servers, GitHub tests
- **Accounts** by command: add, list, set, main, remove
- **Mail:** Gmail and IMAP sync, conversations, recovery after sleep
- **Signals:** tray icon with number, popups, pause, quiet hours, Waybar
- **Commands:** `list`, `status`, `badge`, `pause`, `resume`, `account`, `config`

**Done when** new mail on two accounts, one of them Gmail, changes the number and shows a popup, also after sleep, and `pigeon list` prints the conversations.

Until the panel exists, a click on the tray icon only sets the number to zero, and popups have no "Open".

### M2: the reading panel. Built, not yet tried by the maintainer

- **Panel:** window, list, folders, conversations, keys, crash recovery, screenshots
- **Emails:** HTML as blocks, links, pictures, quoted text, opening and saving attachments
- **Search** on this computer and on the servers
- **Full client:** aerc and one command of your own
- **Popups** get "Open". `pigeon toggle`

**Done when** mail can be read and searched in the panel, also offline, and opened in aerc.

**The real mailbox is still read-only.** Reading in the panel therefore doesn't mark mail as read yet, neither here nor on the server.

### M3: actions

- **Read state:** marking on sight, mark read and unread
- **Archive, move, delete**, held for 10 seconds, with undo. Missing Archive, Trash and Sent folders are created
- **Snooze** with its view
- **Updates that keep data:** an encrypted copy before converting, because from here on pigeon holds data that exists nowhere else

**Done when** these match Gmail, undo is exact, and the real Gmail check has passed. Only then may pigeon change the real mailbox.

### M4: writing and sending

- **Writing:** new, reply, forward, quotes, signatures, aliases, suggestions, attachments, `pigeon compose` and email links
- **Drafts** saved and synced
- **Sending:** outbox with all its states, undo, sent copies
- **Unsubscribe**, all three ways

**Done when** every fault in [testing](spec/testing.md) leaves no email lost or sent twice, and the real Gmail check has passed for sending and drafts.

### M5: invitations and daily use

This is the largest one. Its parts don't depend on each other and can be built in any order:

1. **Invitations and calendars:** card, conflicts, answers, iCal links, CalDAV, `pigeon calendar`
2. **Settings in the panel:** account and calendar forms, "Sign in again"
3. **Your own tools:** `[tools] access`, the popup, `[panel] command`, `docs/protocol.md`. The format becomes number 1 and stays stable
4. **Running:** service, install, `restore`, `uninstall`, `mail-links`, shortcut

**Done when** pigeon has been the maintainer's daily mail tool for a week, installed as described, without a lost email or a lost draft.

### Later

Slack was M6 in the first plan, and stays a later effort of its own.

## What still has to be proven

Nothing here blocks the start. Each point is checked in the milestone named, either in the real Gmail check or by hand in about 10 minutes.

| When | Real Gmail | By hand |
|---|---|---|
| **M1** | Read-only: app password, features offered, both connections, thread IDs, which address an email reached, daily reconnects | One real sleep, switching networks, popups and do-not-disturb, locked screen, number on the tray, Waybar |
| **M2** | Read-only: search, long conversations | Focus, `Esc`, click outside, unfolding, two monitors, scale, keyboard layout, a few real newsletters, colours, whether 3 lines feel right for *seen*, aerc and its window |
| **M3** | Archive, move, delete, read state across labels. Whether moving to Trash drops the connection ([go-imap #666](https://github.com/emersion/go-imap/issues/666)) | Whether 10 seconds feel right |
| **M4** | `Message-ID` kept, how soon a copy is in Sent, the same email twice, drafts replaced, an alias that isn't set up | The formatted copy in Gmail and on a phone, file dialog, pasting, a draft changed on the phone |
| **M5** | What a private iCal link contains and how late it is, what an emailed answer changes in Google Calendar | Answer an invitation sent from another address of yours. Service, login, shutdown during a send, delay before sleep, shortcut, email links from a browser, install, update, uninstall |

**Checked by the automatic tests**, because nothing was run against them yet: the pretend Gmail, servers without MOVE, UIDPLUS or CONDSTORE, both calendar servers, every fault, and the same screenshots on the desk computer and on GitHub.

**Not tested by us.** These stay assumptions: Microsoft 365, iCloud, Fastmail and other services, Sway, niri and KDE, clients other than aerc, and unsubscribing from real senders.

**Known limits**

- A reply that arrives in the instant an archive goes out may be archived too. It stays unread.
- An email from a restored home-folder backup can go out twice if its copy in Sent is gone and you pressed send less than an hour before.
- A program running as you can get around the `[tools]` switch.
- Gmail's daily limit, spam decisions and bounces are only visible as far as Gmail reports them.

## Libraries

| Library | For |
|---|---|
| `emersion/go-imap/v2` | IMAP. Beta, so pin it (`v2.0.0-beta.10`) and keep it inside the shared mail library |
| `emersion/go-smtp`, `go-message`, `go-msgauth` | Sending, building and reading emails, signatures |
| `ncruces/go-sqlite3` | Encrypted database, no C compiler |
| `fyne.io/systray`, `godbus/dbus` | Tray, notifications, keyring, sleep signal, file dialog |
| `golang.org/x/net`, `x/image` | HTML, WebP, colour names |
| `pelletier/go-toml/v2` | Preferences |
| `emersion/go-webdav`, `kentonium3/rrule-go` | CalDAV, repeating events |

A new library must be compatible with GPL-3.0. MIT, BSD, Apache-2.0, MPL-2.0 and LGPL are. Every source file starts with `// SPDX-License-Identifier: GPL-3.0-only`, in Go followed by an empty line.

## Out of scope

- Slack and other services, and Google sign-in (OAuth)
- Packaging, releases and support documents
- GNOME and X11
- A calendar view
- Reporting spam
- Marking several emails at once, creating or renaming folders, adding a Gmail label without moving: use the full client
