#!/usr/bin/env bash
set -euo pipefail

scripts_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work_dir="$(mktemp -d)"
trap 'rm -rf -- "${work_dir}"' EXIT
export step_trace="${work_dir}/trace"
export step_result=27

# Exercise the public scripts without starting or resetting a development cluster.
make() {
  printf 'make %s\n' "$*" >>"${step_trace}"
  if [ "${step_result}" = recover ] && [ "$(wc -l <"${step_trace}")" -gt 1 ]; then
    return 0
  fi
  return 27
}
bash() {
  case "${1:-}" in
    */compose-status.sh) echo compose >>"${step_trace}" ;;
    */kind-status.sh) echo kind >>"${step_trace}" ;;
    *) command bash "$@" ;;
  esac
}
sleep() { printf 'sleep %s\n' "$1" >>"${step_trace}"; }
export -f make bash sleep

check_failure() {
  local script="$1" target="$2"
  shift 2
  : >"${step_trace}"
  local result=0
  command bash "${scripts_dir}/${script}" >"${work_dir}/output" 2>&1 || result=$?
  [ "${result}" -eq 27 ]
  {
    echo "make ${target}"
    printf '%s\n' "$@"
    echo 'sleep 2'
    echo "make ${target}"
    printf '%s\n' "$@"
  } >"${work_dir}/expected"
  diff -u "${work_dir}/expected" "${step_trace}"
}

check_failure verify-local-refresh.sh local-compose-refresh-verify compose kind
check_failure verify-local-truth.sh local-images-build compose kind
check_failure verify-compose-refresh.sh local-compose-refresh compose
check_failure verify-kind-refresh.sh kind-refresh kind

export step_result=recover
: >"${step_trace}"
command bash "${scripts_dir}/verify-local-refresh.sh" >"${work_dir}/output" 2>&1
printf '%s\n' 'make local-compose-refresh-verify' compose kind 'sleep 2' \
  'make local-compose-refresh-verify' 'make kind-refresh-verify' compose kind >"${work_dir}/expected"
diff -u "${work_dir}/expected" "${step_trace}"
grep -Fxq local_refresh_verify_ok=true "${work_dir}/output"
echo local_verification_steps_contract_ok=true
