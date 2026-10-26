#!/usr/bin/env bash
# Prints the local deployment URL, health status and demo account file path.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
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

if [ -f "$ROOT/.runtime/demo.env" ]; then
  echo
  echo "demo accounts (.runtime/demo.env):"
  grep '^DEMO_' "$ROOT/.runtime/demo.env"
fi
