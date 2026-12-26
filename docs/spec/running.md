# Settings, commands and daily use

**Accounts and calendars are managed in the panel or with the `pigeon` command. Preferences live in one text file that only you edit.** Pigeon runs as a user service, and a key that you set in your desktop opens it. Uninstalling keeps your data unless you ask for it to be removed.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Where settings live | Split by kind: accounts and calendars in the panel or by command, stored encrypted. Preferences in a text file only the user edits |
| Keys and colours | Keys can be changed, colours can't |
| Links to email addresses (`mailto:`) | Pigeon offers itself as a mail app. The current default stays until you switch |
| Uninstall | Keeps the data unless asked to remove it |

## Where each setting lives

The rule: something about one account or calendar is stored with it, and a preference goes in the file. No setting has two homes.

**In the file**

| Setting | Default | From |
|---|---|---|
| Age limit for stored mail | 90 days. 7 days to 10 years (3650 days) allowed | [mail](mail.md) |
| Size limit for stored text | 500 MB. 50 MB to 100 GB allowed | [mail](mail.md) |
| Snooze times | 3 hours, tomorrow 08:00, Monday 08:00 | [new mail](new-mail.md) |
| Quiet hours | Off | [new mail](new-mail.md) |
| Undo time, one for sending and one for archive, delete and move | 10 seconds each. 5 to 30 allowed, never off | [sending](sending.md) |
| Ask before sending something that got stuck | After 1 hour. 10 minutes to 24 hours allowed | [sending](sending.md) |
| Words that mean an attachment | `attached`, `attachment`, `enclosed`. An empty list turns the check off | [writing](writing.md) |
| Full client | aerc, or one command | [full client](full-client.md) |
| Terminal that starts it | `xdg-terminal-exec` if installed, otherwise pigeon asks you to set it | [full client](full-client.md) |
| Keys | aerc style | [panel](panel.md) |
| What your own tools may do on the socket | `"command"`: the same as the `pigeon` command. `"all"` opens the rest | [socket](socket.md) |
| Your own panel instead of the built-in one | Empty | [socket](socket.md) |

**With the account or calendar** (panel or command)

| Setting | Default | From |
|---|---|---|
| Name, address, server | Found or typed when adding it | [accounts](accounts.md) |
| Sender name | Asked when adding the account | [writing](writing.md) |
| Confirmed aliases, and addresses you said no to | None | [writing](writing.md) |
| Signature for each address | Empty | [writing](writing.md) |
| Main account | The first one added. If it is removed, the next one | [writing](writing.md) |
| Name in aerc | Its name in pigeon | [full client](full-client.md) |
| Save sent copies | Automatic | [sending](sending.md) |
| Accepted certificate, or no encryption | No, asked once | [accounts](accounts.md) |
| Archive, Trash and Sent folders | Found by pigeon, shown only | [mail](mail.md), [sending](sending.md) |
| Calendars switched on | All | [invitations](invitations.md) |
| Main calendar | Asked at the first writable one | [invitations](invitations.md) |

**Not settings**

- **Pictures, colours and links in emails** ([reading](reading.md)) have no setting so far.
- **Remembered by pigeon:** a running pause ([new mail](new-mail.md)) and the list of known addresses ([writing](writing.md)).
- **Only in the keyring:** passwords, iCal links and the database key.
- **Fixed in the code:** the 2-minute check, the 15-second reply limit, the 15-minute calendar refresh, the 5 MB draft limit and the panel's size.

## The file

`~/.config/pigeon/config.toml`. It is optional, and pigeon never writes to it. `pigeon config example` prints one with every setting and its default.

**A setting appears with the milestone that uses it.** Until then its name is unknown, and counts as a mistake like any other, so no setting is accepted without having an effect. M1 has `[quiet_hours]` and `max_age`, M2 adds `max_size`. This is the file with everything that is planned:

```toml
[storage]
max_age = "90d"
max_size = "500MB"

[snooze]
later_today = "3h"
tomorrow = "08:00"
next_week = "monday 08:00"

[undo]
send = "10s"
changes = "10s"      # archive, delete, move

[outbox]
ask_after = "1h"

[writing]
attachment_words = ["attached", "attachment", "enclosed"]

[quiet_hours]        # a time past midnight belongs to the day it starts on
monday = "22:00-07:00"

[full_client]
terminal = ["foot"]                             # leave out for xdg-terminal-exec
command = ["thunderbird", "mid:{message-id}"]   # leave out for aerc

[tools]
access = "command"   # or "all"

[panel]
command = []         # for example ["quickshell", "-p", "/path"]

[keys.list]
archive = ["e"]      # replaces the default keys of this action; [] removes them
```

