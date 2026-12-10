#!/usr/bin/env bash
#
# Catalina-Support database backup.
#
#   ./scripts/backup-db.sh            # the development environment
#   ./scripts/backup-db.sh prod       # production
#
# What it does, in this order:
#
#   1. Checks that the database is up. Without it there is nothing to copy, and failing here is better
#      than leaving an empty file that looks like a backup.
#   2. Dumps the database with `pg_dump -Fc` **inside the container** —PostgreSQL's compressed format,
#      which is restored with `pg_restore`— and leaves it in the backups folder with the date in the name.
#   3. **Checks that the dump can be read** (`pg_restore --list`). A backup that cannot be
#      restored is not a backup, and that is what must be known today and not on the day it is needed.
#   4. Deletes backups older than 14 days (docs/environments.md, decision 3).
#
# **It does not copy `_files`**, and that is on purpose (decision of the maintainer, 2026-09-25): ticket
# attachments and documents uploaded by people are copied by hand when Support asks for it. This script
# handles the database and nothing else, which is what cannot be rebuilt.
#
# What it reports goes out through standard output, so that `cron` can collect it:
#
#   30 3 * * * /srv/catalina-support/source/scripts/backup-db.sh dev >> /srv/catalina-support/backups/copias.log 2>&1
#
set -euo pipefail

# The days backups are kept. The document says so, and it is here in plain sight so
# that changing it means changing a number and re-reading this line.
RETENTION_DAYS=14

# Where they are left: outside the repository, with the other projects' backups on the machine.
BACKUP_DIR="${BACKUP_DIR:-/srv/catalina-support/backups}"

ENVIRONMENT="${1:-dev}"

case "$ENVIRONMENT" in
    dev)
        PROJECT="$(cd "$(dirname "$0")/.." && pwd)"
        COMPOSE="$PROJECT/dev.yml"
        ENV="$PROJECT/config/env/dev.env"
        ;;
    prod)
        # **`prod.yml` and its environment live in the repository**, not with the artifacts: what is
        # in /srv/catalina-support is the built code (frontend, backend, `_logs` and
        # `_files`), and the compose file mounts them from there (docs/environments.md, sections 4.1 and 4.2).
        PROJECT="$(cd "$(dirname "$0")/.." && pwd)"
        COMPOSE="$PROJECT/prod.yml"
        ENV="$PROJECT/config/env/prod.env"
        ;;
    *)
        echo "Unknown environment: $ENVIRONMENT. Use dev or prod." >&2
        exit 2
        ;;
esac

# The environment file is read **without executing it**, because it is a configuration file and not a
# program: `source` is not fed here.
read_value() {
    sed -n "s/^$1=//p" "$ENV" | head -1
}

DB_USER="$(read_value POSTGRES_USER)"
DB_NAME="$(read_value POSTGRES_DB)"
DB_PORT="$(read_value PGPORT)"

if [ -z "$DB_USER" ] || [ -z "$DB_NAME" ] || [ -z "$DB_PORT" ]; then
    echo "Missing POSTGRES_USER, POSTGRES_DB or PGPORT in $ENV: nothing can be copied." >&2
    exit 1
fi

if [ ! -f "$COMPOSE" ]; then
    echo "The compose file for $ENVIRONMENT is missing: $COMPOSE" >&2
    exit 1
fi

timestamp="$(date +%Y%m%d_%H%M%S)"
destination="$BACKUP_DIR/${DB_NAME}_${timestamp}.dump"

mkdir -p "$BACKUP_DIR"

# The container must be up: `docker compose exec` does not start anything.
if ! docker compose -f "$COMPOSE" ps --status running --format '{{.Service}}' | grep -qx database; then
    echo "$(date '+%F %T')  The database for $ENVIRONMENT is not running: nothing is copied." >&2
    exit 1
fi

echo "$(date '+%F %T')  Copying database $DB_NAME from $ENVIRONMENT…"

# The dump goes out through the container's standard output and is written here: thus there is no need to copy
# files from inside to outside, and `-T` removes the terminal so that the output is the dump and nothing else.
if ! docker compose -f "$COMPOSE" exec -T database \
    pg_dump -U "$DB_USER" -d "$DB_NAME" -p "$DB_PORT" -Fc >"$destination"; then
    rm -f "$destination"
    echo "$(date '+%F %T')  Backup failed: no partial file is left behind." >&2
    exit 1
fi

# A zero-byte dump is a failure that is not seen until it is needed.
if [ ! -s "$destination" ]; then
    rm -f "$destination"
    echo "$(date '+%F %T')  Backup is empty: removing it." >&2
    exit 1
fi

# And that it can be read, which is what separates a backup from a file.
if ! docker compose -f "$COMPOSE" exec -T database pg_restore --list <"$destination" >/dev/null; then
    echo "$(date '+%F %T')  The backup cannot be read by pg_restore: it is kept for inspection, but this must be fixed." >&2
    exit 1
fi

echo "$(date '+%F %T')  Backup complete: $destination ($(du -h "$destination" | cut -f1))"

# And the old ones are cleaned up. Only database backups: attachments are not touched by anyone.
deleted="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name "${DB_NAME}_*.dump" -mtime "+$RETENTION_DAYS" -print -delete | wc -l)"
if [ "$deleted" -gt 0 ]; then
    echo "$(date '+%F %T')  Deleted $deleted backups older than $RETENTION_DAYS days."
fi

echo "$(date '+%F %T')  $(find "$BACKUP_DIR" -maxdepth 1 -type f -name "${DB_NAME}_*.dump" | wc -l) backups of $DB_NAME remain."
