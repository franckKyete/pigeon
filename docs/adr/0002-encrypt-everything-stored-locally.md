# Encrypt everything stored locally

Pigeon keeps 90 days of mail text on disk, and many home disks are not encrypted. So everything pigeon stores is encrypted, with the key in the system keyring. This is why it uses `ncruces/go-sqlite3`, which has built-in encryption and needs no C compiler, instead of the more common `modernc.org/sqlite`.

## Considered Options

- **File permissions only, with `modernc.org/sqlite`:** simpler, but anyone with the disk or a backup could read the mail.
- **SQLCipher:** the best-known encrypted SQLite, but needs a C compiler, which complicates building and later distribution.
- **Encrypting only the text columns:** works with any library, but a search index would still hold the words in plain form.

## Consequences

- Without the keyring, pigeon waits and never writes unencrypted data.
- If the key is lost, accounts must be added again, and then mail is downloaded again. Data that exists only in pigeon, such as snoozes, is gone.
- It protects a stolen disk or a copied backup, not against programs already running as the user. It does not detect tampering with the file.
