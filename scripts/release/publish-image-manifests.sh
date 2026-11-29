#!/usr/bin/env bash
set -euo pipefail

AXERN_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "${AXERN_ROOT}/scripts/release/images.sh"
tag="$(axern_release_version)"
lock_file="${AXERN_LOCAL_IMAGE_LOCK_FILE:?AXERN_LOCAL_IMAGE_LOCK_FILE is required}"
tmp_dir="$(mktemp -d)"
trap 'rm -rf "${tmp_dir}"' EXIT

inspect_digest() {
  local target="$1"
  local output="$2"
  local error_output="$3"
  if docker buildx imagetools inspect "${target}" --raw >"${output}" 2>"${error_output}"; then
    printf 'sha256:%s\n' "$(sha256sum "${output}" | awk '{print $1}')"
    return 0
  fi
  if grep -Eiq 'manifest unknown|not found' "${error_output}"; then
    return 1
  fi
  cat "${error_output}" >&2
  return 2
}

python3 "${AXERN_ROOT}/scripts/release/image_lock.py" "${lock_file}" >"${tmp_dir}/images"
while read -r _ image locked_ref; do
  target="${AXERN_RELEASE_REGISTRY}/${image}:${tag}"
  expected="${locked_ref##*@}"
  output="${tmp_dir}/${image}.json"
  error_output="${tmp_dir}/${image}.err"
  if actual="$(inspect_digest "${target}" "${output}" "${error_output}")"; then
    if [ "${actual}" != "${expected}" ]; then
      echo "published manifest ${target} digest ${actual} does not match locked digest ${expected}" >&2
      exit 1
    fi
    echo "release_image_manifest_already_published=${target}@${actual}"
  else
    status=$?
    if [ "${status}" -ne 1 ]; then
      exit "${status}"
    fi
    docker buildx imagetools create --tag "${target}" "${locked_ref}"
  fi
  docker buildx imagetools inspect "${target}"
  actual="$(inspect_digest "${target}" "${output}" "${error_output}")"
  [ "${actual}" = "${expected}" ] || {
    echo "published manifest ${target} digest ${actual} does not match locked digest ${expected}" >&2
    exit 1
  }
done <"${tmp_dir}/images"
