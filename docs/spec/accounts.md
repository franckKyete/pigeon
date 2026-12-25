# Accounts and signing in

**Passwords only in the first version, with room for browser sign-in (OAuth) later.** No Google Cloud project is needed.

| What | How it signs in |
|---|---|
| Gmail mail | App password, for both IMAP and SMTP. Needs 2-Step Verification |
| Other mail servers | Password over IMAP and SMTP |
| Google calendars | The calendar's private iCal link, read-only |
| Calendars on other servers | CalDAV with that account's password |

## Adding an account

- In a short form in the panel, or with the `pigeon` command. Pigeon tests the details before saving anything.
- **Server settings** come from what the mail domain itself publishes. If there is nothing, you type them. No third-party service is asked.
  Pigeon shows what it found and waits for your yes, because these entries can be forged. A script has to name the servers itself.
- **Which server:** `imap.example.org` or `imap.example.org:993`. With `starttls://` in front, encryption starts after connecting. Ports 143 and 587 mean that by themselves.
- **By command:** `pigeon account add` asks for what is missing. Settings can also be given as `setting=value`, but never a password.
- **Missing folders:** pigeon looks for Archive, Trash and Sent, and creates missing ones ([mail](mail.md)). Until M3 it only looks.
- **Main account:** the first one added. A new email comes from it when nothing else decides ([writing](writing.md)).
- **App passwords blocked** (common for organisation accounts): pigeon explains that this account can't be used yet.

## Secrets

- All of them are in the system keyring, including iCal links, because anyone with the link can read the calendar.
- An account can hold several sign-in details of different kinds, so OAuth can be added without redoing the rest.

## When sign-in is refused

One notification, and the panel shows "Sign in again". Pigeon stops trying, so the account doesn't get locked. Cached mail stays readable. This happens on Gmail whenever the Google password changes, because that revokes all app passwords.

Until there is a panel, `pigeon status` names the command that enters a new password. It also continues after changed encryption, because it asks about that again.

## Encryption

- Servers without encryption, or with a certificate that can't be verified, are allowed after a warning, accepted once per account.
- **Never a silent downgrade:** if a server that was encrypted no longer is, or an accepted certificate changes, pigeon stops and asks.
- Never allowed for Gmail. There pigeon doesn't ask, but says why it can't connect and keeps trying, for example until you leave a hotel network that shows its own certificate.

## Not included

- Browser sign-in (OAuth), for mail or calendars. Distribution with Google sign-in would need Google's review ([#2](https://github.com/franckKyete/pigeon/issues/2)), and organisation accounts may stay out of reach until then.

---
Reasons, tests and sources: [#10](https://github.com/franckKyete/pigeon/issues/10)
