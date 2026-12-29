# Contributing

Start from an [issue](https://github.com/marcowork2/wa-bridge/issues). How
stories, branches and releases work is in the
[way of working](docs/way-of-working.md).

You need Go and [golangci-lint](https://golangci-lint.run) v2.

```bash
make        # lint, tests with coverage gate, vulnerabilities, build
make fuzz   # fuzz the text cleaning
```

## Rules for the code

- Text from WhatsApp goes through `internal/safetext` before it is printed or
  used in a file name.
- Only `internal/session` and `internal/content` know the whatsmeow library.
- Tests never contact WhatsApp. The fake client in `internal/session` plays it.
- Never put real names, numbers or messages in tests, issues or commits.
- A released database migration never changes. Add a new one.
- A new dependency needs a reason in the pull request.
- A choice that is hard to undo gets a
  [decision record](docs/architecture/decisions).
