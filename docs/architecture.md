# Architecture

One program, one folder with data, no background service.

```mermaid
flowchart TD
  main[cmd/wa] --> cli[internal/cli]
  cli --> session[internal/session]
  cli --> archive[internal/archive]
  cli --> safetext[internal/safetext]
  cli --> mcpserver[internal/mcpserver]
  mcpserver --> archive
  session --> content[internal/content]
  session --> archive
  session --> whatsmeow[[whatsmeow]]
  content --> whatsmeow
  archive --> sqlitefile[internal/sqlitefile]
  session --> sqlitefile
```

| Package | Responsibility |
| --- | --- |
| `cli` | Commands, options, output, exit codes |
| `session` | The link with the phone: connect, receive, send |
| `content` | From a WhatsApp message to plain text |
| `archive` | Messages in SQLite, and finding a chat |
| `mcpserver` | Offers the archive to an AI assistant |
| `demo` | Invented chats |
| `safetext` | Makes text from other people safe to print |
| `sqlitefile` | Opens databases that only the owner can read |

## Receiving a message

```mermaid
sequenceDiagram
  participant W as WhatsApp
  participant S as session
  participant C as content
  participant A as archive
  W->>S: event
  alt new message
    S->>C: Text(message)
    C-->>S: "[photo] the new sail"
    S->>A: Save
  else edited or taken back
    S->>A: Edit or Delete, only for the same sender
  end
```

WhatsApp delivers a message once. The handler therefore ignores Ctrl-C while it
stores one, and reports a failure instead of hiding it.

## Reading works offline

`chats` and `read` open only `messages.db`. They never touch the keys of the
link. For that reason `sync` copies names from the address book to the archive.

## Exit codes

| Code | Meaning |
| ---: | --- |
| 0 | It worked, or you stopped it |
| 1 | It failed; the reason is on standard error |
| 2 | The command line is wrong |
