# Mail: connections, folders, storage and search

## Connections

**Never trust the old connection or the server's live hints.** On any sign of trouble pigeon reconnects, then asks "what changed since my last saved position?" and saves the mail and the new position together.

### Decisions

- **On wake or a network change:** drop the connections and reconnect at once, without testing the old one. Retry twice a second for 30 seconds, then wait longer each time, up to 1 minute.
- **A server that signs pigeon in and throws it out again** three times in a row gets the longer waits at once, so pigeon doesn't sign in twice a second.
- **Silent failures:** a full check every 2 minutes. A reply that takes longer than 15 seconds closes the connection and starts a reconnect. A list of many messages may take 5 minutes, as long as the server never falls silent for 15 seconds.
- **Live mail:** the inbox only, one live connection per account. Other folders update during the regular check and when opened.
- **No repeats:** an email is announced once, even if it gets a new number on the server. It is recognised by its `Message-ID` together with its sender and date, because some programs repeat a `Message-ID`, and a stranger could copy one to hide an email.
- **While offline:** after 1 minute the panel shows "Offline since …" for that account and the tray icon dims. Being offline sends no notification. A refused sign-in does ([accounts](accounts.md)). After the first sync, an account counts as connected once a check is complete, so catching up for more than a minute also shows as offline.
- **Gmail's second connection** follows the same rules. Mail still arrives when only that one is down. It opens after the first one, which matters more if Gmail allows only one. A refused sign-in on either of them stops the account, so that it doesn't get locked.

### Notes for the build

- Close the network connection when a time limit expires. That is what unblocks a hanging `go-imap` call.
- One `FETCH 1:* (CHANGEDSINCE n)` returns new messages and flag changes together. Deletions need a comparison with the server's UID list, because CONDSTORE does not report them.
- Don't wait for NetworkManager to report full connectivity: it never did during a real sleep test. Treat its signals as hints, since not every desktop has it.
- Go's timers stop during sleep, so they can't be relied on, including the library's 28-minute IDLE timer. Comparing the real clock with them detects a sleep, and works without D-Bus.
- After a real sleep of 5.5 minutes, a new connection worked 7.7 seconds after waking.
- The first sync of an account announces nothing.
- **The extra connection for fetching** is opened only while the one for mail is signed in, is closed after 3 idle minutes and on wake, and takes one request after the other. All connections of an account share one gate for signing in: once a password is refused, none sends it again. The connections that sync go first: they end another one's sign-in, after at most 5 seconds if its password is already out.
- **A lost connection** while fetching counts as offline, not against the message, until it happens 3 times over the same one. Answers are bounded before the library reads them (500 levels, 32 MB besides literals), because a deeply nested structure would overflow the stack and end the daemon.
- **A text is two questions:** the message's structure, then the parts to read. Both also ask for a header line, because a server answers about a message that is just being deleted with empty texts and no error.

## Gmail's own features

**Pigeon uses Gmail's thread IDs and search syntax, through a small IMAP client of our own.** `go-imap` v2 stays unmodified and does everything else.

| Topic | On Gmail | On other servers |
|---|---|---|
| Conversations | Gmail thread IDs (`X-GM-THRID`) | Standard mail headers |
| Search | Gmail syntax (`X-GM-RAW`) | Standard IMAP search |
| Labels | Treated as folders, no Gmail extension | Folders |

### How it works

- **Boundary:** the second client starts with only what these two features need: sign in, open a folder, fetch thread IDs, run a Gmail search. It may take on more Gmail work later.
- **Hidden:** it lives inside the Gmail provider. Nothing outside that provider knows it exists.
- **Detection:** the provider uses it when the server announces Gmail's extensions (`X-GM-EXT-1`), not because of an account setting.
- **Connection:** always open, one extra per Gmail account.
- **Failure:** new mail is shown at once, grouped by its headers, and regrouped if Gmail's thread ID differs. Notifications never wait for it.

## Conversations

**Gmail groups by its own thread IDs. Every other server groups by reply headers only.** A conversation belongs to one account and spans all its folders except Trash and Spam.

### Grouping

- **Gmail:** thread IDs, through pigeon's own small client. Until an ID arrives, the message is grouped by its headers.
- **Other servers:** `Message-ID`, `In-Reply-To` and `References` only. The subject is never used: equal subjects don't join messages, and a changed subject doesn't split them.
- **Accounts:** never merged. An email that reaches two accounts appears once in each.
- **Copies:** the same email in several folders of one account counts as one message.

### Folders and the inbox list

