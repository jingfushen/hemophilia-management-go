#!/usr/bin/env bash
# Starts the local hemophilia deployment:
#   - a private MySQL 8 instance (data under ~/.local/share/hemophilia-go)
#   - the Go API/static server on 127.0.0.1:18082
#
# The project launcher runs this script through WSL, so the Go server stays in
# the foreground and the launcher can track/stop it. State that must not be
# committed lives in .runtime/ (gitignored) and in the MySQL data directory.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME="$ROOT/.runtime"
BIN="$RUNTIME/bin"
LOGS="$RUNTIME/logs"
DB_DIR="${HEMOPHILIA_DB_DIR:-$HOME/.local/share/hemophilia-go/mysql}"
DB_PORT="${HEMOPHILIA_DB_PORT:-3307}"
DB_NAME="hemophilia_db"
DB_USER="hemophilia"
MYSQLD="${MYSQLD:-/usr/sbin/mysqld}"
MYSQLADMIN="${MYSQLADMIN:-mysqladmin}"
MYSQL="${MYSQL:-mysql}"
HTTP_ADDR="${HEMOPHILIA_HTTP_ADDR:-127.0.0.1:18082}"

log() { printf '[hemophilia] %s\n' "$*"; }

mkdir -p "$RUNTIME" "$LOGS" "$ROOT/uploads"

if [ ! -x "$BIN/hemophilia-server" ]; then
  log "binary missing, building..."
  "$ROOT/scripts/build-server.sh"
fi

