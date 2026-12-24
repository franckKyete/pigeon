# Sending and undo

**Everything you send, archive, delete or move is held on this computer for 10 seconds, and `u` takes it back.** Nothing has reached the server yet, so undo is exact. After that, an email that couldn't leave waits in the outbox. If more than an hour has passed, pigeon asks before sending it.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Undo send | 10 seconds. The countdown goes on when the panel closes, and also covers answers to invitations |
| Undo archive, delete, move | Pigeon waits 10 seconds before telling the server |
| Email that got stuck | Goes out by itself within 1 hour. After that pigeon asks first |
| One address refused | Nobody gets the email yet. You correct or remove the address |

## Undo

- **Each action has its own 10 seconds.** `u` takes back the newest one still running, pressing it again the one before. The message at the bottom shows the newest and how many can be undone.
- **Covered:** send, answers to invitations, a direct unsubscribe request ([reading](reading.md)), archive, delete, move, and setting, changing or cancelling a snooze. A snooze lives only in pigeon ([new mail](new-mail.md)), so it applies at once and undo restores the old one.
- **Only what you did in the panel.** What one of your own tools sends or changes is held in the same way, but has its own undo ([socket](socket.md)).
- **Not covered:** mark read or unread (`U` reverses it), discarding a draft ([writing](writing.md)), and "Remove from calendar" or "Update" on an invitation.
- **Changing the times** ([running](running.md)): one for sending and one for changes, each from 5 to 30 seconds, like Gmail's own range. Undo can't be switched off, and a new value applies to later actions only.
- **After closing the panel**, reopening it shows Undo for the time that is left.
- **Undoing a send** reopens the email for editing. If you are already writing another one, it goes to Drafts and the panel says so.

What `u` can't reach after 10 seconds:

| Action | What is left |
|---|---|
| Archive, move | Open the folder and move the conversation back |
| Delete | Move it back from Trash. On Gmail its other labels are gone |
| Snooze | Change or cancel it in the Snoozed view |
| Send | Nothing, once it has left. While it waits in the outbox you can edit or cancel it |

**The contract needs no undo method**, because the core simply doesn't call the provider until the time is up.

## A held change

It is stored before the list changes, with the local-only data ([mail](mail.md)), so a crash can't lose it. It names its messages by `Message-ID`, like a waiting read change ([reading](reading.md)).

| Where | What it shows meanwhile |
|---|---|
| Lists, folders and search in pigeon | The result, as if it were done |
| Badge | No change: opening the panel already cleared it ([new mail](new-mail.md)) |
| aerc and other devices | The old state, until about 10 seconds have passed |

| What happens meanwhile | What pigeon does |
|---|---|
| Someone replies in that conversation | Cancels the change and shows the conversation again: "New reply, not archived". Your own messages don't cancel it |
| It is joined with another conversation ([mail](mail.md)) | The same |
| Another device already archived, moved or deleted it | Drops an archive or move that no longer applies. A delete still puts the rest in Trash. Undo then only stops pigeon's change, and doesn't bring the conversation back |
| You do something else with the same conversation | Both are kept, and go out in the order you pressed them |
| You open it in the full client ([full client](full-client.md)) | Sends its held changes first, which ends their undo |
| No network when the time is up | Waits up to 3 days and never asks. Undo still ends after 10 seconds |
| It is still waiting after 3 days | Drops it and shows the conversation again: "Too old, not archived". Too much may have changed since |
| The computer sleeps | The real clock counts, so the time is usually over on waking |
| The connection drops during the change | Catches up, then repeats what is still missing. Unlike sending, that is safe |
| The server refuses | The conversation comes back, with a short note |

After a restart, sleep or reconnect, pigeon always catches up first and then checks this table again.

**Reply and archive together** are two separate actions, each with its own undo. A failed send doesn't bring the conversation back. The reply goes to Sent, so it doesn't either ([mail](mail.md)). If you reply and then delete, a reply already in Sent goes to Trash with the rest ([mail](mail.md)).

## The outbox

It carries three kinds of entries: emails, answers to invitations and direct unsubscribe requests. All of them follow the same states and rules.

| State | Meaning | What you can do |
|---|---|---|
| **Held** | The 10 seconds are running | Undo |
| **Waiting** | No network, server busy, sign-in refused or daily limit | Edit, cancel |
| **Asking** | More than 1 hour old, or its draft disappeared elsewhere | Send, edit, cancel |
| **Sending** | Being handed over | Nothing: it can't be stopped |
| **Needs fixing** | Refused address, too large, or another refusal | Edit, cancel |
| **Unconfirmed** | It may or may not have happened | "Send again" or "It was sent" |
| **Copy missing** | Sent, but not saved in Sent | Retry, dismiss |

