#!/usr/bin/env bash
set -euo pipefail

AXERN_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=proxy-env.sh
source "${AXERN_ROOT}/scripts/proxy-env.sh"
# shellcheck source=dev-env/platform.sh
source "${AXERN_ROOT}/scripts/dev-env/platform.sh"

bash -n \
  "${AXERN_ROOT}/scripts/proxy-env.sh" \
  "${AXERN_ROOT}/scripts/dev-env/platform.sh" \
  "${AXERN_ROOT}/scripts/devbox/devbox.sh" \
  "${AXERN_ROOT}/scripts/release/kind-acceptance.sh" \
  "${AXERN_ROOT}/runtime/axnoded/scripts/lib/verify-docker-common.sh"

test "$(container_proxy_url 'http://127.0.0.1:18080')" = 'http://host.docker.internal:18080'
test "$(container_proxy_url 'http://localhost:8080')" = 'http://host.docker.internal:8080'
test "$(container_proxy_url 'https://proxy.example.test:8443')" = 'https://proxy.example.test:8443'
test "$(container_proxy_url 'http://localhost.example.test:8080')" = 'http://localhost.example.test:8080'
test "$(container_proxy_url 'https://[::1]:8443/proxy')" = 'https://host.docker.internal:8443/proxy'
test "$(container_proxy_url 'http://LOCALHOST:8080')" = 'http://host.docker.internal:8080'
test "$(container_proxy_url 'http://proxy.example.test/path/http://localhost')" = 'http://proxy.example.test/path/http://localhost'
test "$(append_no_proxy_entries 'localhost,.svc' '.svc,10.0.0.0/8')" = 'localhost,.svc,10.0.0.0/8'

(
  unset AXERN_OTEL_ENABLED OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_INSECURE
  configure_external_telemetry
  test "${AXERN_OTEL_ENABLED}" = false
  test -z "${OTEL_EXPORTER_OTLP_ENDPOINT}"
  test "${OTEL_EXPORTER_OTLP_INSECURE}" = false
  AXERN_OTEL_ENABLED=true
  if configure_external_telemetry >/dev/null 2>&1; then
    echo "enabled exporter accepted an implicit receiver" >&2
    exit 1
  fi
  OTEL_EXPORTER_OTLP_ENDPOINT=https://telemetry.example:4317
  configure_external_telemetry
  test "${OTEL_EXPORTER_OTLP_ENDPOINT}" = https://telemetry.example:4317
  test "${OTEL_EXPORTER_OTLP_INSECURE}" = false
)

(
  export HTTP_PROXY='http://127.0.0.1:18080'
  export HTTPS_PROXY='http://localhost:18080'
  configure_kind_proxy >/dev/null
  test "${HTTP_PROXY}" = 'http://host.docker.internal:18080'
  test "${HTTPS_PROXY}" = 'http://host.docker.internal:18080'
  test "${http_proxy:-}" = "${HTTP_PROXY}"
  test "${https_proxy:-}" = "${HTTPS_PROXY}"
)

(
  unset HTTP_PROXY HTTPS_PROXY http_proxy https_proxy
  configure_kind_proxy >/dev/null
  test -z "${HTTP_PROXY:-}"
  test -z "${HTTPS_PROXY:-}"
)

(
  export LOCAL_REGISTRY_NAME='axern-registry'
  export LOCAL_REGISTRY_HOST='localhost:5001'
  export LOCAL_REGISTRY_CLUSTER_HOST='host.docker.internal:5001'
  export K8S_NAMESPACE='axern-system'
  export NO_PROXY='proxy.example.test,.svc'
  configure_compose_no_proxy
  test "${NO_PROXY}" = "${no_proxy:-}"
  for expected in proxy.example.test localhost host.docker.internal .svc; do
    case ",${NO_PROXY}," in
      *",${expected},"*) ;;
      *) echo "compose NO_PROXY is missing ${expected}: ${NO_PROXY}" >&2; exit 1 ;;
    esac
  done
)

