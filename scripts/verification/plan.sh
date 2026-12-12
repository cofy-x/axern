#!/usr/bin/env bash
set -Eeo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
base_ref=origin/main
head_ref=HEAD
paths_file=""
github_output=""
plan_only=false
all_heavy=false

usage() {
  cat <<'EOF'
Usage: scripts/verification/plan.sh [options]

Plan and run the host-safe verification affected by a change set.

Options:
  --base REF             Compare REF...HEAD (default: origin/main).
  --head REF             Compare BASE...REF (default: HEAD).
  --paths-file FILE      Classify newline-delimited repository paths instead of Git diff.
  --plan                 Print the plan without running commands.
  --github-output FILE   Append heavyweight scope outputs for GitHub Actions.
  --all-heavy            Require all heavyweight scopes (main/release validation).
  -h, --help             Show this help.

The fast plan never starts Compose, kind, privileged Linux, or qualification
workloads. Heavyweight scopes are consumed by CI; a reduced scope never counts
as release qualification evidence.
EOF
}

while (($# > 0)); do
  case "$1" in
    --base) (($# >= 2)) || { echo "--base requires a value" >&2; exit 2; }; base_ref=$2; shift 2 ;;
    --head) (($# >= 2)) || { echo "--head requires a value" >&2; exit 2; }; head_ref=$2; shift 2 ;;
    --paths-file) (($# >= 2)) || { echo "--paths-file requires a value" >&2; exit 2; }; paths_file=$2; shift 2 ;;
    --plan) plan_only=true; shift ;;
    --github-output) (($# >= 2)) || { echo "--github-output requires a value" >&2; exit 2; }; github_output=$2; shift 2 ;;
    --all-heavy) all_heavy=true; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done

cd "${ROOT_DIR}"
paths=()
if [[ -n "${paths_file}" ]]; then
  [[ -f "${paths_file}" ]] || { echo "paths file not found: ${paths_file}" >&2; exit 1; }
  while IFS= read -r path || [[ -n "${path}" ]]; do [[ -n "${path}" ]] && paths+=("${path}"); done <"${paths_file}"
else
  git rev-parse --verify "${base_ref}^{commit}" >/dev/null
  git rev-parse --verify "${head_ref}^{commit}" >/dev/null
  # Check the proposed source tree even when an earlier commit added the files.
  if [[ "${head_ref}" == HEAD ]]; then
    local_work=$(git ls-files --cached -- work/)
  else
    local_work=$(git ls-tree -r --name-only "${head_ref}" -- work/)
  fi
  if [[ -n "${local_work}" ]]; then
    printf 'Remove repository-local work/ files from the Git index or candidate commit:\n%s\n' "${local_work}" >&2
    exit 1
  fi
  # Removing a log in a later commit still publishes it with the branch.
  work_history=$(git log --full-history -m --no-renames --diff-filter=AMT --format= --name-only "${base_ref}..${head_ref}" -- work/)
  if [[ -n "${work_history}" ]]; then
    printf 'Remove repository-local work/ files from the proposed commit history:\n%s\n' "${work_history}" >&2
    exit 1
  fi
  # Process substitution hides a failed Git comparison from the calling shell.
  # Write the complete, NUL-delimited set before classifying any path.
  change_list=$(mktemp)
  trap 'rm -f -- "${change_list}"' EXIT
  python3 - "${base_ref}" "${head_ref}" >"${change_list}" <<'PY'
import subprocess
import sys

base, head = sys.argv[1:]
diff = ["git", "diff", "--no-renames", "--name-only", "-z"]
commands = [[*diff, f"{base}...{head}"]]
if head == "HEAD":
    commands.extend([diff, [*diff, "--cached"], ["git", "ls-files", "--others", "--exclude-standard", "-z"]])

paths = set()
for command in commands:
    data = subprocess.run(command, stdout=subprocess.PIPE)
    if data.returncode:
        sys.exit(data.returncode)
    paths.update(data.stdout.split(b"\0"))
for path in sorted(paths - {b""}):
    sys.stdout.buffer.write(path + b"\0")
PY
  while LC_ALL=C IFS= read -r -d '' path; do paths+=("${path}"); done <"${change_list}"
fi

docs=false docs_site=false proto=false root_go=false axnoded=false egressd=false bpfnet=false
sdk_fixtures=false typescript=false python=false broad=false network_policy_linux=false
release_contract=false agent_images=false native_release_only=true

for path in "${paths[@]}"; do
  # Workload-image tooling is independent of the Python SDK and host network
  # enforcement. Keep its host-safe contract checks in the owning directory.
  case "${path}" in
    images/agents/*|mk/agent-images.mk)
      agent_images=true
      native_release_only=false
      case "${path}" in *.md|*.mdx) docs=true ;; esac
      continue
      ;;
  esac
  case "${path}" in
    *.md|*.mdx)
      docs=true
      case "${path}" in apps/docs/*) docs_site=true ;; esac
      continue
      ;;
  esac
  # These paths check release evidence or prepare a disposable hosted guest.
  # Keep the broad local and release checks for them.
  case "${path}" in
    .github/workflows/native-provenance.yml|\
    scripts/release/native_delivery_notices.py|scripts/release/native_delivery_notices_test.py|\
    scripts/release/prepare-qualification-runner.sh|\
    scripts/release/qualification-receipt.py|scripts/release/qualification_receipt_test.py)
      broad=true
      release_contract=true
      continue
      ;;
  esac
  native_release_only=false
  # Select the checks owned by this path. A new component falls through to
  # the full host-safe gate even when its parent already contains known modules.
  case "${path}" in
    .x/*|docs/*) docs=true ;;
    apps/docs/*) docs=true; docs_site=true ;;
    sdk/contracts/*) sdk_fixtures=true; typescript=true; python=true ;;
    sdk/proto/*)
      proto=true; root_go=true; axnoded=true
      case "${path}" in sdk/proto/axern/private/*) ;; *) typescript=true; python=true ;; esac
      ;;
    sdk/go/gen/*) proto=true; root_go=true ;;
    sdk/python/src/axern/*|sdk/python/scripts/generate_proto.sh) proto=true; python=true ;;
    runtime/axnoded/internal/apipb/*|runtime/axnoded/Makefile) proto=true; axnoded=true ;;
    apps/cli/*|control/controld/*|gateway/gatewayd/*|lib/go/*|runtime/imagemgr/*|runtime/tunneld/*|sdk/go/*|go.work|go.work.sum) root_go=true ;;
    runtime/axnoded/*) axnoded=true ;;
    runtime/egressd/*) egressd=true ;;
    network/bpfnet/*) bpfnet=true ;;
    sdk/typescript/*|pnpm-workspace.yaml|pnpm-lock.yaml|package.json) typescript=true ;;
    sdk/python/*|pyproject.toml|uv.lock) python=true ;;
    VERSION) release_contract=true ;;
    *) broad=true ;;
  esac
  case "${path}" in */go.mod|*/go.sum) root_go=true ;; esac
  case "${path}" in *.ts|*.tsx|*.mts|*.cts) typescript=true ;; esac
  case "${path}" in *.py) python=true ;; esac
  case "${path}" in
    runtime/egressd/*|lib/go/networkpolicy/*|network/bpfnet/*|runtime/axnoded/cmd/network-policy-*|runtime/axnoded/cmd/verify-network-policy-*|runtime/axnoded/internal/egress/*|runtime/axnoded/internal/network/*|runtime/axnoded/internal/bpfnetstatus/*|runtime/axnoded/internal/nodeinventory/bpfnet_*|runtime/axnoded/internal/runtime/oci/spec_network.go|runtime/axnoded/internal/service/egress_*|runtime/axnoded/internal/service/network_policy_*|runtime/axnoded/internal/service/networking/*|runtime/axnoded/internal/service/allocation/egress_*|runtime/axnoded/scripts/qualification/*|sdk/proto/axern/private/runtime/egress/*|sdk/proto/axern/node/sandbox/v1/node.proto) network_policy_linux=true ;;
  esac
  case "${path}" in apps/cli/internal/localbundle/assets/images.list|.github/workflows/*|scripts/release/*|scripts/dev-env/docker-build-cache*|scripts/verification/*|scripts/verify-all.sh|scripts/verify-release.sh|scripts/grafana-assets-check.sh|scripts/helm-*-contract-check.sh|deploy/helm/*|deploy/images/*|mk/deploy.mk) release_contract=true ;; esac
done

if [[ "${broad}" == "true" && "${native_release_only}" == "false" ]]; then
  network_policy_linux=true
fi

if [[ "${all_heavy}" == "true" ]]; then
  network_policy_linux=true
  release_contract=true
fi

fast_groups=()
add_group() {
  local candidate=$1 existing
  for existing in "${fast_groups[@]}"; do [[ "${existing}" == "${candidate}" ]] && return; done
  fast_groups+=("${candidate}")
}

if [[ "${broad}" == "true" ]]; then
  add_group verify-fast-all
  [[ "${release_contract}" == "true" ]] && add_group release-contract
else
  [[ "${docs}" == "true" ]] && add_group docs
  [[ "${agent_images}" == "true" ]] && add_group agent-images
  [[ "${docs_site}" == "true" ]] && add_group docs-site
  [[ "${proto}" == "true" ]] && add_group proto
  if [[ "${root_go}" == true ]]; then
    add_group go
  elif [[ "${axnoded}" == true || "${egressd}" == true || "${bpfnet}" == true ]]; then
    add_group go-modules
  fi
  if [[ "${sdk_fixtures}" == true && "${root_go}" == false ]]; then add_group sdk-go; fi
  [[ "${axnoded}" == "true" ]] && add_group axnoded
  [[ "${egressd}" == "true" ]] && add_group egressd
  [[ "${bpfnet}" == "true" ]] && add_group bpfnet
  [[ "${typescript}" == "true" ]] && add_group typescript
  [[ "${python}" == "true" ]] && add_group python
  [[ "${release_contract}" == "true" ]] && add_group release-contract
fi

printf 'verification.paths=%s\n' "${#paths[@]}"
if ((${#fast_groups[@]} == 0)); then
  printf 'verification.fast=none\n'
else
  printf 'verification.fast=%s\n' "$(IFS=,; echo "${fast_groups[*]}")"
fi
printf 'verification.network_policy_linux=%s\n' "${network_policy_linux}"
printf 'verification.release_contract=%s\n' "${release_contract}"

if [[ -n "${github_output}" ]]; then
  {
    printf 'network_policy_linux=%s\n' "${network_policy_linux}"
    printf 'release_contract=%s\n' "${release_contract}"
  } >>"${github_output}"
fi

if [[ "${plan_only}" == "true" || ${#fast_groups[@]} -eq 0 ]]; then exit 0; fi

run() { printf '+'; printf ' %q' "$@"; printf '\n'; "$@"; }
for group in "${fast_groups[@]}"; do
  case "${group}" in
    verify-fast-all) run make verify-fast-all ;;
    docs) run make agent-doc-check ;;
    agent-images) run make agent-images-check ;;
    docs-site) run make docs-check ;;
    proto) run make -C sdk/proto lint; run make proto-generated-check ;;
    sdk-go) run make sdk-go-test ;;
    go-modules) run make go-check-module-graph ;;
    go) run make go-check-architecture; run make test-go; run make lint-go ;;
    axnoded)
      if [[ "${root_go}" != true ]]; then run make axnoded-check-architecture; fi
      run make -C runtime/axnoded test-host
      run make -C runtime/axnoded vet
      ;;
    egressd) run make egressd-verify ;;
    bpfnet) run make -C network/bpfnet test ;;
    typescript) run make test-ts; run make lint-ts ;;
    python) run make test-py; run make lint-py ;;
    release-contract) run make release-check ;;
    *) echo "internal error: unknown verification group ${group}" >&2; exit 1 ;;
  esac
done
