#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

source "${ROOT_DIR}/scripts/dev-env/verify-steps.sh"

on_error() {
  local exit_code="$1"
  verify_log "local refresh verification failed"
  verify_local_status
  exit "${exit_code}"
}

trap 'on_error $?' ERR

cd "${ROOT_DIR}"

verify_log "running compose refresh verification"
verify_step verify_local_status make local-compose-refresh-verify

verify_log "running kind refresh verification"
verify_step verify_local_status make kind-refresh-verify

verify_log "local refresh verification completed"
verify_local_status
echo "local_refresh_verify_ok=true"
