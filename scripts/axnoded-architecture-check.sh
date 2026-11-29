#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

source "$repo_root/scripts/verification/architecture.sh"

production_go=(-g '*.go' -g '!*_test.go')

check_empty \
	"allocation networking must not reintroduce node-global endpoint or DNAT state" \
	matches -n 'PortSpec|PORT_FORWARDING|SetupDNAT|CleanupDNAT|DnatRule|DNATRulesBucket' runtime/axnoded sdk/proto/axern/private/node sdk/proto/axern/control/common sdk/proto/axern/control/capability -g '*.go' -g '*.proto'

check_empty \
	"bpfnet must remain an egress-only dataplane" \
	matches -n 'UpsertService|DeleteService|service_map|rev_nat_map|localhost_(connect|getpeername|sock_release)' network/bpfnet -g '*.go' -g '*.c' -g '*.h'

expected_internal_packages='runtime/axnoded/internal/api
runtime/axnoded/internal/apipb
runtime/axnoded/internal/app
runtime/axnoded/internal/bpfnetstatus
runtime/axnoded/internal/cgroup
runtime/axnoded/internal/container
runtime/axnoded/internal/controlplane
runtime/axnoded/internal/egress
runtime/axnoded/internal/environmentcache
runtime/axnoded/internal/hostlinux
runtime/axnoded/internal/natbench
runtime/axnoded/internal/network
runtime/axnoded/internal/nodecapability
runtime/axnoded/internal/nodeinventory
runtime/axnoded/internal/nodestate
runtime/axnoded/internal/observability
runtime/axnoded/internal/resources
runtime/axnoded/internal/runtime
runtime/axnoded/internal/sandboxd
runtime/axnoded/internal/service
runtime/axnoded/internal/storetest
runtime/axnoded/internal/workspace'

check_output \
	"axnoded internal top-level packages must stay intentional" \
	"$expected_internal_packages" \
	source_children runtime/axnoded/internal

