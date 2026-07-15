#!/usr/bin/env bash
set -euo pipefail

command_name="${1:-}"
backup_dir="${BACKUP_DIR:-./backups}"
mysql_host="${MYSQL_HOST:-127.0.0.1}"
mysql_port="${MYSQL_PORT:-3306}"
mysql_user="${MYSQL_USER:-root}"
mysql_database="${MYSQL_DATABASE:-vblog}"

require_command() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1" >&2
    exit 2
  }
}

require_file() {
  [[ -f "$1" ]] || {
    echo "backup file not found: $1" >&2
    exit 2
  }
}

backup() {
  require_command mysqldump
  require_command gzip
  require_command shasum
  mkdir -p "$backup_dir"
  timestamp="$(date -u '+%Y%m%dT%H%M%SZ')"
  output="$backup_dir/${mysql_database}-${timestamp}.sql.gz"
  # --single-transaction gives a consistent InnoDB snapshot without a long global read lock.
  MYSQL_PWD="${MYSQL_PASSWORD:-}" mysqldump \
    --host "$mysql_host" --port "$mysql_port" --user "$mysql_user" \
    --single-transaction --routines --triggers --set-gtid-purged=OFF \
    "$mysql_database" | gzip -9 >"$output"
  shasum -a 256 "$output" >"$output.sha256"
  gzip -t "$output"
  echo "$output"
}

verify_file() {
  file="${1:-}"
  require_file "$file"
  require_file "$file.sha256"
  require_command shasum
  require_command gzip
  (cd "$(dirname "$file")" && shasum -a 256 -c "$(basename "$file").sha256")
  gzip -t "$file"
}

restore() {
  file="${2:-}"
  target_database="${RESTORE_DATABASE:-}"
  require_file "$file"
  [[ "${ALLOW_RESTORE:-no}" == "yes" ]] || {
    echo "restore requires ALLOW_RESTORE=yes" >&2
    exit 2
  }
  [[ -n "$target_database" && "$target_database" == *_restore_drill ]] || {
    echo "RESTORE_DATABASE must use the *_restore_drill safety suffix" >&2
    exit 2
  }
  verify_file "$file"
  require_command mysql
  require_command gzip
  MYSQL_PWD="${MYSQL_PASSWORD:-}" mysql \
    --host "$mysql_host" --port "$mysql_port" --user "$mysql_user" \
    -e "CREATE DATABASE IF NOT EXISTS \`${target_database}\`"
  gzip -dc "$file" | MYSQL_PWD="${MYSQL_PASSWORD:-}" mysql \
    --host "$mysql_host" --port "$mysql_port" --user "$mysql_user" "$target_database"
  MYSQL_PWD="${MYSQL_PASSWORD:-}" mysql \
    --host "$mysql_host" --port "$mysql_port" --user "$mysql_user" \
    --database "$target_database" \
    --batch --skip-column-names \
    -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()"
}

case "$command_name" in
  backup) backup ;;
  verify) verify_file "${2:-}" ;;
  restore) restore "$@" ;;
  *)
    echo "usage: $0 backup | verify <file.sql.gz> | restore <file.sql.gz>" >&2
    exit 2
    ;;
esac
