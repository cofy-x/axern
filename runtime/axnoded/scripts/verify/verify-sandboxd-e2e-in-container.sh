#!/usr/bin/env bash
set -euo pipefail

cd /workspace/runtime/axnoded

tmpdir="$(mktemp -d /tmp/axern-sandboxd-e2e.XXXXXX)"
cleanup() {
  if [ -n "${daemon_pid:-}" ]; then
    kill -KILL "${daemon_pid}" >/dev/null 2>&1 || true
    wait "${daemon_pid}" >/dev/null 2>&1 || true
  fi
  rm -rf "${tmpdir}"
}
trap cleanup EXIT

go test ./cmd/axern-sandboxd/...
CGO_ENABLED=0 go build -o "${tmpdir}/axern-sandboxd" ./cmd/axern-sandboxd

cat >"${tmpdir}/unixget.go" <<'GO'
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 3 || len(os.Args) > 5 {
		fmt.Fprintln(os.Stderr, "usage: unixget <socket> <path> [method] [body]")
		os.Exit(2)
	}
	socketPath := os.Args[1]
	requestPath := os.Args[2]
	method := http.MethodGet
	if len(os.Args) >= 4 {
		method = os.Args[3]
	}
	var requestBody io.Reader
	if len(os.Args) == 5 {
		requestBody = strings.NewReader(os.Args[4])
	}
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		},
	}
	req, err := http.NewRequest(method, "http://unix"+requestPath, requestBody)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%d\n%s", resp.StatusCode, responseBody)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		os.Exit(1)
	}
}
GO

http_client="${tmpdir}/unixhttp"
go build -o "${http_client}" "${tmpdir}/unixget.go"
socket_path="${tmpdir}/sandboxd.sock"

start_daemon() {
  "${tmpdir}/axern-sandboxd" --socket "${socket_path}" "$@" &
  daemon_pid=$!
  local deadline=$((SECONDS + 10))
  until [[ -S "${socket_path}" ]]; do
    if ! kill -0 "${daemon_pid}" 2>/dev/null || (( SECONDS >= deadline )); then
      echo "sandboxd did not open ${socket_path}" >&2
      return 1
    fi
    sleep 0.05
  done
}

stop_daemon() {
  local expected="$1" code=0 deadline=$((SECONDS + 10))
  kill -TERM "${daemon_pid}"
  while kill -0 "${daemon_pid}" 2>/dev/null; do
    if (( SECONDS >= deadline )); then
      echo "sandboxd did not stop after SIGTERM" >&2
      return 1
    fi
    sleep 0.05
  done
  wait "${daemon_pid}" || code=$?
  daemon_pid=""
  if [[ "${code}" != "${expected}" ]]; then
    echo "sandboxd exited with ${code}, expected ${expected}" >&2
    return 1
  fi
}

assert_get_contains() {
  local path="$1" expected="$2"
  local output
  output="$("${http_client}" "${socket_path}" "${path}")"
  grep -Fq "${expected}" <<<"${output}" || {
    echo "expected ${path} output to contain ${expected}" >&2
    echo "${output}" >&2
    exit 1
  }
}

assert_retained_exit() {
  local entrypoint="$1" expected="$2" state="$3" result repeated
  start_daemon --entrypoint-json "${entrypoint}"
  result="$("${http_client}" "${socket_path}" /workload/wait POST)"
  if ! grep -Eq '"exitCode":'"${expected}"'[,}]' <<<"${result}"; then
    echo "unexpected workload result: ${result}" >&2
    return 1
  fi
  assert_get_contains /status "\"state\":\"${state}\""
  repeated="$("${http_client}" "${socket_path}" /workload/wait POST)"
  if [[ "${repeated}" != "${result}" ]]; then
    echo "workload result changed on repeated wait: ${result} -> ${repeated}" >&2
    return 1
  fi
  stop_daemon "${expected}"
}

start_daemon
assert_get_contains /healthz '"status":"ok"'
assert_get_contains /readyz '"ready":true'
assert_get_contains /capabilities '"protocolVersion":1'
assert_get_contains /capabilities '"supervisor"'
assert_get_contains /capabilities '"providers"'
assert_get_contains /capabilities '"name":"computer_use"'
assert_get_contains /capabilities '"available":false'
assert_get_contains /diagnostics '"providerSummary"'
assert_get_contains /diagnostics '"processSummary"'
assert_get_contains '/diagnostics?detail=full' '"mounts"'
assert_get_contains '/diagnostics?detail=full' '"ports"'
assert_get_contains '/diagnostics?detail=full' '"fileLimits"'
assert_get_contains '/diagnostics?detail=full' '"computerUse"'
assert_get_contains /status '"state":"not_started"'
if invalid="$("${http_client}" "${socket_path}" /processes POST '{"args":["/bin/true"],"unexpected":true}')"; then
  echo "sandboxd accepted an unknown process field" >&2
  exit 1
fi
if [[ "${invalid%%$'\n'*}" != 400 ]]; then
  echo "unexpected invalid process response: ${invalid}" >&2
  exit 1
fi
stop_daemon 0

entrypoint_exit7="${tmpdir}/exit7.json"
printf '{"args":["/bin/sh","-c","exit 7"]}\n' >"${entrypoint_exit7}"
assert_retained_exit "${entrypoint_exit7}" 7 exited

entrypoint_missing="${tmpdir}/missing.json"
printf '{"args":["/tmp/axern-sandboxd-missing-binary"]}\n' >"${entrypoint_missing}"
assert_retained_exit "${entrypoint_missing}" 127 failed

entrypoint_signal="${tmpdir}/signal.json"
printf '{"args":["/bin/sh","-c","while true; do sleep 1; done"]}\n' >"${entrypoint_signal}"
start_daemon --entrypoint-json "${entrypoint_signal}"
deadline=$((SECONDS + 10))
until "${http_client}" "${socket_path}" /status | grep -q '"state":"running"'; do
  if (( SECONDS >= deadline )); then
    echo "signal test workload did not reach running" >&2
    exit 1
  fi
  sleep 0.05
done
stop_daemon 143

entrypoint_fast="${tmpdir}/fast.json"
printf '{"args":["/bin/sh","-c","exit 23"]}\n' >"${entrypoint_fast}"
for _ in $(seq 1 25); do
  assert_retained_exit "${entrypoint_fast}" 23 exited
done

echo "verify_sandboxd_e2e_ok=true"
