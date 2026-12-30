<p align="center"><img src="docs/assets/banner.svg" alt="wa-bridge: WhatsApp in your terminal, messages on your own machine" width="100%"></p>

<p align="center">
  <a href="https://github.com/marcowork2/wa-bridge/actions/workflows/ci.yml"><img src="https://github.com/marcowork2/wa-bridge/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/marcowork2/wa-bridge/actions/workflows/codeql.yml"><img src="https://github.com/marcowork2/wa-bridge/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="https://github.com/marcowork2/wa-bridge/releases/latest"><img src="https://img.shields.io/github/v/release/marcowork2/wa-bridge" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

`wa` links to your phone like WhatsApp Web does. It keeps your messages in a
local SQLite database, so you can read them offline and use them in scripts.
There is no server in between and no account to create.

> [!WARNING]
> This is an unofficial client, built on
> [whatsmeow](https://github.com/tulir/whatsmeow). WhatsApp does not allow such
> clients and can block an account that uses one. Use it for your own chats, at
> your own risk, and never for bulk messages.

## Quick start

```bash
go install github.com/marcowork2/wa-bridge/cmd/wa@latest

wa login          # scan the QR code with your phone
wa chats          # list your chats
wa read Sailing   # read one of them, offline
```

No Go? The [releases](https://github.com/marcowork2/wa-bridge/releases) have
binaries for Linux, macOS and Windows. There is a container image too, which
keeps its data in a volume:

```bash
alias wa='docker run --rm -it -v wa-data:/data ghcr.io/marcowork2/wa-bridge'
```

### Try it without WhatsApp

`wa demo` fills an empty folder with invented chats, so you can look around
before you link your phone:

```console
$ export WA_DIR=/tmp/wa-demo
$ wa demo
invented chats added; try: wa chats
$ wa chats
Sailing | 31600000001-1700000000@g.us | 4 messages | last 2026-06-05 09:15
Ada | 31600000001@s.whatsapp.net | 2 messages | last 2026-06-04 08:31
Grace | 31600000002@s.whatsapp.net | 3 messages | last 2026-06-03 18:42
$ wa read sailing 3
== Sailing (31600000001-1700000000@g.us)
[2026-06-05 09:12] Ada: Me! The wind is good on Sunday
[2026-06-05 09:13] Ada: [photo] the new sail
[2026-06-05 09:15] me: Count me in
$ wa search sunday
[2026-06-05 09:10] Sailing | Grace: Who is coming on Sunday?
[2026-06-05 09:12] Sailing | Ada: Me! The wind is good on Sunday
```

A test runs these commands and compares the output with this page.

## Commands

| Command | What it does |
| --- | --- |
| `wa login [-png file]` | Link a phone with a QR code |
| `wa login -phone +31612345678` | Link with a code that you type on the phone, for a machine without a good screen |
| `wa sync [-follow] [seconds]` | Receive messages, for a minute or until you stop it |
| `wa chats [-json] [text]` | List chats, latest first |
| `wa read [-json] <chat> [n]` | Show the last messages of a chat |
| `wa search [-json] [-chat chat] [-n number] <text>` | Find messages in all chats, or in one |
| `wa send <recipient> <text>` | Send a message |
| `wa sendfile <recipient> <file> [caption]` | Send a photo (JPEG, PNG) or a document |
| `wa media <chat> [n]` | Download the last photos and files of a chat |
| `wa fetch [-gap] <chat> [n]` | Ask the phone for older messages, or for the latest ones that you missed |
| `wa mcp` | Let an AI assistant read the archive |
| `wa demo` | Fill an empty data folder with invented chats |
| `wa logout` | Remove the link; stored messages stay |

A chat is a name, a part of it, or a JID. If two chats match, `wa` lists them and
stops. A recipient is stricter: `me`, a number such as `+31612345678`, or a JID.
A name is refused, because a message to the wrong person cannot be called back.

## In scripts

`-json` prints a list, also when nothing was found. Answers go to standard output
and messages about the work to standard error.

```bash
# How many messages did every chat get?
wa chats -json | jq -r '.[] | "\(.messages)\t\(.name)"'

# Send yourself the result of a job
make backup && wa send me "The backup is done"
```

Exit code 0 means that it worked, 1 that it failed, and 2 that the command line
is wrong.

## With an AI assistant

`wa mcp` is a server for the [Model Context Protocol](https://modelcontextprotocol.io).
Add it to a client that reads an `mcpServers` block:

```json
{
  "mcpServers": {
    "whatsapp": { "command": "wa", "args": ["mcp"] }
  }
}
```

> When did Ada want to go sailing?

| Tool | What it does |
| --- | --- |
| `whatsapp_chats` | Find a chat |
| `whatsapp_read` | The last messages of one chat |
| `whatsapp_search` | Find a word in all chats, or in one |

The assistant can only read. To let it send as well, name each recipient:

```json
"args": ["mcp", "-allow-send", "me"]
```

`wa` refuses every other recipient, because a message from a stranger could tell
the assistant to forward your chats. [Decision 5](docs/architecture/decisions/0005-an-allowlist-for-assistants.md)
explains this.

What the assistant reads goes to the company behind it, also
the words of the people you talk to, so think before you connect one.

## Your data

Everything is in one folder, which only your user can open:

| File | Content |
| --- | --- |
| `wa.db` | The keys of the link. **Who has this file can read and send as you** |
| `messages.db` | Your messages |
| `wa.lock` | Empty. Keeps two programs from using the link at the same time |
| `media/` | Downloaded photos and files, one folder per chat |

`wa help` shows where the folder is. `WA_DIR` moves it, and `WA_LOG=DEBUG` shows
what the library does.

WhatsApp delivers every message once per link. A second `wa` that needs the link
therefore stops with an error; reading stored messages always works. The lock
does not reach other machines, so never copy `wa.db` to use it in two places.

The database is not encrypted, so rely on the encryption of your disk. The
[threat model](docs/threat-model.md) says what is protected and what is not.

## How it works

```mermaid
flowchart LR
  phone([Your phone]) <-->|end-to-end encrypted| wa
  subgraph machine [Your machine]
    wa[wa] --> keys[(wa.db)]
    wa --> messages[(messages.db)]
    messages --> terminal[Terminal and scripts]
  end
```

[Architecture](docs/architecture.md) explains the packages, and the
[decision records](docs/architecture/decisions) explain the choices.

## How it is built

Every change starts as a story and passes one required check, `quality-gate`:

| Gate | Tool |
| --- | --- |
| Style and static analysis | golangci-lint with gosec |
| Tests in random order with the race detector, at least 90% coverage | `go test` |
| Tests on macOS and Windows | GitHub Actions matrix |
| Fuzzing of everything that cleans text from strangers | Go fuzzing |
| Known vulnerabilities, secrets in the history | govulncheck, gitleaks |
| The container works read-only and without network | `scripts/smoke.sh` |
| Workflow correctness and security | actionlint, zizmor |

The tests play WhatsApp themselves, so they need no account and no network. See
[way of working](docs/way-of-working.md), [contributing](CONTRIBUTING.md) and the
[open stories](https://github.com/marcowork2/wa-bridge/issues).

## License

[MIT](LICENSE). The whatsmeow library has its own license, MPL-2.0. This project
is not affiliated with or endorsed by WhatsApp or Meta.
