#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
lock="${1:?usage: check-public-images.sh IMAGES_LOCK}"
temporary="$(mktemp -d)"
trap 'rm -rf "${temporary}"' EXIT

# Use an empty, task-owned client configuration. A runner's registry login must
# never make an inaccessible release look usable by unauthenticated consumers.
python3 "${script_dir}/image_lock.py" "${lock}" >"${temporary}/references"
mkdir "${temporary}/docker"
while read -r _ _ reference; do
  if ! docker --config "${temporary}/docker" manifest inspect "${reference}" >/dev/null; then
    echo "release image is not anonymously readable: ${reference}; verify package visibility and registry transport before publication" >&2
    exit 1
  fi
done <"${temporary}/references"
echo 'public_release_images_ok=true'
