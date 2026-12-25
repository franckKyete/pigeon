# New mail and snooze

**All new inbox mail notifies, through one popup that updates itself. The tray icon carries a number that drops to zero when the panel opens.** Pigeon can be paused, and stays silent during quiet hours.

## Decisions

| Topic | Decision |
|---|---|
| Which mail | Everything new in the inbox, newsletters included |
| Popup text | Sender and subject |
| Several emails | One popup that updates, for all accounts together |
| Action | Open only. Mail is never changed from a popup |
| Silence | Pause from the tray menu, plus a schedule of quiet hours |
| After silence | One summary. Nothing if no new mail is left to report |
| Number | On the tray icon, with an optional Waybar item |
| Handled elsewhere | Mail read, archived, moved or deleted in another program stops counting |

## What the number counts

It counts messages, plus one for each conversation whose snooze time came.

| Event | Number |
|---|---|
| A message arrives in the inbox while the panel is closed | +1 |
| The same email again, for example moved away and back ([mail](mail.md)) | No change |
| It arrives already read | No change, and no popup. Marking it unread later changes nothing either |
| First sync of an account | No change, and no popup |
| A snooze time comes | +1 for the conversation, even if all of it was read before |
| A snooze ends because someone replied | +1 for the reply only |
| **The panel opens**, in any way | Zero |
| Mail arrives while the panel is open | No change and no popup. It appears in the list |
| A counted message is read, or leaves the inbox, elsewhere | -1 |
| A returned conversation leaves the inbox, or its last unread message is read, elsewhere | Its 1 is removed. If it was fully read when it returned, only leaving the inbox or opening the panel removes it |
| Mail is read in the panel ([reading](reading.md)) | No change: opening the panel already cleared it |
| A message is marked unread again, here or elsewhere | No change. *Unread* is not *new* |

Your own messages, drafts, and folders other than the inbox never count or notify. Invitations, changes and cancellations ([invitations](invitations.md)) are treated like any other inbox mail.

## The popup

- **One email:** sender and subject. With more than one account set up, also the account's name.
- **Several:** "3 new emails", then the newest senders and subjects, up to three, and "and 2 more". Accounts are mixed, newest first.
- New mail is added while the popup is on screen. Once it has gone, the next email starts a fresh one.
- **Open** shows the conversation, or the list if the popup covers several. If the conversation has left the inbox meanwhile, it shows the list.
- Opening the panel closes the popup. Mail handled elsewhere is taken out of it.

### Other popups

None of them shows names or subjects. All but the one about another program stay until dismissed.

| Popup | When | During pause or quiet hours |
|---|---|---|
| Sign-in refused, or a server that is no longer as safe as accepted ([accounts](accounts.md)) | Once per refusal. A start of pigeon tries once more | Waits, and appears only if still refused |
| "An email was not sent" ([sending](sending.md)) | Something in the outbox needs you while the panel is closed. Answers and unsubscribe requests have their own words | Waits |
| "Another program is sending an email" ([socket](socket.md)) | One of your own tools sends something while the panel is closed | Waits, then says how many were sent |
| The panel doesn't start ([socket](socket.md)) | It failed 5 times in a minute | Shown at once |

## Pause and quiet hours

- **Pause:** for 1 hour, until 08:00, or until resumed. It survives a restart. Until 08:00 means the next time that clocks show it, so shortly after midnight it is the same morning.
- **Quiet hours:** off until set. Times per weekday, in local time, in the configuration. A changed time zone applies after pigeon restarts.
- Silence ends when neither applies. The summary covers what the number still counts, such as "12 new emails since 20:00". Opening the panel during the silence therefore leaves only later mail to report. Mail that a popup had already shown before the silence isn't reported again. A single email gets its ordinary popup. A popup that is still on screen when a silence begins only loses mail that was handled elsewhere, and the summary takes its place.
- Returned snoozes wait too, because they follow the same rules as new mail.
- Refused sign-in also waits, and is announced afterwards only if still refused. The icon and panel show it at once.
- The desktop's own do-not-disturb mode is left to the desktop.

## Tray icon

| State | Icon |
|---|---|
| Nothing new | Plain |
| New mail | Number, 1 to 9, then "9+" |
| Paused or quiet hours | Silent mark, number still shown |
| An account offline for over 1 minute ([mail](mail.md)) | Dimmed, number still shown |
| Sign-in refused | Warning mark, which replaces the silent mark |

The tooltip gives the exact number and the reason for any mark, but no senders, subjects or account names. While the stored data can't be opened, it says why.

## Waybar

A command prints one line of JSON at each change, so nothing is polled:

```jsonc
"custom/pigeon": {
  "exec": "pigeon badge --follow",
  "return-type": "json",
  "hide-empty-text": true,
  "restart-interval": 5,
  "on-click": "pigeon toggle"
}
```

