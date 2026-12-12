#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PLAN="${ROOT_DIR}/scripts/verification/plan.sh"
work_dir=$(mktemp -d)
trap 'rm -rf "${work_dir}"' EXIT

assert_plan() {
  local name=$1 path=$2 expected_fast=$3 expected_network=$4 expected_release=${5:-false}
  local paths_file="${work_dir}/${name}.paths" output_file="${work_dir}/${name}.out"
  printf '%s\n' "${path}" >"${paths_file}"
  "${PLAN}" --paths-file "${paths_file}" --plan >"${output_file}"
  grep -Fx "verification.fast=${expected_fast}" "${output_file}" >/dev/null
  grep -Fx "verification.network_policy_linux=${expected_network}" "${output_file}" >/dev/null
  grep -Fx "verification.release_contract=${expected_release}" "${output_file}" >/dev/null
}

assert_plan docs docs/architecture/runtime-architecture.md docs false
assert_plan egress runtime/egressd/internal/enforcement/nft.go go-modules,egressd true
assert_plan axnoded-volume runtime/axnoded/internal/volume/store.go go-modules,axnoded false
assert_plan migration control/controld/internal/postgres/migrations/000005_example.sql go false
assert_plan agent-dockerfile images/agents/Dockerfile agent-images false
assert_plan agent-python images/agents/build.py agent-images false
assert_plan agent-lock images/agents/versions.lock.json agent-images false
assert_plan agent-tests images/agents/test_images.py agent-images false
assert_plan agent-docs images/agents/README.md docs,agent-images false
assert_plan agent-make mk/agent-images.mk agent-images false
assert_plan python-sdk sdk/python/src/axern_sdk/client.py python false
assert_plan sdk-fixtures sdk/contracts/v1/resources.json sdk-go,typescript,python false
assert_plan sdk-fixtures-with-go $'sdk/contracts/v1/resources.json\nsdk/go/resources.go' go,typescript,python false
assert_plan unknown-image images/unknown/build.py verify-fast-all true
assert_plan unknown-runtime runtime/future/manifest.json verify-fast-all true
assert_plan mixed-unknown $'sdk/python/src/axern_sdk/client.py\nsdk/future/contract.json' verify-fast-all true
assert_plan public-proto sdk/proto/axern/control/workspace/v1/workspace.proto proto,go,axnoded,typescript,python false
assert_plan private-proto sdk/proto/axern/private/control/node/v1/node.proto proto,go,axnoded false
assert_plan node-schema runtime/axnoded/internal/apipb/v1/process.proto proto,go-modules,axnoded false
assert_plan node-generator runtime/axnoded/Makefile proto,go-modules,axnoded false
assert_plan go-generated sdk/go/gen/axern/control/run/v1/run.pb.go proto,go false
assert_plan python-generator sdk/python/scripts/generate_proto.sh proto,python false
assert_plan python-generated sdk/python/src/axern/control/run/v1/run_pb2.py proto,python false
assert_plan classifier scripts/verification/plan.sh verify-fast-all,release-contract true true
assert_plan classifier-test scripts/verification/plan-test.sh verify-fast-all,release-contract true true
assert_plan release-workflow .github/workflows/release.yml verify-fast-all,release-contract true true
assert_plan post-merge-workflow .github/workflows/post-merge-full.yml verify-fast-all,release-contract true true
assert_plan ci-workflow .github/workflows/ci.yml verify-fast-all,release-contract true true
assert_plan image-inventory apps/cli/internal/localbundle/assets/images.list go,release-contract false true
assert_plan grafana-dashboard deploy/helm/axern/files/grafana/dashboards/axern-core.json verify-fast-all,release-contract true true
assert_plan grafana-check scripts/grafana-assets-check.sh verify-fast-all,release-contract true true
assert_plan helm-observability-check scripts/helm-observability-contract-check.sh verify-fast-all,release-contract true true
assert_plan build-cache scripts/dev-env/docker-build-cache.sh verify-fast-all,release-contract true true
assert_plan full-gate scripts/verify-all.sh verify-fast-all,release-contract true true
assert_plan release-gate scripts/verify-release.sh verify-fast-all,release-contract true true
assert_plan native-notices $'deploy/standalone/README.md\nscripts/release/native_delivery_notices.py\nscripts/release/native_delivery_notices_test.py' verify-fast-all,release-contract false true
assert_plan native-attestation $'.github/workflows/native-provenance.yml\ndeploy/standalone/README.md' verify-fast-all,release-contract false true
assert_plan native-host-prep $'.github/workflows/native-provenance.yml\nscripts/release/prepare-qualification-runner.sh' verify-fast-all,release-contract false true
assert_plan native-receipt $'scripts/release/qualification-receipt.py\nscripts/release/qualification_receipt_test.py' verify-fast-all,release-contract false true
assert_plan native-mixed-network $'.github/workflows/native-provenance.yml\nruntime/axnoded/internal/network/network.go' verify-fast-all,release-contract true true
assert_plan native-mixed-sdk $'.github/workflows/native-provenance.yml\nsdk/python/src/axern_sdk/client.py' verify-fast-all,release-contract true true
assert_plan native-mixed-agent $'.github/workflows/native-provenance.yml\nimages/agents/Dockerfile' verify-fast-all,release-contract true true
assert_plan native-general-script scripts/release/build-native-archive.sh verify-fast-all,release-contract true true

