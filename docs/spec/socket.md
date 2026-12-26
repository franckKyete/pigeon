# Socket protocol

**Panel, command and your own tools speak one simple format over one local socket: a line of JSON per message. The daemon decides and keeps everything, and the others only show it and ask.** Your own tools can do everything too, once you switch that on.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| What your own tools may do | Everything the panel can do with mail, including reading and sending |
| Switch | Off until you turn it on in `config.toml` |
| When a tool sends something | A popup says so, and the usual 10 seconds of undo apply |
| Stable format | From M5, only additions. If something must break, the version number goes up and old tools get a clear message |
| The panel crashes while open | It comes back where you were. After a second crash within a minute it stays closed |

## Who may ask for what

| Who | How pigeon knows | Access |
|---|---|---|
| **The panel** | Pigeon started that process itself, and the system reports who is connecting | Everything, plus requests that only make sense for the one panel, such as "I was opened" |
| **The `pigeon` command** | It isn't recognised. Like any other program, it gets what the command offers | Status, inbox list, badge, pause, open the panel or the writing view, accounts and calendars |
| **Your tools**, switched on | `[tools] access = "all"` | Everything except the panel's own requests |
| **Your tools**, not switched on | The default, `access = "command"` | The same as the command |

- **This prevents accidents, not attacks.** A program running as you could change `config.toml` or imitate the panel. Another user can't connect.
- **Even without the switch,** any program running as you can read senders and subjects through `list`, and manage accounts.
- **Passwords, iCal links and keys** can be sent to the daemon, but it never gives them out.
- **Turning the switch off** disconnects tools at once.
- **Your own panel:** `[panel] command = ["…"]` starts yours instead. Pigeon then treats it as the panel. There is always only one.

## When a tool acts

- **The same rules apply:** the 10 seconds, the outbox, the 1-hour question, limits, and Trash instead of deleting for good ([sending](sending.md), [mail](mail.md)).
- **Popup:** "Another program is sending an email", without names or subject. Several update the same popup. "Open" shows the outbox, where Undo works for the time that is left. Answers to invitations and unsubscribe requests have their own wording.
- **While paused or in quiet hours** it waits, and then says how many were sent.
- **If the panel is open,** a line in it says so instead, with its own Undo.
- **`u` only takes back what you did in the panel.** Otherwise a tool archiving in the background would change what `u` means. A tool can undo its own actions.
- **Reading through a tool marks nothing as read** and doesn't change the badge, unless the tool asks for it.
- The `pigeon` command itself still never sends, archives or deletes mail ([running](running.md)).

## The three kinds of messages

```jsonc
// 1. A request, and its answer with the same id
→ {"id": 7, "do": "conversation.archive", "conversation": "c81"}
← {"id": 7, "ok": {"held": "h12", "until": 1782310210000}}

// 2. Something to keep watching: first the whole state, then only what changed
→ {"id": 8, "watch": "list", "folder": "inbox", "limit": 50}
← {"watch": 8, "all": [ {"id": "c82", "order": "…", "from": "Mara Lind", "unread": true, "can": ["archive", "snooze", "delete"]} ], "more": true}
← {"watch": 8, "set": [ {"id": "c90", …} ], "remove": ["c82"]}

// 3. A question that must be answered first
→ {"id": 9, "do": "link.open", "message": "m5", "link": 3}
← {"id": 9, "confirm": {"key": "k4", "text": "Goes to login-check.example, not harbourbooks.example", "yes": "Open anyway"}}
→ {"id": 10, "do": "link.open", "message": "m5", "link": 3, "confirm": "k4"}
```

- **"ok" means the daemon has stored it,** not that the mail server has done it. Whatever comes later arrives through what you watch.
- **Errors** have a kind for programs and a text for people: `not_allowed`, `not_found`, `not_supported`, `changed`, `offline`, `locked`, `too_large`, `bad_request`, `unknown_request`, `sign_in`, `failed`. The server's own words are in a separate field.
- **The panel's `opened` and `closed`** carry the number from the watch `panel`, so that a late answer about an earlier opening is ignored.
- **Questions are asked by the daemon,** so neither a panel mistake nor a tool can skip one. They cover suspicious links, pictures from the internet, a forgotten attachment, a different organizer, unsubscribing, certificates, removing an account and quitting. A key works once, only for exactly that request, and only while nothing about it has changed.
- **After a lost connection** a client connects and watches again. It gets the whole state, so nothing has to be replayed.
- **Repeating a request is safe.** A draft can be sent only once: a second `draft.send` returns the outbox entry of the first.

## What can be watched

