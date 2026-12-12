#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

list_only=false
from_step=""
to_step=""
include_proto_breaking=false
include_bpfnet_generate_check=false
bootstrap_first=false
suite=all

usage() {
  cat <<'EOF'
Usage: bash ./scripts/verify-all.sh [options]

Run the repository validation pass serially, including all standardized E2E and
verification entrypoints.

Options:
  --bootstrap            Run `make bootstrap` before validation.
  --include-bpfnet-generate-check
                         Include slow `make -C network/bpfnet generate-check`.
  --list                 List the ordered validation steps and exit.
  --suite <name>         Select all (default), source, or runtime. The two
                         named suites partition the default full gate.
  --from <step>          Start from the named step.
  --to <step>            Stop after the named step.
  --include-proto-breaking
                         Include `make -C sdk/proto breaking`.
  -h, --help             Show this help text.

Notes:
  - Use `--bootstrap` on a fresh machine or after clearing workspace deps.
  - This script covers the repository's stable validation and E2E entrypoints.
  - Proto breaking checks are opt-in during the active V1 control-plane reset.
  - `network/bpfnet generate-check` is opt-in because it is slow and only
    relevant when the committed tc artifacts may have changed.
  - It intentionally excludes demos, benchmarks, perf profiles, and optional
    feature-gated integration tests that do not have a standard repo-level
    entrypoint today.
EOF
}

while (($# > 0)); do
  case "$1" in
    --bootstrap)
      bootstrap_first=true
      shift
      ;;
    --include-bpfnet-generate-check)
      include_bpfnet_generate_check=true
      shift
      ;;
    --include-proto-breaking)
      include_proto_breaking=true
      shift
      ;;
    --list)
      list_only=true
      shift
      ;;
    --suite)
      if (($# < 2)); then
        echo "missing value for --suite" >&2
        exit 1
      fi
      suite="$2"
      shift 2
      ;;
    --from)
      if (($# < 2)); then
        echo "missing value for --from" >&2
        exit 1
      fi
      from_step="$2"
      shift 2
      ;;
    --to)
      if (($# < 2)); then
        echo "missing value for --to" >&2
        exit 1
      fi
      to_step="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

case "${suite}" in
  all|source|runtime) ;;
  *) echo "unknown verification suite: ${suite}" >&2; exit 1 ;;
esac
if [ "${suite}" != all ] && { [ -n "${from_step}${to_step}" ] || [ "${include_proto_breaking}" = true ] || [ "${include_bpfnet_generate_check}" = true ]; }; then
  echo "named suites cannot be combined with ranges or optional gates; use --suite all" >&2
  exit 1
fi

cd "${ROOT_DIR}"

host_os="$(uname -s)"
current_step=""
current_command=""

timestamp() {
  date '+%Y-%m-%d %H:%M:%S'
}

log() {
  printf '[%s] %s\n' "$(timestamp)" "$*"
}

run_cmd() {
  local quoted

  current_command=""
  for arg in "$@"; do
    printf -v quoted '%q' "${arg}"
    current_command+=" ${quoted}"
  done
  current_command="${current_command# }"
  printf '+ %s\n' "${current_command}"
  "$@"
}

steps=()
descriptions=()
add_step() {
  steps+=("$1")
  descriptions+=("$2")
}

if [[ "${bootstrap_first}" == true ]]; then
  add_step bootstrap "Bootstrap repository toolchains and workspace dependencies"
fi
if [[ "${suite}" != runtime ]]; then
  add_step agent-doc-check "Validate repository Markdown links and module contract indexing"
  add_step axern-cli-check-architecture "Verify product CLI package boundary constraints"
  add_step controld-check-architecture "Verify controld package boundary constraints"
  add_step gatewayd-check-architecture "Verify gatewayd package boundary constraints"
  add_step imagemgr-check-architecture "Verify imagemgr package boundary constraints"
  add_step axnoded-check-architecture "Verify axnoded package boundary constraints"
  add_step proto-lint "Run shared protobuf lint checks"
  add_step proto-generated-check "Check committed protobuf generated outputs for drift"
  add_step go-check-module-graph "Check Go workspace module import cycles"
  add_step lint "Run root non-mutating lint checks"
  if [[ "${include_proto_breaking}" == true ]]; then
    add_step proto-breaking "Run shared protobuf breaking-change checks against HEAD"
  fi
  if [[ "${include_bpfnet_generate_check}" == true ]]; then
    add_step bpfnet-generate-check "Check committed bpfnet tc artifacts for drift"
  fi
  add_step build "Build the root language workspaces"
  add_step test "Run the root workspace test suites"
  add_step controld-postgres-test "Run controld integration tests against ephemeral PostgreSQL"
  add_step bpfnet-test "Run network/bpfnet Go tests"
  if [[ "${host_os}" == Linux ]]; then
    add_step axnoded-test "Run runtime/axnoded full Linux test suite"
  else
    add_step axnoded-test "Run runtime/axnoded host-safe test suite on ${host_os}"
  fi
fi
if [[ "${suite}" != source ]]; then
  add_step axern-cli-e2e "Run product CLI end-to-end verification"
  add_step axnoded-verify-docker-runsc "Run axnoded Docker truth-path verification for runsc"
  add_step axnoded-verify-docker-runsc-ebpf "Run axnoded Docker truth-path verification for runsc with ebpf NAT"
  add_step axnoded-verify-bpfnetctl-e2e "Run bpfnetctl JSON readiness E2E against the axnoded ebpf dashboard demo"
  add_step axnoded-verify-docker-runsc-debug "Run axnoded Docker truth-path verification for runsc with diagnostics"
  add_step axnoded-verify-node-cli-e2e "Run axnoded node all-in-one axctl CLI E2E"
  add_step axnoded-verify-node-inventory-e2e "Run axnoded node inventory E2E"
  add_step axnoded-verify-node-startup-metrics-e2e "Run axnoded startup metrics E2E"
  add_step axnoded-verify-node-startup-matrix-smoke "Run axnoded startup matrix smoke verification"
  add_step axnoded-verify-node-bundle-template-e2e "Run axnoded bundle-template reuse E2E"
  add_step axnoded-verify-node-python-runtime-e2e "Run axnoded programmable Python runtime E2E"
  add_step axnoded-verify-node-retention-e2e "Run axnoded environment retention E2E"
  add_step axnoded-verify-node-locality-e2e "Run axnoded locality signals E2E"
  add_step axnoded-verify-node-warm-pool-e2e "Run axnoded warm-pool E2E"
  add_step axnoded-verify-node-oci-e2e "Run axnoded OCI image E2E"
fi

run_step() {
  case "$1" in
    proto-lint|proto-breaking) run_cmd make -C sdk/proto "${1#proto-}" ;;
    bpfnet-generate-check|bpfnet-test) run_cmd make -C network/bpfnet "${1#bpfnet-}" ;;
    axnoded-test)
      if [[ "${host_os}" == Linux ]]; then
        run_cmd make -C runtime/axnoded test
      else
        run_cmd make -C runtime/axnoded test-host
      fi
      ;;
    axnoded-verify-*) run_cmd make -C runtime/axnoded "${1#axnoded-}" ;;
    *) run_cmd make "$1" ;;
  esac
}