printf '%s' 'sdk/contracts/v1/resources.json' >"${work_dir}/last.path"
"${PLAN}" --paths-file "${work_dir}/last.path" --plan >"${work_dir}/last.out"
grep -Fxq 'verification.fast=sdk-go,typescript,python' "${work_dir}/last.out"

# A deleted file no longer exists for the classifier to inspect. Exercise real
# Git history, index and working-tree diffs separately, without a paths fixture
# or resetting any checkout. Planner output stays outside each temporary repo.
for state in committed staged unstaged; do
  fixture="${work_dir}/deletion-${state}"
  mkdir -p "${fixture}/scripts/verification" "${fixture}/runtime/axnoded/internal/network"
  cp "${PLAN}" "${fixture}/scripts/verification/plan.sh"
  source_path=runtime/axnoded/internal/network/deletion.go
  printf 'package network\n' >"${fixture}/${source_path}"
  git -C "${fixture}" init --quiet
  git -C "${fixture}" config user.name 'Axern Verification Fixture'
  git -C "${fixture}" config user.email 'verification@example.invalid'
  git -C "${fixture}" config commit.gpgsign false
  git -C "${fixture}" config core.hooksPath /dev/null
  git -C "${fixture}" add .
  git -C "${fixture}" commit --quiet -m 'fixture baseline'
  base="$(git -C "${fixture}" rev-parse HEAD)"
  if [[ "${state}" == unstaged ]]; then
    rm "${fixture}/${source_path}"
  else
    git -C "${fixture}" rm --quiet "${source_path}"
    if [[ "${state}" == committed ]]; then
      git -C "${fixture}" commit --quiet -m 'delete network source'
    fi
  fi
  output="${work_dir}/deletion-${state}.out"
  heavy="${work_dir}/deletion-${state}.github"
  bash "${fixture}/scripts/verification/plan.sh" --base "${base}" --plan --github-output "${heavy}" >"${output}"
  grep -Fx 'verification.paths=1' "${output}" >/dev/null
  grep -Fx 'verification.fast=go-modules,axnoded' "${output}" >/dev/null
  grep -Fx 'verification.network_policy_linux=true' "${output}" >/dev/null
  grep -Fx 'verification.release_contract=false' "${output}" >/dev/null
  grep -Fx 'network_policy_linux=true' "${heavy}" >/dev/null
done

# Ignored logs stay local. A forced addition fails for both the index and an
# explicit revision. Deleting it later still exposes the original commit.
fixture="${work_dir}/deletion-staged"
mkdir -p "${fixture}/work"
printf '/work/\n' >"${fixture}/.gitignore"
touch "${fixture}/work/verify.log"
base=$(git -C "${fixture}" rev-parse HEAD)
planner="${fixture}/scripts/verification/plan.sh"
bash "${planner}" --base "${base}" --plan >/dev/null
git -C "${fixture}" add -f work/verify.log
assert_work_rejected() {
  if bash "${planner}" --base "${base}" --plan "$@" >"${work_dir}/scratch.out" 2>&1; then
    echo 'planner accepted tracked verification output' >&2
    exit 1
  fi
  grep -Fxq 'work/verify.log' "${work_dir}/scratch.out"
}
assert_work_rejected
git -C "${fixture}" commit --quiet -m 'fixture with tracked scratch file'
revision=$(git -C "${fixture}" rev-parse HEAD)
git -C "${fixture}" rm --cached --quiet work/verify.log
assert_work_rejected --head "${revision}"
git -C "${fixture}" commit --quiet -m 'remove scratch file'
assert_work_rejected
# A cleanup of a file already published on the base is a valid change.
bash "${planner}" --base "${revision}" --plan >/dev/null

