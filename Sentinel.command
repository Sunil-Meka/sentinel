#!/usr/bin/env bash
# Double-click on macOS. An existing console is reused when available.
set -eu
cd "$(dirname "$0")"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
url="http://127.0.0.1:${SENTINEL_PORT:-7474}"
ready() {
  curl --noproxy '*' --max-time 2 -fsS "$url/" 2>/dev/null | grep -q "Sentinel · Incident lab"
}
if ready; then open "$url"; exit 0; fi
(
 for n in {1..240}; do
   if ready; then open "$url"; exit 0; fi
   sleep 1
 done
) &
watcher=$!
trap 'kill "$watcher" 2>/dev/null || true' EXIT
./start
