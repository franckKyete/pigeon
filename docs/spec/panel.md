# The panel

**The panel is a small card at the top right that shows your list, and unfolds to the left when you open something.** It has its own dark theme with a little red, and its keys follow aerc.

## Decided by the maintainer

| Topic | Decision |
|---|---|
| Shape | Corner card: only the list at first, unfolding for the email |
| Look | Clean and modern, dark with red, "not too much red". |
| Keys | aerc style |
| Esc | One step back: reply, email, list, closed |
| Several accounts | One list, with a filter for one account |

## Shape and size

| | Value |
|---|---|
| Place | Top right, 10 px under the bar. Fixed, because the tray library doesn't say where the icon is |
| Closed | 388 x 624, list only |
| Open | 976 x 624. The list stays where it is and the email unfolds to its left |
| Smaller screens | Height and width shrink to fit, and the list keeps its width |

It uses the full-screen catcher described below. A click outside always closes the panel, and drafts are saved first.

## Where things are

| Part | Place |
|---|---|
| Folders, Snoozed, Drafts, Outbox while it isn't empty, account filter | Click the "Inbox" heading |
| Search, settings, new email | Icons in the red header |
| List row | Sender, subject, time, account. Archive, snooze, read and delete appear on hover |
| Actions in an email | Archive, snooze, delete. The rest is under "More" |
| Reply | A field below the email, which opens in place so the email stays readable. It replies to the sender |
| Invitation | A card above its message |
| Problem of one account, paused notifications, "1 email waiting", "Settings not loaded", "Update failed" | One line above the list, with at most one button |
| "Another program is sending an email" | A line of its own, with its own Undo |
| Keyring locked, no account yet | The whole card |
| Undo with the number that can be undone, "Opening in aerc…", "Couldn't open this email" | A short message at the bottom |
| "Forward as a file", "Unsubscribe" | Under "More" and, for Unsubscribe, a button on the message |
| Link warnings, picture frames, "Show quoted text", "Show pictures" | Inside the email ([reading](reading.md)) |
| Accounts and calendars, and where the preferences file is | Settings, which unfolds like an email |

- **New** mail ([new mail](new-mail.md)) is above a line called "Earlier". **Unread** is a red dot.
- **Conversations** ([reading](reading.md)) open at the first unread message, or at the newest if all are read. Read messages are folded and unread ones are open. "1 more unread" at the top jumps to the next one.
- `J` and `K` go on from the open conversation. Where the list doesn't hold it, such as after a search, they open the marked row.
- After archive, delete, move, snooze or "mark unread" the list shows. The next conversation never opens by itself.
- Only allowed actions are drawn ([contracts](contracts.md)).

### Several accounts

- One merged inbox, newest first, with the account named on each row. Snoozed and Drafts are merged too. Other folders belong to one account.
- A filter shows one account. It is forgotten when the panel closes, so no mail stays hidden by mistake.

## Colours

| Use | Colour |
|---|---|
| Card, list, selected row | `#171717`, `#111111`, `#222222` |
| Text, secondary text | `#f3f1f1`, `#aaa5a5` |
| Header | Deep red `#3a0d14` |
| The one main button | Red `#b4232f` |
| Unread dot | `#ec5a60` |
| Problems | Amber `#e9b44c`, always with an icon and words. Never red |

Calculated contrast is at least 5.5:1 for the text pairs checked. The font is Inter if installed, otherwise the system's.

## Keys

"aerc" means the default in aerc 0.22.0's `binds.conf`. "Proposed" keys have no aerc default in the same view.

| Action | List | Open email | Source |
|---|---|---|---|
| Next, previous | `j` `k`, arrows | Scroll | aerc |
| Half page, page | `Ctrl+d` `Ctrl+u`, `PgDn` `PgUp` | The same | aerc for the list; proposed in an email |
| First, last | `g` `G` | | aerc |
| Next, previous conversation | | `J` `K` | aerc |
| Open; edit a draft | `Enter` | | aerc |
| One step back | `Esc`, `q` | `Esc`, `q` | `q` aerc, except that in aerc's list it quits; `Esc` decided here |
| Archive | `a`, `A` | `A` | aerc |
| Delete, asking first | `d` | | aerc |
| Delete at once | `D` | `D` | aerc |
| Reply to all | `rr` | `rr` | aerc |
| Reply to the sender | `Rr` | `Rr` | aerc |
| Forward | `f` | `f` | aerc in an email; proposed in the list |
| New email | `C`, `m` | `C`, `m` | aerc for the list; proposed in an email |
| Search all mail | `/` | `/` | aerc for the list. In an email, aerc searches the text instead |
| Next, previous result | `n` `N` | | aerc |
| Folders and account filter | `c` | `c` | aerc for the list; proposed in an email |
| Open, save an attachment: the selected one, or else the first in view | | `o`, `S` | aerc |
| Select the next, previous link or attachment | | `Tab`, `Shift+Tab` | Proposed. aerc asks which link |
| Open, copy the selected link | | `Ctrl+l`, `Ctrl+y` | aerc |
| Next unread message | | `n` | Proposed |
| Snooze | `w`, then `1` to `4` | the same | Proposed ("wait") |
| Move | `M` | `M` | Proposed. aerc only has the command `:move` |
| Mark read or unread | `U` | `U` | Proposed. aerc only has `:read` and `:unread` |
| Undo | `u` | `u` | Proposed, as in vim |
| Open in the full client | `x` | `x` | Proposed ("external") |
| Accept, maybe, decline | | `ia`, `im`, `id` | Proposed. aerc only has commands |
| More menu | `,` | `,` | Proposed. `.` repeats a command in aerc |
| Show the keys | `?` | `?` | aerc |

