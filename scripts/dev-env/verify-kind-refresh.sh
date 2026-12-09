#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

source "${ROOT_DIR}/scripts/dev-env/verify-steps.sh"

on_error() {
  local exit_code="$1"
  verify_log "kind refresh verification failed"
  verify_kind_status
  exit "${exit_code}"
}

trap 'on_error $?' ERR

cd "${ROOT_DIR}"

verify_log "refreshing repo-managed kind environment"
verify_step verify_kind_status make kind-refresh

verify_log "running kind smoke suite"
verify_step verify_kind_status make kind-smoke
verify_step verify_kind_status make kind-run-smoke
verify_step verify_kind_status make kind-quota-smoke

verify_log "checking kind admin reliability"
verify_command bash -lc 'export K8S_ENV_NAME=kind; source scripts/dev-env/lib.sh; local_smoke_report_reliability "${K8S_ENV_NAME}" "127.0.0.1:${K8S_GATEWAY_LOCAL_CONTROL_PORT}"'

if [ "${KIND_REFRESH_REGISTRY_IMAGE_SMOKE:-0}" = "1" ] || [ "${KIND_REFRESH_REGISTRY_IMAGE_SMOKE:-0}" = "true" ]; then
  verify_step verify_kind_status make kind-axern-registry-image-smoke
fi

verify_log "kind refresh verification completed"
verify_kind_status
echo "kind_refresh_verify_ok=true"
