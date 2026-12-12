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
if [[ -e inspect-tool-overrides ]]; then
  make -s -f - check <<'MAKE'
check:
	@test "$(PROTO_TOOLS_ROOT)" = "$(CURDIR)/sdk/proto/bin" && test "$(PROTOC_GEN_GO_VERSION)" = v2
MAKE
fi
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

touch inspect-tool-overrides
make -s -f - PROTO_TOOLS_ROOT="$fixture/outer-cache" PROTOC_GEN_GO_VERSION=v2 check <<'MAKE'
check:
	@bash scripts/proto-generated-check.sh > check.log
MAKE
rm inspect-tool-overrides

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

# Exercise both Make entrypoints against one warm cache. The stand-ins record
# which compiler/plugin actually runs, without downloading another toolchain.
cd "$fixture"
mkdir -p tool-cache-test
cd tool-cache-test
unset MAKEFLAGS MFLAGS GNUMAKEFLAGS
mkdir -p shims sdk/proto sdk/go/gen/axern internal/proto/gen/axern runtime/axnoded/internal/apipb/v1
cp "$root/sdk/proto/"{Makefile,tools.mk} sdk/proto/
cp "$root/runtime/axnoded/Makefile" runtime/axnoded/
export PATH="$PWD/shims:$PATH" TOOL_RUNS="$PWD/runs" TOOL_INSTALLS="$PWD/installs"
export PROTO_TOOLS_ROOT="$PWD/cache"
cat > shims/go <<'GO'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == env ]]; then
  echo fixture
  exit 0
fi
[[ "$1" == install ]]
tool=${2##*/}
name=${tool%@*}
echo "$tool" >> "$TOOL_INSTALLS"
mkdir -p "$GOBIN"
cat > "$GOBIN/$name" <<PLUGIN
#!/usr/bin/env bash
set -euo pipefail
echo '$tool' >> "\$TOOL_RUNS"
if [[ '$name' == buf && "\${1:-}" == generate ]]; then
  protoc-gen-go
  protoc-gen-go-grpc
fi
PLUGIN
chmod +x "$GOBIN/$name"
GO
cat > shims/protoc <<'PROTOC'
#!/usr/bin/env bash
set -euo pipefail
plugin=protoc-gen-go
for arg in "$@"; do
  case "$arg" in --plugin=protoc-gen-go=*) plugin=${arg#--plugin=protoc-gen-go=} ;; esac
done
"$plugin"
touch internal/apipb/v1/fixture.pb.go
PROTOC
chmod +x shims/{go,protoc}
for version in v1 v2 v1; do
  export BUF_VERSION="$version" PROTOC_GEN_GO_VERSION="$version" PROTOC_GEN_GO_GRPC_VERSION="$version" GO_FIX_ACRONYM_VERSION="$version"
  for component in sdk/proto runtime/axnoded; do
    : > "$TOOL_RUNS"
    if [[ "$component" == sdk/proto ]]; then
      make -s -C "$component" generate-go
      expected=(buf protoc-gen-go protoc-gen-go-grpc go-fix-acronym)
    else
      make -s -C "$component" gen-protoc-internal
      expected=(protoc-gen-go go-fix-acronym)
    fi
    diff -u <(for tool in "${expected[@]}"; do echo "$tool@$version"; done | sort -u) <(sort -u "$TOOL_RUNS")
  done
done
[[ "$(wc -l < "$TOOL_INSTALLS")" -eq 8 ]]
echo 'proto_versioned_tool_cache_ok=true'
