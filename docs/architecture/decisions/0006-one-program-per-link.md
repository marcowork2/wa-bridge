# 6. One program per link

Status: accepted, December 2026

## Context

Two programs on one link push each other off the server, and each stores only
the messages that it happened to receive. The user notices that much later.

## Decision

A program takes a lock before it opens the link, and stops at once if that
fails. The lock is an exclusive SQLite transaction on `wa.lock`.

## Rejected

- **A file with the process number**: it stays behind after a crash, and the
  number can belong to another program by then.
- **The lock calls of each operating system**: two implementations to maintain,
  while SQLite already contains them.
- **Waiting for the other program**: `wa sync -follow` never ends.

## Consequences

- To send while `wa sync -follow` runs, stop it first.
- An assistant with `-allow-send` holds the link as long as it runs.
- The commands that only read stored messages take no lock.
