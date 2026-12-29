# 4. Store text, and honour deletions

Status: accepted, December 2026

## Context

A WhatsApp message is a large structure with keys. Most of it has no use after
it was read. And when people take back a message, they expect it to be gone.

## Decision

- Store the text and who sent it when. Keep the original structure only for
  media, because its keys are needed to download the file.
- When the sender takes a message back, replace its text and remove its keys.
  Receiving the message again does not restore it.

## Consequences

- Reactions, contacts and places are stored as a short label.
- A new kind of message shows nothing until `content` knows it.
