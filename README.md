# pigeon

A small message daemon for Linux desktops. It sits in the tray, tells you when new messages arrive, and opens a [Quickshell](https://quickshell.org) panel for reading threads, replying and writing. Your full mail client, such as [aerc](https://aerc-mail.org), stays one click away.

Email comes first. Slack and other messaging apps are planned.

**Status: being built.** The first milestone can be tried: new mail from Gmail and other IMAP servers in a tray icon, in popups and on the command line. It only reads and never changes your mailbox. The panel is being built: so far it lists the inbox and folders, shows conversations, searches mail, opens and saves attachments, and hands an email to aerc (`x`). "Open" on a popup opens its email there, and `?` shows its keys. Nothing is ready for daily use. See [docs/PLAN.md](docs/PLAN.md) for the design and milestones, [docs/spec](docs/spec) for the rules of each area, and [GLOSSARY.md](GLOSSARY.md) for the vocabulary.

## Trying it

You need Go 1.27, a keyring that runs and is unlocked, such as gnome-keyring, KWallet or KeePassXC, and a notification service. The panel needs Wayland with layer-shell and Quickshell 0.3.0 or newer, and looks best with the Inter font. There is no installer yet, so pigeon runs from its folder.

1. `make build`
2. `bin/pigeond` in one terminal. It keeps running and prints its log, which never contains mail or addresses.
3. `bin/pigeon account add` in another. For Gmail the password is an [app password](https://myaccount.google.com/apppasswords), not that of your Google account.
4. `bin/pigeon status`, until it says "Connected", and `bin/pigeon list`

| Command | Does |
|---|---|
| `pigeon toggle` | Opens or closes the panel |
| `pigeon list --unread` | Prints the conversations in the inbox |
| `pigeon pause 1h`, `pigeon resume` | Keeps popups back. The number goes on counting |
| `pigeon status --trace 10m` | Logs every step for ten minutes, without mail or addresses |
| `pigeon config example` | Prints a settings file with quiet hours and how long mail is stored |
| `pigeon account remove NAME` | Forgets an account and its mail on this computer |

A left click on the tray icon opens the panel, which sets the number to zero. `j` and `k` move, `Esc` or a click outside closes it. Its menu has the pauses and "Quit".

## The number in Waybar

The tray icon shows how many messages arrived since you last opened the panel. Waybar can show the same number, without a tray. Until there is an installer, write the full path to `bin/pigeon`:

```jsonc
"custom/pigeon": {
  "exec": "pigeon badge --follow",
  "return-type": "json",
  "format": "✉ {}",
  "hide-empty-text": true,
  "restart-interval": 5,
  "on-click": "/path/to/bin/pigeon toggle"
}
```

```css
#custom-pigeon.offline { opacity: 0.5; }
#custom-pigeon.silent { font-style: italic; }
#custom-pigeon.needs_you { color: #e9b44c; }
```

## Building and testing

Pigeon needs Go 1.27 and nothing else to build. `make build` puts `pigeond` and `pigeon` in `bin/`.

| Command | Runs | Needs |
|---|---|---|
| `make test` | The quick tests | Nothing else. The panel's view tests run too if what they need is installed |
| `make test-all` | Everything automatic | `dbus`, `dovecot` 2.4, `gcc` for the race detector, and for the panel Quickshell, `qmltestrunner`, Inter, `sway`, `wtype`, `wl-clipboard`, `grim` and `pgrep` |

`make test-all` starts its own servers and its own D-Bus, and never touches your desktop or your mail. Run it as an ordinary user.

## Licence

Copyright (C) 2026 franckKyete

Pigeon is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License version 3 only, as published by the Free Software Foundation. It comes without any warranty. See [LICENSE](LICENSE) for the details.

Contributions are accepted under the same licence.

The agent skills in `.agents/skills/` (also linked from `.claude/skills/`) were written by other people and are under the MIT licence, not pigeon's. The files in `docs/agents/` are copied from them and under the same MIT licence. See [.agents/skills/LICENSE](.agents/skills/LICENSE).
