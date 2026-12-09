#!/usr/bin/env bash

verify_steps_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

verify_log() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"
}

verify_command() {
  printf '+'
  printf ' %q' "$@"
  printf '\n'
  "$@"
}

verify_compose_status() {
  bash "${verify_steps_dir}/compose-status.sh" || true
}

verify_kind_status() {
  bash "${verify_steps_dir}/kind-status.sh" || true
}

verify_local_status() {
  verify_log 'compose status snapshot'
  verify_compose_status
  verify_log 'kind status snapshot'
  verify_kind_status
}

# All local refresh and smoke steps allow one retry after a status snapshot.
verify_step() {
  local snapshot="$1"
  shift
  if verify_command "$@"; then
    return 0
  fi
  verify_log 'command failed on attempt 1/2; retrying'
  "${snapshot}"
  sleep 2
  if verify_command "$@"; then
    return 0
  else
    return $?
  fi
}