- **Order:** per account, oldest first, one at a time. One that waits, asks or needs fixing doesn't hold up the others. One being handed over does, for up to 12 minutes in the worst case.
- **Unsubscribe requests** can't be edited, only tried again or cancelled. They have their own words: "Still unsubscribe?" after an hour, and "This may have worked" with "Try again" and "Dismiss" if unconfirmed. The other two ways to unsubscribe need nothing new: one is an ordinary email, the other opens a web page.
- **Contents:** an email is stored complete, with its attachments, so it doesn't matter if the original files change.
- **Draft:** the server's draft stays until sending is confirmed. If it disappears elsewhere before that, pigeon asks, because it may have been sent there. If it was changed elsewhere, that newer version stays as a draft.
- **In the panel:** one line above the list, such as "1 email waiting", and an Outbox entry under the "Inbox" heading while it isn't empty.
- **Popup:** if an email needs you while the panel is closed, a popup says "An email was not sent", without names or subject. An answer or an unsubscribe request has its own wording. It stays until dismissed and waits during silence, like the one for refused sign-in ([new mail](new-mail.md)).

### The 1-hour rule

- **It starts when you press send**, not when the 10 seconds end, and is measured by the real clock.
- **It is checked before every attempt**, including retries. Pigeon asks once the account is online again, not while it is offline.
- **Every explicit press starts over**, with a new 10 seconds and a new hour: sending a corrected email, "Send" when asked, and "Send again".
- **Before asking, pigeon looks in Sent.** If the email is there, the entry disappears.
- **It never applies to *unconfirmed* entries.** They have their own question, however old they are.
- If the stored time lies in the future because the clock was changed, pigeon asks.

### Errors

