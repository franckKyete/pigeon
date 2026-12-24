# Glossary

The words used in pigeon's code, docs and interface.

| Term | Meaning |
|---|---|
| **Provider** | A messaging service pigeon can talk to, such as Gmail, IMAP mail or Slack. |
| **Account** | One signed-in identity on a provider, such as one mailbox. |
| **Main account** | The account a new email comes from when nothing else decides it. |
| **Alias** | Another address of yours that receives mail in an account. Pigeon sends from it only after you confirm it. |
| **Capability** | Something an account or calendar source supports, such as archiving, drafts, search or saving an answer. Two accounts on the same provider can differ. The panel only offers what is supported. |
| **Conversation** | A group of related messages in one account: an email thread, a Slack thread or a direct chat. Never spans accounts. |
| **Message** | One item in a conversation. |
| **Folder** | A named place that holds messages. A Gmail label is a folder. On Gmail a message can be in several folders at once; on most servers it is in exactly one. |
| **Archive** | Take a conversation's messages out of the inbox and keep them. |
| **Move** | Take a conversation's messages out of the folder being viewed and put them in another. Its messages in other folders stay where they are. |
| **Delete** | Put the whole conversation in Trash. Pigeon never deletes for good, except outdated copies of a draft that it uploaded itself. |
| **Snooze** | Hide an inbox conversation in pigeon until a chosen time or a new reply. Nothing changes on the provider. |
| **Cache** | Copies of mail and calendar events kept on this computer that can be downloaded again. Data that exists only in pigeon, such as a snooze, is not cache. |
| **Local-only data** | Data that exists only in pigeon and can't be downloaded again, such as accounts, snoozes, the outbox and known people. Kept apart from the cache. |
| **Preferences** | Settings in the text file that only the user edits. Settings of an account or calendar are not preferences. |
| **Restore** | Going back to the copy of the local-only data made before an upgrade. Nothing is sent by itself afterwards. |
| **Draft** | A message being written, here or on another device. It is never sent without an explicit action. |
| **Known person** | Someone pigeon can suggest as a recipient, because you wrote to them or they wrote to you. Kept until you remove them. |
| **Formatted copy** | The second version inside an email you send, made from your plain text for programs that show formatting. |
| **Held** | An action you just took that pigeon keeps on this computer for a few seconds before passing it on. Until then it can be undone. |
| **Undo** | Take back a held action or a snooze while its time is still running. The provider never hears of a held action you undo. |
| **Outbox** | Emails, answers to invitations and unsubscribe requests the user chose to send that are not yet confirmed as done. |
| **Unconfirmed** | An outbox state: the connection dropped, or pigeon stopped or was restored, when the other side may already have accepted it. Pigeon asks and never repeats it by itself. |
| **New** | Arrived in the inbox, or returned from a snooze, while the panel was closed, and not dealt with since. It stops being new when the panel opens, or when it is read or leaves the inbox elsewhere. The badge counts these. |
| **Unread** | Not marked as read on the provider. A conversation is unread while at least one message you received in it is. Different from *new*: opening the panel by itself marks nothing read. |
| **Seen** | A message's text has been on screen in a conversation the user opened. Only the sender's own text counts, not folded quotes. Seeing a message marks it read. |
| **Block** | One piece of an email as pigeon shows it, such as a heading, a paragraph, a table or a picture. The panel only ever receives blocks, never HTML. |
| **Suspicious link** | A link whose text or address looks meant to mislead, such as text naming one site and leading to another. Pigeon marks it and asks before opening it. |
| **Unsubscribe** | Ask a sender to take you off a mailing list. Pigeon always shows who will be contacted and waits for your yes. |
| **Pause** | Hold back notifications for a while, chosen from the tray menu. The badge keeps counting. |
| **Quiet hours** | Set times when notifications are held back in the same way. |
| **Invitation** | An email that asks you to an event, or changes or cancels one. |
| **Organizer** | The person an invitation names as running the event. Answers go to this address, which can differ from the email's sender. |
| **Answer** | Your reply to an invitation: accepted, maybe or declined. Pigeon never answers by itself. |
| **Calendar source** | One connected way to read calendars, such as a Google iCal link or a CalDAV sign-in. It can hold several calendars. |
| **Main calendar** | The one calendar you choose for accepted invitations that aren't in a writable calendar yet. |
| **Conflict** | An invitation overlaps one of your own events or one you accepted. |
| **Possible conflict** | An invitation overlaps something less certain: an event you answered with maybe or haven't answered, or an all-day event marked busy. |
| **Panel** | The quick Quickshell window opened from the tray icon. |
| **Tool** | A program of the user's own that talks to pigeon, such as a script. The panel pigeon starts is not a tool, even if the user wrote it. |
| **Full client** | The complete mail program opened from the panel, such as aerc. |
| **Hand-off** | Opening one email from pigeon in the full client, as the real email or as a copy. |