- Opening a conversation shows its messages from every folder except Trash and Spam, including your own replies.
- It is in the inbox list while at least one of its messages is in the inbox.
- The list is ordered by each conversation's newest message, and your own replies count.
- Replying to an archived conversation does not bring it back to the inbox list, because the reply goes to Sent.

### Older messages

- The list uses what is already synced.
- Opening a conversation shows that at once, then fetches missing older messages: Inbox, Sent and archive first, then other folders in the background.

### Notes for the build

- **A folder** is read over the extra connection, 50 messages at a time and newest first, as far as the list is scrolled. Once opened, the regular check keeps it up with what arrives afterwards. Only Inbox and Sent are fetched in advance.
- **Older messages** are found by searching each folder for the `Message-ID`s of the conversation in `Message-ID`, `References` and `In-Reply-To`, on Gmail too, so no Gmail command is needed. Where the archive holds all mail, only it and Sent are searched. The inbox is complete and isn't searched. A Gmail thread member that no header ties to the others isn't found. What was searched for isn't searched for again for two minutes.
- **Older than the age limit:** what was asked for stays until pigeon starts again, as texts do.
- **Trash, Spam and Drafts** never join conversations: a new message there goes to the one it answers, so spam can't tie two together. What is only there doesn't count for a conversation's time, state or senders. A message that is moved out of them counts like any other.
- **Read state:** a message in the inbox is read once its inbox copy is. Other copies are looked at less often.
- IDs that aren't plain ASCII aren't searched for, because they would have to be sent as literals, which the read-only guard refuses. At most 100 are searched for: those of the conversation's own messages first, the latest first, then the closest ones they follow.
- **If the second connection fails** while the account stays online, opened views try again, after 5 seconds at first and then up to once a minute.

### When messages regroup

- If the conversation is open, nothing moves until you leave it.
- A reply belongs to the message it answers, not to the conversation, so regrouping never misdirects it. Read marks and drafts also stay with their messages.
- If two conversations turn out to be one, the joined conversation is shown, even if one of them was snoozed.

### Notes for the build

- Dovecot's THREAD command is not used for grouping. Its `REFERENCES` method also joins by subject, which breaks the headers-only rule.
- Thread IDs and headers can disagree, so pigeon needs its own conversation identity that survives a regroup.
- Once Gmail has named a thread, headers no longer join it with another.
- Open the folder again before asking for the thread of a new message. A server may answer nothing about messages that came since.
- Gmail refuses too many connections (15 per account) with the same kind of answer as a wrong password. Only the words differ, so pigeon looks at them and tries again.

## Folders

**Everything is a folder.** A Gmail label is a folder. The only difference in the model is that a message can be in several folders on Gmail, and in one on most servers. Code and panel use the word "folder" everywhere.

### Actions

| Action | Which messages | Gmail | Other servers |
|---|---|---|---|
| **Archive** | The conversation's messages in the inbox | Move from the inbox to All Mail; other labels stay | Move from the inbox to the Archive folder |
| **Move** | The conversation's messages in the folder being viewed | That label is swapped for the new one; other labels stay | Move to the chosen folder |
| **Delete** | The whole conversation, including your replies | Move to Trash | Move to Trash |

Pigeon never deletes for good. Emptying Trash is left to the server or the full client.

Archive, move and delete are held for 10 seconds before the server is told, so they can be undone ([sending](sending.md)).

### In the panel

- Open any folder and browse its conversations.
- Archive, move and delete.
- Not included: adding a Gmail label without moving, and creating, renaming or deleting folders. Use the full client or Gmail's website.

### Finding Archive, Trash and Sent

When an account is added, pigeon looks for each folder in this order:

1. The folder the server marks for that purpose. On Gmail, All Mail is the archive.
2. A folder with a usual name, such as `Archive` or `Archives`.
3. Otherwise it creates one, without asking.

Folders are recognised by the server's marks before their names, because names are translated.

### Servers without MOVE

`go-imap` v2's own fallback is not used, because it can delete the original when the copy failed. Pigeon copies, waits for the server to confirm, and only then removes the originals, by message number (this needs UIDPLUS). Without UIDPLUS, archive, move and delete are not offered on that account.

### Notes for the build

- Delete covers messages pigeon may not have synced, so it must first complete the conversation.
- Never use "mark deleted and expunge" as delete or archive on Gmail: the result depends on the user's settings.
- Gmail's behaviour here rests on help pages from 2015 and 2016 ([#3](https://github.com/franckKyete/pigeon/issues/3)). The check at M3 confirms or corrects it ([testing](testing.md)).