| Error | What pigeon does |
|---|---|
| No network | Sends after reconnecting |
| Server busy, including "try later" for one address | Tries again after 30 seconds, then 2, 5, 10 and 20 minutes |
| Sign-in refused | Waits for the new password |
| Daily limit | Waits and says so. Gmail names [1 to 24 hours](https://support.google.com/mail/answer/22839?hl=en), so you will normally be asked before it goes out |
| Address refused | Stops before the text is sent, and names the address |
| Too large | Says so, if possible before sending: many servers announce their limit. It certainly wasn't sent, so it is never *unconfirmed* |
| Anything else the server refuses | Shows the server's words. No retry |
| Unclear error | Counts as *unconfirmed* |

An address can also be accepted and bounce later. That arrives as an ordinary email.

## *Unconfirmed*

An email becomes unconfirmed when the connection ends after its last line went out and before the server's OK, or when pigeon stops while handing it over. On stopping, it still gets the 15 seconds from [running](running.md).

1. After reconnecting, pigeon looks for its `Message-ID` in Sent, and again a minute later.
2. **Found:** it was sent. The entry disappears without a question.
3. **Not found:** that proves nothing, so pigeon asks. On servers that don't save copies themselves, this is always the case.

> **Was this sent?** "Planning call" to Jonas Weber. The connection dropped at the last moment, so it may have arrived. If you send it again, it may arrive twice.

- **"Send again"** is your explicit choice. Pigeon looks in Sent once more, then sends the same email with the same `Message-ID`, after the usual 10 seconds.
- **"It was sent"** closes the entry and saves the missing copy in Sent.
- Closing the question decides nothing, and the email stays in the outbox.

## After a restore or an old backup

- **`pigeon restore` ([running](running.md)):** every outbox entry becomes *unconfirmed*, and held or waiting archive, delete and move changes are dropped. The question then says "This comes from an older copy, so it may have been sent since".
- **Your own backup of the home folder:** pigeon can't notice that. A counter in the keyring wouldn't help, because the keyring is usually in the same backup. Instead, after **every** start, pigeon looks in Sent for each waiting email before sending it. That finds one sent since the backup, as long as its copy is still in Sent. Otherwise the 1-hour rule asks, unless you pressed send less than an hour ago.
- **An unsubscribe request** can't be looked up, so only the 1-hour rule protects it. For an answer to an invitation, pigeon looks in Sent, or in the calendar if its server sends the reply.
- **Changes** from such a backup are repeated if they are less than 3 days old. The worst case is a conversation that you had moved back going to Archive or Trash again.

## Sent copies

| Server | Who saves the copy |
|---|---|
| Gmail | [Gmail itself](https://support.google.com/mail/answer/78892?hl=en). Pigeon never adds one |
| Any other | Pigeon looks in Sent for the `Message-ID`, looks again after 5 seconds, and adds the copy only if it is missing |

- **Two copies** are possible if a server saves late or changes the `Message-ID`. Microsoft 365 [reportedly changes it](https://learn.microsoft.com/en-us/answers/questions/1421147/how-to-prevent-ms365-smtp-server-to-override-the-o). A setting per account, "Save sent copies: automatic or never", covers that.
- **Saving fails:** the email still counts as sent. Pigeon tries the copy again after reconnecting, and the panel shows "Sent, copy not saved" with Retry. Retry never sends.
- **The Sent folder** is found like Archive and Trash ([mail](mail.md)): by the server's mark, then by a usual name, otherwise created.

## Answers to invitations

The 10 seconds hold back **both the email and the calendar change**, because a calendar server may send the reply itself as soon as the answer is saved ([invitations](invitations.md)).

- **When the time is up**, pigeon looks for the event again, decides who sends the reply, and follows the order in [invitations](invitations.md): email first, then the calendar, or only the calendar if its server replies.
- **Undo** brings back the unanswered card. Choosing another answer within the 10 seconds replaces the first and starts them again.
- **A newer invitation or a cancellation** that arrives meanwhile cancels the held answer and shows the change.
- **Unconfirmed calendar reply:** if the calendar server replies itself, pigeon reads the event back instead of looking in Sent ([invitations](invitations.md)).
- **The 1-hour rule** applies to whatever informs the organizer: the email, or the calendar change if the server replies. Saving in the calendar after an email never asks.
- **Unconfirmed email:** the calendar waits until it is settled. Found in Sent or "It was sent" then saves the answer.

## Quitting and removing an account

- **Quit** sends held archive, delete and move changes at once, for up to 3 seconds. The rest follows at the next start.
- **Stopping during a send:** at most 15 seconds, then it is *unconfirmed* ([running](running.md)). The usual wait of up to 12 minutes would hold up a shutdown.
- **Quit never sends an email early.** If the outbox isn't empty, pigeon says so and offers "Quit anyway" or "Stay". Stopping the service, such as at shutdown, doesn't ask.
- **Removing an account** sends its held changes first and waits for an email being handed over. The question from [panel](panel.md) also names waiting and unconfirmed emails, because they are deleted with the account.

## One outbox, several kinds of entries

The outbox knows only four things about an entry, and never which kind it is:

| Question | Email | Answer to an invitation | Unsubscribe request |
|---|---|---|---|
| **Do it** | `Send` | `Send`, or save the answer if the calendar server replies | The web request from [reading](reading.md) |
| **Did it happen?** | `FindSent` | `FindSent`, or read the event back | Can't tell |
| **Finish** (informs nobody, safe to repeat) | Save the missing copy, remove the draft | The same, then save the answer in the calendar | Nothing |
| **Words** | Texts and buttons for each state | Its own | Its own |

- Each kind is one type in one file, and translates its service's errors into "done", "later", "needs you" or "unclear". A forgotten case counts as "unclear", so it asks and never resends.
- The kind's name is stored with the entry and used in one place only, to load it again.
- An answer decides **once, before the first attempt,** who sends the reply, and stores that. After a crash pigeon then knows where to look.
- Archive, delete and move share the 10 seconds and `u`, but not the outbox: they never ask and are never unconfirmed.

The sketch is in [contracts](contracts.md).

## Notes for the build

- **Store "sending" before calling `Send`.** After a crash, every email in that state is unconfirmed.
- **Don't use `go-smtp`'s `SendMail` helper.** It doesn't say which step failed. Use the separate steps: any error other than `*SMTPError` from closing the data step means unconfirmed. Offer every address before the text, collect all refusals, then cancel.
- **Keep the 12-minute wait for the OK.** The standard asks for [at least 10](https://www.rfc-editor.org/rfc/rfc5321#section-4.5.3.2.6), because giving up early causes duplicates.
- **Read the detailed error code, not only the first digit.** Gmail reports its daily limit as [`550 5.4.5`](https://knowledge.workspace.google.com/admin/support/troubleshooting/gmail-smtp-errors-and-codes?hl=en), which looks permanent.
- **Use a plain `Message-ID`** with one `@` and no spaces. Gmail reportedly replaces malformed ones. An edited email gets a new one.
- **Freeze the reply headers when you press send.** An archive of the same conversation can change the answered message's number before the email leaves.
- **Repeating a move without MOVE support** ([mail](mail.md)): check the target folder by `Message-ID` first, or the copy is made twice.
- **A small gap remains:** a reply that arrives in the instant a change goes out may be archived with the rest. It stays unread and is never deleted for good.
- Go's timers stop during sleep ([mail](mail.md)), so compare with the real clock, and check on every wake.

---
Reasons, tests and sources: [#24](https://github.com/franckKyete/pigeon/issues/24)
