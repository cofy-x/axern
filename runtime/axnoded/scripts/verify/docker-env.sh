#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../../../scripts/proxy-env.sh"

default_verify_docker_platform() {
  local docker_platform
  if docker_platform="$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}' 2>/dev/null)"; then
    case "${docker_platform}" in
      linux/amd64 | linux/arm64)
        printf '%s\n' "${docker_platform}"
        return 0
        ;;
    esac
  fi
  printf '%s\n' "linux/amd64"
}

# The provider's full profile starts additional checks on this same platform.
VERIFY_DOCKER_PLATFORM="${VERIFY_DOCKER_PLATFORM:-$(default_verify_docker_platform)}"
export VERIFY_DOCKER_PLATFORM

run_sandboxd_go_check() {
  local check="$1"
  local repo_root
  repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
  local image="${SANDBOXD_E2E_IMAGE:-${GO_IMAGE:-golang:1.27.4}}"
  local http_proxy_url="${VERIFY_DOCKER_HTTP_PROXY:-${HTTP_PROXY:-${http_proxy:-}}}"
  local https_proxy_url="${VERIFY_DOCKER_HTTPS_PROXY:-${HTTPS_PROXY:-${https_proxy:-}}}"
  local no_proxy_value="${VERIFY_DOCKER_NO_PROXY:-${NO_PROXY:-${no_proxy:-}}}"
  local run_args=(
    --rm --platform "${VERIFY_DOCKER_PLATFORM}"
    -v "${repo_root}:/workspace:ro" -w /workspace/runtime/axnoded
    -e "GOFLAGS=${GOFLAGS:--mod=readonly}" -e GOWORK=off
    -e "GOPROXY=${GOPROXY:-https://proxy.golang.org,direct}" -e "GOSUMDB=${GOSUMDB:-sum.golang.org}"
  )
  if [ -n "${http_proxy_url}" ]; then
    http_proxy_url="$(container_proxy_url "${http_proxy_url}")"
    run_args+=(-e "HTTP_PROXY=${http_proxy_url}" -e "http_proxy=${http_proxy_url}")
  fi
  if [ -n "${https_proxy_url}" ]; then
    https_proxy_url="$(container_proxy_url "${https_proxy_url}")"
    run_args+=(-e "HTTPS_PROXY=${https_proxy_url}" -e "https_proxy=${https_proxy_url}")
  fi
  if [ -n "${no_proxy_value}" ]; then
    no_proxy_value="${no_proxy_value},host.docker.internal"
    run_args+=(-e "NO_PROXY=${no_proxy_value}" -e "no_proxy=${no_proxy_value}")
  fi
  docker run "${run_args[@]}" "${image}" /bin/bash "/workspace/runtime/axnoded/scripts/verify/${check}"
}
