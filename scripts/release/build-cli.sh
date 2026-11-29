#!/usr/bin/env bash
set -euo pipefail

AXERN_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
version="$(tr -d '[:space:]' < "${AXERN_ROOT}/VERSION")"
dist="${AXERN_RELEASE_DIST:-${AXERN_ROOT}/dist/release}"
go_bin="${GO:-go}"
work_root="$(mktemp -d)"
cleanup() { rm -rf "${work_root}"; }
trap cleanup EXIT
image_lock=""
if [ -n "${AXERN_LOCAL_IMAGE_LOCK_FILE:-}" ]; then
  cp "${AXERN_LOCAL_IMAGE_LOCK_FILE}" "${work_root}/images.lock"
  image_lock="$(python3 "${AXERN_ROOT}/scripts/release/image_lock.py" "${work_root}/images.lock" |
    awk '{printf "%s%s=%s", (NR > 1 ? ";" : ""), $1, $3}')"
fi
rm -rf "${dist}"
mkdir -p "${dist}"

for os in darwin linux; do
  for arch in amd64 arm64; do
    work="${work_root}/${os}-${arch}"
    mkdir -p "${work}"
    archive="axern_${version}_${os}_${arch}.tar.gz"
    (
      cd "${AXERN_ROOT}"
      ldflags="-s -w -X github.com/cofy-x/axern/sdk/go.version=${version}"
      if [ -n "${image_lock}" ]; then
        ldflags="${ldflags} -X github.com/cofy-x/axern/apps/cli/internal/localbundle.imageLock=${image_lock}"
      fi
      CGO_ENABLED=0 GOOS="${os}" GOARCH="${arch}" "${go_bin}" build \
        -trimpath -ldflags "${ldflags}" \
        -o "${work}/axern" ./apps/cli
    )
    cp "${AXERN_ROOT}/LICENSE" "${work}/LICENSE"
    tar -C "${work}" -czf "${dist}/${archive}" axern LICENSE
  done
done
cp "${AXERN_ROOT}/install.sh" "${dist}/install.sh"
chmod 0755 "${dist}/install.sh"
if [ -n "${AXERN_LOCAL_IMAGE_LOCK_FILE:-}" ]; then
  cp "${work_root}/images.lock" "${dist}/images.lock"
  chmod 0644 "${dist}/images.lock"
fi
echo "cli_release_dist=${dist}"
