#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GENERATED_PATHS=(
  "sdk/go/gen"
  "internal/proto/gen"
  "sdk/python/src/axern"
  "runtime/axnoded/internal/apipb"
)

cd "${ROOT_DIR}"

if rg -n 'PortSpec|PortProtocol|PORT_FORWARDING|repeated PortSpec|^[[:space:]]*reserved[[:space:]]' \
	sdk/proto/axern/control/common/v1/common.proto \
	sdk/proto/axern/control/capability/v1/capability.proto \
	sdk/proto/axern/private/node/lifecycle/v1/lifecycle.proto \
	runtime/axnoded/internal/apipb/v1/lifecycle.proto; then
	echo "execution contracts must not reintroduce host-port publication or transition-only field reservations" >&2
	exit 1
fi

if rg -n 'execution_lease_token' sdk/proto/axern/node/sandbox/v1/node.proto; then
	echo "public NodeSandbox protobuf messages must not expose internal execution lease credentials" >&2
	exit 1
fi

if awk '/message EnvironmentImageSource/{inside=1} inside{print} inside && /^}/{exit}' sdk/proto/axern/control/environment/v1/environment.proto | rg -n 'digest'; then
	echo "Environment image source must not duplicate the resolved OCI digest" >&2
	exit 1
fi

if awk '/message Environment \{/{inside=1} inside{print} inside && /^}/{exit}' sdk/proto/axern/control/environment/v1/environment.proto | rg -n 'deleted_at'; then
	echo "Environment must use physical deletion rather than a public tombstone" >&2
	exit 1
fi

if awk '/message ListFilter \{/{inside=1} inside{print} inside && /^}/{exit}' sdk/proto/axern/control/environment/v1/environment.proto | rg -n 'include_deleted'; then
	echo "Environment list must not expose the removed tombstone filter" >&2
	exit 1
fi

run_message="$(awk '/message Run \{/{inside=1} inside{print} inside && /^}/{exit}' sdk/proto/axern/control/run/v1/run.proto)"
if ! rg -q 'EnvironmentSpec environment_spec' <<<"${run_message}" ||
	! rg -q 'ResolvedEnvironmentSpec resolved_environment_spec' <<<"${run_message}"; then
	echo "Run must carry both immutable Environment admission snapshots" >&2
	exit 1
fi

if awk '/message NamespaceQuotaEvent \{/{inside=1} inside{print} inside && /^}/{exit}' sdk/proto/axern/control/quota/v1/quota.proto | rg -n 'run_id'; then
	echo "rejected quota admission must not manufacture an identity for a Run that was never created" >&2
	exit 1
fi

scratch="$(mktemp -d "${TMPDIR:-/tmp}/axern-proto-check.XXXXXX")"
trap 'rm -rf -- "${scratch}"' EXIT
candidate="${scratch}/source"
before="${scratch}/before"
python3 scripts/export-source-tree.py "${candidate}"

# Keep compiler output, tools, and the Python environment inside the export.
# Other source symlinks are left as exported by Git.
write_paths=("${GENERATED_PATHS[@]}" sdk/proto/bin .venv)
while IFS= read -r -d '' link; do
  relative="${link#"${candidate}/"}"
  for path in "${write_paths[@]}"; do
    if [[ "${relative}" == "${path}" || "${relative}" == "${path}/"* || "${path}" == "${relative}/"* ]]; then
      echo "Cannot regenerate protobuf files through a symlink: ${relative}" >&2
      exit 1
    fi
  done
done < <(find "${candidate}" -type l -print0)

# Keep the current generated files (including uncommitted changes) as the
# baseline. The generator can remove whole trees before invoking its tools.
for path in "${GENERATED_PATHS[@]}"; do
  mkdir -p "${before}/${path}"
  if [[ -d "${candidate}/${path}" ]]; then
    cp -R "${candidate}/${path}/." "${before}/${path}/"
  fi
done
# Reuse the tool cache in the export. Each requested tool version has a
# distinct target, so obsolete entries cannot stand in for the selected ones.
cache="${PROTO_TOOLS_ROOT:-sdk/proto/bin}"
if [[ -d "${cache}" ]]; then
  mkdir -p "${candidate}/sdk/proto/bin"
  cp -RL "${cache}/." "${candidate}/sdk/proto/bin/"
fi
(
  cd "${candidate}"
  # The parent make exports command-line pins in the environment. Its flags
  # also repeat assignments with higher precedence than this isolated cache.
  unset MAKEFLAGS MFLAGS GNUMAKEFLAGS
  PROTO_TOOLS_ROOT="${candidate}/sdk/proto/bin" UV_PROJECT_ENVIRONMENT="${candidate}/.venv" bash scripts/proto-generate.sh
)

drift=false
for path in "${GENERATED_PATHS[@]}"; do
  mkdir -p "${candidate}/${path}"
  if ! git diff --no-index --stat -- "${before}/${path}" "${candidate}/${path}"; then
    drift=true
  fi
done
if [[ "${drift}" == true ]]; then
  echo "Generated protobuf outputs differ. Run 'make protos' and commit the generated outputs." >&2
  exit 1
fi
echo "proto_generated_check_ok=true"
