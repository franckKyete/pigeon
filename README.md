# pigeon

A small message daemon for Linux desktops. It sits in the tray, tells you when new messages arrive, and opens a [Quickshell](https://quickshell.org) panel for reading threads, replying and writing. Your full mail client, such as [aerc](https://aerc-mail.org), stays one click away.

Email comes first. Slack and other messaging apps are planned.

**Status: being built.** Nothing here is ready for daily use yet. See [docs/PLAN.md](docs/PLAN.md) for the design and milestones, [docs/spec](docs/spec) for the rules of each area, and [GLOSSARY.md](GLOSSARY.md) for the vocabulary.

## The number in Waybar

The tray icon shows how many messages arrived since you last clicked it. Waybar can show the same number, without a tray:

```jsonc
"custom/pigeon": {
  "exec": "pigeon badge --follow",
  "return-type": "json",
  "format": "✉ {}",
  "hide-empty-text": true,
  "restart-interval": 5
}
```

```css
#custom-pigeon.offline { opacity: 0.5; }
```

## Building and testing

Pigeon needs Go 1.27 and nothing else to build. `make build` puts `pigeond` and `pigeon` in `bin/`.

| Command | Runs | Needs |
|---|---|---|
| `make test` | The quick tests | Nothing else |
| `make test-all` | Everything automatic | `dbus`, `dovecot` 2.4, and `gcc` for the race detector |

`make test-all` starts its own servers and its own D-Bus, and never touches your desktop or your mail. Run it as an ordinary user.

## Licence

Copyright (C) 2026 franckKyete

Pigeon is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License version 3 only, as published by the Free Software Foundation. It comes without any warranty. See [LICENSE](LICENSE) for the details.

Contributions are accepted under the same licence.

The agent skills in `.agents/skills/` (also linked from `.claude/skills/`) were written by other people and are under the MIT licence, not pigeon's. The files in `docs/agents/` are copied from them and under the same MIT licence. See [.agents/skills/LICENSE](.agents/skills/LICENSE).
