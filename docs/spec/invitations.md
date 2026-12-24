# Invitations and calendars

**Pigeon checks every calendar you connect, answers invitations by email, and saves the answer in your calendar where it can.** Google calendars are read-only, so there pigeon offers a button to open Google Calendar instead. Calendars get their own contract next to the provider contract ([contracts](contracts.md)).

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Calendars checked | All connected ones, for every invitation, whichever account received it. Single calendars can be switched off |
| Conflict | Your own events and those you accepted |
| Possible conflict | Events you answered "maybe" or haven't answered, and all-day events marked busy |
| Never counts | Events you declined, cancelled events, events marked "free" |
| What the panel shows | Title and time of the clashing event. Notifications never show it |
| Replying on Google | Pigeon emails the answer, says Google Calendar may not show it, uses it in its own checks, and offers to open Google Calendar |
| Replying elsewhere | Pigeon also saves the answer in your calendar. The organizer must not get two replies |
| New events | Accepted invitations go into **one main calendar** you pick, including those sent to Gmail, even if Google Calendar already lists the event |
| Sender and organizer differ | Shows both addresses and asks once more before answering |
| Moved or cancelled | Shows the change. Your calendar changes only after you click |

An answer is held for 10 seconds, email and calendar change together ([sending](sending.md)). Then the order below applies.

## Who sends the reply

| Situation | Sender | Order |
|---|---|---|
| The event is only in a read-only calendar, or in none | Pigeon | Email, then add to the main calendar if there is one |
| It is in a writable calendar whose server won't reply | Pigeon | Email, then save the answer there |
| It is in a writable calendar whose server replies itself | The server | Save the answer, no email |

A server replies itself when all of these are true: it announces `calendar-auto-schedule`, the invited address belongs to that calendar's owner, and the event isn't marked `SCHEDULE-AGENT=CLIENT` or `NONE` ([RFC 6638](https://www.rfc-editor.org/rfc/rfc6638#section-3.2.2)). Events pigeon adds are marked `CLIENT`, so the server stays silent.

## Which calendar is written to

1. Pigeon first looks for the event, by its `UID`, in all connected calendars.
2. **Found in a writable calendar:** the answer is saved there, even if it isn't the main calendar. Nothing is added. With several copies, only one is changed: first one whose server replies itself, then the main calendar's, then any other.
3. **Found only in a read-only calendar, or not at all:** it is added to the main calendar. An event already in Google Calendar then exists in both. Pigeon treats equal `UID`s as one event, so it never clashes with itself.
4. **No main calendar, or only Google calendars:** the answer goes out by email and the panel says "Not added to a calendar".

## When part of it fails

| What happened | What pigeon does |
|---|---|
| Email sent, saving failed | "Answer sent, not saved in your calendar", with Retry. Retry only saves |
| Email failed for certain | Nothing is saved. The email stays in the outbox |
| Email *unconfirmed* | Pigeon asks, and saves nothing until that is settled |
| Server should reply, but the save timed out | Pigeon reads the event back before doing anything else |
| Server reports that its reply failed | Pigeon offers to email it |
| Server's report is missing or still pending | "Not confirmed". Nothing is sent by itself |

## Without calendar access

Showing and answering invitations always works. The panel says "Calendar not checked", never "No conflicts". "No conflicts" appears only when every switched-on calendar was checked. Otherwise the missing or old ones are named.

## More rules

- **Moved event:** old and new time are shown, conflicts are checked again and a new answer is needed. Answering it counts as the click that updates your calendar.
- **Older invitations** opened later say "Replaced by a newer one" or "Cancelled".
- **Declining** never adds an event.
- **Main calendar:** asked for when the first writable calendar is connected. It can be changed or left empty.
- **Repeating events:** an answer covers what the email covers, the series or one date. Conflicts are checked for 90 days from the first upcoming date, and the panel says so.
- **All-day invitations:** any overlap is at most a possible conflict.
- **Unknown answer:** if a calendar doesn't say what you answered, the event counts as a conflict, unless pigeon knows the answer it sent.
- **Not on the guest list** (alias or mailing list): pigeon says so and lets you confirm the address to answer with.
- **Refresh:** every 15 minutes, not with the 2-minute mail check ([mail](mail.md)), and on opening an invitation if the copy is over 1 minute old. The invitation shows at once, the result follows.
- **Storage:** events from today to 90 days ahead go in the encrypted cache ([mail](mail.md)). Answers pigeon sent, with title and time, go with the local-only data until 90 days after the event.
- **Google source:** adding a Gmail account also creates its calendar source, "not connected" until you paste a link. It can already open Google Calendar in the browser. It is never writable, so it can't be the main calendar.
- **No note** with an answer in the first version. Use an ordinary reply.

## Security

- The panel always shows where an answer goes, and pigeon never answers by itself.
- A matching sender is not proof, because it can be faked. That is why changes wait for a click.
- Titles, notes and links are untrusted text. Nothing in an invitation is fetched automatically.

## Libraries

- **Repeats:** [`kentonium3/rrule-go`](https://github.com/kentonium3/rrule-go) v1.15.0 (MIT) instead of the unmaintained `teambition/rrule-go`. Small tests passed for a daylight-saving change, `UNTIL`, comma-separated `EXDATE`, a rule that never matches and invalid rules. **Windows time zone names are not built in:** the library uses the zone definition inside the invitation if there is one, and otherwise needs a name table from pigeon. It is a young fork with one main maintainer, so pin it and keep it inside one package with limits on time, file size and number of dates.
- **CalDAV:** `emersion/go-webdav`. It and `go-ical` still pull in the old library, so never call their recurrence helper.

## Notes for the build

- **Google's link has no cheap change check.** The public feed looked at had no `ETag` or `Last-Modified`, and `DTSTAMP` was the download time. Compare contents without `DTSTAMP`, and never use it from this feed to pick the newest version.
- **Removing an event can send a "declined" reply.** On servers that reply themselves, `Schedule-Reply: F` prevents that. go-webdav has no option for this header. Its HTTP client can be wrapped to add it.
- **A server may refuse a time change** on an event it manages itself. Then the panel says the calendar was not updated.
- Write with `If-Match`, add with `If-None-Match: *`. If the event changed meanwhile, read it again and retry.
- Look for the event again just before adding it: the server may have added it by itself.
- The reply email needs exactly one `ATTENDEE`, the `method=REPLY` parameter, and the address from `ORGANIZER`. Compare addresses ignoring case.
- Keep the latest `SEQUENCE` and `DTSTAMP` per `UID` and `RECURRENCE-ID` from invitation emails, because they can arrive out of order.

---
Reasons, tests and sources: [#19](https://github.com/franckKyete/pigeon/issues/19)