# Git can report only the destination name by default. A move from data-plane
# code to a scoped path still needs the data-plane gate.
fixture="${work_dir}/deletion-committed"
source_path=runtime/axnoded/internal/network/rename.go
release_path=scripts/release/native_delivery_notices.py
git -C "${fixture}" config diff.renames true
mkdir -p "${fixture}/$(dirname "${source_path}")" "${fixture}/scripts/release"
printf 'package network\n' >"${fixture}/${source_path}"
git -C "${fixture}" add "${source_path}"
git -C "${fixture}" commit --quiet -m 'add network source'
base="$(git -C "${fixture}" rev-parse HEAD)"
mv "${fixture}/${source_path}" "${fixture}/${release_path}"
for state in unstaged staged committed; do
  case "${state}" in
    staged) git -C "${fixture}" add -A -- "${source_path}" "${release_path}" ;;
    committed) git -C "${fixture}" commit --quiet -m 'move network source to a scoped path' ;;
  esac
  output="${work_dir}/rename-${state}.out"
  bash "${fixture}/scripts/verification/plan.sh" --base "${base}" --plan >"${output}"
  grep -Fx 'verification.paths=2' "${output}" >/dev/null
  grep -Fx 'verification.network_policy_linux=true' "${output}" >/dev/null
  grep -Fx 'verification.release_contract=true' "${output}" >/dev/null
done

# Preserve the owning directory when a Git path needs quoting, and classify
# type changes (for example replacing a tracked source file with a symlink).
fixture="${work_dir}/deletion-unstaged"
source_path=$'runtime/axnoded/internal/network/line\nbreak-\302'
printf 'package network\n' >"${fixture}/${source_path}"
git -C "${fixture}" add -- "${source_path}"
git -C "${fixture}" commit --quiet -am 'record path with newline'
base=$(git -C "${fixture}" rev-parse HEAD)
rm "${fixture}/${source_path}"
ln -s target.go "${fixture}/${source_path}"
bash "${fixture}/scripts/verification/plan.sh" --base "${base}" --plan >"${work_dir}/type.out"
grep -Fxq 'verification.paths=1' "${work_dir}/type.out"
grep -Fxq 'verification.fast=go-modules,axnoded' "${work_dir}/type.out"
grep -Fxq 'verification.network_policy_linux=true' "${work_dir}/type.out"

# Valid refs can have no merge base (including an incomplete shallow fetch).
# Losing the comparison must stop before declaring any verification scope.
other=$(git -C "${fixture}" -c commit.gpgsign=false commit-tree 'HEAD^{tree}' -m 'independent history')
if bash "${fixture}/scripts/verification/plan.sh" --base "${other}" --plan >"${work_dir}/no-base.out" 2>&1; then
  echo 'planner accepted unrelated histories as a change set' >&2
  exit 1
fi
if grep -q '^verification.fast=' "${work_dir}/no-base.out"; then
  echo 'planner emitted a scope for a failed comparison' >&2
  exit 1
fi

# Execute the actual group selection with an inert make function. This catches
# a planner which prints the right scope but runs SDK or Docker checks anyway.
make() { printf 'mock_make=%s\n' "$*"; }
export -f make
printf '%s\n' runtime/axnoded/internal/service/service.go >"${work_dir}/go.paths"
"${PLAN}" --paths-file "${work_dir}/go.paths" >"${work_dir}/go.out"
grep -Fxq 'mock_make=go-check-module-graph' "${work_dir}/go.out"
grep -Fxq 'mock_make=axnoded-check-architecture' "${work_dir}/go.out"
printf '%s\n' control/controld/internal/postgres/store.go >>"${work_dir}/go.paths"
"${PLAN}" --paths-file "${work_dir}/go.paths" >"${work_dir}/go.out"
grep -Fxq 'mock_make=go-check-architecture' "${work_dir}/go.out"
if grep -Eq '^mock_make=(axnoded-check-architecture|go-check-module-graph)$' "${work_dir}/go.out"; then
  echo 'node boundary check ran twice' >&2
  exit 1
