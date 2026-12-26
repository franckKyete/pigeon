# Reading

## Showing emails

**An email is shown as simple formatted text in pigeon's own style, and nothing in it is loaded from the internet until you click.** Pigeon turns the HTML into small blocks itself. The panel never receives HTML.

### Decided by the maintainer

| Topic | Decision |
|---|---|
| Formatting | Headings, bold, italics, lists, simple tables and links, plus the sender's text colours |
| Colours too dark for the panel | Made lighter until readable, in the same hue |
| Links | Open at once. Only suspicious ones ask first |
| Codes in links that track you | Links are left exactly as the sender wrote them |
| Pictures from the internet | "Show pictures" loads them in the panel, for this email only |
| Pictures inside the email | Up to 1 MB each appear by themselves, larger ones on a click. **This is an exception to [mail](mail.md)**, where attachments are fetched only on a click |
| Quoted text | Folded when it is at the end. Quotes between the lines and signatures stay visible |
| Unsubscribe | All three ways: a direct request first, then an email, then the web page |

### Which text is used

1. The HTML part, because the plain-text part of a newsletter is often useless.
2. The plain-text part, if there is no HTML, or if the HTML gives no text or can't be read.
3. Otherwise: "This email can't be shown as text", with "Show pictures" if there are any, and "Open in the full client" ([full client](full-client.md)).

An email with a complex layout and pictures from the internet may stay unreadable in aerc too. aerc's default HTML filter cuts off the network, so it doesn't load them either.

### What is kept

| In the email | In the panel |
|---|---|
| Heading, bold, italics, list, dividing line | Kept, in pigeon's font and three heading sizes |
| Table with data | Kept. If it is too wide, one group of lines per row |
| Table used for layout | Read as normal text, in order |
| Text colour | Kept, by the rules below |
| Background, underline, font, size, forms, scripts | Dropped |
| Hidden text | Dropped |
| Very long email | The first 200 kB of text, then "Show more". HTML above 5 MB counts as unreadable |

### Colours

The rules run in this order:

1. **Greys, black and white** become pigeon's normal text colour.
2. **Too dark:** below 4.5:1 against the card (`#171717`), a colour is made lighter, in the same hue, until it reaches 5:1.
3. **Too close to pigeon's amber:** a colour whose hue is within 35 degrees of `#e9b44c` becomes the normal text colour. That covers gold, `#ff9900` and yellow. A redder orange such as `#ff6600` stays.

Colours on links are ignored. The panel receives a colour only as a checked number.

