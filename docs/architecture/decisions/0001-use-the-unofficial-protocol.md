# 1. Use the linked-device protocol

Status: accepted, December 2026

## Context

The official WhatsApp Business API is for companies. It needs a separate number
and cannot read the chats of a normal account. Steering WhatsApp Web with a
browser is slow and breaks when the page changes.

## Decision

Use whatsmeow, which speaks the same protocol as WhatsApp Web.

## Consequences

- End-to-end encryption stays intact. No third party sees a message.
- WhatsApp does not allow it. The README says so before the first command.
- The protocol changes, so the library must be updated often. Dependabot does
  that every week, behind the same gates.
