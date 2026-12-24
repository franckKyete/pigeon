# Writing and addresses

**You write plain text, and pigeon sends it together with a formatted copy that adds nothing you didn't write.** It picks the sender for you, suggests people you know, and always shows both before anything goes out.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Format | Plain text plus a formatted copy. Lines are never cut at a fixed width |
| Who is suggested | People you wrote to first, then people who wrote to you. No newsletters or automatic senders |
| How long people are remembered | Until you remove them |
| Reply with the original | Your answer goes above it |
| Aliases | Pigeon suggests addresses your mail arrives at, and you confirm |
| Signature | Added to every email: new, reply and forward |
| Forwarding | The text and files. "Forward as a file", with the whole email, is under "More" |
| Sender of a new email | Follows the recipient, starting from your main account |

## Which address it is sent from

| Email | Sender |
|---|---|
| Reply, forward | The address the email reached, if it is yours. Otherwise the main address of that account |
| New, while one account is filtered | That account |
| New, otherwise | Your main account. When you add someone you wrote to before, it changes to the address you last used with them |

- **A change is always announced**, for example "Sending from Club, as last time with Tomas".
- With several recipients, the first one you wrote to before decides. After that the sender stays.
- **Your own choice is never overridden.** Click the sender, or press `Alt+n` or `Alt+p`. These go through all your addresses, not only accounts.
- A signature you haven't touched changes with the sender. One you edited stays.
- If the account changes, the draft moves too: it is saved in the new account first, then removed from the old one.

**Aliases**

