#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=./lib.sh
source "${ROOT_DIR}/scripts/dev-env/lib.sh"

source "${ROOT_DIR}/scripts/dev-env/verify-steps.sh"

on_error() {
  local exit_code="$1"
  verify_log "compose refresh verification failed"
  verify_compose_status
  exit "${exit_code}"
}

trap 'on_error $?' ERR

cd "${ROOT_DIR}"

verify_log "refreshing local compose environment"
verify_step verify_compose_status make local-compose-refresh

verify_log "importing the explicit compose smoke image"
LOCAL_SMOKE_RESOLVED_IMAGE_REF="$(local_smoke_prepare_compose_image)"
export LOCAL_SMOKE_RESOLVED_IMAGE_REF
printf 'compose_smoke_image=%s\n' "${LOCAL_SMOKE_RESOLVED_IMAGE_REF}"

verify_log "running compose smoke suite"
verify_step verify_compose_status make local-compose-smoke
verify_step verify_compose_status make local-compose-doctor-smoke
verify_step verify_compose_status make local-compose-dns-doctor-smoke
verify_step verify_compose_status make local-compose-run-smoke
verify_step verify_compose_status make local-compose-rootfs-snapshot-smoke
verify_step verify_compose_status make local-compose-quota-smoke
verify_step verify_compose_status make local-compose-python-sdk-e2e
verify_step verify_compose_status make local-compose-go-sdk-e2e

verify_log "checking compose admin repair actions"
verify_command bash -lc 'source scripts/dev-env/lib.sh; local_smoke_assert_compose_admin_repair_actions "127.0.0.1:${COMPOSE_GATEWAY_CONTROL_PORT}"'

verify_log "checking compose admin reliability"
verify_command bash -lc 'source scripts/dev-env/lib.sh; local_smoke_report_reliability compose "127.0.0.1:${COMPOSE_GATEWAY_CONTROL_PORT}"'

if [ "${LOCAL_COMPOSE_REGISTRY_IMAGE_SMOKE:-0}" = "1" ] || [ "${LOCAL_COMPOSE_REGISTRY_IMAGE_SMOKE:-0}" = "true" ]; then
  verify_step verify_compose_status make local-compose-registry-image-smoke
fi

verify_log "waiting for compose allocation cleanup convergence"
verify_command bash -lc 'source scripts/dev-env/lib.sh; local_smoke_wait_for_compose_allocation_cleanup 120'

verify_log "compose refresh verification completed"
verify_compose_status
echo "compose_refresh_verify_ok=true"
