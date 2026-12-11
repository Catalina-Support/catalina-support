#!/usr/bin/env bash
set -euo pipefail

# Builds and publishes Catalina-Support's production artifacts to
# /srv/catalina-support and, unless told otherwise, starts the containers
# that consume them (docs/environments.md, section 4.2).
#
#   ./scripts/prod-build.sh                 # both artifacts + deploy
#   ./scripts/prod-build.sh --no-deploy     # build and publish only
#   ./scripts/prod-build.sh --only backend  # frontend | backend
#
# Before building, it rotates the previous artifact to <name>_prev. Rotation is by COPY
# and not by move: the directory is mounted inside the production containers
# and renaming it would leave them pointing to the old inode.

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${CATALINA_PROD_DIR:-/srv/catalina-support}"
# The frontend is not served by a container: these static files are the ones the host
# web server exposes. The path can come from the process environment or from prod.env.
if [ -z "${FRONTEND_STATIC_PATH:-}" ] && [ -f "$REPO_DIR/config/env/prod.env" ]; then
  FRONTEND_STATIC_PATH="$(sed -n 's/^FRONTEND_STATIC_PATH=//p' "$REPO_DIR/config/env/prod.env" | head -1)"
fi
FRONTEND_STATIC_PATH="${FRONTEND_STATIC_PATH:-$OUT_DIR/frontend}"
# **Deployment runs from the deployment folder**, not from the repository: `prod.yml` has volume paths
# **relative to itself**, so the file (and what it needs: `config/`) must
# be next to the artifacts. The frontend builder writes to FRONTEND_STATIC_PATH;
# backend and database run from this deployment folder.
COMPOSE=(docker compose -f "$OUT_DIR/prod.yml")
BUILD_OVERRIDE="$OUT_DIR/.prod-build.override.yml"
# The build context is the repository; the deployment folder only receives artifacts.
BUILD_COMPOSE=(docker compose -f "$OUT_DIR/prod.yml" -f "$BUILD_OVERRIDE")
AI_COMPOSE=(docker compose --env-file "$OUT_DIR/config/env/prod.env" -f "$OUT_DIR/ai.yml")
DATABASE_VOLUME="catalina_support_prod_database"

ONLY=""
DEPLOY=1
while [ $# -gt 0 ]; do
  case "$1" in
    --no-deploy) DEPLOY=0 ;;
    --only) ONLY="${2:-}"; shift ;;
    -h|--help) sed -n '3,13p' "$0"; exit 0 ;;
    *) echo "Unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

case "$ONLY" in
  ""|frontend|backend) ;;
  *) echo "--only acepta frontend o backend" >&2; exit 2 ;;
esac

# The temporary override is removed even when a build fails.
cleanup_build_override() {
  rm -f "$BUILD_OVERRIDE"
}
trap cleanup_build_override EXIT