- If an email reached an unknown address, the reply asks: "This email reached you at … Is that yours?" The question doesn't hold you up. Until you say yes, the main address is used.
- Pigeon asks by itself only after three different emails, never because of a newsletter or mailing list, and never again after "No". The one exception is when you press Unsubscribe on a newsletter that reached an unknown address ([reading](reading.md)). Settings lists the candidates, and you can type an alias there.
- **"Send a test"** sends an email from the alias to yourself, and pigeon checks which sender arrived. Gmail reportedly puts your main address there if the alias isn't set up under "Send mail as", without an error.
- Gmail is not ending "Send mail as" for other addresses. Many articles say so, but [Google has reversed that](https://support.google.com/mail/answer/17101213?hl=en).

## Suggesting people

- **Learned from** Inbox and Sent ([mail](mail.md)), so also from emails sent with aerc or a phone. A recipient counts once the email has really been sent, so a refused address is never learned.
- **Never learned:** Spam, Trash, your own addresses, no-reply addresses, and mail marked as a newsletter, list or automatic message.
- **Order:** people you wrote to, by how often and how recently. Then the others, newest first.
- **Matches** the start of any part of the name, or of the address. All accounts are searched.
- **Against lookalikes:** the full address is always visible, and people you never wrote to are marked "never written to".
- **Removing someone:** the × on the suggestion. They return only when you send them an email again, although their mail is still stored. Pigeon remembers this as a keyed fingerprint, not as the address.
- **Storage:** with the data that exists only here ([mail](mail.md)), encrypted. For each account pigeon keeps the name, address, how often, when, and which of your addresses you used. Removing an account removes what was learned through it.

## Replying

| | |
|---|---|
| `Rr`, reply | To the reply address if the email names one, otherwise the sender. If that address differs from the sender, a line says so |
| `rr`, reply to all | The same, with everyone else in Cc. All your own addresses are left out |
| Your own message | Goes to the people it was sent to |
| Subject | "Re: " is added once |

- `rq` and `Rq` add the original below your answer and signature, after "On 23 December 2026 at 14:12, Mara Lind wrote:". The cursor is at the top.
- Only that message's own text is quoted, not the older quotes inside it. Colours and layout are not kept, and link addresses are left out, because the recipients normally have the original.
- The quote is ordinary text that you can shorten, for example to answer point by point.

## Forwarding

- **By default (`f`):** your text, your signature, then "Forwarded message" with sender, date, subject and recipients, then the full text with older quotes.
- **Links keep their address**, as in "See them all <https://…>". Links in newsletters can be personal to you, as when forwarding from any mail program.
- **Files** are added and can be removed one by one. They are downloaded first. Until then Send waits, and says which file is missing.
- **Pictures inside the text** are not included. "Add 3 pictures from the text" attaches them.
- **Forward as a file:** the original email, unchanged, attached as an `.eml`. Not offered where the account can't provide it.
- An invitation is forwarded as text, never as something the other person can answer in your name.

## The formatted copy

The shared mail library makes it from the text when sending. The provider contract has no field for it, so services without formatting are unaffected.

| In your text | In the formatted copy |
|---|---|
| Line breaks, empty lines, indents | The same |
| A complete `https://` or `http://` address, also inside `<…>` | Clickable. The visible text is always the real address |
| Lines starting with `> ` | A quote with a bar at the side |
| Anything else, such as `*word*`, `- item`, `# title`, `<b>` | Exactly as typed |

- **One thing is reinterpreted:** a line you start with `> ` yourself becomes a quote, as is usual in email. `>5` does not.
- No fonts, sizes, colours or pictures are set, so phones and dark modes use their own.
- **Drafts** are uploaded as plain text only. Pigeon's own drafts therefore never cause the warning about lost formatting below.
- **Answers to invitations** ([invitations](invitations.md)) get no formatted copy, only text and the calendar part.

## Signature

- One for each address, plain text, empty by default. You see it while writing and can delete it.
- The usual `-- ` line goes above it only when nothing follows. With a quote or forwarded text below, some mail programs, including aerc, could take everything after that line for the signature and cut it.

## Attachments

- **Adding:** the paperclip opens the desktop's file dialog. You can also paste copied files or a screenshot. If the clipboard also holds text, the text is pasted.
- **No dragging from other windows:** the panel's outside-click layer ([panel](panel.md)) covers them, so pressing there closes the panel.
- **A copy is stored** encrypted as soon as you add a file. Changing or deleting the original later makes no difference.
- **Size:** pigeon uses the limit the server announces, or 25 MB of files if there is none. Above it, Send is off and the panel says how much is too much. For Gmail this is about 25 MB of files, because packing makes them about 37% larger. The recipient's server may accept less.
- **Too many recipients** for the server is shown the same way. Gmail announced 100 per email.
- **Forgotten attachment:** if your own text mentions one and there is none, pigeon asks once before sending. Quotes, forwarded text and the signature don't count.

**While the file dialog is open**, the panel hides, because it would cover the dialog.

- This is not closing. What you wrote is saved here but not uploaded, and the panel comes back to the same place, whether you choose a file or cancel.
- Nothing counts as seen meanwhile ([reading](reading.md)). For new mail ([new mail](new-mail.md)) the panel counts as closed, and coming back counts as opening it.
- A click on the tray icon brings the panel back and cancels the dialog, so a stuck dialog can't lock you out.

## A draft that grows past 5 MB

Such a draft stays on this computer only. If an older version is already on the server:

1. The complete draft is saved here first.
2. The server's copy then goes to **Trash**, even if pigeon uploaded it. The rule for its own outdated copies would allow removing it for good, but in Trash the older text can still be rescued if this computer is lost.
3. **Offline**, the removal waits, and the panel says "An older version is still on the server".
4. If that copy was changed elsewhere meanwhile, the newest version wins, as under "Drafts".
5. Back under 5 MB, it is uploaded again.

Until step 2 is done, another device can still send the old version. Pigeon can't prevent that.

## When sending comes back

| What happened | What you see |
|---|---|
| Undo within 10 seconds | The email exactly as it was, with files and cursor |
| An address was refused | All addresses are kept and the refused one is marked in amber, with the server's words and the cursor on it. "Nobody got this email yet" |
| Too large | The files with their sizes, and how much is too much |

- It opens by itself only if the panel is open and you aren't writing something else. Otherwise it waits in the outbox as "Needs fixing".
- Sending a corrected email starts the 10 seconds and the hour again, as [sending](sending.md) says.

## Opened from a link or a command

A `mailto` link and `pigeon compose` ([running](running.md)) open a new email with To, Cc, Bcc, subject and text filled in.

- Nothing is sent, and a link can never attach a file.
- Bcc is unfolded if the link fills it, so no recipient is hidden.
- An email you are writing is saved to Drafts first.
- **Unsubscribe emails** ([reading](reading.md)) don't open here. They get no signature, and their address is not learned. Pigeon remembers the `Message-ID` of each one, so that its copy in Sent isn't learned from either.

## Keys

| Action | Key | Source |
|---|---|---|
| Next, previous sender | `Alt+n` `Alt+p` | aerc |
| Show Cc and Bcc | `Alt+c` | Proposed |
| Add a file | `Alt+a` | Proposed |
| Choose a suggestion | `Up` `Down`, then `Enter` or `Tab` | Proposed |
| Remove a suggestion | `Shift+Delete` | Proposed, as in browsers |

## Notes for the build

- **Reply headers** come from `References`. `InReplyTo` can be out of date by the time the email leaves.
- **Bcc** is kept in the uploaded draft, and must be left out of the email that is sent.
- **Send long lines as quoted-printable.** `format=flowed` is not used: [Fastmail says](https://www.fastmail.com/blog/format-flowed/) that Outlook, macOS Mail and the big webmail services don't support it.
- **Text with link addresses** is written by one core function from [reading](reading.md)'s `Blocks`. Forwarding asks for the addresses, quoting doesn't. Without `Blocks`, `Body.Text` is used.
- **Pigeon's own removal** of a draft's server copy, above 5 MB or when the account changes, must not count as "removed elsewhere".
- **File dialog:** the daemon can ask the desktop's file portal over D-Bus. The portal must offer file choosing, which not every one does.
- **Clipboard:** Quickshell's own clipboard property holds text only. Files and pictures need another way, such as `wl-paste`.
- **The fingerprint of a removed person** is a keyed hash of the address in lower case, with the key in the same encrypted file.
- **Server limit:** `go-smtp` reports the announced size ([RFC 1870](https://www.rfc-editor.org/rfc/rfc1870.txt)). It counts the packed email, including the formatted copy.

## Drafts

**Drafts sync to the server.** They are saved on this computer as you type, and uploaded when you leave the draft or close the panel.

### Rules

| Situation | What pigeon does |
|---|---|
| Draft started on another device | Shows it and lets you edit it, with a warning first if formatting would be lost |
| Grows past 5 MB after it was uploaded | See "A draft that grows past 5 MB" above |
| Changed both here and elsewhere | The newest version wins. The other goes to Trash |
| Gone from the server (sent or deleted elsewhere) | Removes it here too, unless it has edits not yet uploaded. Then it stays and says it was removed elsewhere |
| More than 5 MB of attachments | Stays on this computer only, and the panel says so |
| Discarded | Server copy goes to Trash. One that was never uploaded can be restored for 30 days |
| Sent | The server draft is removed |

### An exception to "never delete for good"

IMAP can't edit a message, so each upload adds a new copy and removes the old one. Outdated copies that **pigeon uploaded itself** are removed for good. Every other version, including one started on another device, goes to Trash.

### Notes for the build

- Upload the new copy first, and remove the old one only after the server confirms. A dropped connection then leaves a duplicate, never a loss.
- Mark each uploaded draft with its own ID, so pigeon recognises its copies and cleans up such duplicates.
- Removing one exact message needs UIDPLUS ([mail](mail.md)). On a server without it, drafts stay on this computer.
- "Newest" compares the server's time with this computer's, so allow for a wrong clock.
- On Gmail, what removing a draft does may depend on the user's settings ([#3](https://github.com/franckKyete/pigeon/issues/3)). Check this while building.
- Local drafts belong with the data that exists only here, not with the cache ([mail](mail.md)).

---
Reasons, tests and sources: [#23](https://github.com/franckKyete/pigeon/issues/23), [#16](https://github.com/franckKyete/pigeon/issues/16)
