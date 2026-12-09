#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${script_dir}/docker-env.sh"

run_sandboxd_go_check verify-sandboxd-computer-use-e2e-in-container.sh
