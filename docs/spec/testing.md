# Tests

**Pigeon is tested against local servers and a pretend Gmail, automatically on the desk computer and on GitHub.** What only the real Gmail can show is checked with a few test emails in the maintainer's own inbox, started by hand at M3 and M4. A short list for each milestone covers what a program can't judge.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Real Gmail | A check started by hand sends a few marked test emails to yourself, and archives, moves and deletes only those. **This loosens the rule "a real inbox may be read but never changed", for these emails only** |
| Where tests run | On the desk computer while working, and on GitHub at every push and pull request |
| Panel | Behaviour and screenshots are checked automatically. Feel, and focus on the real desktop, by hand |

## Kinds of tests

| Kind | Runs against | When |
|---|---|---|
| **Quick:** rules, outbox states, HTML to blocks, search words, formats | Nothing outside the program | Every change, under a minute |
| **Contract:** the same tests for every provider and calendar source | The servers below | Every push |
| **Whole daemon:** the real program with pretend desktop services, driven through the socket ([socket](socket.md)) | The servers below | Every push |
| **Panel:** keys, steps, *seen*, warnings, screenshots | A pretend daemon | Every push |
| **Long random runs:** faults and crashes at random, as in [mail](mail.md) | Dovecot | Every week, and before each milestone ends |
| **Real Gmail, and the checklists** | The real thing | By hand, at the milestones in the [plan](../PLAN.md) |

- `make test` runs the quick ones, `make test-all` everything automatic, and `make chaos TIME=1h` a long random run. `PIGEON_SEED` repeats one. The aim for all of it is 10 minutes.
- **No test needs a real account or a password.** The real Gmail check never runs on GitHub, and no secret is stored there.
- **The contract tests** also check that what an account says it supports is what it does.
- **A test that can't fail is no test.** Each fault test is run once with the protection switched off, as [mail](mail.md) did, to see it fail.

## The servers