**While searching** the field has the keyboard: letters write, arrows and `PgDn` `PgUp` move in the results, `Enter` goes to the results and also asks the servers, and `Esc` closes the search. What is still searched or was left out is said in a line above the results, with "Retry" where that helps. In the results, the list's keys work, and `Esc` or `q` goes back to the inbox. From an open result, `Esc` goes back to the results. What is opened from the results is read as from the inbox, whatever folder was listed, and opening the folders ends the search.

**While writing:** `Tab`, `Shift+Tab`, `Ctrl+j` and `Ctrl+k` change field, and `Alt+n` and `Alt+p` change the sending address, all as in aerc. `Alt+c` shows Cc and Bcc, and `Alt+a` adds a file (both proposed). `Ctrl+Enter` sends (proposed: aerc sends from a review screen, which pigeon doesn't have). `Esc` saves the draft.

**Two-key actions** (`rr`, `Rr`, `ia`, `im`, `id`):

- The first key does nothing but show what can follow.
- After 3 seconds it is forgotten. `Esc` cancels it and nothing else.
- A wrong second key does nothing, not even its own action.
- `rq` and `Rq` reply with the original below your answer, as in aerc ([writing](writing.md)).

aerc keys for things the panel lacks, such as marking several emails, splits, patches and pipes, do nothing.

## Not archiving by accident

- The keys are the same as in aerc, so one press archives from the list, and an open email needs `A`. In an email, `a` does nothing.
- A held key acts once.
- Letters never act while a text field has the keyboard.
- Archive, delete, move and snooze show a message with Undo, and `u` does the same. aerc has no undo.
- A mouse click on the delete icon acts at once, like `D`. Trash and Undo cover it.

Undo lasts 10 seconds unless changed ([sending](sending.md)).

## Not drawn, only placed

| Case | Place | Words |
|---|---|---|
| Cancelled invitation | Card, no answer buttons | "Cancelled by the organizer". Button "Remove from calendar" if it is in a writable one |
| Replaced invitation | Card, no answer buttons | "Replaced by a newer one". Button "Show it" |
| Calendar not checked | The card's conflict line | "Calendar not checked", with the name and reason. Never "No conflicts" |
| Not on the guest list | Card, before answering | "You are not on the guest list. Answer as …?" with a choice of address |
| Repeating event | Under the date | "Every Tuesday. Your answer covers all dates", or "only this date", then "Conflicts checked for 90 days" |
| Main calendar | Settings, menu on a writable calendar | "Add accepted events here". Also "Don't add events anywhere" |
| Remove an account | Settings, menu on the account | "Remove Personal? Mail stored on this computer is deleted, also drafts and snoozes that exist only here, and emails that weren't sent. Nothing changes on the server." |

## Notes for the build

- List and email are separate views with their own keys, as in aerc.
- Keep the views separate from the window, so they can be tested without a desktop ([testing](testing.md)).
- Draw icons as shapes, so no icon font is needed.
- Ask the provider contract's allowed actions before showing a key's hint, so `a` stays silent where archiving isn't possible.
- The panel stays loaded when hidden. It opens on the list, or on a conversation if a popup asked for one ([new mail](new-mail.md)).

## Tray icon and window

A left click on the tray icon opens the panel with the keyboard in it. This was tried on Hyprland with Waybar. The panel needs Wayland with layer-shell.

### Decisions

- **Tray library:** `fyne.io/systray` v1.12.2 is enough, so there is no need to write the D-Bus part by hand.
- **Outside clicks:** an invisible full-screen layer (the "catcher") with exclusive keyboard focus, on every desktop. No Hyprland-only code. The click that closes the panel does not reach the window behind it, and that is accepted.
- **Panel process:** always running and hidden. The daemon starts it, restarts it if it crashes, and tells it to open over their socket.

### Notes for the build

- Call `systray.SetOnTapped` **before** `systray.Run`. The library reads it once to decide whether a left click activates the icon or opens the menu.
- Do not trust QML `activeFocus` alone: it is true before the panel is on screen. Combine it with `Window.active`.
- `systray.Run` ends the program if it is stopped without a bus, so call only the library's start, again for each new bus. The icon goes away with pigeon.
- The library drops the click position and always reports the status `Active`, so it can't tell the panel where the icon is or ask for attention. A badge would have to be drawn into the icon.
- The catcher needs `ExclusionMode.Ignore` so it also covers the bar. A click on the tray icon while the panel is open then closes it instead of reopening it.

---
Reasons, tests and sources: [#8](https://github.com/franckKyete/pigeon/issues/8), [#6](https://github.com/franckKyete/pigeon/issues/6)
