# One local socket that your own tools can use too

The panel and the `pigeon` command need a way to talk to the daemon. We use one Unix socket with one line of JSON per message, and make it a stable format that the user's own programs can use for everything, including reading and sending mail. The user has to switch this on in `config.toml`. Without it, other programs only get what the `pigeon` command offers.

## Considered Options

- **Private format:** easier to change at any time, but the user's own tools and panels would be shut out.
- **Reading for tools, but no actions:** any program running as the user could still read mail by asking, and automation would stay impossible.

## Consequences

- From M5 on, the format may only grow. A breaking change needs a new version number, and old tools then stop with a clear message.
- The switch prevents accidents, not attacks: a program running as the user can change the file or imitate the panel. Passwords are never given out.
- Safety questions, such as the one for suspicious links, are asked by the daemon, because it can't rely on the panel being the one that asks.
- A tool's emails go through the same outbox and undo time, and a popup says that something is being sent.
