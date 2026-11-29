#!/usr/bin/env bash

AXERN_RELEASE_REGISTRY="${AXERN_RELEASE_REGISTRY:-ghcr.io/cofy-x/axern}"

AXERN_RELEASE_IMAGE_INVENTORY="${AXERN_ROOT}/apps/cli/internal/localbundle/assets/images.list"

axern_release_version() {
  local version="${AXERN_RELEASE_VERSION:-}"
  if [ -z "${version}" ]; then
    version="$(tr -d '[:space:]' < "${AXERN_ROOT}/VERSION")"
  fi
  case "${version}" in
    v*) printf '%s\n' "${version}" ;;
    *) printf 'v%s\n' "${version}" ;;
  esac
}

# Source-build tools call the registry image LOCAL_REGISTRY_IMAGE.
axern_release_image_variable() {
  if [ "$1" = REGISTRY_IMAGE ]; then printf '%s\n' LOCAL_REGISTRY_IMAGE; else printf '%s\n' "$1"; fi
}

axern_export_release_images() {
  local tag key name
  tag="$(axern_release_version)"
  export NODE_RUNTIME_BASE_IMAGE_TAG="${AXERN_RELEASE_REGISTRY}/node-runtime-base:${tag}"
  while IFS='=' read -r key name; do
    key="$(axern_release_image_variable "${key}")"
    export "${key}=${AXERN_RELEASE_REGISTRY}/${name}:${tag}"
  done <"${AXERN_RELEASE_IMAGE_INVENTORY}"
}

axern_release_images() {
  local key name
  while IFS='=' read -r key name; do
    key="$(axern_release_image_variable "${key}")"
    printf '%s\n' "${!key}"
  done <"${AXERN_RELEASE_IMAGE_INVENTORY}"
}
