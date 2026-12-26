# What M2 found, for planning M3

**For whoever plans M3. Nothing here is decided, and the [spec](../spec/) always wins.** Each point says whether it is a fact about the code of M2, or only a suggestion. Delete this file once M3 is planned.

M2 is built and passes its tests, but has not been tried by the maintainer ([#77](https://github.com/franckKyete/pigeon/issues/77)). What is found there may change this.

## Decide first

These shape several tickets, so they are cheaper to settle before splitting the work.

### 1. How pigeon stays read-only while M3 is built

**Fact:** M3 is the first code that changes a mailbox, and by the [plan](../PLAN.md) pigeon may change the real one only once the real Gmail check has passed. That check program ([testing](../spec/testing.md)) does not exist yet: `cmd/` has only `pigeon` and `pigeond`. M3 is also built while the longer trial (#45) runs.

**Suggestion:** build the check early, and keep changes switched off for real accounts in code until it has passed.

### 2. The read-only guard, and which connection writes

**Fact:** the guard sits on every connection ([guard.go](../../internal/provider/mail/guard.go)) and ends the connection at the first command it doesn't know, so `SELECT`, `STORE`, `COPY`, `MOVE`, `APPEND`, `CREATE` and `EXPUNGE` are all refused, and so is any literal after the sign-in. M3 has to loosen it, on purpose and by name, command by command. The connection that brings new mail opens the inbox with `EXAMINE` and waits there. The extra one only reads, and is shared by texts, folders, older messages, search, attachments, pictures and the hand-off to aerc.

**Suggestion:** decide whether changes get a connection of their own, with its own guard, so that the two that read keep today's guard. That costs one more of Gmail's 15 connections.

### 3. Data that exists only here

**Fact:** held and waiting changes and snoozes go to `state.db`. M2 didn't change that file's schema. The encrypted copy before converting, and `pigeon restore` ([running](../spec/running.md)), don't exist. `cache.db` can be downloaded again, and M2 did exactly that for M1's.

**Suggestion:** the copy and the restore are the first ticket that touches `state.db`.

### 4. Keys pressed one after another

**Fact:** snoozing is `w` and then `1` to `4` ([panel](../spec/panel.md)), and M3 has snooze. M2 refuses two keys in a row, both in the settings file ([keys.go](../../internal/prefs/keys.go)) and in the panel's table ([Keys.js](../../internal/panel/qml/views/Keys.js)). [running](../spec/running.md) says such keys come with replying, which is M4.

## What M2 has that M3 uses

| Part | State |
|---|---|
| **Contract** | `SetRead`, `Archive`, `Move` and `Delete` answer `ErrNotSupported`. `Supports` lists only `original` and `search` |
| **`can`** | [socket](../spec/socket.md) lists allowed actions per row and message. M2 sends none, and the panel draws no action |
| **Where a message is** | Folder and reference are stored for each message, and the provider finds it again from them ([locate.go](../../internal/provider/mail/locate.go)) |
| **Folders** | Names and roles are stored. Inbox and Sent are fetched in advance, others once opened. Missing ones are not created |
| **Extra connection** | One request after the other, closed after 3 idle minutes and on wake, shares the gate for signing in ([extra.go](../../internal/provider/mail/extra.go)) |
| **Panel** | Views apart from the window, a pretend daemon, pictures, questions from pigeond (`server.Confirm`), a short message at the bottom, a line above the list with a button |
| **Keys** | Two tables that a test compares. A new key is one row in each |
| **Full client** | Reports `real`, `copy`, `unknown` or `not_opened`. [reading](../spec/reading.md) says what each does to the read state |
| **Opening** | `x` hands over the newest message of a conversation. There is no message selection yet |
| **Tests** | The long random run has a stand-in panel that reads texts and searches. The pretend Gmail knows the search and All Mail holding the other folders, both marked "assumed" |

## Easy to forget

- **A copy handed to aerc must mark the email read** in M3 ([reading](../spec/reading.md)). aerc can't mark the original. A folder with a space in its name, such as Gmail's All Mail, always goes as a copy.
- **Opening in the full client sends held changes first** ([sending](../spec/sending.md)).
- **"Seen" is 3 visible lines.** Whether that feels right is to be noted while trying M2.
- **A search or an opened folder must not undo a change.** In M2, what the extra connection fetched could be older than what the check knew, and brought read or deleted mail back. A change that is waiting here has the same race.
- **Removing is not one transaction.** Texts and accounts are removed 100 at a time, because one large statement ran out of the database library's memory with the search index. Deleting many messages meets the same limit.

## Risks to check early

| Risk | Why | Cheap check |
|---|---|---|
| **The shared extra connection** | Its interactions caused faults again and again: a text refused while another connection signed in, a lost connection counted against the message, one bad message making the others fail, a search overtaking the check | Give each new use a fault test with the others running, and keep the long random run doing everything at once |
| **Account removal and the write lock** | It empties the search index while holding the write lock for about 10 seconds with 500 MB of text (sandbox), and `busy_timeout` is 10 seconds. A change made meanwhile could fail | Save a held change while an account is being removed, on a large file |
| **Search speed has no room left** | `from:` matching everyone, plus a common word: about 101 ms cold, against a target of 100 (sandbox, [#90](https://github.com/franckKyete/pigeon/pull/90)). Before folders it was 92. `is:unread` alone once took 438 ms because a new filter stopped an index being used | Measure again after anything that changes what a search leaves out, such as snooze |
| **Moving to Trash on Gmail** | It may drop the connection ([go-imap #666](https://github.com/emersion/go-imap/issues/666)) | Part of the real Gmail check |
| **Gmail is assumed** | M2's search syntax and All Mail were never tried against the real one | #77 and #45 |

## Learned while building M2

- **Reviews found serious faults that the tests had missed, in almost every ticket.** Among them: an attachment that was really markup would have opened in the browser; a damaged attachment was saved cut short, without a word; a search or an opened folder during the first sync could leave inbox mail never fetched; a progressive JPEG with endless scans stalled decoding; a deeply nested message structure could overflow the stack and end the daemon. Plan a review by someone who tries to break each ticket, with hostile input.
- **Test the outside program, not what its manual says.** aerc splits a command line again after filling in the template, so a helper given the selected Message-ID could receive another, and pigeon would have opened and marked read the wrong email. aerc now does the comparing itself ([full client](../spec/full-client.md)).
- **Gmail's contract test can't be repeated in one process:** with `-count=2` the second round fails, because Go reads the test certificate once. To repeat, start `go test -count=1` several times.
- **Two tests timed out once after 20 seconds and were never explained:** `TestCrashWhileStoringText` and `TestCrashAfterPopup`. They were not reproduced.
- **The long random run failed once on the unread number** while server search was built. The same seed passed twice afterwards, and the cause was not found.
- **Screenshots come from GitHub.** The committed pictures are those its Arch container draws. Where the storage of its artifacts can't be reached, they can only be taken from the job's log ([how](../../internal/panel/test/README.md)).

## Not proven yet

Nothing of M2 has been tried on Hyprland, on the maintainer's computers, or with real Gmail or other real servers. So these are assumptions: Gmail's search syntax, bringing aerc to the front, popup buttons with a real notification service, opening with a real `xdg-open` and viewers, real newsletters and their pictures, IPv6-only networks, speed on a slow disk and on a large mailbox. [#77](https://github.com/franckKyete/pigeon/issues/77) and [#45](https://github.com/franckKyete/pigeon/issues/45) collect them.
