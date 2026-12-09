#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

source "${ROOT_DIR}/scripts/dev-env/verify-steps.sh"

on_error() {
  local exit_code="$1"
  verify_log "local truth verification failed"
  verify_local_status
  exit "${exit_code}"
}

trap 'on_error $?' ERR

cd "${ROOT_DIR}"

verify_log "building shared local images"
verify_step verify_local_status make local-images-build

verify_log "resetting repo-managed kind environment"
verify_step verify_local_status env AXERN_SKIP_LOCAL_IMAGES_BUILD=1 make kind-reset

verify_log "resetting local compose environment"
verify_step verify_local_status env AXERN_SKIP_LOCAL_IMAGES_BUILD=1 make local-compose-reset

verify_log "running compose smoke suite"
verify_step verify_local_status make local-compose-smoke
verify_step verify_local_status make local-compose-run-smoke
verify_step verify_local_status make local-compose-quota-smoke
verify_step verify_local_status make local-compose-python-sdk-e2e

verify_log "running kind smoke suite"
verify_step verify_local_status make kind-smoke
verify_step verify_local_status make kind-run-smoke
verify_step verify_local_status make kind-quota-smoke

verify_log "local truth verification completed"
verify_local_status
echo "local_truth_verify_ok=true"
