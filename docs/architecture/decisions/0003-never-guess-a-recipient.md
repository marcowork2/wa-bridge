# 3. Never guess a recipient

Status: accepted, December 2026

## Context

Sending to a name is convenient. But names are not unique, contacts choose their
own, and a script does not notice a wrong match.

## Decision

- Sending accepts `me`, an international number or a JID. Never a name.
- Reading accepts a part of a name. If more than one chat matches, it lists them
  and stops.

## Consequences

One extra step: `wa chats Ada` gives the JID. In return a message never goes to
somebody because of how they call themselves.
