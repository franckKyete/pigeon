# One interface for every provider

Pigeon will support several messaging services, and its core must call them all the same way without checking which one it is talking to. So every provider implements one `Account` interface that includes the actions only some services have. Each account declares what it supports, and a shared base answers "not supported" for optional methods it leaves out.

Gmail and standard IMAP mail are separate providers that share a mail library, because Gmail groups and searches mail in its own way.

## Considered Options

- **A small core interface plus optional ones:** more usual in Go and leaves no unsupported methods, but the contract is spread over several types.
- **One email provider with Gmail as a variation inside it:** less code around the shared parts, but Gmail's differences would be hidden inside a general provider.

## Consequences

- The compiler catches a missing required method, but not a missing optional one. A shared test suite checks that what an account declares matches what it does.
- A new optional method needs only a default answer in the shared base. A new required method touches every provider.
- Each provider runs its own connections and catches up by itself. The core only stores what it is given, together with a position it never looks inside.
- Calendars have a separate contract built the same way, because a calendar can be connected without a mail account and is checked for invitations from every account.