It gives the exact number, the tooltip and a class for each state. It never contains mail text.

| Field | Value |
|---|---|
| `text` | The exact number. Empty for zero, so Waybar hides the item |
| `class` | A list of all that applies: `new`, `offline`, `silent`, `needs_you` |
| `alt` | One of them, for `format-icons`: the last in `class`, or `none` |

- While pigeon isn't running, the item is empty, with `stopped` as `alt` and `class`. The command waits and goes on by itself.
- After an update of pigeon the old command ends, and `restart-interval` starts the new one.
- `pigeon toggle` comes with M2. Until then, leave `on-click` out.
- `pigeon badge` without `--follow` prints the line once.

## Privacy

- Wayland's session-lock protocol tells the desktop to hide normal windows while locked, so popups should not show there. A desktop can make exceptions.
- Pigeon can't reliably tell that the screen is being shared. Pause first, or use a desktop rule that hides notifications from sharing. Hyprland has one, `no_screen_share`.

## Notes for the build

- Keep a *new* mark per message and per returned snooze, stored with the local-only data ([mail](mail.md)). Number, popup and summary are all worked out from these marks.
- Marks and mail are in two files, which can't be stored together. So the cache numbers its arrivals and notes which are over, and the local-only data remembers up to which number it has made marks. After a crash the rest is made up from there.
- A mark survives a new download of the cache. If its message was deleted elsewhere meanwhile, the mark goes once that first sync is complete.
- Quiet hours are worked out as moments, not as times on a clock, so they begin and end once in the night when the clocks change.
- Update the popup with the standard `replaces_id`. There is no standard grouping hint. Forget the ID when the popup closes or the notification service restarts.
- Use the `default` action key, so clicking works where the service supports it. Services may ignore actions or show them in a menu.
- Use normal urgency and the category `email.arrived`. Critical notifications should never expire.
- **Escape sender and subject** when the service supports markup, and strip control characters. They are written by strangers.
- `fyne.io/systray` can't set an attention status or overlay ([panel](panel.md)), so draw every state into the icon. It also gets the colours of half-transparent points wrong, so use none, and dim with darker colours.
- After sleep, and when pigeon starts, wait up to 20 seconds until every account is connected again, then show one popup, so mail handled elsewhere isn't announced.
- Note for each mark whether a popup has shown it. Mail that came while no notification service ran is then announced once there is one.
- Texts longer than 100 characters are cut.
- A popup's number belongs to the service that gave it. After a restart of the service all popups are forgotten. A warning isn't shown again then, but the icon and `pigeon status` still have it.
- Close a warning when pigeon stops. The next start shows it again if it is still true.
- Until the service has said whether it reads HTML, assume that it does.
- If the service is slow to answer, wait for that answer. Asking again would show the popup twice.
- After a crash between showing a popup and noting it, the same mail is announced again. That is better than never.
- Changes made elsewhere may take up to 2 minutes to show, the interval of the full check ([mail](mail.md)).

## Snooze

**A snooze lives only in pigeon.** The server never changes, so the conversation stays in the inbox on every other device, and nothing is lost if this computer stays off.

### What ends a snooze

| Event | Result |
|---|---|
| Its time comes | Returns |
| Someone else replies | Returns |
| Its time passed while the computer was off or asleep | Returns when pigeon runs again, even without a network. Several at once give one notification |
| It leaves the inbox on another device (archived, deleted or moved) | Cancelled; does not return |
| It is joined with another conversation ([mail](mail.md)) | Ends, and the joined conversation is shown |
| You reply to it yourself, or read it on another device | Nothing, it stays snoozed |

### How it returns

Like new mail: at the top of the list, marked "Snoozed", counted in the badge, with a notification.

### In the panel

- Only conversations in the inbox can be snoozed.
- Times: later today (3 hours), tomorrow 08:00, next Monday 08:00, or a chosen date and time. The hours can be changed in the configuration.
- A Snoozed view beside the folders shows each return time. From there you can open, reply, change the time or cancel.
- Search also finds snoozed conversations.

### Storage

Snoozes are kept apart from the mail cache, so clearing the cache or reaching its size limit never loses one. They refer to messages by `Message-ID`, so the conversation is found again after a fresh download or a renumbered folder.

### Notes for the build

- Go's timers stop during sleep ([mail](mail.md)), so compare return times with the real clock, and check them on every wake.
- After being offline, sync before sending the return notification if the network is there, so a conversation handled elsewhere is cancelled instead of announced.

---
Reasons, tests and sources: [#13](https://github.com/franckKyete/pigeon/issues/13), [#17](https://github.com/franckKyete/pigeon/issues/17)
