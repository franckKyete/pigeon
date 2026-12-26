# pigeon

A small message daemon for Linux desktops. It sits in the tray, tells you when new messages arrive, and opens a [Quickshell](https://quickshell.org) panel for reading threads, replying and writing. Your full mail client, such as [aerc](https://aerc-mail.org), stays one click away.

Email comes first. Slack and other messaging apps are planned.

**Status: being built.** The first two milestones can be tried. M1: new mail from Gmail and other IMAP servers in a tray icon, in popups and on the command line. M2: a panel that lists the inbox and folders, shows conversations, searches mail on this computer and on the servers, opens links and attachments, and hands an email to aerc. **M2 is built and tested automatically, but its maintainer has not yet tried it** on a real desktop or with real mail ([#77](https://github.com/franckKyete/pigeon/issues/77)). Pigeon only reads and never changes your mailbox. Nothing is ready for daily use. See [docs/PLAN.md](docs/PLAN.md) for the design and milestones, [docs/spec](docs/spec) for the rules of each area, and [GLOSSARY.md](GLOSSARY.md) for the vocabulary.

## Trying it

M2 is on the branch `M2`. There is no installer yet, so pigeon runs from its folder.

### What has to be installed

On Arch Linux:

```sh
# to build (make is part of base-devel)
sudo pacman -S --needed git go make
# for the panel
sudo pacman -S --needed quickshell qt6-declarative qt6-wayland inter-font
# to open links and attachments, and to open an email in aerc
sudo pacman -S --needed xdg-utils aerc xdg-terminal-exec
```

| Needed | For | Without it |
|---|---|---|
| Go 1.27 or newer | Building | |
| A keyring that runs and is unlocked, such as gnome-keyring, KWallet or KeePassXC | Passwords and the key of the stored mail | Pigeon waits |
| A notification service, such as mako or dunst | Popups | |
| Wayland with layer-shell, and `quickshell` 0.3.0 or newer in `PATH`, built for the Qt it runs with | The panel | No panel. Tray, popups and the `pigeon` command go on |
| Inter font | The panel's looks | The system's font is used |
| `xdg-open` (xdg-utils) | Links and "Open" on an attachment | Pigeon says it couldn't open it. Attachments can still be saved |
| `aerc`, and `xdg-terminal-exec` or `terminal` under `[full_client]` in the settings | `x`, open in aerc | Pigeon says why. A command of your own can take aerc's place |
| `hyprctl` (comes with Hyprland) | Bringing aerc's window to the front | The window stays where it is. Other desktops aren't handled |

### Building and running

1. `git switch M2 && make build`
2. `bin/pigeond` in one terminal. It keeps running and prints its log, which never contains mail or addresses.
3. `bin/pigeon account add` in another. For Gmail the password is an [app password](https://myaccount.google.com/apppasswords), not that of your Google account.
4. `bin/pigeon status`, until it says "Connected", and `bin/pigeon list`
5. `bin/pigeon toggle`, or click the tray icon, to open the panel.

To have a key for the panel, give your desktop one that runs `pigeon toggle` with its full path. In Hyprland's Lua settings:

```lua
hl.bind("SUPER + M", hl.dsp.exec_cmd("/path/to/pigeon/bin/pigeon toggle"))
```

### Coming from M1

Stop `pigeond`, run `git fetch && git switch M2 && git pull && make build`, and start it again. To be able to go back, copy the data first:

```sh
mkdir -m 700 ~/pigeon-m1-backup
cp -a "${XDG_STATE_HOME:-$HOME/.local/state}/pigeon" ~/pigeon-m1-backup/state
cp -a "${XDG_CACHE_HOME:-$HOME/.cache}/pigeon" ~/pigeon-m1-backup/cache
cp -a "${XDG_CONFIG_HOME:-$HOME/.config}/pigeon" ~/pigeon-m1-backup/config   # only if you have a settings file
```

- **Nothing to set up again.** Accounts, passwords, the number on the tray, a pause and the settings file stay.
- **The mail is downloaded again,** once: the list of the inbox, and of Sent within the age limit (90 days), then the texts of both, newest first, within that age and 500 MB. Mail that arrives meanwhile is listed, but not announced or counted. Older mail, other folders, attachments and pictures come when you ask for them.
- **M1 can't read the new cache.** To go back, stop `pigeond`, move the three folders aside, copy the backup back, then `git switch main && make build`. Don't add or remove accounts in between, as the passwords in the keyring are not part of the copy.

## Using the panel

A left click on the tray icon opens the panel, which sets the number to zero. `?` shows the keys in use. A click outside closes it.

These keys can't be changed: `Enter` opens, `Esc` goes one step back, the arrows move or scroll. The others can, under `[keys.list]` and `[keys.email]` in the settings file.

| In the list | Keys |
|---|---|
| Next, previous | `j` `k` |
| Half a page, a page | `Ctrl+d` `Ctrl+u`, `PgDn` `PgUp` |
| First, last | `g` `G` |
| Open | `Enter` |
| Close (in search results: back to the inbox) | `q`, `Esc` |
| Search all mail | `/` |
| Next, previous search result | `n` `N` |
| Folders and accounts | `c` |
| Open in the full client | `x` |
| Show the keys | `?` |

| In an open conversation | Keys |
|---|---|
| Scroll | `j` `k` |
| Half a page, a page | `Ctrl+d` `Ctrl+u`, `PgDn` `PgUp` |
| Next, previous conversation | `J` `K` |
| Next unread message | `n` |
| Select the next, previous link or attachment | `Tab` `Shift+Tab` |
| Open, copy the link whose address shows | `Ctrl+l` `Ctrl+y` |
| Open, save an attachment | `o` `S` |
| Back to the list | `q`, `Esc` |
| Search, folders, full client, keys | `/` `c` `x` `?` |

In the search field, the arrows and `PgDn` `PgUp` move in the results, `Enter` also asks the servers, and `Esc` closes the search. Words match on this computer as you type. `from:`, `to:`, `subject:`, `before:`, `after:` (a date such as `2026-01-31`) and `is:unread` narrow it down. To a question pigeon asks, `Enter` says yes, `Esc` or `q` no.

Reading marks nothing as read. Archive, delete, reply and the like aren't there yet.

## Commands

| Command | Does |
|---|---|
| `pigeon toggle` | Opens or closes the panel |
| `pigeon list --unread` | Prints the conversations in the inbox |
| `pigeon pause 1h`, `pigeon resume` | Keeps popups back. The number goes on counting |
| `pigeon status --trace 10m` | Logs every step for ten minutes, without mail or addresses |
| `pigeon config example` | Prints a settings file with every setting and its default |
| `pigeon account set ACCOUNT client_name=NAME` | Says what aerc calls the account, if not the same |
| `pigeon account remove NAME` | Forgets an account and its mail on this computer |

The tray icon's menu has the pauses and "Quit".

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
