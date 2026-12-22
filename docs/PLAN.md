# Plan

Status: draft, to be challenged before any code is written. Settled decisions will be recorded in `docs/adr/`.

## Why

A terminal mail client only shows mail while it is open. Pigeon is light and always running: a tray icon signals new mail and opens a panel for reading threads, replying and writing, with a button to open the full client. Slack and other messaging apps come later, so the core must not be email-only.

## Decisions so far

| Topic | Decision |
|---|---|
| Names | Daemon `pigeond`, command line `pigeon` |
| Language | Go for the daemon, QML (Quickshell) for the panel |
| Compose | Full compose in the panel: attachments, drafts, signatures |
| First provider | Email (Gmail over IMAP/SMTP), then Slack |
| Full client | aerc by default, set by a configurable command |

## Overview

```
Gmail  <-- IMAP IDLE / SMTP -->  pigeond  <-- Unix socket, JSON -->  Quickshell panel
Slack  <-- later ------------->     |     <-- same socket -------->  pigeon (command line)
                                    +-- tray icon, notifications, SQLite cache, keyring
```

## Daemon

Entry point `cmd/pigeond`, packages under `internal/`:

- **`core`**: provider-neutral types (Account, Conversation, Message, Draft, Attachment) and an event bus.
- **`provider`**: a small interface (sync, fetch, send, change state) plus capability flags such as archive, subject, HTML and reactions. The panel shows only what a provider supports, so Slack does not have to pretend to be email.
- **`provider/email`**: IMAP IDLE on the inbox, reconnect with backoff, resync after sleep. Built for slow networks: recent headers first, bodies on demand, attachments only on click. Fetching uses `BODY.PEEK`, so nothing is marked read by accident.
- **`store`**: SQLite cache in the user's state folder, readable only by the user, with a size and age limit.
- **`outbox`**: every send is stored first, with a short undo delay. If the connection drops when the server may already have accepted the message, it becomes *unconfirmed* and pigeon asks. It never resends automatically.
- **`render`**: HTML to safe text, with no remote images or trackers.
- **`tray`**: StatusNotifierItem over D-Bus. Left click toggles the panel. The right-click menu has New email, Open mail client, Pause notifications and Quit.
- **`api`**: newline-delimited JSON requests and events on a socket in `$XDG_RUNTIME_DIR`, mode 0600, with a protocol version.

**Badge:** counts messages that arrived since the panel was last opened, not everything unread, so it stays useful with a large unread backlog.

**Secrets:** passwords and tokens live in the system keyring. Config files hold only the keyring lookup.

## Panel

A Quickshell config in `panel/`.

- List of recent conversations, thread view and compose view.
- Actions: reply, reply all, forward, archive, delete, mark read or unread, open in the full client.
- Drafts save automatically to the daemon, so closing the panel loses nothing.
- Connects with Quickshell's `Socket`. An `IpcHandler` lets the tray icon and a keyboard shortcut toggle it.
- Takes keyboard focus, and closes with Esc or a click outside.
- Follows the Waybar colours.

**Opening the full client:** focus its window if it is running, or start it in the configured terminal. aerc has no documented command to jump straight to one email by its ID, so "open this email in aerc" needs a small experiment first.

## Libraries

- `emersion/go-imap/v2`: still beta, so pin it and keep it behind the provider interface
- `emersion/go-message` and `emersion/go-smtp`
- `fyne.io/systray` or `godbus/dbus` for the tray
- `modernc.org/sqlite`: needs no C compiler
- `zalando/go-keyring`
- `slack-go/slack`, later

## Milestones

| # | Result | Done when |
|---|---|---|
| M0 | Risky parts tried out | A tray click opens a test panel; IDLE recovers after sleep; the full-client hand-off is chosen |
| M1 | Read-only daemon | New mail updates the badge and sends a notification; `pigeon list` prints threads |
| M2 | Reading panel | List and threads work, also offline from the cache |
| M3 | Actions | Archive, delete and read state match Gmail, with undo |
| M4 | Compose | New, reply, forward, attachments, drafts, signatures and undo send |
| M5 | Daily use | systemd user service, keyboard shortcut, install and uninstall steps |
| M6 | Slack | Added without changing core types beyond new capability flags |

## Testing

- Unit tests for threading, HTML rendering, outbox states and the socket protocol.
- Email tests run against a local fake IMAP/SMTP server, never a real inbox.
- Failure tests: network drop during sync and during send, laptop sleep, daemon restart with the panel open.
- Manual checks on a real inbox are read-only. Test emails go only to the tester's own address.

## Open questions

1. One email account, or several from the start?
2. App password or OAuth? OAuth is safer, but needs a Google Cloud project, and Gmail scopes have extra review rules for public apps.
3. Threads from standard mail headers, or Gmail's own thread IDs? The second is closer to the web version, but may need work on the IMAP library.
4. How much should be cached, and is an unencrypted cache acceptable?
5. Which messages deserve a notification: everything, or only people and chosen senders? Quiet hours?
6. Does opening a thread in the panel mark it read?
7. Are drafts local only, or synced to Gmail so other devices see them?
8. Tray icon only, or also a Waybar module with a visible number?
9. Panel shape: a dropdown under the bar, or a side panel?
10. Which Slack workspaces, and will their admins allow a custom app?
11. Does anything overlap with other personal tools, such as notifications or phone sharing?
12. Licence: MIT, GPL, or none for now?
