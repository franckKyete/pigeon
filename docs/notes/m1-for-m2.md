# What M1 found, for planning M2

**For whoever plans M2. Nothing here is decided, and the [spec](../spec/) always wins.** Each point says whether it is a fact about the code of M1, or only a suggestion. Delete this file once M2 is planned.

## Decide first

These shape several tickets, so they are cheaper to settle before splitting the work.

### 1. Which connection fetches while you read

**Fact:** an account has one connection for mail, which `Account.Sync` owns. It holds the inbox open and waits in `IDLE` ([account.go](../../internal/provider/mail/account.go)). Nothing can ask it for a text, a folder or a search. `Body`, `OpenFolder`, `Complete` and `Attachment` return `ErrNotSupported`. Gmail's second connection only asks for thread IDs.

**Suggestion:** one more connection per account, opened when it is first needed and closed after some idle minutes. New mail then never waits for a large attachment or a slow search, as the spec asks. Waking up, refused passwords and Gmail's limit of 15 connections have to cover it too: M1 had a fault where a refused password was sent on both connections at once.

### 2. The number of a message must sort by date

**Fact:** search is only fast if message numbers rise with the date ([mail](../spec/mail.md), [#32](https://github.com/franckKyete/pigeon/issues/32)). In M1, `messages.number` simply counts up as mail is stored, and the first sync stores the newest first. So the order is nearly the reverse for old mail.

**Suggestion:** change it in the same ticket that starts storing text, before the search index is built on it. Clearing the cache and downloading again is enough, because nothing in `cache.db` exists only there. `state.db` refers to messages by the provider's ID, not by this number.

### 3. Search words with accents

**Fact:** the read-only guard refuses every literal after the sign-in, and closes the connection. `go-imap` sends a word such as "café" as a literal, unless the server allows UTF-8 in quotes. So that search would fail each time. Plain ASCII searches and `X-GM-RAW` with ASCII words pass. Checked by asking the guard, not with a real server.

**Suggestion:** let the guard accept a literal only inside `SEARCH`, with a small limit, and only after the server has agreed to receive it. The guard explains why literals are dangerous: if the server refuses one, it takes the text for a command.

## What already exists

| Part | State |
|---|---|
| **Reading commands** | `BODY.PEEK`, `BINARY.PEEK`, `BODYSTRUCTURE` and ASCII `SEARCH` pass the guard. `BODY[]` without `PEEK` and `SELECT` don't, so reading can't mark mail as read by mistake |
| **Contract** | The types for texts, blocks, attachments, pages and searches are in `internal/provider`, unused. A test keeps the code equal to [contracts](../spec/contracts.md) |
| **Socket** | Requests, watches, questions and the three access levels. The panel's level exists, but nobody gets it yet: every client counts as the command. The process number is already read for the check of the user |
| **Watch `list`** | Only the inbox, with a filter for account and unread. Rows have no `can`. Growing the limit means watching again |
| **Folders** | Names and roles are stored. Only Inbox and Sent are synced |
| **Tray click** | Sets the number to zero. In M2 it opens the panel, and that sets it to zero |
| **Popups** | No "Open" yet |
| **Settings** | The file refuses names that no milestone uses yet, so `[panel]` and the full client's settings have to be added with their tickets |
| **Stored text** | None. M1 keeps headers only, and no preview line |

## Suggestions for the tickets

1. **Start with one thin path through everything:** `pigeond` starts Quickshell, recognises it, and the tray click shows the real inbox list. It proves the window, the process and the socket together, which is where the unknowns are.
2. **Views against a pretend daemon early,** as [testing](../spec/testing.md) wants. After that, the panel and the mail side can be built in parallel. They only meet at the socket's messages, so write those down first.
3. **HTML to blocks is independent** of everything else. It needs no server and no panel, and can start at once. It takes the most hostile input, so give it the random tests in the same ticket.
4. **Storing text, then local search, then server search,** in that order. Each needs the one before.
5. **aerc last.** It needs only the original email and a button.
6. **Keep the tray number's rules in one ticket** with opening and closing the panel. "Opened" clears the marks, closes the popup and stops new ones.

## Risks to check early

| Risk | Why | Cheap check |
|---|---|---|
| **Quickshell and Qt don't match** | On the maintainer's laptop, Quickshell 0.3.1 was built for Qt 6.11.2 and runs with 6.12.1. It warns that crashes are likely. On Arch this can return with each Qt update, also in the container on GitHub | Print both versions in the tests and in `pigeon status`. Say it clearly when the panel keeps crashing |
| **Mail text in a crash dump** | On that laptop the shell said "core dumped" although the limit was 0. Whether systemd stored anything is still open ([#33](https://github.com/franckKyete/pigeon/issues/33)). The service's `LimitCORE=0` comes only with M5, but the panel holds mail from M2 on | Let `pigeond` set the limit itself for the panel it starts, and test what is stored |
| **Memory and speed of a panel that is always loaded** | The laptop has a slow processor and 8 GB. Nothing was measured there | Measure the empty hidden panel in the first ticket |
| **The pretend Gmail is too simple** | It doesn't know `X-GM-RAW`, and its All Mail lacks what is in the other folders. Both matter for search and older messages | Extend it in the ticket that needs it, and add each new rule to its list as "assumed" |

## Learned while building M1

- **One lost DNS question takes 5 seconds in Go.** Ask independent questions at the same time, and say so when nothing was found. That was the only problem reported from the first real try.
- **Servers answer about mail that is just being deleted** with an empty message, without an error. Texts will have the same problem: an empty answer doesn't mean an empty email.
- **Dovecot sometimes doesn't report mail** that arrives in the moment before `IDLE`. A second look after 5 seconds finds it.
- **Compare states, don't count events.** The tray number, popups and lists are all worked out again from what is stored. That survived every crash test, and the panel should do the same after each reconnect.
- **The long random run found what the normal tests didn't.** Add reading texts and searching to it as soon as they work.
- **Tests that depend on time were the main source of failures on GitHub.** Go's `synctest` or the test clock avoided them. A failure that comes and goes was more than once a real fault in pigeon, so look into each one.
- **`TestContract` can't run with `-count`:** Go reads the test certificate once per process. Start it several times instead.
- **An older pigeon refuses files of a newer one.** Someone who tries M2 and goes back to M1 needs separate data folders, or has to add the accounts again.

## Not proven yet

The two-day run with a real Gmail is postponed until pigeon is usable ([#45](https://github.com/franckKyete/pigeon/issues/45)). Until then these are assumptions: Gmail's daily disconnect, thread IDs compared with the website, and which address an email reached. The third one matters for choosing the sender in M4.