| Server | Stands for |
|---|---|
| **Dovecot 2.4** | The standards-following mail server |
| **The same with features hidden** | Servers without MOVE, UIDPLUS or CONDSTORE ([mail](mail.md), [writing](writing.md)) |
| **A pretend Gmail:** our own layer in front of Dovecot | Thread IDs, Gmail search, labels as folders, All Mail, no `\Archive` |
| **A pretend sending server**, written with `go-smtp` | Every sending case in [writing](writing.md) and [sending](sending.md): a refused address, a limit, a small size, a replaced sender, own copies in Sent, the connection dropped before its OK |
| **Radicale** | A calendar server that doesn't reply by itself ([invitations](invitations.md)) |
| **Stalwart** | A calendar server that does. It says it supports [scheduling](https://stalw.art/docs/collaboration/scheduling/). Its mail part also serves as a second standard mail server |
| **A pretend calendar server** | What a real one won't do on request: report a failed or missing reply, change an event meanwhile |
| **A pretend web server** | Pictures, unsubscribing and iCal links, with every answer in [reading](reading.md), also slow, redirecting to a private address, or silent |

- **The panel's views** run in `qmltestrunner` against a pretend daemon, and the real window on sway without a screen ([how to add to them](../../internal/panel/test/README.md)).
- **Installed as ordinary packages** on the desk computer. Each test starts its own servers without administrator rights, in a temporary folder and on random ports, and stops them afterwards.
- **On GitHub** everything runs in an Arch container with the same packages, because its Ubuntu machines don't package Quickshell.
- **The pretend Gmail only does what we believe Gmail does.** Its rules are kept in one list, each marked "assumed" until the real check confirms it. If the real Gmail differs, the list is corrected first, and the tests then show what breaks.
- `go-imap` has a test server of its own, but it has neither CONDSTORE nor Gmail's features, so it isn't enough here.

## Faults

One small program sits between pigeon and any server. On command it goes silent without closing, cuts the connection at a named step, answers slowly, or refuses new connections.

| Fault | How |
|---|---|
| **Sleep** | The line goes silent, the test clock jumps ahead, and a pretend logind sends its signal. One real sleep on the laptop at M1 |
| **Time:** 10 seconds, 1 hour, 3 days, 90 days | Pigeon asks one replaceable clock for the time, so no test waits |
| **Crash** | A test build stops itself at a named step, without cleaning up. A test goes through all steps: every outbox state, a held change, saving new mail, an upgrade, a restore |
| **Old backup put back** | Copy the state folder, send, put the copy back, start ([sending](sending.md)) |
| **Failed upgrade, broken settings file, stopping during a send** | As [running](running.md) describes them |
| **Panel crash,** once and twice, open and closed | End the process ([socket](socket.md)) |

After every fault the same four things must hold:

1. No mail is missing or announced twice, except after a crash in the moment between a popup and its note.
2. No email was sent twice, unless the user pressed "Send again".
3. The list matches the server.
4. Nothing was deleted for good, except pigeon's own outdated draft copies.

## Pretend desktop

Each test has a private D-Bus with its own pretend notification service ([new mail](new-mail.md)), tray, sleep signal, file dialog and keyring. The real desktop never sees a test popup. The keyring can be locked, missing, or without its key ([mail](mail.md)). A small pretend aerc answers on aerc's socket, also with the wrong email selected ([full client](full-client.md)). Where aerc is installed, as on GitHub, the real one is tried against Dovecot too.

## The socket

- Both access modes for a tool, every request without permission, and every question skipped on purpose.
- A repeated send after a lost connection, two editors of one draft, a client that never reads, and random input.
- From M5, the recorded messages of format number 1 must still work after every change ([socket](socket.md)).

## The panel

- **The views are separate from the window**, because Quickshell can't open a panel window without a desktop, as a test showed. The views can be tested without one.
- **Behaviour:** every key in [panel](panel.md), `Esc` step by step, two-key actions, when a message counts as seen ([reading](reading.md)), warnings, and text that tries to look like pigeon's own.
- **Screenshots:** one for each view and important state, at one fixed size, with made-up mail. They are drawn by the processor, without a screen.
- **When one differs,** the test fails and shows old, new and difference. `make shots-approve` accepts the new ones, and they are committed with the change that caused them. The versions of Qt, Quickshell and Inter are stored beside the pictures. With other versions, the test asks for new pictures in a commit of their own instead of failing.
- **The window itself,** with focus and the click outside, is on the checklists. Sway running without a screen could automate part of it later.

## Hostile and made-up mail

- **A collection of made-up emails** covers [reading](reading.md): hidden text, reversed text, lookalike links, broken and huge HTML, oversized pictures, tampered signatures, templates in a `Message-ID` ([full client](full-client.md)), and calendar parts that repeat forever ([invitations](invitations.md)).
- **Random input** goes to everything that reads what strangers wrote: HTML, headers, calendars and `mailto` links. Every input that once broke something is kept.
- **Only made-up mail goes into the repository**, with addresses ending in `.example`. Never a real email, not even a cleaned one.
- **Marker words** are in every made-up address, name, subject, file name and text. After each test, the logs, the files on disk and the popups are searched for them. One in the logs or readable on disk fails the test, so [mail](mail.md)'s and [running](running.md)'s promises are checked everywhere, not in one special test.

## The real Gmail check

A separate program in the repository, not part of the `pigeon` command, which still never sends or deletes mail ([running](running.md)). It uses the same provider code as pigeon.

1. It asks for the app password and doesn't store it.
2. It lists what it will do, and waits for a typed yes.
3. It sends about 10 emails from you to yourself, titled "pigeon test" with a random number, and creates one label with the same name.
4. It tries each action, and compares the result with the list of assumptions.
5. It puts the test emails in Trash, which Gmail empties after 30 days, and removes the label once it is empty.
6. It prints a report without addresses or subjects. If something failed, it says what is left to clean up.

**A guard sits on the connection itself, below pigeon's own code.** Before each changing command it reads the affected messages again, and refuses unless all of them are its own test emails. It also refuses commands that act on a whole folder. The guard is tested first, with a deliberately wrong command against the pretend Gmail.

**Until M3, everything uses the real inbox read-only:** the same guard then refuses every changing command.

## Notes for the build

- **GitHub:** the workflow gets a read-only token and no secrets, so a stranger's pull request can't misuse it.
- **Ports and folders** are random for each test, so several can run together, also next to a real pigeon.
- **The crash steps** exist only in the test build.

---
Reasons, tests and sources: [#28](https://github.com/franckKyete/pigeon/issues/28)