## Storage

**Pigeon keeps headers and text for 90 days, encrypted.** Attachments are never kept unless saved.

### What is kept

| Data | Kept |
|---|---|
| Headers and text | 90 days per account, 500 MB in total, oldest text removed first, but what was asked for only when nothing else is left. Both limits can be changed |
| Headers of inbox messages | Always, whatever their age |
| Attachments | Not kept. Fetched on click into private, memory-backed storage that is gone at logout. "Save" puts them in Downloads |
| Pictures inside an email, up to 1 MB each | Fetched by themselves when the email is opened, into the same storage ([reading](reading.md)) |
| Files added to a draft or a waiting email | A stored copy, until the email is sent or discarded |
| Data that exists only in pigeon, such as snoozes | Never expires and does not count towards the limit |

- **In advance:** Inbox and Sent. Other folders are kept once opened, within the same limits.
- **Older text:** downloaded when the conversation is opened.
- **Removing an account** deletes its local data, also what was opened of its attachments.

### Protection

- Everything stored is encrypted. The key is in the system keyring.
- **Keyring locked or missing:** the panel says "Unlock your keyring", and pigeon waits. It never writes mail unencrypted.
- **At the start, a locked keyring is asked once to show its own dialog.** After that pigeon only looks every 2 seconds whether it is open.
- **Key lost:** pigeon says so, and sets the unreadable file aside without deleting it. Accounts must be added again, and then mail is downloaded again. Snoozes and other local-only data are gone.
- It protects a stolen disk or a copied backup. It does not protect against programs already running as the user.

### Notes for the build

