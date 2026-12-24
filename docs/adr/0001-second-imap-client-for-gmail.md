# A second IMAP client for Gmail's own features

On Gmail accounts, pigeon groups conversations by Gmail's thread IDs and accepts Gmail's search syntax. `go-imap` v2, which handles all other mail work, has declined Gmail's extensions and offers no public way to add them. So the Gmail provider also contains a small IMAP client of our own, which handles those two features on a second, always-open connection. An account uses the Gmail provider only when the server announces Gmail's extensions, and nothing outside that provider knows the second client exists.

## Considered Options

- **Fork `go-imap` v2:** a small patch and a single connection, but a fork of a beta library that has to keep up with upstream.
- **Use `go-imap` v1:** can be extended without a fork, as aerc does, but has had no release since 2022, has open crash reports and lacks built-in change tracking.
- **Standard IMAP only:** one code path for every server, but conversations could differ from Gmail's website, and Gmail's search syntax would not work.

## Consequences

- Each Gmail account needs an extra signed-in connection, which must recover from sleep and network drops like the first.
- New mail is shown at once, grouped by its headers, and moves if Gmail's thread ID says otherwise.
- The second client starts with these two features and may take on more Gmail work later. Until then, Gmail labels are treated as folders through `go-imap` v2.
