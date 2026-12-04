#!/bin/sh
# Applies the sample data for the requested language and copies the seed attachments.
set -eu
language="en"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --language) language="$2"; shift 2 ;;
    *) shift ;;
  esac
done
case "$language" in
  es) file="/migrations/v1.0_seed_es.sql" ;;
  en) file="/migrations/v1.0_seed_en.sql" ;;
  *) echo "unknown seed language: $language" >&2; exit 2 ;;
esac
[ -f "$file" ] || { echo "seed file not found: $file" >&2; exit 1; }
export PGPASSWORD="${POSTGRES_PASSWORD:-}"
psql -h "${POSTGRES_HOST:-database}" -p "${PGPORT:-5432}" -U "${POSTGRES_USER:-catalina_support}" -d "${POSTGRES_DB:-catalina_support}" -v ON_ERROR_STOP=1 -f "$file"
if [ -d "/config/seed/${language}" ] && [ -d /files ]; then
  psql -At -F '|' -h "${POSTGRES_HOST:-database}" -p "${PGPORT:-5432}" -U "${POSTGRES_USER:-catalina_support}" -d "${POSTGRES_DB:-catalina_support}" \
    -c "SELECT filename, stored_name FROM ticket_attachments" |
  while IFS='|' read -r filename stored_name; do
    [ -n "$filename" ] && [ -n "$stored_name" ] || continue
    source="/config/seed/${language}/${filename}"
    [ -f "$source" ] || continue
    destination="/files/${stored_name}"
    mkdir -p "$(dirname "$destination")"
    cp "$source" "$destination"
  done
fi