| Name | Contains |
|---|---|
| `badge` | One row with number, states and tooltip ([new mail](new-mail.md)). Also available while the stored data isn't open |
| `state` | Connection and problem of each account, pause, settings errors, keys in use, a failed update, locked keyring, how many wait in the outbox, and what can be undone until when |
| `folders`, `list` | Folders of each account. Rows of a folder, Snoozed or Drafts, filtered by account if wanted |
| `conversation` | Its messages, without their texts, and files (known once a text is stored, with how far one is that is being fetched), pictures, invitation and conflicts. If it is joined with another one, the new ID. Watching the conversation `""` in its place ends it. If the messages don't fit on one line, the oldest are left out and `more` is set |
| `search` | Results on this computer, and with `servers` also those of the servers as they arrive, which accounts are done, and what was not searched and why. A higher `limit` or `retry` goes on with the same search, and `retry` asks again what failed. A new search ends the old one |
| `draft` | Text, sender, recipients, files with progress, limits, notes such as "Sending from Club" |
| `outbox` | Entries with state, words and buttons |
| `accounts`, `calendars` | Settings, without secrets |
| `panel` | For the panel only: whether it should be open, with a number that grows each time it is asked to open or close, and where to open if not at the inbox: at a popup's conversation, or where it was when it crashed, as the panel said with `place` |

A watch with the `id` of a running one takes its place, which is how a client asks for more rows. The list takes `new`, which puts conversations with new mail first and marks them.

**A folder** is listed with `folder` as `folders` names it, and its `account`. This is for the panel and tools, and the command only gets `inbox`. `skip` leaves out rows before the first one, to go further back than one limit reaches. The row `folder` of such a list has a `note` on what is still loading or missing. The watch `conversation` takes the `folder` it is opened from, so that Trash and Spam show their messages there, and its row `conversation` has `missing` while older messages are looked for or can't be had. Ending a watch ends what is being fetched for it.

## What can be asked

| Group | Requests | Access |
|---|---|---|
| `status`, `trace` | Versions, connections, problems, what is waiting | Command |
| `pause` | `minutes`, or `until` such as "08:00", or neither | Command |
| `resume` | | Command |
| `panel.` | `toggle`, `open` at a conversation, the outbox or settings, `compose` from an email link | Command |
| `account.` | `form`, `check`, `add`, `set`, `main`, `remove`, `sign_in`, `alias_yes`, `alias_no`, `alias_test` | Command |
| `calendar.` | `form`, `check`, `add`, `set`, `main`, `remove`, `open_web` | Command |
| `conversation.` | `archive`, `move`, `delete`, `snooze`, `unsnooze`, `mark_read`, `mark_unread`, `open_full_client` | All |
| `message.` | `seen`, `text`, `show_pictures`, `open_file`, `save_file`, `cancel_file`, `unsubscribe` | All |
| `link.` | `open`, `address` for copying | All |
| `invitation.` | `answer`, `update`, `remove`, `retry` | All |
| `draft.` | `new`, `save`, `sender`, `add_file`, `remove_file`, `add_pictures`, `close`, `discard`, `restore`, `send` | All |
| `people.` | `suggest`, `remove` | All |
| `outbox.act` | Presses one of the buttons an entry offers | All |
| `undo` | The newest action of this client, or a named one | All |
| `quit` | Asks first if the outbox isn't empty ([sending](sending.md)) | All |
| `panel.` | `opened`, `closed`, `place`, `pick_file`, `cancel_pick`, `paste`, `saved` | Panel |

- **`draft.new`** names the kind: new, reply, reply to all, forward, or forward as a file, with or without the quote. The daemon returns the finished draft, so quoting and choosing the sender exist in one place.
- **`message.text`** gives one part of a message's text as blocks, and fetches it first if it isn't stored. It isn't part of the watch, because all rows of a watch have to fit on one line, and the texts of a few long emails wouldn't.
- **`message.open_file`** and **`message.save_file`** name a file by its message and its number. They are answered once the file is opened or saved, with the name it was saved under. `message.cancel_file` stops one, and it then answers `cancelled`. Ending the watch of the conversation stops an open, so that nothing pops up later, and never a save.
- **`link.open`** and **`link.address`** name a link by its message and its number, as in the blocks of `message.text`. Only web links open. `link.address` answers with the address, its `site` (who would be asked, or the domain written to) and whether it opens.
- **`message.show_pictures`** loads the pictures that are parts of an email (`"from": "email"`, or one large one by its number) or those from the internet (`"from": "web"`, asked about every time). It answers with the paths of pigeon's own copies. The message's conversation has to be watched, because the copies are removed when it no longer is.
- **`message.seen`** carries the IDs of messages on screen ([reading](reading.md)).
- **`open_full_client`** takes the conversation, and the message if it isn't the newest. It answers with one of [full client](full-client.md)'s four results.

