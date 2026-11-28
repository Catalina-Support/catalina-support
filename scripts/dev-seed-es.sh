#!/usr/bin/env bash
# Development sample data in Spanish; the real seeder is Go.
set -euo pipefail
PROJECT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$PROJECT"
exec docker compose -f dev.yml run --rm seed-es
