#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fixture="$(mktemp -d "${TMPDIR:-/tmp}/axern-proto-check-test.XXXXXX")"
trap 'rm -rf -- "$fixture"' EXIT
cd "$fixture"
git init -q
mkdir -p scripts sdk/proto runtime/axnoded/internal/apipb/v1 sdk/go/gen/axern
cp "$root/scripts/"{proto-generated-check.sh,export-source-tree.py} scripts/
cp -R "$root/sdk/proto/axern" sdk/proto/
cp "$root/runtime/axnoded/internal/apipb/v1/lifecycle.proto" runtime/axnoded/internal/apipb/v1/
cat > scripts/proto-generate.sh <<'GENERATOR'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf sdk/go/gen/axern
if [[ -e stop-generation ]]; then exit 42; fi
mkdir -p sdk/go/gen/axern
cat sdk/proto/input sdk/proto/extra > sdk/go/gen/axern/output.pb.go
GENERATOR
out=sdk/go/gen/axern/output.pb.go
printf 'original input\n' > sdk/proto/input
printf 'old output\n' > "$out"
git add .
printf 'working input\n' > sdk/proto/input
printf 'untracked input\n' > sdk/proto/extra

check() {
  bash scripts/proto-generated-check.sh > check.log 2>&1
}

expect_drift() {
  if check; then
    echo 'incorrectly accepted out-of-date generated files' >&2
    exit 1
  fi
  rg -q 'Run .make protos.' check.log || { cat check.log >&2; exit 1; }
}

expect_drift
[[ "$(cat "$out")" == 'old output' ]]
rm "$out"
expect_drift
[[ ! -e "$out" ]]
cat sdk/proto/input sdk/proto/extra > "$out"
touch sdk/go/gen/axern/stale.pb.go
expect_drift
[[ -f sdk/go/gen/axern/stale.pb.go ]]
rm sdk/go/gen/axern/stale.pb.go
check || { cat check.log >&2; exit 1; }
rg -qx 'proto_generated_check_ok=true' check.log

touch stop-generation
result=0
check || result=$?
[[ "$result" == 42 ]]
cmp "$out" <(cat sdk/proto/input sdk/proto/extra)
rm stop-generation
mv "$out" kept-output
ln -s "$fixture/kept-output" "$out"
if check; then
  echo 'verification followed a generated output symlink' >&2
  exit 1
fi
rg -q 'symlink' check.log
cmp kept-output <(cat sdk/proto/input sdk/proto/extra)
echo 'proto_generated_workspace_isolation_ok=true'
