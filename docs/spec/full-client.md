# Handing over to the full client

**"Open in full client" opens the real email in aerc, after checking that it is the right one.** If that fails, aerc gets a copy. If that fails too, aerc just opens and pigeon says why.

## Decisions

| Step | What you get | Used when |
|---|---|---|
| 1. Real email | Everything aerc can do with it, including archive and delete | Always tried first |
| 2. Copy | Read and reply only | The email isn't found in time, or its ID is unsafe to use |
| 3. Only aerc | aerc comes to the front, and pigeon gives the reason | No copy either, for example offline |

**Other mail programs:** you write one command, and pigeon fills in the details. aerc works without any setup.

## What the user sees

- One email is handed over: the selected message, otherwise the newest in the conversation.
- **Read state:** the real email becomes read as soon as it opens, as in [reading](reading.md). aerc does this itself, so turning off `auto-mark-read` in aerc leaves it unread.
- Opening the real email changes the folder and selection in aerc's list.
- If aerc isn't running, pigeon starts it in the configured terminal.

## Opening the real email

Commands go through aerc's socket, one at a time:

1. `:ct <account>`. If aerc doesn't know the account, open no email and go to step 3 of the table. Otherwise a reply could go out from the wrong address.
2. `:cf -a <account> <folder>`, **only if another folder is open**. Reopening the current folder made aerc drop the search.
3. Wait until aerc reports the right folder.
4. `:search -H Message-ID:<id>`, repeated until the check succeeds, because a folder that was just opened may still be loading.
5. Wait until aerc reports exactly this ID as selected.
6. `:view`

For steps 3 and 5, aerc does the comparing itself, inside a template, and only says yes or no:

```
:exec touch <folder of pigeon>/{{if and (eq .Account "A") (eq .Folder "F") (eq .MessageId "I")}}y1{{else}}n1{{end}}
```

Pigeon waits for one of the two files. After about 10 seconds in total, it uses the copy.

- **aerc's values are never handed to a program.** aerc splits the command line again after filling in the template, which changes them: with `<tar""get@x.example>` selected, a helper given `{{.MessageId}}` received `target@x.example`, so pigeon would have confirmed, opened and marked read the wrong email (sandbox: aerc 0.21.0 and Dovecot 2.4).

- **Never send these steps without the checks.** With no match, `:view` opened a different email and marked it read, while every step reported success.
- **The check confirms account, folder and Message-ID only.** A sender who reuses another email's Message-ID in the same folder could get that one confirmed.
- **What remains:** if you move aerc's selection in the instant between steps 5 and 6, the email you moved to opens and is marked read.
- The check reports what is selected in the list, not what is on screen. "Success" therefore means that the right email was selected and aerc accepted `:view`.

## Handing over a copy

- `:ct <account>`, then `:eml <file>`. If aerc isn't running: `<terminal> aerc -I -a <account> ":eml <file>"`. Without `-I`, an aerc that started meanwhile would get only the command, and could open the copy under another account.
- If the account's name is unsafe to put in a command, `:ct` can't be used. Pigeon then starts an aerc of its own for the copy, in the same way.
- A terminal that ends with an error opened nothing, and pigeon says so.
- The file is in a folder in `$XDG_RUNTIME_DIR` that only the user can read, like attachments in [mail](mail.md). Pigeon chooses a random name. If that folder isn't memory-backed, no copy is made.
- It is deleted once aerc has answered, because aerc has read it by then. After a fresh start, or with another client, it is deleted after 1 minute. Leftovers are removed when pigeon starts.
- **Outside pigeon's control:** when you reply in aerc, aerc keeps its own unencrypted draft file on disk.

## Safety

The sender chooses the Message-ID, and aerc runs templates inside commands. A harmless test confirmed that a crafted ID runs the sender's code, and so does a crafted file name.

- IDs containing `{{`, `}}`, quotes, backticks, backslashes, spaces or control characters, or starting with `-`, are never put in a command. Pigeon uses the copy instead.
- Folder and account names get the same check. An account name that is a number is unsafe too, because `:ct 2` means the second tab.
- Commands run as a list of arguments, never through a shell.

The same text inside a handed-over email did not run, on opening or replying.

## Other clients

| Placeholder | Value |
|---|---|
| `{message-id}` | The ID without `<` and `>` |
| `{file}` | A temporary copy of the email, made only if the command uses it |
| `{account}`, `{folder}` | The account's name in that client, and the folder |

If a value is missing or unsafe, the command doesn't run, and pigeon says why.

## What pigeon reports

In the code there is one "full client" interface with two versions, aerc and custom command. Both return one of these results, and nothing else checks which client is used:

| Result | Read state in pigeon ([reading](reading.md)) |
|---|---|
| Real email | Pigeon changes nothing and picks up what the client does |
| Copy | Pigeon marks the email that was handed over |
| Unknown: a custom command started | Pigeon changes nothing, because it can't know what was opened |
| Not opened, with a reason | Pigeon changes nothing |

## Bringing the window to the front

Built, and not yet tried on Hyprland. Pigeon starts aerc with its own window class, so that it can be found again, and then asks Hyprland to focus it:

1. `kitty --class pigeon-aerc aerc` (the same for Alacritty; `--app-id=pigeon-aerc` for foot and `xdg-terminal-exec`; other terminals get no class)
2. `hyprctl dispatch 'hl.dsp.focus({ window = "class:^pigeon-aerc$" })'`

An aerc that you started yourself has no such mark, so focusing it is best effort. The commands for other desktops are in [#5](https://github.com/franckKyete/pigeon/issues/5).

## Notes for the build

- Set a time limit on every socket call. A frozen aerc never answers.
- Read the error in the reply. The `aerc` command exits with status 0 even when it failed.
- An empty command checks whether aerc is running. After a crash, the socket file stays behind but refuses connections.
- With `disable-ipc` in aerc there is no socket, so each hand-off starts another aerc and can only use the copy. The first one starts two.
- `aerc -a` with an account that aerc doesn't know opens its "New account" window. It only happens where `:ct` can't ask first: an unsafe account name, or no socket.
- Use `:search`, not `:filter`, which leaves the list filtered.
- Don't use `mbox:` to hand over a whole conversation. It crashed aerc 0.22.0 every time. The 0.22.1 source has a fix, which was not run.
- notmuch accounts ignore the header search ([#5](https://github.com/franckKyete/pigeon/issues/5)), so they get the copy.
- Each account has an optional "name in aerc". The default is its name in pigeon: `pigeon account set ACCOUNT client_name=NAME`.
- Programs that pigeon starts get back the core dump limit that pigeon lowers for itself.

---
Reasons, tests and sources: [#9](https://github.com/franckKyete/pigeon/issues/9)