## No service names in the format

The panel never needs to know whether something is Gmail, IMAP or later Slack.

- **`can`** lists the allowed actions for each row, conversation, message and draft ([contracts](contracts.md)). What isn't listed isn't drawn, and the daemon checks it again.
- **`account.form`** returns the fields to fill in, such as a name, a password and a hint. A new service therefore needs no new form in the panel.
- **`outbox`** entries bring their own words and buttons, whatever they carry.
- **Words** that depend on a service, an error or a kind of entry come from the daemon. The panel's own fixed labels are in the panel. English only, for now.
- A service's name appears only as text to show.

## Writing without losing text

- The panel sends the whole text half a second after the last key, and at once when you leave the view, open the file dialog or press send.
- Every save has a number. An older one never replaces a newer one. If a tool and the panel edit the same draft, the second gets `changed`, not a silent overwrite.
- **`draft.send` names the number it wants to send.** The daemon refuses if it has another version, so what leaves is what was on screen.

## Files and pictures

They never travel through the socket. The daemon puts them in its private folder ([mail](mail.md)) and sends the path. Its own cleaned-up copies are the only pictures the panel opens ([reading](reading.md)). To attach a file, a client names its path, and the daemon copies it at once. An email link can't do that ([writing](writing.md)).

## When something stops

| What | What happens |
|---|---|
| **The panel crashes while open** | It restarts and reopens at the same conversation or draft. At most the last half second of typing is lost, or a little more if you type without pausing, because pigeon then saves every 2 seconds |
| **It crashes again within a minute** | It stays closed, and the tray tooltip says so. The next opening shows the list. Your text is in Drafts |
| **It crashes while closed** | It restarts silently |
| **It can't start 5 times in a minute** | Pigeon stops trying until you open it again. A popup says that the panel doesn't start |
| **The daemon crashes** | The panel goes too, and both restart ([running](running.md)). The panel stays closed, and your text is in Drafts |
| **The daemon stops** | It tells the panel, which saves and answers `saved`. Pigeon waits up to 2 seconds |
| **Quit with a full outbox** | The panel opens with [sending](sending.md)'s question. If the panel doesn't work, pigeon quits, because the entries stay stored |
| **A client reads too slowly** | The daemon never waits for it. It keeps only the newest state of each row, and disconnects a client that is stuck for 30 seconds |

## Versions

1. Both sides first say `hello`, with the format's number and their own version. The daemon adds which access the client has.
2. **Number 0** is for M1 to M4 and promises nothing. **Number 1** starts with M5.
3. **With the same number:** requests, fields, events and error kinds may be added, never removed or given another meaning. Clients ignore what they don't know, and treat an unknown error like `failed`.
4. **The daemon refuses unknown fields.** A newer tool then learns that an older pigeon doesn't understand its option, instead of getting another result than it asked for.
5. **With a different number:** the daemon says which number it speaks, and closes the connection.
6. **The `pigeon` command** still has to be the same version as the daemon ([running](running.md)). The built-in panel always is.

## Notes for the build

- **Socket:** `$XDG_RUNTIME_DIR/pigeon/socket`, mode 0600, in a folder with mode 0700. Check the user of every connection as well.
- **Recognising the panel:** compare the process number from `SO_PEERCRED` with the child that pigeon started. Pigeon learns of the child's end itself, so the number can't be reused meanwhile. For that, Quickshell's own crash handling has to be off ([running](running.md)). The panel must connect from that same process: a starting script has to use `exec`.
- **IDs are text.** JavaScript rounds large numbers, as the test below shows. Times are milliseconds since 1970, which fit. IDs mean nothing to clients and may change after the cache is cleared.
- **Sorting:** rows carry an `order` text, so the panel sorts Inbox and Snoozed the same way.
- **Line length:** at most 4 MB towards the daemon. The daemon stays below 1 MB: a message's text comes in parts of 200 kB ([reading](reading.md)). The daemon writes `<`, `>` and `&` as they are, because six bytes for each would burst that.
- **One type per request, in one file,** with its name, its access and its handler. A test fails if a request has no access level.
- **Text from strangers** is cleaned by the daemon, but remains plain text for every client. The documentation has to say so to people writing tools.
- **Logs** name the kind of request only ([running](running.md)).
- **Documentation:** `docs/protocol.md`, written with M5. Recorded example messages are kept as tests, so that an accidental break of number 1 is noticed.

---
Reasons, tests and sources: [#27](https://github.com/franckKyete/pigeon/issues/27)
