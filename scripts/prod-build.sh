#!/usr/bin/env bash
set -euo pipefail

# Builds and publishes Catalina-Support's production artifacts to
# /srv/catalina-support and, unless told otherwise, starts the containers
# that consume them (docs/ambientes.md, section 4.2).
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
# **Deployment runs from the deployment folder**, not from the repository: `prod.yml` has volume paths
# **relative to itself**, so the file (and what it needs: `config/`) must
# be next to the artifacts. Thus deployment works from any folder and on
# any system, and `./frontend` is `$OUT_DIR/frontend`, which is what it was with absolute paths.
COMPOSE=(docker compose -f "$OUT_DIR/prod.yml")
AI_COMPOSE=(docker compose --env-file "$OUT_DIR/config/env/prod.env" -f "$OUT_DIR/ai.yml")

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

# The three directories mounted by the containers, and the database backups folder already
# used by scripts/backup-db.sh prod (docs/ambientes.md, section 6).
mkdir -p "$OUT_DIR/frontend" "$OUT_DIR/backend" "$OUT_DIR/_files" "$OUT_DIR/_logs" "$OUT_DIR/backups"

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

rotate() {
  local target="$1"
  [ -d "$OUT_DIR/$target" ] || return 0

  # It is rotated to a temporary path and then renamed, so that a failure halfway does not leave the
  # previous artifact lost: until the temporary copy is complete, the good one is still there.
  rm -rf "$OUT_DIR/${target}_prev.tmp"
  cp -a "$OUT_DIR/$target" "$OUT_DIR/${target}_prev.tmp"
  rm -rf "$OUT_DIR/${target}_prev"
  mv "$OUT_DIR/${target}_prev.tmp" "$OUT_DIR/${target}_prev"
  echo "rotado: $target -> ${target}_prev"
}

build_image() {
  local name="$1"
  echo "== building $name without touching the running installation =="

  # **The builder image is built before using it**, and it is not an extra step: `run` only
  # builds if the image **does not exist**, so from the second deployment onward it would reuse the
  # previous one and **publish the old artifact without saying anything**. This was discovered on 2026-09-26, when
  # replacing the logos: the published artifact still carried the old ones.
  "${COMPOSE[@]}" --profile build build "builder_$name"
  if [ "$name" = "backend" ]; then
    # Backend and migrator share the runtime; it is built before the interruption to ensure
    # that pg_dump/pg_restore have the same major version as PostgreSQL.
    "${COMPOSE[@]}" build backend
  fi
}

publish() {
  local name="$1"
  rotate "$name"
  echo "== publicando $name =="
  "${COMPOSE[@]}" --profile build run --rm "builder_$name"
}

# An artifact that is missing **stops the deployment**: deploying without it would leave the application
# without that component, which is worse than not deploying.
verify() {
  case "$1" in
    frontend)
      [ -f "$OUT_DIR/frontend/index.html" ] || { echo "FALTA $OUT_DIR/frontend/index.html" >&2; exit 1; } ;;
    backend)
      [ -x "$OUT_DIR/backend/catalina-support" ] || { echo "FALTA $OUT_DIR/backend/catalina-support (o no es ejecutable)" >&2; exit 1; }
      [ -x "$OUT_DIR/backend/catalina-migrate" ] || { echo "FALTA $OUT_DIR/backend/catalina-migrate (o no es ejecutable)" >&2; exit 1; }
      [ -x "$OUT_DIR/backend/catalina-seed" ] || { echo "FALTA $OUT_DIR/backend/catalina-seed (o no es ejecutable)" >&2; exit 1; } ;;
  esac
}

publish_notices() {
  local target="$1"
  cp "$REPO_DIR/THIRD_PARTY_NOTICES.md" "$OUT_DIR/$target/THIRD_PARTY_NOTICES.md"
  rm -rf "$OUT_DIR/$target/third_party_licenses"
  cp -a "$REPO_DIR/third_party_licenses" "$OUT_DIR/$target/third_party_licenses"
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
  "${COMPOSE[@]}" stop frontend backend >/dev/null 2>&1 || true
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
} > "$OUT_DIR/BUILD_INFO"
echo "--- $OUT_DIR/BUILD_INFO ---"
cat "$OUT_DIR/BUILD_INFO"

if [ "$DEPLOY" = "1" ]; then
  echo "== starting/updating production containers =="
  # A completed one-shot service is removed so that every deployment checks the
  # history again. If there is nothing pending, it exits without creating a backup or running SQL.
  "${COMPOSE[@]}" rm -f migrate >/dev/null 2>&1 || true
  "${COMPOSE[@]}" up migrate
  "${COMPOSE[@]}" up -d
  AI_PROJECT_NAME=catalina-support-ai-prod \
    AI_NETWORK_NAME=catalina-support-ai-prod \
    AI_MODELS_VOLUME=catalina_support_ai_models_prod \
    "${AI_COMPOSE[@]}" up -d --build

  for t in "${TARGETS[@]}"; do
    case "$t" in
      # **The frontend is not restarted**: its container is nginx and it reads the static files from
      # disk on every request, so the new artifact is served by itself.
      backend)
        "${COMPOSE[@]}" restart backend >/dev/null
        echo "reiniciado: backend"
        ;;
    esac
  done

  "${COMPOSE[@]}" ps
fi