# The legacy production layout kept `_files` next to the source checkout while the
# deployment compose now mounts `$OUT_DIR/_files`. Preserve the custom brand when moving
# to the new layout: the database still points to those file names, and losing them would
# silently replace the installation logo with the factory one. The copy is brand-only and
# never overwrites an existing destination; attachments keep their own migration policy.
preserve_legacy_brand() {
  local legacy source target
  source="$(cd "$REPO_DIR" && pwd -P)/_files/brand"
  target="$(cd "$OUT_DIR" && pwd -P)/_files/brand"
  legacy="$source"

  [ "$legacy" = "$target" ] && return 0
  [ -d "$legacy" ] || {
    [ -d "$target" ] || echo "brand: no legacy brand folder found at $legacy" >&2
    return 0
  }
  if [ -d "$target" ] && [ -n "$(find "$target" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
    return 0
  fi

  mkdir -p "$target"
  cp -a "$legacy/." "$target/"
  echo "brand: preserved legacy files from $legacy to $target"
}

# The three directories mounted by the containers, and the database backups folder already
# used by scripts/backup-db.sh prod (docs/environments.md, section 6).
mkdir -p "$FRONTEND_STATIC_PATH" "$OUT_DIR/backend" "$OUT_DIR/_files" "$OUT_DIR/_logs" "$OUT_DIR/backups"

preserve_legacy_brand

# **The compose file and what it needs go to the deployment folder, before building**: the build
# stages write to `./frontend` and `./backend`, which are relative to `prod.yml` itself, so
# the file must already be there for them to point to the artifacts and not the repository.
cp "$REPO_DIR/prod.yml" "$OUT_DIR/prod.yml"
cp "$REPO_DIR/ai.yml" "$OUT_DIR/ai.yml"
rm -rf "$OUT_DIR/config"
cp -a "$REPO_DIR/config" "$OUT_DIR/config"
rm -rf "$OUT_DIR/ai-manager"
cp -a "$REPO_DIR/ai-manager" "$OUT_DIR/ai-manager"
rm -rf "$OUT_DIR/migrations"
cp -a "$REPO_DIR/backend/migrations" "$OUT_DIR/migrations"

# The compose in the deployment folder cannot see the sources: its build contexts would be
# /srv/catalina-support, where only artifacts live. This override points the builders at the
# repository while keeping their output volumes in the deployment folder.
rm -f "$BUILD_OVERRIDE"
cat > "$BUILD_OVERRIDE" <<EOF
services:
  backend:
    build:
      context: "$REPO_DIR"
  builder_frontend:
    build:
      context: "$REPO_DIR"
    volumes:
      - "$FRONTEND_STATIC_PATH:/out"
  builder_backend:
    build:
      context: "$REPO_DIR"
    volumes:
      - "$OUT_DIR/backend:/out"
EOF


# ---------------------------------------------------------------------------------------
# What is being built
#
# **An artifact built from a dirty tree does not correspond to any commit**, and that
# must be known before and not after: it is written to BUILD_INFO.
# ---------------------------------------------------------------------------------------
COMMIT="$(git -C "$REPO_DIR" rev-parse --short HEAD)"
BRANCH="$(git -C "$REPO_DIR" rev-parse --abbrev-ref HEAD)"
if [ -n "$(git -C "$REPO_DIR" status --porcelain)" ]; then
  DIRTY="con cambios locales: el artefacto NO corresponde a un commit limpio"
  echo "WARNING: the working tree has uncommitted changes." >&2
else
  DIRTY="limpio"
fi

artifact_dir() {
  case "$1" in
    frontend) printf '%s' "$FRONTEND_STATIC_PATH" ;;
    backend) printf '%s' "$OUT_DIR/backend" ;;
  esac
}

rotate() {
  local target="$1" dir previous temporary
  dir="$(artifact_dir "$target")"
  previous="${dir%/}_prev"
  temporary="${previous}.tmp"
  [ -d "$dir" ] || return 0

  # It is rotated to a temporary path and then renamed, so that a failure halfway does not leave the
  # previous artifact lost: until the temporary copy is complete, the good one is still there.
  rm -rf "$temporary"
  cp -a "$dir" "$temporary"
  rm -rf "$previous"
  mv "$temporary" "$previous"
  echo "rotado: $target -> ${previous}"
}

build_image() {
  local name="$1"
  echo "== building $name without touching the running installation =="

  # **The builder image is built before using it**, and it is not an extra step: `run` only
  # builds if the image **does not exist**, so from the second deployment onward it would reuse the
  # previous one and **publish the old artifact without saying anything**. This was discovered on 2026-09-26, when
  # replacing the logos: the published artifact still carried the old ones.
  "${BUILD_COMPOSE[@]}" --profile build build "builder_$name"
  if [ "$name" = "backend" ]; then
    # Backend and migrator share the runtime; it is built before the interruption to ensure
    # that pg_dump/pg_restore have the same major version as PostgreSQL.
    "${BUILD_COMPOSE[@]}" build backend
  fi
}

