#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

source "$repo_root/scripts/verification/architecture.sh"

production_go=(-g '*.go' -g '!*_test.go')

expected_internal_packages='gateway/gatewayd/internal/adapters
gateway/gatewayd/internal/api
gateway/gatewayd/internal/app
gateway/gatewayd/internal/application
gateway/gatewayd/internal/auth
gateway/gatewayd/internal/config
gateway/gatewayd/internal/kernel
gateway/gatewayd/internal/observability'

check_output \
	"gatewayd internal top-level packages must stay intentional" \
	"$expected_internal_packages" \
	source_children gateway/gatewayd/internal

expected_application_packages='gateway/gatewayd/internal/application/terminal'

check_output \
	"application packages must be explicit gateway use-case domains" \
	"$expected_application_packages" \
	source_children gateway/gatewayd/internal/application

expected_adapter_packages='gateway/gatewayd/internal/adapters/controlplane
gateway/gatewayd/internal/adapters/nodebridge'

check_output \
	"adapter packages must be explicit external integration points" \
	"$expected_adapter_packages" \
	source_children gateway/gatewayd/internal/adapters

expected_kernel_packages='gateway/gatewayd/internal/kernel/nodebridge'

check_output \
	"kernel packages must stay focused on gateway capability contracts" \
	"$expected_kernel_packages" \
	source_children gateway/gatewayd/internal/kernel

expected_api_packages='gateway/gatewayd/internal/api/control
gateway/gatewayd/internal/api/http
gateway/gatewayd/internal/api/node
gateway/gatewayd/internal/api/ssh
gateway/gatewayd/internal/api/tunnel'

check_output \
	"api packages must be explicit protocol adapters" \
	"$expected_api_packages" \
	source_children gateway/gatewayd/internal/api

expected_http_adapter_packages=''

check_output \
	"HTTP adapter subpackages must stay intentional" \
	"$expected_http_adapter_packages" \
	source_children gateway/gatewayd/internal/api/http

check_empty \
	"application production code must not import api, app, or concrete adapters" \
	matches -n '"github\.com/cofy-x/axern/gateway/gatewayd/internal/(api|app|adapters)(/|")' gateway/gatewayd/internal/application "${production_go[@]}"

check_empty \
	"kernel production code must not import outer layers or adapters" \
	matches -n '"github\.com/cofy-x/axern/gateway/gatewayd/internal/(api|application|app|adapters|observability|config|auth)(/|")' gateway/gatewayd/internal/kernel "${production_go[@]}"

check_empty \
	"adapters production code must not import api, application, app, config, auth, or observability" \
	matches -n '"github\.com/cofy-x/axern/gateway/gatewayd/internal/(api|application|app|config|auth|observability)(/|")' gateway/gatewayd/internal/adapters "${production_go[@]}"

check_empty \
	"api production code must not import concrete adapters or app" \
	matches -n '"github\.com/cofy-x/axern/gateway/gatewayd/internal/(adapters|app)(/|")' gateway/gatewayd/internal/api "${production_go[@]}"

check_empty \
	"support packages must not import gateway layers or concrete adapters" \
	matches -n '"github\.com/cofy-x/axern/gateway/gatewayd/internal/(api|application|app|adapters)(/|")' gateway/gatewayd/internal/auth gateway/gatewayd/internal/config gateway/gatewayd/internal/observability "${production_go[@]}"

check_empty \
	"HTTP URL path parsing must stay in the HTTP adapter" \
	matches -n 'ParseServicePath|parseServicePath|RewriteRequestPath|rewriteRequestPath' gateway/gatewayd/internal/application gateway/gatewayd/internal/kernel gateway/gatewayd/internal/adapters -g '*.go'

check_empty \
	"gatewayd must not use package-level type aliases" \
	matches -n '^type[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=' gateway/gatewayd/internal -g '*.go'

check_empty \
	"gatewayd must not re-export functions through var bridges" \
	matches -n '^var[[:space:]]+[A-Z][A-Za-z0-9_]*[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_]*\.' gateway/gatewayd/internal -g '*.go'

check_empty \
	"gatewayd constructors must stay single-purpose, without New...With... variants" \
	matches -n 'func[[:space:]]+New[A-Za-z0-9_]*With[A-Za-z0-9_]+' gateway/gatewayd/internal -g '*.go'

check_empty \
	"gatewayd must not contain aliases.go files" \
	find gateway/gatewayd/internal -name aliases.go -print

check_empty \
	"gatewayd should not contain catch-all helper files" \
	find gateway/gatewayd/internal \( -name helpers.go -o -name helper.go -o -name utils.go \) -print

check_empty \
	"public NodeSandbox protobuf messages must not expose internal execution lease credentials" \
	matches -n 'execution_lease_token' sdk/proto/axern/node/sandbox/v1/node.proto

finish_checks