- **Quiet hours** have one start and one end for each weekday, both with four digits. `"00:00-24:00"` is the whole day, and `""` means never. The same time twice is a mistake.
- **Commands are lists**, never one line of text, because they don't run through a shell ([full client](full-client.md)).
- **Keys** are set separately for the list (`[keys.list]`), an open email (`[keys.email]`) and the writing view. `pigeon config example` prints the name of every action. A key is one character, `Ctrl+` with a letter, or `PgUp`, `PgDn`, `Home`, `End`, `Space`, `Tab`, `Shift+Tab`, `Backspace` or `Delete`. Keys pressed one after another come with replying. Pigeon refuses the same key twice in one view, and a single key that starts a two-key action, such as `r` next to `rr`. `Esc`, `Enter`, the arrows and `?` can't be changed. `?` always shows the keys in use.
- **Reloading:** saving the file is enough. Without a file, the defaults apply, also when it was removed while pigeon runs.
- **A mistake never stops pigeon.** The whole file is refused, the last good settings stay in use, also after a restart, and the panel says "Settings not loaded: line 12". Unknown names and values outside the allowed range count as mistakes, so a typo is noticed. A file that can't be read, or a link that leads nowhere, is treated the same way.
- **While the keyring is locked** after a restart, the last good settings can't be read yet, because they are stored encrypted. If the file has a mistake, the defaults apply until then.
- **No secrets and no addresses** belong in the file, so it can be shared. A password setting doesn't exist, and is refused like any unknown name.

## The `pigeon` command

| Command | What it does | If pigeon isn't running |
|---|---|---|
| `toggle` | Opens or closes the panel | Starts it, then opens. Until there is a service (M5), says so |
| `compose [mailto:…]` | Opens the writing view | The same |
| `list` | Prints inbox conversations. `--account`, `--unread` | Says so |
| `badge --follow` | Feeds the bar ([new mail](new-mail.md)) | Shows nothing and waits |
| `pause [1h \| until 08:00]`, `resume` | Without a time: until resumed | Says so |
| `account add \| list \| set \| main \| remove` | The same as in the panel | Says so |
| `calendar add \| list \| on \| off \| main \| remove` | The same as in the panel | Says so |
| `status` | Versions, connections, problems, and what is waiting to go out: emails, answers to invitations and unsubscribe requests | Says so, and why it stopped if known |
| `config check \| example` | Tests the file and names every mistake, or prints an example | Works anyway |
| `mail-links on \| off` | Makes pigeon the default for email links, or restores the previous app | Works anyway |
| `restore` | Goes back to a copy made before an upgrade | Works only then |
| `uninstall [--everything]` | See below | Works anyway |

- **For scripts:** `--json` on `list`, `status`, `account list` and `calendar list`. Problems go to the error output.
- **Exit codes:** 0 done, 1 failed, 2 wrong use, 3 not running, 4 needs you, such as a locked keyring or a refused sign-in. A mistake in the settings file is shown by `status` but leaves its code at 0, because pigeon keeps working. `config check` returns 1 for it.
- **Passwords** are typed without being shown, or read from standard input. Never as an argument, because other programs can see those.
- **No command sends, archives or deletes mail.**