check_empty \
	"managed Workspace storage must not depend on lifecycle orchestration or transport" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(app|api|service|container|resources|environmentcache|runtime|controlplane)(/|")' runtime/axnoded/internal/workspace "${production_go[@]}"

expected_service_subpackages='runtime/axnoded/internal/service/allocation
runtime/axnoded/internal/service/allocationoutput
runtime/axnoded/internal/service/controlplane
runtime/axnoded/internal/service/networking
runtime/axnoded/internal/service/process
runtime/axnoded/internal/service/rootfssnapshot
runtime/axnoded/internal/service/sandboxaccess
runtime/axnoded/internal/service/sandboxcontrol
runtime/axnoded/internal/service/sandboxtarget
runtime/axnoded/internal/service/startplan'

check_output \
	"service subpackages must stay focused domain packages" \
	"$expected_service_subpackages" \
	source_children runtime/axnoded/internal/service

expected_cmd_packages='runtime/axnoded/cmd/axern-sandboxd
runtime/axnoded/cmd/axnoded
runtime/axnoded/cmd/dns-fixture
runtime/axnoded/cmd/dns-probe
runtime/axnoded/cmd/egress-probe
runtime/axnoded/cmd/internal
runtime/axnoded/cmd/memory-hog
runtime/axnoded/cmd/natbench-compare
runtime/axnoded/cmd/natbench-startup-matrix
runtime/axnoded/cmd/network-policy-fixture
runtime/axnoded/cmd/network-policy-probe
runtime/axnoded/cmd/protoc-gen-go-fieldpath
runtime/axnoded/cmd/verify-cli
runtime/axnoded/cmd/verify-egress
runtime/axnoded/cmd/verify-network-policy-qualification
runtime/axnoded/cmd/verify-sandboxd-oci
runtime/axnoded/cmd/verify-sandboxd-provider
runtime/axnoded/cmd/verify-smoke
runtime/axnoded/cmd/verify-startup'

check_output \
	"cmd packages must stay explicit executable entrypoints" \
	"$expected_cmd_packages" \
	source_children runtime/axnoded/cmd

expected_pkg_packages='runtime/axnoded/pkg/errord
runtime/axnoded/pkg/fileutil
runtime/axnoded/pkg/jsonutil
runtime/axnoded/pkg/queue
runtime/axnoded/pkg/truncindex'

check_output \
	"pkg packages must stay limited to reusable support utilities" \
	"$expected_pkg_packages" \
	source_children runtime/axnoded/pkg

check_empty \
	"daemon source must live in cmd/axnoded plus internal/app" \
	find runtime/axnoded -path '*/build/executable*' -print

check_empty \
	"runtime handlers must stay daemon-internal under internal/runtime" \
	find runtime/axnoded/pkg -maxdepth 1 -name runtime -print

check_empty \
	"metrics and tracing are axnoded observability adapters and must live under internal/observability" \
	find runtime/axnoded/pkg -maxdepth 1 -type d \( -name metrics -o -name trace \) -print

check_empty \
	"pkg production code must remain support-level and must not import axnoded internal packages" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/' runtime/axnoded/pkg "${production_go[@]}"

incorrect_runtime_imports() {
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/runtime"' runtime/axnoded/internal "${production_go[@]}" -g '!runtime/axnoded/internal/runtime/**' | matches -v 'runtimecore "github\.com/cofy-x/axern/runtime/axnoded/internal/runtime"'
}

check_empty \
	"imports of internal/runtime must use the runtimecore alias outside internal/runtime" \
	incorrect_runtime_imports

check_empty \
	"cmd/axnoded must remain a thin entrypoint over internal/app" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(api|service|container|resources|environmentcache|controlplane)(/|")' runtime/axnoded/cmd/axnoded "${production_go[@]}"

check_empty \
	"internal/app must not implement API handlers or sandbox lifecycle behavior" \
	matches -n 'func .*\(.*\) (CreateAllocation|DeleteAllocation|Exec|ExecStream|Wait|ListAllocations|ValidateAllocationTunnel|ForceTerminateAllocation|ForceCleanupAllocation|Start|Delete|Kill|PortForward)\(' runtime/axnoded/internal/app "${production_go[@]}"

check_empty \
	"API adapters must not import app or concrete low-level runtime packages" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(app|container|resources|environmentcache)(/|")' runtime/axnoded/internal/api "${production_go[@]}"

check_empty \
	"service layer must not import app or API adapters" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(app|api)(/|")' runtime/axnoded/internal/service "${production_go[@]}"

check_empty \
	"core runtime handlers must not import app, API adapters, or service orchestration" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(app|api|service)(/|")' runtime/axnoded/internal/runtime "${production_go[@]}"

check_empty \
	"observability must not depend on daemon composition, adapters, or lifecycle orchestration" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/(app|api|service|container|resources|environmentcache|runtime|controlplane)(/|")' runtime/axnoded/internal/observability "${production_go[@]}"

check_empty \
	"maintained runtime code must not use cross-package type aliases" \
	matches -n '^type[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=' runtime/axnoded/internal runtime/axnoded/pkg "${production_go[@]}" -g '!runtime/axnoded/internal/apipb/**'

check_empty \
	"maintained runtime code must not re-export functions as var bridges" \
	matches -n '^var[[:space:]]+[A-Z][A-Za-z0-9_]*[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*[[:space:]]*$' runtime/axnoded/internal runtime/axnoded/pkg "${production_go[@]}" -g '!runtime/axnoded/internal/apipb/**'

check_empty \
	"maintained runtime code should not use catch-all helper, util, or types files" \
	find runtime/axnoded/internal -type f ! -name '*_test.go' \( -name '*helper*.go' -o -name '*helpers*.go' -o -name util.go -o -name utils.go -o -name types.go \) -print

check_empty \
	"generated empty test-case placeholders must be replaced with real tests or removed" \
	matches -n 'TODO: Add test cases' runtime/axnoded -g '*.go' -g '!vendor/**'

check_empty \
	"test doubles must not live in maintained production code" \
	find runtime/axnoded/internal runtime/axnoded/pkg -type f ! -name '*_test.go' ! -path 'runtime/axnoded/internal/*test/*' ! -path 'runtime/axnoded/internal/*/*test/*' \( -name '*mock*.go' -o -name '*fake*.go' \) -print

check_empty \
	"production code must not import test support packages" \
	matches -n '"github\.com/cofy-x/axern/runtime/axnoded/internal/.*/[^/"]*test(/|")' runtime/axnoded/internal "${production_go[@]}"

finish_checks
