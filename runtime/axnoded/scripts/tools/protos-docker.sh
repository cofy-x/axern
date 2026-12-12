#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
AXNODED_DIR=$(cd "${SCRIPT_DIR}/../.." && pwd)
REPO_ROOT=$(git -C "${AXNODED_DIR}" rev-parse --show-toplevel)

PROTO_IMAGE_TAG=${PROTO_IMAGE_TAG:-axnoded-proto-tools:latest}
BUILD_ONLY=0

if [[ "${1:-}" == "--build-only" ]]; then
  BUILD_ONLY=1
fi

# Forward the caller's optional pins at both build time and generation time.
build_args=()
run_env=()
for name in BUF_VERSION PROTOC_GEN_GO_VERSION PROTOC_GEN_GO_GRPC_VERSION GO_FIX_ACRONYM_VERSION; do
  build_args+=(--build-arg "$name")
  run_env+=(--env "$name")
done

docker build \
  "${build_args[@]}" \
  -t "${PROTO_IMAGE_TAG}" \
  -f "${AXNODED_DIR}/docker/proto/Dockerfile" \
  "${REPO_ROOT}"

if [[ "${BUILD_ONLY}" == "1" ]]; then
  exit 0
fi

docker run --rm \
  "${run_env[@]}" \
  -v "${REPO_ROOT}:/workspace" \
  -w /workspace \
  "${PROTO_IMAGE_TAG}" \
  bash -c 'make -C runtime/axnoded protos'
