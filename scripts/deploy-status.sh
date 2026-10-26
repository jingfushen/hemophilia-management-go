#!/usr/bin/env bash
# Prints the local deployment URL, health status and demo account file path.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE_DIR="${HEMOPHILIA_STATE_DIR:-$HOME/.local/share/hemophilia-go}"
DEMO_ENV="$STATE_DIR/secrets/demo.env"
ADDR="${HEMOPHILIA_HTTP_ADDR:-127.0.0.1:18082}"
BASE="http://$ADDR"

echo "entry:    $BASE/"
echo "flutter:  $BASE/flutter_web/"
echo -n "health:   "
if curl -fsS --max-time 3 "$BASE/healthz"; then
  echo
else
  echo "unreachable"
fi

if [ -f "$DEMO_ENV" ]; then
  echo
  echo "demo accounts ($DEMO_ENV):"
  grep '^DEMO_' "$DEMO_ENV"
fi
