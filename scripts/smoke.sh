#!/bin/sh
# Uses an image as a user would: with a new volume, a read-only file system and
# no network.
set -eu
image=$1
volume=wa-smoke-$$
trap 'docker volume rm -f "$volume" >/dev/null' EXIT
wa() { docker run -i --rm --read-only --network none --cap-drop ALL -v "$volume:/data" "$image" "$@"; }

expect() {
  case $2 in
    *"$1"*) echo "ok: $1" ;;
    *) echo "missing: $1" >&2; echo "$2" >&2; exit 1 ;;
  esac
}

expect "invented chats added" "$(wa demo)"
expect "Sailing" "$(wa chats)"
expect "Count me in" "$(wa read Sailing)"
expect "run: wa login" "$(wa sync 1 2>&1 || true)"
answer=$( {
  echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
  echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  echo '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whatsapp_search","arguments":{"text":"sunday"}}}'
  sleep 2
} | wa mcp)
expect "The wind is good on Sunday" "$answer"