- **Message numbers** are the date in seconds, shifted by 22 bits, plus a counter within the second.
- **Texts in advance** are fetched by the core, newest first, one at a time. What had to go for the size limit isn't fetched again until the limit is raised or room is freed. A text that was asked for counts as asked for until the next start, and there, if there was one, pigeon finds out anew which texts fit.
- **The size limit** counts the stored text and its blocks, not the headers.
- **An upgrade that renumbers** downloads the mail again. It keeps what has arrived in the inbox, so nothing old counts as new, and marks stay.
- Keep the cache and the local-only data in separate files, so the cache can be deleted safely.
- `state.db` holds the local-only data and `cache.db` the cache. A file that the key doesn't open is renamed to `….unreadable-` with the date and time.
- A key counts as lost only if every part of the keyring is open and has no such entry.
- Different keyring programs don't know each other's entries. If another one answers for one login, pigeon starts empty, and what it had is set aside.
- KeePassXC asks before a program may save or read entries. Pigeon was built for that by reading KeePassXC's source, and not tried with the real one.
- The keyring is used through its D-Bus interface directly. `zalando/go-keyring` shows the unlock dialog at every try and has no time limits, so pigeon couldn't wait quietly with it.
- Set `PRAGMA temp_store = memory`, as the library recommends.
- **Measured** ([#32](https://github.com/franckKyete/pigeon/issues/32)): encryption is fast enough. With 500 MB of text, the inbox list and a word search stay under 100 ms, also with a cold file cache. For that, the list needs its order and state stored with each conversation, and the search needs message numbers that sort by date.
- Never run `VACUUM` with `temp_store = memory`: the library's memory limit ends the program.
- For the same reason, never remove many indexed messages or texts in one statement, or drop a large table: pigeon removes 100 at a time.

## Attachments

- **Only on a click,** over the extra connection, 512 kB at a time, so a large file is never held in memory and a text that is wanted meanwhile waits for one piece only. The connection that brings new mail isn't used.
- **Cancel** stops it. Leaving the conversation or closing the panel also stops an open, so that no program pops up later. A save goes on, and only Cancel stops it.
- **The name** that the sender gave is made into one plain name in one folder: no path, no leading dot, no marks that turn it around, and the ending always in sight.
- **Only documents, pictures, sound, video, archives, calendar entries, contacts and emails are opened,** by their ending. Everything else can only be saved, as a desktop may run it. The content is looked at too, because some desktops go by it: a program, a script, a desktop entry or an installer isn't opened whatever its name says. A binary ending needs a mark of its own family at the start, such as a picture's for `.png`. In a text ending, anything that looks like a tag or a prolog counts as a web page, whose scripts would run in the browser, and so does HTML or SVG. Only an email, a calendar entry or a contact that starts as one may hold that.
- **Opened files** go into `$XDG_RUNTIME_DIR/pigeon/files`, readable only, and are removed when pigeon stops or starts, and those of an account when it is removed. Opening an attachment again uses the same copy. Together they take at most 256 MB or a quarter of that folder, and the one opened longest ago goes first; a single larger file stays until the next. If that folder isn't kept in memory, pigeon says so and writes nothing.
- **Saved files** go into the folder that `user-dirs.dirs` names for downloads, or else `~/Downloads`. A taken name gets a number. The file has no name until it is whole (`O_TMPFILE`), or a hidden temporary one where the file system can't do that.
- **Opening closes the panel,** like opening a link.
- **Listed:** at most 50 files of a message, and also pictures inside it that its text doesn't show.

## Search

**Both.** Typing searches the mail on this computer at once. Pressing Enter also searches the servers.

### Scope

- All accounts and all folders except Trash and Spam. Each result shows its account.
- Results are conversations, each listed once.

### Filters

| Filter | Works on |
|---|---|
| Plain words, `from:`, `to:`, `subject:`, `before:`, `after:`, `is:unread` | Everywhere, including offline |
| Any other Gmail filter, such as `filename:pdf` | Gmail's server only |

With a Gmail-only filter, the local copy and other accounts are skipped, not searched with the filter ignored. A note names what was left out. `OR` and what stands on both sides of it count as such a filter, because only Gmail is given them as typed.

**Words with accents,** and any others beyond plain ASCII, are searched only on this computer (decided by the maintainer, [#65](https://github.com/franckKyete/pigeon/issues/65)). They would have to be sent as a literal, which the [read-only guard](testing.md) refuses, and it closes the connection with that. So pigeon sees this before it sends anything, keeps the connections, and says that the servers weren't searched, and why.

### Results

- One list, newest first. Server results slot in as they arrive, and the selected row stays selected and in view.
- The list loads more as you scroll.
- "Open in full client" is always available for longer work.
- **Incomplete searches always say so**, for example "Offline: only mail on this computer" or "Account not searched. Retry". A slow or failing account never holds back the others.

### Storage

- Results stay in memory while searching.
- Opening a conversation caches it within the storage limits above. Text older than 90 days is therefore kept only until pigeon restarts.

### Notes for the build

- Other servers search one folder at a time, so their results arrive gradually: the inbox, sent mail and the archive first. Gmail's can come from All Mail in one search.
- **Server results are stored like the messages of an opened folder,** headers only and 50 at a time from each folder, so that they open like any conversation. The folder is kept up from then on. Folders without a match aren't. Older matches are fetched as the list is scrolled.
- **The standard search** looks for each word anywhere in a message, also in the middle of another one. `before:` and `after:` go by the date in the message. Drafts are left out.
- **Gmail's search** runs on the second connection, before the thread IDs that are waiting. The headers are then fetched over the extra one.
- **What is incomplete** is said with the account's name: offline, a refused sign-in, a filter it doesn't know, words with accents, or mail that couldn't be searched. "Retry", or Enter again, asks once more what failed. Other accounts don't wait for a slow one.
- **On this computer** the search is an FTS5 index beside the messages, kept by triggers, so that text which the limits remove, or mail which is deleted, can't be found any more. Its words leave the encrypted file afterwards, when pigeon merges the index in small steps (`deletemerge` is off: with it, removing an account with 500 MB of mail took 6 minutes). A merge writes the whole index anew, about 1 GB for 500 MB of text, so the next one starts 6 hours after the last at the earliest. Removing an account empties the index at once and fills it again with the other accounts' mail.
- **Mail stored before there was an index** gets into it after pigeon has started, newest first, a few hundred messages at a time, and goes on after a restart where it stopped. Searches say so until then.
- **Words** match from their beginning once two letters are there, a single letter only as a whole word. A phrase between quotes matches as it is. `after:` includes the day, `before:` doesn't, and `to:` also looks at Cc and Bcc.
- **The order** is that of the newest message that fits, which is also the time a result shows. The index is read newest first and only as far as the list reaches.
- A new search must cancel the previous one, and late results from the old one must be dropped.
- Search and mail sync must not block each other: IMAP works on one selected folder per connection, and the live connection is busy with the inbox.
- Results come back as messages. Grouping them into conversations follows the rules above.

---
Reasons, tests and sources: [#7](https://github.com/franckKyete/pigeon/issues/7), [#21](https://github.com/franckKyete/pigeon/issues/21), [#11](https://github.com/franckKyete/pigeon/issues/11), [#15](https://github.com/franckKyete/pigeon/issues/15), [#12](https://github.com/franckKyete/pigeon/issues/12), [#18](https://github.com/franckKyete/pigeon/issues/18)
