#!/usr/bin/env bash
set -euo pipefail
umask 077

APP_DIR="${APP_DIR:-/www/wwwroot/stacknote}"
BACKUP_DIR="${BACKUP_DIR:-/www/backup/stacknote}"
ENV_FILE="$APP_DIR/config.env"
STAMP="$(date +%Y%m%d-%H%M%S)"

read_setting() {
  local key="$1"
  local value
  value="$(grep -E "^${key}=" "$ENV_FILE" | tail -n 1 || true)"
  value="${value#*=}"
  value="${value%$'\r'}"
  value="${value%\"}"
  value="${value#\"}"
  printf '%s' "$value"
}

DB_NAME="${DB_NAME:-$(read_setting DB_NAME)}"
DB_NAME="${DB_NAME:-stacknote}"
DB_USER="${DB_USER:-$(read_setting DB_USER)}"
DB_USER="${DB_USER:-stacknote}"
DB_PASSWORD="${DB_PASSWORD:-$(read_setting DB_PASSWORD)}"
DB_HOST="${DB_HOST:-$(read_setting DB_HOST)}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-$(read_setting DB_PORT)}"
DB_PORT="${DB_PORT:-3306}"
STORAGE_DIR="${STORAGE_DIR:-$(read_setting STORAGE_DIR)}"
STORAGE_DIR="${STORAGE_DIR:-./data}"

if [[ -z "$DB_PASSWORD" ]]; then
  echo "DB_PASSWORD is required (environment variable or $ENV_FILE)" >&2
  exit 1
fi
if [[ "$STORAGE_DIR" != /* ]]; then
  STORAGE_DIR="$APP_DIR/${STORAGE_DIR#./}"
fi
if [[ ! -d "$STORAGE_DIR" ]]; then
  echo "storage directory does not exist: $STORAGE_DIR" >&2
  exit 1
fi

mkdir -p "$BACKUP_DIR"

MYSQL_PWD="$DB_PASSWORD" mysqldump --single-transaction --quick \
  -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" "$DB_NAME" \
  | gzip > "$BACKUP_DIR/db-$STAMP.sql.gz"

tar -C "$(dirname "$STORAGE_DIR")" -czf "$BACKUP_DIR/storage-$STAMP.tar.gz" "$(basename "$STORAGE_DIR")"

find "$BACKUP_DIR" -type f -mtime +14 -delete

echo "Backup completed: $BACKUP_DIR/backup files for $STAMP"
