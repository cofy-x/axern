#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${script_dir}/docker-env.sh"

VERIFY_SANDBOXD_PROVIDER_SCOPE="${VERIFY_SANDBOXD_PROVIDER_SCOPE:-full}"

case "${VERIFY_SANDBOXD_PROVIDER_SCOPE}" in
  contract|full) ;;
  *)
    echo "unsupported VERIFY_SANDBOXD_PROVIDER_SCOPE=${VERIFY_SANDBOXD_PROVIDER_SCOPE}; want contract or full" >&2
    exit 1
    ;;
esac

run_sandboxd_go_check verify-sandboxd-provider-e2e-in-container.sh

if [ "${VERIFY_SANDBOXD_PROVIDER_SCOPE}" = "contract" ]; then
  echo "verify_sandboxd_provider_smoke_ok=true"
  exit 0
fi

bash "${script_dir}/verify-sandboxd-e2e.sh"
bash "${script_dir}/verify-sandboxd-computer-use-e2e.sh"
bash "${script_dir}/verify-sandboxd-oci-e2e.sh"

echo "verify_sandboxd_provider_e2e_ok=true"
