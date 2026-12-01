#!/usr/bin/env bash
set -eo pipefail

# =============================================================================
# Container Entrypoint Script - MINIMAL
# Only: set env and exec the binary
# Binary handles: directories, permissions, user/group, Tor, etc.
# =============================================================================

APP_NAME="search"
APP_BIN="/usr/local/bin/${APP_NAME}"

# Export environment defaults (binary reads these)
export TZ="${TZ:-America/New_York}"
export CONFIG_DIR="${CONFIG_DIR:-/config/${APP_NAME}}"
export DATA_DIR="${DATA_DIR:-/data/${APP_NAME}}"
export CACHE_DIR="${CACHE_DIR:-/data/${APP_NAME}/cache}"
export LOG_DIR="${LOG_DIR:-/data/log/${APP_NAME}}"
export BACKUP_DIR="${BACKUP_DIR:-/data/backups/${APP_NAME}}"

log() { echo "[entrypoint] $(date '+%Y-%m-%dT%H:%M:%S%z') $*"; }

# =============================================================================
# Start main application
# =============================================================================
log "Starting ${APP_NAME}..."

# Build flags from environment
APP_FLAGS=(--address "${LISTEN:-[::]}" --port "${PORT:-80}")
if [ "${DEBUG:-false}" = "true" ]; then
    APP_FLAGS+=(--debug)
fi

# Start binary (binary handles ALL setup: dirs, perms, user/group, Tor, etc.)
exec "$APP_BIN" "${APP_FLAGS[@]}" "$@"
