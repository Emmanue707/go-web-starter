#!/usr/bin/env bash
set -euo pipefail

SITE_ID="${SITE_ID:-gostarter}"
DOMAIN="${DOMAIN:-gostarter.example}"
COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.yml}"

usage() {
  echo "Usage: $0 <deploy-path> [--startup] [--dry-run]"
}

if [[ $# -lt 1 ]]; then
  usage
  exit 1
fi

DEPLOY_PATH="$1"
shift
STARTUP=0
DRY_RUN=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --startup) STARTUP=1 ;;
    --dry-run) DRY_RUN=1 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 1 ;;
  esac
  shift
done

if [[ ! -d "$DEPLOY_PATH" ]]; then
  echo "Deploy path does not exist: $DEPLOY_PATH" >&2
  exit 1
fi

resolve_hosting_root() {
  if [[ -d "/opt/hosting" ]]; then
    echo "/opt/hosting"
  elif [[ -d "/home/wcp/hosting" ]]; then
    echo "/home/wcp/hosting"
  else
    echo "$(dirname "$DEPLOY_PATH")"
  fi
}

HOSTING_ROOT="$(resolve_hosting_root)"
PERSIST_DIR="${HOSTING_ROOT}/persist/${SITE_ID}"
PERSIST_ENV="${PERSIST_DIR}/.env"
COMPOSE_PROJECT="${SITE_ID}"
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT}"

run() {
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "+ $*"
  else
    "$@"
  fi
}

cd "$DEPLOY_PATH"

if [[ -f "$PERSIST_ENV" ]]; then
  run mkdir -p "$(dirname "$PERSIST_ENV")"
  if [[ "$DRY_RUN" -eq 0 ]]; then
    install -m 600 "$PERSIST_ENV" ./.env
  fi
  echo "Restored environment from ${PERSIST_ENV}"
elif [[ -f .env.example ]] && [[ ! -f .env ]]; then
  echo "No persist .env found; copy .env.example to ${PERSIST_ENV} before first deploy" >&2
  exit 1
fi

if [[ "$DRY_RUN" -eq 0 ]] && [[ -f .env ]]; then
  run mkdir -p "$PERSIST_DIR"
  run install -m 600 .env "$PERSIST_ENV"
fi

IMAGE_REPO="go-web-starter"
IMAGE_TAG="${IMAGE_VERSION:-dev}"
IMAGE="${IMAGE_REPO}:${IMAGE_TAG}"

if docker image inspect "${IMAGE}:previous" >/dev/null 2>&1; then
  run docker rmi "${IMAGE}:previous" || true
fi
if docker image inspect "$IMAGE" >/dev/null 2>&1; then
  run docker tag "$IMAGE" "${IMAGE}:previous"
fi

if [[ "$STARTUP" -eq 1 ]] && docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "Startup mode: reusing existing image ${IMAGE}"
else
  echo "Building image ${IMAGE}"
  run docker compose -f "$COMPOSE_FILE" build app
fi

run docker compose -f "$COMPOSE_FILE" up -d --force-recreate --no-deps app worker

wait_healthy() {
  local svc="$1"
  local attempts=30
  local i
  for ((i=1; i<=attempts; i++)); do
    if docker compose -f "$COMPOSE_FILE" ps --status running "$svc" 2>/dev/null | grep -q "$svc"; then
      health="$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$(docker compose -f "$COMPOSE_FILE" ps -q "$svc")" 2>/dev/null || echo unknown)"
      if [[ "$health" == "healthy" || "$health" == "none" ]]; then
        echo "${svc} is ${health}"
        return 0
      fi
    fi
    sleep 2
  done
  return 1
}

for svc in worker app; do
  if ! wait_healthy "$svc"; then
    echo "ERROR: ${svc} failed health checks for site ${SITE_ID} (${DOMAIN})" >&2
    run docker compose -f "$COMPOSE_FILE" ps || true
    run docker compose -f "$COMPOSE_FILE" logs --tail=100 "$svc" || true
    exit 1
  fi
done

echo "Deploy complete for ${SITE_ID} at ${DEPLOY_PATH}"