# --- secrets and demo credentials (generated once, never committed) --------
random_hex() { head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'; }

if [ ! -s "$RUNTIME/auth.secret" ]; then
  ( umask 077; random_hex 32 > "$RUNTIME/auth.secret" )
  log "generated AUTH_SECRET in .runtime/auth.secret"
fi
AUTH_SECRET="$(cat "$RUNTIME/auth.secret")"

if [ ! -s "$RUNTIME/db.pass" ]; then
  ( umask 077; random_hex 16 > "$RUNTIME/db.pass" )
  log "generated database password in .runtime/db.pass"
fi
DB_PASS="$(cat "$RUNTIME/db.pass")"

if [ ! -s "$RUNTIME/demo.env" ]; then
  ( umask 077; cat > "$RUNTIME/demo.env" <<EOF
# Generated demo accounts for the local deployment. Gitignored.
DEMO_PATIENT_PHONE=13800000000
DEMO_PATIENT_PASSWORD=$(random_hex 6)
DEMO_DOCTOR_PHONE=13900000001
DEMO_DOCTOR_PASSWORD=$(random_hex 6)
DEMO_ADMIN_USERNAME=admin
DEMO_ADMIN_PASSWORD=$(random_hex 6)
EOF
  )
  log "generated demo accounts in .runtime/demo.env"
fi
# shellcheck disable=SC1091
. "$RUNTIME/demo.env"

# --- private MySQL instance ------------------------------------------------
mkdir -p "$DB_DIR/data" "$DB_DIR/run"
if [ ! -d "$DB_DIR/data/mysql" ]; then
  log "initializing private MySQL data directory at $DB_DIR"
  "$MYSQLD" --no-defaults --initialize-insecure --user="$(id -un)" \
    --datadir="$DB_DIR/data" --log-error="$DB_DIR/init.log"
fi

mysql_ping() { "$MYSQLADMIN" --no-defaults --socket="$DB_DIR/mysql.sock" -uroot ping >/dev/null 2>&1; }

if ! mysql_ping; then
  log "starting MySQL on 127.0.0.1:$DB_PORT"
  MYSQL_CMD=("$MYSQLD" --no-defaults --user="$(id -un)" --datadir="$DB_DIR/data"
    --socket="$DB_DIR/mysql.sock" --port="$DB_PORT" --bind-address=127.0.0.1
    --pid-file="$DB_DIR/run/mysqld.pid" --log-error="$DB_DIR/run/error.log"
    --mysqlx=0 --skip-log-bin)
  if command -v setsid >/dev/null 2>&1; then
    setsid "${MYSQL_CMD[@]}" >/dev/null 2>&1 &
  else
    nohup "${MYSQL_CMD[@]}" >/dev/null 2>&1 &
  fi
  for _ in $(seq 1 120); do
    if mysql_ping; then break; fi
    sleep 0.5
  done
  if ! mysql_ping; then
    log "MySQL failed to start; tail of $DB_DIR/run/error.log:"
    tail -n 20 "$DB_DIR/run/error.log" >&2 || true
    exit 1
  fi
fi

if ! "$MYSQL" --no-defaults --socket="$DB_DIR/mysql.sock" -uroot -e "USE $DB_NAME" >/dev/null 2>&1; then
  log "creating database and application user (first run)"
  "$MYSQL" --no-defaults --socket="$DB_DIR/mysql.sock" -uroot <<SQL
CREATE DATABASE IF NOT EXISTS \`$DB_NAME\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '$DB_USER'@'127.0.0.1' IDENTIFIED BY '$DB_PASS';
CREATE USER IF NOT EXISTS '$DB_USER'@'localhost' IDENTIFIED BY '$DB_PASS';
ALTER USER '$DB_USER'@'127.0.0.1' IDENTIFIED BY '$DB_PASS';
ALTER USER '$DB_USER'@'localhost' IDENTIFIED BY '$DB_PASS';
GRANT ALL PRIVILEGES ON \`$DB_NAME\`.* TO '$DB_USER'@'127.0.0.1';
GRANT ALL PRIVILEGES ON \`$DB_NAME\`.* TO '$DB_USER'@'localhost';
FLUSH PRIVILEGES;
SQL
  log "importing SQL/hemophilia_db.sql"
  "$MYSQL" --no-defaults --socket="$DB_DIR/mysql.sock" -uroot "$DB_NAME" < "$ROOT/SQL/hemophilia_db.sql"
fi

# Keep the password in sync when .runtime/db.pass is regenerated.
"$MYSQL" --no-defaults --socket="$DB_DIR/mysql.sock" -uroot <<SQL >/dev/null
ALTER USER '$DB_USER'@'127.0.0.1' IDENTIFIED BY '$DB_PASS';
ALTER USER '$DB_USER'@'localhost' IDENTIFIED BY '$DB_PASS';
SQL

DB_DSN="$DB_USER:$DB_PASS@tcp(127.0.0.1:$DB_PORT)/$DB_NAME?charset=utf8mb4"
export DB_DSN

log "applying database migrations"
"$BIN/hemophilia-migrate" >>"$LOGS/migrate.log" 2>&1

log "seeding demo accounts (idempotent)"
DEMO_PATIENT_PHONE="$DEMO_PATIENT_PHONE" DEMO_PATIENT_PASSWORD="$DEMO_PATIENT_PASSWORD" \
DEMO_DOCTOR_PHONE="$DEMO_DOCTOR_PHONE" DEMO_DOCTOR_PASSWORD="$DEMO_DOCTOR_PASSWORD" \
DEMO_ADMIN_USERNAME="$DEMO_ADMIN_USERNAME" DEMO_ADMIN_PASSWORD="$DEMO_ADMIN_PASSWORD" \
  "$BIN/hemophilia-seed" >>"$LOGS/seed.log" 2>&1

export HTTP_ADDR
export STATIC_ROOT="$ROOT"
export UPLOAD_ROOT="$ROOT/uploads"
export AUTH_SECRET
export APP_TIME_ZONE="${APP_TIME_ZONE:-Asia/Shanghai}"
export HTTP_READ_TIMEOUT="${HTTP_READ_TIMEOUT:-5m}"

log "starting server on $HTTP_ADDR (accounts: .runtime/demo.env)"
exec "$BIN/hemophilia-server"
