# 2. SQLite without a C compiler

Status: accepted, December 2026

## Context

The usual SQLite driver for Go is written in C. Every platform then needs its
own compiler, and a binary for one system cannot be built on another.

## Decision

Use `modernc.org/sqlite`, a translation of SQLite to Go.

## Consequences

- `go install` works everywhere, and one job builds all releases.
- It is slower than the C version. For the messages of one person that does not
  matter.
- The binary is larger.
