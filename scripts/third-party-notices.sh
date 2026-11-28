#!/usr/bin/env sh
set -eu

REPO_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
MODE=${1:-write}

case "$MODE" in
  write) TOOL_ARGS="" ;;
  check) TOOL_ARGS="--check" ;;
  *) echo "Uso: $0 [write|check]" >&2; exit 2 ;;
esac

# Installs exactly the lockfile in the isolated development volume. The machine does not need
# Node or Go: the generator uses the same container environments as the rest of the project.
docker compose -f "$REPO_DIR/dev.yml" run --rm --no-deps frontend npm ci

docker run --rm \
  -v "$REPO_DIR:/repo" \
  -v catalina_support_dev_frontend_node_modules:/repo/frontend/node_modules:ro \
  -v catalina_support_dev_backend_go_mod:/go/pkg/mod \
  -w /repo/backend \
  golang:1.27-alpine \
  go run ../scripts/third-party-notices.go $TOOL_ARGS
