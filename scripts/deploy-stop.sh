#!/usr/bin/env bash
# Stops the local hemophilia deployment.
#   scripts/deploy-stop.sh          stop the Go server (MySQL keeps running)
#   scripts/deploy-stop.sh --all    also shut the private MySQL instance down
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME="$ROOT/.runtime"
DB_DIR="${HEMOPHILIA_DB_DIR:-$HOME/.local/share/hemophilia-go/mysql}"

pkill -f "$RUNTIME/bin/hemophilia-server" 2>/dev/null || true
echo "server stopped"

if [ "${1:-}" = "--all" ]; then
  if command -v mysqladmin >/dev/null 2>&1; then
    mysqladmin --no-defaults --socket="$DB_DIR/mysql.sock" -uroot shutdown 2>/dev/null || true
  fi
  echo "database stopped"
fi
