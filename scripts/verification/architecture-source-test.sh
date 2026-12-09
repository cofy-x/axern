#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
candidate="$(mktemp -d "${TMPDIR:-/tmp}/axern-architecture-source.XXXXXX")"
trap 'rm -rf -- "$candidate"' EXIT

# Git does not preserve empty directories or ignored build artifacts. Exercise
# every component contract against exactly the exportable source tree.
python3 "${repo_root}/scripts/export-source-tree.py" "$candidate"
make -C "$candidate" go-check-architecture

# Node capability definitions already import generated SDK types. Adding the
# reverse module edge creates no Go package cycle. Exercise a non-host target.
cat >"$candidate/sdk/go/module_cycle_darwin_arm64.go" <<'GO'
package axernsdk

import _ "github.com/cofy-x/axern/lib/go/nodecapability"
GO
if make -C "$candidate" go-check-module-graph >"$candidate/module-cycle.log" 2>&1; then
  echo "workspace check accepted a cycle on darwin/arm64" >&2
  exit 1
fi
grep -Fq 'darwin/arm64 Go workspace module cycle' "$candidate/module-cycle.log"
grep -Fq '/sdk/go imports github.com/cofy-x/axern/lib/go/nodecapability' "$candidate/module-cycle.log"

# The public schema is a required scan input. Losing it must fail the check
# even when every remaining file satisfies the gateway import restrictions.
rm "$candidate/sdk/proto/axern/node/sandbox/v1/node.proto"
if bash "$candidate/scripts/gatewayd-architecture-check.sh" >"$candidate/missing-input.log" 2>&1; then
  echo "gateway architecture check accepted a missing public schema" >&2
  exit 1
fi
grep -Fq 'sdk/proto/axern/node/sandbox/v1/node.proto' "$candidate/missing-input.log"

echo "architecture_source_contract_ok=true"