**Email links.** `compose` opens the writing view ([writing](writing.md)) with To, Cc, Bcc, subject and text filled in, and sends nothing. A filled Bcc is always shown, so no recipient is hidden. Everything else in the link is ignored, and a link can never attach a file, because a website may have written it. [RFC 6068](https://www.rfc-editor.org/rfc/rfc6068.html#section-7) also says that nothing should be sent without showing it first. Email links inside an email ([reading](reading.md)) open the same way.

## Running

- **Service:** a systemd user service, `pigeond.service`, that starts and stops with the graphical session. It needs no fixed order: the tray icon registers when a tray appears, and pigeon waits for a locked keyring ([mail](mail.md)).
- **Desktops that don't tell systemd about the session:** let the desktop's own start file run `systemctl --user start pigeond`, after passing its environment to systemd.
- **After a crash** it restarts after 2 seconds, and gives up after 5 crashes in a minute.
- **Quit** in the tray menu lasts until the next login or `pigeon toggle`.
- **A second copy** notices the first and stops.
- **The panel's files are packed inside `pigeond`.** At each start it writes them to a fresh private folder in `$XDG_RUNTIME_DIR` and runs `quickshell` from the `PATH` on it. Daemon and panel therefore always have the same version.

**Stopping**

1. The panel hands over what you are writing, and pigeon saves it.
2. Nothing new starts to go out. [sending](sending.md) says what happens to held changes. Quit asks first if emails, answers or unsubscribe requests are waiting, and names them.
3. Something already being handed over gets up to 15 seconds. After that it is *unconfirmed*, and pigeon settles it at the next start ([sending](sending.md)).

Before sleep and shutdown pigeon asks for a short delay, but only while an email is being handed over. The desktop normally allows [5 seconds](https://www.freedesktop.org/software/systemd/man/latest/logind.conf.html).

**aerc and the browser run outside the service.** Otherwise systemd would close them whenever pigeon stops or updates.

## The shortcut

Wayland apps can't simply take a key for themselves, so you give your desktop a key that runs `pigeon toggle`:

| Desktop | Line |
|---|---|
| Hyprland (Lua) | `hl.bind("SUPER + M", hl.dsp.exec_cmd("pigeon toggle"))` |
| Sway | `bindsym $mod+m exec pigeon toggle` |
| niri | `Mod+M { spawn "pigeon" "toggle"; }` |
| KDE | A custom command in its shortcut settings |

The GlobalShortcuts portal is not used. On Hyprland you would still write such a line, [Sway's portal](https://github.com/emersion/xdg-desktop-portal-wlr/blob/master/wlr.portal) doesn't offer it, and niri's docs list it for the next release only, with parts of GNOME.

## Install, update, uninstall

`make install`, run in the repository, builds pigeon and copies it into your home folder. It needs no administrator rights. Running it again updates pigeon and restarts it.

| What | Where |
|---|---|
| `pigeond`, `pigeon` | `~/.local/bin` |
| Service | `~/.local/share/systemd/user` |
| App entry and icon | `~/.local/share` |
| Preferences | `~/.config/pigeon` |
| Accounts and data that exist only here, encrypted | `~/.local/state/pigeon` |
| Mail cache, encrypted | `~/.cache/pigeon` |
| Socket, panel files, opened attachments | `$XDG_RUNTIME_DIR/pigeon`, gone at logout |

The usual `XDG_…` variables are respected.

- **`pigeon uninstall`** removes the program, service and app entry, and restores the previous app for email links if pigeon is still the default. It lists what stays, and names waiting emails, answers and unsubscribe requests, because they won't go out.
- **`pigeon uninstall --everything`** also deletes accounts, mail, passwords and the database key. First it names what exists only here: waiting emails, answers and unsubscribe requests, drafts, snoozes and known addresses. You confirm by typing a word. Scripts add `--yes`.
- If the keyring is locked, pigeon can't look inside its data. It says so before asking.
- **`config.toml` always stays**, because you wrote it. Pigeon names it.

## Logs

Pigeon writes to the system journal only: `journalctl --user -u pigeond`.

| Written | Never written |
|---|---|
| Start, stop, versions | Addresses, names, subjects, text |
| Connected, lost, how long it took | Folder, file and calendar names |
| Kind of error, and the server's code | The server's own words, because they often contain addresses |
| Counts and sizes | Message-IDs, links, search words |
| Which account, as a random number | Passwords and keys |

- `pigeon status` shows which number is which account, on your screen only.
- **More detail:** `pigeon status --trace 10m` logs every step for a while, under the same rule. There is no mode that logs mail.
- **The server's own words** appear in the panel and in `pigeon status`, and are forgotten when pigeon stops.

## Surviving an update

| Data | If the new version stores it differently |
|---|---|
| **Data that exists only here** | Pigeon makes an encrypted copy, then converts everything in one step. If that fails, the old data is unchanged, pigeon doesn't start syncing, and the panel says so |
| **Mail cache** | Converted if that is simple, otherwise deleted and downloaded again |
| **Text made from HTML emails** ([reading](reading.md)) | Fetched again when needed, not all at once |

If the cache is downloaded again, that counts as a first sync. Mail that arrived during the update then appears in the list without a popup.

**Going back to an older version:** the older version notices data it can't read, changes nothing, and points to `pigeon restore`. That uses the newest copy it can read, says from when it is, and sets the current data aside. Later drafts, snoozes, accounts and known addresses are missing.

**After a restore nothing goes out by itself**, because the copy doesn't know what happened since ([sending](sending.md)):

- Everything in the outbox becomes *unconfirmed*: emails, answers to invitations and unsubscribe requests, also those that were only held or waiting.
- Held or waiting archive, delete and move changes are dropped, and waiting read changes too.

**Your own backup of the home folder** is different: pigeon can't notice that it was put back. [sending](sending.md) describes what protects you then, and what doesn't.

**If the database key is lost, you must add your accounts again.** They are encrypted with the same key as everything else. Mail is then downloaded again, but drafts that were never uploaded, snoozes, waiting emails, known addresses, aliases and signatures are gone. `config.toml` is not affected.

**Copies** are deleted after 30 days. Only the newest two are kept. They are also deleted when you remove an account or a known person, because older copies still list them. For a removed person, the current list keeps only a fingerprint ([writing](writing.md)), so later copies are fine.

**Command and daemon** compare versions when they connect. If they differ, the command says "Restart pigeon to finish the update".

## Notes for the build

- **File:** `pelletier/go-toml` v2 (MIT), with unknown names refused. Watch the folder, not the file, because editors replace files, and the folder of every link on the way too. Some changes are never reported, such as on network folders, so also look once a minute. Keep the last accepted settings with the local-only data.
- **Never edit the user's file from code.** The one Go library found for keeping comments, `creachadair/tomledit`, calls itself unready for production.
- **Service:** `Type=notify`, `PartOf=`, `After=` and `WantedBy=graphical-session.target`, `Restart=on-failure`, `KillMode=mixed`, so that the panel can save before it is stopped, and `UMask=0077`. The stop time must be longer than the 15 seconds above plus 3 seconds for held changes ([sending](sending.md)), for example 30.
- **Crash dumps** can contain mail and are saved unencrypted. Set `LimitCORE=0`.
- **Crash messages:** log the kind of error and the stack, not the error's text, which can quote mail.
- **Starting other programs:** `systemd-run --user --scope` with a fixed `--description`. Without one, systemd uses the whole command as the description, which would put account names, Message-IDs and links in the journal. The hand-off to the [full client](full-client.md) (M2) starts them directly, in a session of their own. From M5 on, when pigeon runs as a service, it has to do this, or they stop with the service.
- **Panel output:** Quickshell keeps its own log in the runtime folder. Don't copy it to the journal, only that the panel stopped and its exit code. The panel must never print mail.
- **Without a Wayland session** pigeon starts no panel. Without any panel, a click on the tray icon still sets the number to zero.
- **Crash dumps:** pigeond sets the soft limit to 0 for itself, and so for everything it starts. A program that should leave dumps, such as aerc, has to get the limit back.
- **Panel files:** turn off Quickshell's reloading on file changes, which is on by default: start it with `QS_DISABLE_FILE_WATCHER=1`.
- **Panel crashes:** start Quickshell with `QS_DISABLE_CRASH_HANDLER=1`, so that a crash ends the process and only pigeon restarts it. Otherwise Quickshell restarts itself under the same process number, opens its own crash window and keeps a report in `~/.cache/quickshell/crashes`. Set it in the environment: a `//@ pragma Env` line in the panel's file comes too late ([test](https://github.com/franckKyete/pigeon/issues/33)). It needs Quickshell 0.3.0 or newer.
- **Keyring entries** are labelled with the account's random number, not its address.
- **Database copy:** `VACUUM INTO` with the encrypted file system and the same key. The upgrade and its version number go in one transaction.
- **Starting twice:** hold a lock on a file in the runtime folder. An existing socket proves nothing after a crash.
- **`mail-links on`** remembers the previous app, so that `off` can restore it.

---
Reasons, tests and sources: [#26](https://github.com/franckKyete/pigeon/issues/26)