step_index() {
  local index
  for index in "${!steps[@]}"; do
    if [[ "${steps[index]}" == "$1" ]]; then
      echo "${index}"
      return 0
    fi
  done
  return 1
}

first=0
last=$((${#steps[@]} - 1))
if [[ -n "${from_step}" ]]; then
  first=$(step_index "${from_step}") || { echo "unknown --from step: ${from_step}" >&2; exit 1; }
fi
if [[ -n "${to_step}" ]]; then
  last=$(step_index "${to_step}") || { echo "unknown --to step: ${to_step}" >&2; exit 1; }
fi
if ((first > last)); then
  echo "failed to apply --to step: ${to_step}" >&2
  exit 1
fi

if [[ "${list_only}" == true ]]; then
  for ((index = first; index <= last; index++)); do
    printf '%-42s %s\n' "${steps[index]}" "${descriptions[index]}"
  done
  exit 0
fi

print_failure_context() {
  local status="$1"

  if [ -z "${current_step}" ]; then
    return
  fi

  {
    echo "validation_failed=true"
    echo "validation_failed_step=${current_step}"
    echo "validation_failed_description=${descriptions[index]}"
    if [ -n "${current_command}" ]; then
      echo "validation_failed_command=${current_command}"
    fi
    echo "validation_failed_rerun=bash ./scripts/verify-all.sh --from ${current_step}"
    echo "validation_failed_status=${status}"
  } >&2
}

trap 'status=$?; if [ "${status}" -ne 0 ]; then print_failure_context "${status}"; fi; exit "${status}"' ERR

total_steps=$((last - first + 1))
log "starting serial repository validation (${total_steps} steps)"

if [ -n "${VERIFY_TIMINGS_FILE:-}" ]; then
  printf 'step\tseconds\texit_code\n' >"${VERIFY_TIMINGS_FILE}"
fi
step_started=0
# This directory is disposable export bookkeeping, not an image cache. Builds
# continue to validate all inputs, including dirty local sources, with BuildKit.
AXERN_DOCKER_CACHE_SESSION_DIR="$(mktemp -d "${TMPDIR:-/tmp}/axern-cache-export.XXXXXX")"
export AXERN_DOCKER_CACHE_SESSION_DIR
record_step() {
  local status="$1"
  local elapsed=$((SECONDS - step_started))
  log "stage_completed=${current_step} seconds=${elapsed} exit_code=${status}"
  if [ -n "${VERIFY_TIMINGS_FILE:-}" ]; then
    printf '%s\t%s\t%s\n' "${current_step}" "${elapsed}" "${status}" >>"${VERIFY_TIMINGS_FILE}"
  fi
}
finish_validation() {
  local status=$?
  if [ -n "${current_step}" ]; then
    record_step "${status}"
  fi
  rm -rf -- "${AXERN_DOCKER_CACHE_SESSION_DIR}"
  return "${status}"
}
trap finish_validation EXIT

for ((index = first; index <= last; index++)); do
  current_step="${steps[index]}"
  step_started=${SECONDS}
  log "[$((index - first + 1))/${total_steps}] ${current_step}: ${descriptions[index]}"
  run_step "${current_step}"
  record_step 0
  current_step=""
done

current_step=""
current_command=""
log "repository validation completed successfully"