Hue, lightness and "grey" (chroma below 0.04) are measured in [Oklab](https://bottosson.github.io/posts/oklab/). The older HSL measure would not fit rule 3: in it, `#ff6600` is only 16 degrees from `#e9b44c`, in Oklab it is 37.

**Pigeon's own signs never depend on colour alone:**

- A warning is a separate row with a filled background, a drawn icon and pigeon's own words. Link text is the only underlined text.
- A sender's text can have none of these. A typed "⚠" stays an ordinary character in the text.
- A picture could imitate a warning, so every picture gets a thin frame, and pigeon's rows are always outside it.

### Links

- **The real address** shows when you point at a link or select it. `Tab` and `Shift+Tab` select the next and the previous link. `Ctrl+l` opens a link and `Ctrl+y` copies it, as in aerc: the one pointed at or selected last, which is the one whose address shows. Folding its message drops it. An address of more than one line has its site above it, as a long one can hide who is asked.
- **Suspicious** links have an amber row below the paragraph, such as "Goes to login-check.example, not harbourbooks.example". Opening one asks first and shows the full address.

A link is suspicious if:

- its text looks like a web address, but on another site than the real one
- the address contains a user name, as in `mybank.example@evil.example`
- the site is a bare number instead of a name
- the site's name mixes alphabets. It is then shown in its technical form (`xn--…`)

**Newsletters will trigger this too**, when they write "www.shop.example" but send you through a counting page first. Pigeon can't tell the two cases apart. It never follows a link to find out.

- **Only `http`, `https` and `mailto` can be opened.** Anything else is shown as text. `mailto` opens the writing view ([writing](writing.md)).
- Opening a web link closes the panel, which would otherwise cover the browser.

### Pictures

| | Inside the email | From the internet |
|---|---|---|
| **Shown** | By themselves up to 1 MB each and 10 MB per email, the rest on a click | Only after "Show pictures" |
| **What the sender learns** | Nothing | That you opened the email, when, and your network address |
| **Not available** | A frame with the picture's description | The same |

**"Show pictures"** says what the sender learns before you click. Nothing is remembered: reopening the email asks again.

- **The daemon loads them, never the panel**, over HTTPS only. An `http` address is tried as `https`.
- **No cookies, no `Referer`,** and a general program name that says nothing about you.
- **Private and local addresses are refused** when connecting, so redirects and names that lead there are covered. At most 3 redirects.
- **Limits:** 5 MB each, 20 MB and 50 pictures per email, 25 million pixels each, 10 seconds each.
- **Tracking pixels** (3 px or smaller, or hidden) are never loaded. A visible picture can identify you too.

All pictures are decoded and saved anew by the daemon, so the panel never opens a sender's file. PNG, JPEG, WebP and the first frame of a GIF work. SVG never does. Like attachments ([mail](mail.md)), they live in private, memory-backed storage, and are deleted when the conversation closes.

### Quoted text

- **At the end** means that nothing of the sender's own follows, except a signature. It folds into "Show quoted text, 14 lines", together with its "On … wrote:" line.
- **Not folded:** quotes with an answer below them, forwarded emails, and an email that is nothing but a quote.
- Quotes are recognised by their HTML marks, by the header block Outlook writes, or by `>`. One that isn't recognised stays visible.

**What this means for *seen*:** only the sender's own text counts. Folded text never keeps a message unread, and unfolding it changes nothing.

### Hidden and misleading text

- **Hidden:** text the email marks as invisible or gives no size is dropped, and so is text with less than 1.2:1 contrast against its own background. If a background picture is involved, the text stays, because it may be a real headline.
- **Invisible characters** and those that reverse the reading direction are removed. The marks that Arabic, Hebrew and joined emoji need are kept.
- The same cleaning applies to subjects, names and file names, so "invoice" can't hide an `.exe`.

### Unsubscribe

The button appears if the email offers a way to unsubscribe, and never in Spam, where it would confirm your address.

1. Pigeon checks the email's signature.
2. It shows one way and who will be contacted, and waits for your yes.
3. If that way fails, it offers the next one. It never switches by itself.

| Way | When | What happens |
|---|---|---|
| **Direct request** | The signature proves it is genuine | One web request, without cookies ([RFC 8058](https://www.rfc-editor.org/rfc/rfc8058.txt)) |
| **Email** | An address is given | An email from the address the newsletter went to, through the outbox ([sending](sending.md)). Only its recipient, subject and text are taken from the newsletter |
| **Web page** | Only a page is given | Opens in the browser, like a link |

**If the newsletter went to an address you haven't confirmed as yours** ([writing](writing.md)), the question also asks "Is … yours?". Without a yes, the email way isn't offered, because a request from another address may not work.

**Genuine** means a valid DKIM signature that covers both unsubscribe headers, and exactly one of each header. A test showed why the second part matters: with another address added on top, the signature stayed valid.

**The direct request** goes through the outbox ([sending](sending.md)), with 10 seconds of undo and the 1-hour question. It gets 10 seconds to connect and 30 in total.

| Answer | Outbox result ([sending](sending.md)) | Words |
|---|---|---|
| 2xx | Done | "Request accepted". Not "unsubscribed", because pigeon can't know that |
| No connection, 429 or 503 | Later | Waits and tries again |
| Redirect, invalid certificate, private address, any other error | Needs you | "Refused", with "Try again" and the next way |
| Dropped or no answer after connecting, 408, 502 or 504 | Unclear | "This may have worked", with "Try again" |

### Notes for the build

- **Never give a sender's text to a Qt item that isn't `Text.PlainText`,** except through one function that escapes it and adds only bold, italics, a checked colour and a link number. [Qt warns](https://doc.qt.io/qt-6/qml-qtquick-text.html) that `Text` can load images over the network, and guesses the format by default. Markdown is no safer.
- **The panel sends back a link's number,** never an address.
- **Plain-text emails** become blocks in the core, so the panel knows only one form.
- **One function writes text from blocks:** without addresses for previews, search and quoting, and with them for forwarding ([writing](writing.md)), as in "See them all <https://…>".
- **Converter:** our own, on `golang.org/x/net/html` (BSD-3), in `internal/provider/mail/convert`. Keep the library up to date: a denial-of-service problem in it was fixed in 0.55.0. It gives an error above 512 nested elements.
- **The parser never sees what was written.** The HTML is first written again, token by token, with only the attributes pigeon reads and with the formatting elements (`b`, `font`, `a` …), `svg`, `math`, `select` and `template` renamed. The parser opens unclosed formatting elements again in every paragraph that follows, so 300 kB of HTML made it use 4.6 GB (sandbox). Renamed, a misnested end tag no longer moves formatting around; only where a link ends is kept.
- **Limits**, above which the HTML counts as unreadable: 5 MB, 100,000 elements, 400,000 tags and texts, 512 kB of style sheets, 5,000 selectors and 5 million tries to match them. Plain text is cut off at 5 MB, and says so.
- **Style rules:** simple `<style>` rules are read by pigeon's own few lines: tags, classes, IDs, descendants and children. Rules inside `@media` and other at-rules are skipped, and so is a selector with anything else in it, such as `:hover`. Many emails hide text that way.
- **Other libraries:** `emersion/go-msgauth` (MIT) for signatures, `golang.org/x/image` (BSD-3) for WebP. Site names are compared with `x/net/publicsuffix`.
- **Go adds a `Referer` on redirects by itself.** Remove it in `CheckRedirect`.
- **Check the address in the dialer,** after the name is resolved. Read a picture's size before decoding it: a 34 kB test file claimed 144 million pixels.
- **The signature check** needs the original email and a DNS lookup, so do it only when the button is pressed.
- **Stored text** carries the converter's version. After a change, a text is fetched again when it is opened ([running](running.md)).
- **Opening the browser** goes through the one way of starting programs ([running](running.md)), which runs `xdg-open`. From M5 on, when pigeon is a service, it gets a fixed description such as "pigeon: open link", so the address stays out of the system log. Pass it as one argument, never through a shell.
- **Pictures** are asked for with `message.show_pictures` ([socket](socket.md)). Each is saved as a JPEG or PNG of at most 1600 x 4000 points, turned as its Exif data says. A JPEG with more than 100 scans is refused, as each scan of a large one takes seconds. They stay while a conversation with their message is watched.
- **"Private and local"** is everything that isn't an ordinary address on the internet, and also every network that this computer is on, because with IPv6 the computers at home have public addresses; around each of its own global IPv6 addresses, at least the /64 counts. A proxy from the environment isn't used, as the address couldn't be checked through it.

## Long conversations

- **At most 20 messages unfold by themselves,** from the first unread one on. `n` or a click opens the others. A thread of thousands of unread messages would otherwise keep the panel busy for seconds.
- **The panel gets one line of under 1 MB** for a conversation ([socket](socket.md)). If its messages don't all fit, the oldest are left out, and the panel says "Older messages aren't shown".

## Read state

Marking starts at M3. Before that pigeon only shows what the server says.

**A message is marked read as soon as its text is on screen in a conversation you opened.** Messages you haven't scrolled to stay unread, so a conversation can still be unread after you open it.

### Decisions

- **When:** at once, with no delay. Moving the selection through the list never counts.
- **Which messages:** only those you see.
- **Mark unread:** in an open conversation, the messages that were unread before you saw them become unread again. If there were none, only the newest message you received.
- **Archive and delete:** read state doesn't change. Something you never read stays unread in Archive or Trash.

### What counts as seen

| Case | Seen? |
|---|---|
| At least 3 lines of its text are visible, or all of it if shorter | Yes. The same rule covers a message taller than the panel |
| Collapsed, with only sender or preview visible | No, until you expand it |
| Text still loading, or not available offline | No, until the text appears |
| No text, such as only an attachment | Yes, once its header is visible |
| The panel jumps past it, for example to the newest message | No |
| A reply arrives in the open conversation | Only once it is on screen |
| The panel is hidden | No |

### What each action does

| Action | Read state |
|---|---|
| **Mark read** | The whole conversation, including older messages not loaded yet. Offline: the messages pigeon knows |
| **Mark unread** from the list | The newest message you received |
| **Reply** from the list | Only the message you answer, once you send |
| **Open** on a popup ([new mail](new-mail.md)) | Like any other opening if it shows the conversation. If it shows the list, nothing changes. Showing or dismissing a popup changes nothing |
| **Archive, delete, move, snooze** | Unchanged |
| **Open in the full client** ([full client](full-client.md)) | Depends on the result, see below |

- After "mark unread" the conversation closes, so it isn't marked read again straight away.
- A conversation is unread while at least one message you received is unread. Your own messages and drafts don't count. Copies in Trash and Spam are left alone.

The hand-off to the full client reports one of four results ([full client](full-client.md)):

| Result | Read state |
|---|---|
| Real email | Pigeon changes nothing. aerc marks it read by its own setting, and pigeon picks that up |
| Copy | Pigeon marks the email that was handed over, because the client can't mark the original |
| Unknown: a custom command started | Pigeon changes nothing |
| Not opened | Pigeon changes nothing |

### *Unread* and *new* stay separate

- **Unread** is the provider's mark on a message.
- **New** means arrived in the inbox, or returned from a snooze, while the panel was closed, and not dealt with since. It ends when the panel opens, or when the message is read or leaves the inbox elsewhere. The badge counts these ([new mail](new-mail.md)).

Marking a message unread never makes it new again. Reading it on another device ends *new*; [new mail](new-mail.md) has the exact rules, including for returned snoozes. Opening the panel ends *new* but marks nothing read by itself: only messages you see in an opened conversation are marked.

### Offline and other devices

A change shows at once and is kept until the server confirms it.

| Situation | Result |
|---|---|
| Changed here while offline | Sent after reconnecting, once pigeon has caught up |
| Changed on another device, nothing waiting here | The server's state is shown |
| Changed on both sides | They normally agree, because there are only two states. If a message was changed and changed back elsewhere, pigeon's waiting change wins |
| Older server data arrives while a change is waiting | The waiting change stays on screen |
| A reply arrived meanwhile | Stays unread. A change names messages, never a whole conversation |
| The message is gone | The change is dropped |
| The server refuses the change | The server's state is shown again, with a short note |

### Notes for the build

- **Fetching must never mark mail read.** In IMAP, fetching `BODY[...]` or `BINARY[...]` does; the `.PEEK` forms don't ([RFC 9051](https://www.rfc-editor.org/rfc/rfc9051.txt)). In `go-imap` v2, `Peek` is off unless set. Use one shared fetch helper, also in pigeon's own Gmail client ([mail](mail.md)), and test that no fetch changes a flag.
- The panel reports the IDs of messages seen. The daemon stores them at once, skips those already read, and may group what it sends.
- The daemon remembers which messages were unread, for "mark unread", until you leave the conversation. This includes messages that loaded or arrived while it was open.
- Keep waiting changes with the data that exists only in pigeon, not in the cache ([mail](mail.md)), and refer to messages by `Message-ID`, as [new mail](new-mail.md) does.
- Send a waiting read change before moving the same message, because a move can give it a new number.
- An email with copies in several folders is one message ([mail](mail.md)), so the provider marks every copy. If copies disagree, it counts as read.
- The server should keep read state when it moves or copies a message, but the standard says only "should". Check it, including the fallback for servers without MOVE ([mail](mail.md)).

---
Reasons, tests and sources: [#25](https://github.com/franckKyete/pigeon/issues/25), [#14](https://github.com/franckKyete/pigeon/issues/14)