fi
printf '%s\n' images/agents/build.py >"${work_dir}/agent-execution.paths"
"${PLAN}" --paths-file "${work_dir}/agent-execution.paths" >"${work_dir}/agent-execution.out"
grep -Fx 'mock_make=agent-images-check' "${work_dir}/agent-execution.out" >/dev/null
if grep -Eq '^mock_make=.*(test-py|lint-py|agent-images-smoke|verify-fast-all)' "${work_dir}/agent-execution.out"; then
  echo 'workload image checks escaped their host-safe owner' >&2
  exit 1
fi

# Broad plans must include the race and vet checks selected for egressd alone.
command make --no-print-directory -s -C "${ROOT_DIR}" verify-fast-all MAKE=echo >"${work_dir}/broad.out"
grep -Fxq 'egressd-verify' "${work_dir}/broad.out"

# Execute the Make wrappers with an inert interpreter to verify their argv
# boundary. Spaces and shell punctuation in caller paths must stay data.
cat >"${work_dir}/mock python" <<'PY'
#!/usr/bin/env python3
import json
import os
import sys
with open(os.environ["AGENT_MAKE_RECEIPT"], "a") as receipt:
    receipt.write(json.dumps(sys.argv[1:]) + "\n")
PY
chmod +x "${work_dir}/mock python"
export AGENT_MAKE_RECEIPT="${work_dir}/agent-make.jsonl"
command make --no-print-directory -s -C "${ROOT_DIR}" agent-images agent-images-check agent-images-smoke \
  "AGENT_IMAGE_PYTHON=${work_dir}/mock python" \
  'AGENT_IMAGE_TAG_PREFIX=registry.example.test/team;echo' \
  'AGENT_IMAGE_TAG_SUFFIX=contract' \
  "AGENT_IMAGE_CACHE_DIR=${work_dir}/cache with spaces" \
  "AGENT_IMAGE_DOCKER_CONFIG=${work_dir}/docker with spaces" \
  "AGENT_IMAGE_OUTPUT_DIR=${work_dir}/output with spaces"
python3 - "${ROOT_DIR}" "${work_dir}" <<'PY'
import json
import pathlib
import sys
root, scratch = map(pathlib.Path, sys.argv[1:])
build, check, smoke = [json.loads(line) for line in (scratch / "agent-make.jsonl").read_text().splitlines()]
common = ["--targets", "base,toolchain,claude-code,codex", "--tag-prefix",
          "registry.example.test/team;echo", "--tag-suffix", "contract"]
paths = ["--docker-config", str(scratch / "docker with spaces"),
         "--output-dir", str(scratch / "output with spaces")]
assert build == [str(root / "images/agents/build.py"), *common,
                 "--cache-dir", str(scratch / "cache with spaces"), *paths], build
assert check == [str(root / "images/agents/check.py")], check
assert smoke == [str(root / "images/agents/smoke.py"), *common, *paths], smoke
PY

github_output="${work_dir}/github.out"
paths_file="${work_dir}/empty.paths"
: >"${paths_file}"
"${PLAN}" --paths-file "${paths_file}" --plan --all-heavy --github-output "${github_output}" >/dev/null
grep -Fx 'network_policy_linux=true' "${github_output}" >/dev/null
grep -Fx 'release_contract=true' "${github_output}" >/dev/null
"${PLAN}" --paths-file "${work_dir}/native-host-prep.paths" --plan --all-heavy >"${work_dir}/native-all-heavy.out"
grep -Fx 'verification.network_policy_linux=true' "${work_dir}/native-all-heavy.out" >/dev/null
grep -Fx 'verification.release_contract=true' "${work_dir}/native-all-heavy.out" >/dev/null

printf 'verification_plan_contract_ok=true\n'
