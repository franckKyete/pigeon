# Glossary

The words used in pigeon's code, docs and interface.

| Term | Meaning |
|---|---|
| **Provider** | A type of messaging service pigeon can talk to, such as email or Slack. |
| **Account** | One signed-in identity on a provider, such as one mailbox. |
| **Capability** | Something a provider supports, such as archiving, subjects or reactions. The panel only offers what the provider supports. |
| **Conversation** | A group of related messages: an email thread, a Slack thread or a direct chat. |
| **Message** | One item in a conversation. |
| **Draft** | A message being written. It is never sent without an explicit action. |
| **Outbox** | Messages the user chose to send that are not yet confirmed as sent. |
| **Unconfirmed** | An outbox state: the connection dropped when the server may already have accepted the message. Pigeon asks and never resends by itself. |
| **New** | Arrived since the panel was last opened. The badge counts these. |
| **Unread** | Not marked as read on the provider. Different from *new*. |
| **Panel** | The quick Quickshell window opened from the tray icon. |
| **Full client** | The complete mail program opened from the panel, such as aerc. |
