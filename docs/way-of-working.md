# Way of working

One maintainer, small steps, and the same rules for every change.

## From idea to release

```mermaid
flowchart LR
  idea[Issue] --> ready{Ready?}
  ready -->|yes| branch[Branch and small commits]
  branch --> pr[Pull request]
  pr --> gate{quality-gate}
  gate -->|red| branch
  gate -->|green| main[main]
  main --> tag[Tag and release]
```

1. **Backlog.** Every change is an issue. A story says who needs it and why.
2. **One at a time.** A story is finished, released included, before the next
   one starts.
3. **Small commits.** Each commit does one thing and explains why.
4. **Pull request.** It lists the evidence for each acceptance criterion, and it
   says what was not tested.
5. **Release.** Every feature gets its own version.

## Ready to start

- The reason is clear, and so is what is out of scope.
- Each acceptance criterion can be tested.
- Risks for privacy and for existing data are named.

## Done

- Each criterion has evidence, usually the name of a test.
- `quality-gate` is green.
- The documentation matches the new behaviour.
- The version is released, and its download was started once.

## Branches and commits

- Branch: `feat/<issue>-<slug>`, `fix/…`, `docs/…` or `chore/…`.
- Commit: [Conventional Commits](https://www.conventionalcommits.org), with a
  body that gives the reason.
- Pull requests are rebased onto `main`, so the separate commits stay visible.

## Versions

[Semantic versioning](https://semver.org). Before 1.0.0 a feature raises the
middle number, and a fix raises the last one. A change that breaks a command or
the database is marked with `!` and explained in the release notes.

## Labels

| Label | Meaning |
| --- | --- |
| `story` | Something a user needs |
| `quality` | Tests, pipeline or documentation |
| `security` | Affects the threat model |
| `bug` | It does not do what the documentation says |
| `needs-refinement` | Not ready to start |

Milestones group the stories per version.