publish() {
  local name="$1"
  rotate "$name"
  echo "== publicando $name =="
  "${BUILD_COMPOSE[@]}" --profile build run --rm "builder_$name"
}

# An artifact that is missing **stops the deployment**: deploying without it would leave the application
# without that component, which is worse than not deploying.
verify() {
  case "$1" in
    frontend)
      [ -f "$FRONTEND_STATIC_PATH/index.html" ] || { echo "FALTA $FRONTEND_STATIC_PATH/index.html" >&2; exit 1; } ;;
    backend)
      [ -x "$OUT_DIR/backend/catalina-support" ] || { echo "FALTA $OUT_DIR/backend/catalina-support (o no es ejecutable)" >&2; exit 1; }
      [ -x "$OUT_DIR/backend/catalina-migrate" ] || { echo "FALTA $OUT_DIR/backend/catalina-migrate (o no es ejecutable)" >&2; exit 1; }
      [ -x "$OUT_DIR/backend/catalina-seed" ] || { echo "FALTA $OUT_DIR/backend/catalina-seed (o no es ejecutable)" >&2; exit 1; } ;;
  esac
}

publish_notices() {
  local target="$1" dir
  dir="$(artifact_dir "$target")"
  cp "$REPO_DIR/THIRD_PARTY_NOTICES.md" "$dir/THIRD_PARTY_NOTICES.md"
  rm -rf "$dir/third_party_licenses"
  cp -a "$REPO_DIR/third_party_licenses" "$dir/third_party_licenses"
}

if [ -n "$ONLY" ]; then
  TARGETS=("$ONLY")
else
  TARGETS=(frontend backend)
fi

for t in "${TARGETS[@]}"; do
  build_image "$t"
done

# Up to here the previous version keeps serving. Only after compiling all
# components does the interruption needed to publish and migrate begin.
if [ "$DEPLOY" = "1" ]; then
  # There is no frontend container: the host web server reads the static artifact.
  "${COMPOSE[@]}" stop backend >/dev/null 2>&1 || true
fi

for t in "${TARGETS[@]}"; do
  publish "$t"
  verify "$t"
  publish_notices "$t"
done

# The answer to «what is deployed right now?» without guessing.
{
  echo "commit=$COMMIT"
  echo "rama=$BRANCH"
  echo "arbol=$DIRTY"
  echo "fecha=$(date -Is)"
  echo "artefactos=${TARGETS[*]}"
  echo "frontend_static_path=$FRONTEND_STATIC_PATH"
} > "$OUT_DIR/BUILD_INFO"
echo "--- $OUT_DIR/BUILD_INFO ---"
cat "$OUT_DIR/BUILD_INFO"

if [ "$DEPLOY" = "1" ]; then
  echo "== starting/updating production containers =="
  # A completed one-shot service is removed so that every deployment checks the
  # history again. If there is nothing pending, it exits without creating a backup or running SQL.
  # The database volume is external: Compose will not create it. Creating it when missing is
  # idempotent and prevents a first deployment from failing after the containers were stopped.
  docker volume create "$DATABASE_VOLUME" >/dev/null
  "${COMPOSE[@]}" rm -f migrate >/dev/null 2>&1 || true
  "${COMPOSE[@]}" up migrate
  "${COMPOSE[@]}" up -d
  AI_PROJECT_NAME=catalina-support-ai-prod \
    AI_NETWORK_NAME=catalina-support-ai-prod \
    AI_MODELS_VOLUME=catalina_support_ai_models_prod \
    AI_CONTAINER_NAME=prod_catalina_ai \
    "${AI_COMPOSE[@]}" up -d --build

  # The host web server serves the static files directly, so only the backend is restarted.
  "${COMPOSE[@]}" restart backend >/dev/null
  echo "reiniciado: backend"

  "${COMPOSE[@]}" ps
fi
