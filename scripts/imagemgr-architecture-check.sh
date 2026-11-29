#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

source "$repo_root/scripts/verification/architecture.sh"

production_go=(-g '*.go' -g '!*_test.go')

expected_top_level='runtime/imagemgr/api
runtime/imagemgr/cmd
runtime/imagemgr/configs
runtime/imagemgr/docs
runtime/imagemgr/internal
runtime/imagemgr/oci
runtime/imagemgr/pkg'

check_output \
	"top-level imagemgr packages must stay intentional" \
	"$expected_top_level" \
	directories runtime/imagemgr

expected_cmd_packages='runtime/imagemgr/cmd/imagemgr'

check_output \
	"cmd packages must stay explicit executable entrypoints" \
	"$expected_cmd_packages" \
	directories runtime/imagemgr/cmd

expected_internal_packages='runtime/imagemgr/internal/app
runtime/imagemgr/internal/mountstore
runtime/imagemgr/internal/observability
runtime/imagemgr/internal/rootfssupport'

check_output \
	"internal packages must stay limited to app wiring, daemon-owned adapters, and imagemgr-private rootfs helpers" \
	"$expected_internal_packages" \
	directories runtime/imagemgr/internal

expected_pkg_packages='runtime/imagemgr/pkg/asynclog
runtime/imagemgr/pkg/diskusage
runtime/imagemgr/pkg/imageregistry
runtime/imagemgr/pkg/registryauth'

check_output \
	"pkg packages must stay limited to support utilities and registry helpers" \
	"$expected_pkg_packages" \
	directories runtime/imagemgr/pkg

check_empty \
	"daemon source must live in cmd/imagemgr plus internal/app" \
	find runtime/imagemgr -maxdepth 1 -name '*.go' -print

if ! rg -n 'go build -o /out/imagemgr ./cmd/imagemgr' deploy/images/lib/node-runtime-base.Dockerfile >/dev/null; then
    printf '%s: %s\n' "$architecture_check" 'container imagemgr build must target cmd/imagemgr' >&2
    fail=1
fi

check_empty \
	"imagemgr build commands must not target the module root" \
	matches -n 'go build[^\n]*(/out/imagemgr|bin/imagemgr|../../bin/imagemgr)[^\n]*(\s\.(\s|;|&&|$)|runtime/imagemgr\s*$)' deploy mk scripts runtime/imagemgr -g '*.Dockerfile' -g 'Dockerfile' -g '*.mk' -g '*.sh' -g '*.md'

check_empty \
	"imagemgr run examples must not target the module root" \
	matches -n 'go run \.(\s|$)' runtime/imagemgr deploy mk scripts -g '*.Dockerfile' -g 'Dockerfile' -g '*.mk' -g '*.sh' -g '*.md'

check_empty \
	"cmd/imagemgr must remain a thin entrypoint over internal/app" \
	matches -n '"github\.com/cofy-x/axern/runtime/imagemgr/(api|oci|pkg)(/|")' runtime/imagemgr/cmd/imagemgr "${production_go[@]}"

check_empty \
	"API package must not import daemon composition root" \
	matches -n '"github\.com/cofy-x/axern/runtime/imagemgr/internal/app(/|")' runtime/imagemgr/api "${production_go[@]}"

check_empty \
	"API, app, cmd, and support packages must not open BoltDB directly" \
	matches -n '"go\.etcd\.io/bbolt"' runtime/imagemgr/api runtime/imagemgr/internal/app runtime/imagemgr/cmd runtime/imagemgr/pkg "${production_go[@]}"

check_empty \
	"domain packages must not import API adapters or daemon composition root" \
	matches -n '"github\.com/cofy-x/axern/runtime/imagemgr/(api|internal/app)(/|")' runtime/imagemgr/oci "${production_go[@]}"

check_empty \
	"pkg production code must remain support-level and must not import daemon internals" \
	matches -n '"github\.com/cofy-x/axern/runtime/imagemgr/internal/' runtime/imagemgr/pkg "${production_go[@]}"

check_empty \
	"maintained imagemgr code must not use cross-package type aliases" \
	matches -n '^type[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=' runtime/imagemgr "${production_go[@]}"

check_empty \
	"maintained imagemgr code must not re-export functions as var bridges" \
	matches -n '^var[[:space:]]+[A-Z][A-Za-z0-9_]*[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*[[:space:]]*$' runtime/imagemgr "${production_go[@]}"

check_empty \
	"generated empty test-case placeholders must be replaced with real tests or removed" \
	matches -n 'TODO: Add test cases' runtime/imagemgr -g '*.go' -g '!vendor/**'

finish_checks
