# Show emails as blocks, never as HTML

Emails are HTML written by strangers. Qt's text items load remote and local images by themselves when given HTML or Markdown, which would tell senders when an email is opened. So the provider turns every HTML email into a small structure of blocks: headings, text, lists, tables and pictures, with links as numbers and colours as checked values. The panel draws only blocks, and HTML never leaves the provider. The converter is our own, on the Go project's HTML parser.

## Considered Options

- **A web view:** shows emails exactly as designed, but brings a browser engine into a quick panel, with its memory use and attack surface.
- **Cleaned HTML or Markdown for Qt's own text items:** less code, but one mistake in the cleaning loads remote content, and both formats can do that.
- **A ready-made converter to text or Markdown:** less code, but the ones tried showed hidden text and lost what is needed to spot misleading links.

## Consequences

- Complex layouts are lost. Some emails stay unreadable in pigeon and need the full client.
- We maintain the converter. When it improves, stored text has to be fetched again.
- Blocks are part of the provider contract and the socket protocol, so changing them touches both, and the panel.
- Other services can map their own formatting to the same blocks.