(
  export REGISTRY_PROXY_URL=''
  export REGISTRY_NO_PROXY=''
  # Proxy normalization requires no local runtime download or Docker inspection.
  export RUNSC_SOURCE=remote
  export RUNSC_CACHE_ARCH=x86_64
  # shellcheck source=../runtime/axnoded/scripts/lib/verify-docker-common.sh
  source "${AXERN_ROOT}/runtime/axnoded/scripts/lib/verify-docker-common.sh"
  resolve_docker_daemon_proxy() { return 0; }

  export VERIFY_DOCKER_HTTP_PROXY='http://127.0.0.1:18080'
  test "$(resolve_build_http_proxy)" = 'http://host.docker.internal:18080'
  export VERIFY_DOCKER_HTTP_PROXY=''
  export HTTP_PROXY='http://localhost:18081'
  test "$(resolve_build_http_proxy)" = 'http://host.docker.internal:18081'
  export VERIFY_DOCKER_HTTPS_PROXY='https://[::1]:18443'
  test "$(resolve_build_https_proxy)" = 'https://host.docker.internal:18443'
)

(
  export VERIFY_DOCKER_PLATFORM=linux/amd64 VERIFY_SANDBOXD_PROVIDER_SCOPE=contract
  export VERIFY_DOCKER_HTTP_PROXY='http://localhost.example.test:8080'
  export VERIFY_DOCKER_HTTPS_PROXY='https://[::1]:8443'
  export VERIFY_DOCKER_NO_PROXY='.example.test'
  docker() { printf '%s\n' "$@"; }
  export -f docker
  for check in verify-sandboxd-e2e verify-sandboxd-computer-use-e2e verify-sandboxd-provider-e2e; do
    args="$(bash "${AXERN_ROOT}/runtime/axnoded/scripts/verify/${check}.sh")"
    for arg in 'HTTP_PROXY=http://localhost.example.test:8080' 'http_proxy=http://localhost.example.test:8080' \
      'HTTPS_PROXY=https://host.docker.internal:8443' 'https_proxy=https://host.docker.internal:8443' \
      'NO_PROXY=.example.test,host.docker.internal' 'no_proxy=.example.test,host.docker.internal' \
      "/workspace/runtime/axnoded/scripts/verify/${check}-in-container.sh"; do
      grep -Fxq -- "${arg}" <<<"${args}"
    done
  done
)

python3 - "${AXERN_ROOT}" <<'PY'
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
release_harness = root / "scripts/release/kind-acceptance.sh"
required = (
    'source "${AXERN_ROOT}/scripts/proxy-env.sh"',
    "release_kind_proxy_configured=true",
    'export HTTP_PROXY="${release_http_proxy}"',
    'export HTTPS_PROXY="${release_https_proxy}"',
    'proxyEnv.HTTP_PROXY=',
    'proxyEnv.HTTPS_PROXY=',
    'proxyEnv.NO_PROXY=',
    'proxyEnv.http_proxy=',
    'proxyEnv.https_proxy=',
    'proxyEnv.no_proxy=',
)
harness = release_harness.read_text()
for value in required:
    if value not in harness:
        raise SystemExit(f"kind acceptance is missing proxy contract: {value}")

policy_paths = (
    root / "scripts/dev-env/platform.sh",
    root / "scripts/devbox/devbox.sh",
    root / "runtime/axnoded/scripts/lib/verify-docker-common.sh",
)
deprecated_policy = (
    ":7890",
    "KIND_PROXY_PORT",
    "COMPOSE_PROXY_PORT",
    "LOCAL_PROXY_PORT",
    "AXERN_LOCAL_PROXY_URL",
    "AXERN_LOCAL_PROXY_AUTODETECT",
    "DEVBOX_BUILD_PROXY=auto",
)
for path in policy_paths:
    content = path.read_text()
    for value in deprecated_policy:
        if value in content:
            raise SystemExit(f"{path.relative_to(root)} contains deprecated proxy policy: {value}")
PY

rendered="$(helm template axern "${AXERN_ROOT}/deploy/helm/axern" \
  --set-string 'node.memorySystemReserveBytes=1' \
  --set-string 'node.enrollment.existingSecret=enrollment-token' --set-string 'node.enrollment.nodes[0].nodeName=test-node' --set-string 'node.enrollment.nodes[0].nodeID=test-identity' \
  --set-string 'proxyEnv.HTTP_PROXY=http://host.docker.internal:18080' \
  --set-string 'proxyEnv.NO_PROXY=localhost\,127.0.0.1\,.svc')"
grep -Fq 'HTTP_PROXY: "http://host.docker.internal:18080"' <<<"${rendered}"
grep -Fq 'NO_PROXY: "localhost,127.0.0.1,.svc"' <<<"${rendered}"

echo "proxy_env_contract_ok=true"
