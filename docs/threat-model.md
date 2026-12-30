# Threat model

## What is worth protecting

1. The keys in `wa.db`. They give full access to the account.
2. The messages, which also belong to the people you talk to.
3. Your reputation: a message sent in your name.

## Threats and measures

| Threat | Measure |
| --- | --- |
| Another user of the machine reads the files | The folder has mode 0700, the files 0600. On Windows the rights of your profile folder apply |
| A message contains terminal control codes | `safetext` removes them before printing |
| A message imitates another message, such as a false line "me: …" | Following lines are indented |
| Somebody edits or deletes a message of another person | The archive compares the sender first |
| The name of a chat, message or file points to another folder | Only letters, digits, spaces, `-` and `_` remain. An existing file is never replaced |
| You send to the wrong person | A recipient is never a name, see [decision 3](architecture/decisions/0003-never-guess-a-recipient.md) |
| A message tells an AI assistant what to do | By default the tools only read. Sending works only to recipients that you named at the start, see [decision 5](architecture/decisions/0005-an-allowlist-for-assistants.md) |
| Somebody asks you for a link code, or to type one | Whoever made the code gets the account. Only type a code that your own `wa` shows |
| A dependency or an action is replaced | Checksums in `go.sum`, actions pinned by commit, govulncheck |
| A secret ends up in the repository | `.gitignore` for databases, gitleaks over the whole history |

## Not protected

- **Malware or an administrator on your machine.** They can read everything you
  can read.
- **A stolen disk without encryption.** The databases are not encrypted.
- **What an AI assistant reads.** It goes to the company behind the assistant.
- **Your account status.** WhatsApp can block unofficial clients.
- **Messages deleted by an administrator of a group.** They stay in the archive,
  because the sender is somebody else.
