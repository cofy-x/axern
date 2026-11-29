#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
temporary="$(mktemp -d)"
trap 'rm -rf "${temporary}"' EXIT
mkdir "${temporary}/bin"
cat >"${temporary}/bin/docker" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
[ "$1 $2" = 'buildx imagetools' ]
case "$3" in
  create) printf '%s\n' "$*" >>"${TEST_CREATES}" ;;
  inspect)
    if [ "${5:-}" = --raw ]; then
      printf '{"schemaVersion":2,"manifests":[{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64"}}]}\n'
    else
      printf 'linux/amd64\n'
      if [ "${TEST_MISSING_ARM:-0}" != 1 ]; then printf 'linux/arm64\n'; fi
    fi
    ;;
  *) exit 2 ;;
esac
SH
chmod 0755 "${temporary}/bin/docker"
export PATH="${temporary}/bin:${PATH}"
export AXERN_RELEASE_REGISTRY=registry.example.test:5443/axern
export AXERN_RELEASE_VERSION=v9.8.7
export GITHUB_SHA=0123456789abcdef0123456789abcdef01234567
export TEST_CREATES="${temporary}/creates"
bash "${root}/scripts/release/build-local-image-lock.sh" "${temporary}/images.lock" >/dev/null
python3 - "${temporary}" <<'PY'
from pathlib import Path
import re
import sys

root = Path(sys.argv[1])
lines = (root / "images.lock").read_text().splitlines()
expected = {"POSTGRES_IMAGE": "postgres", "REGISTRY_IMAGE": "registry", "CONTROLD_IMAGE": "controld",
            "TUNNELD_IMAGE": "tunneld", "GATEWAYD_IMAGE": "gatewayd", "NODE_ALL_IN_ONE_IMAGE": "node-all-in-one"}
assert lines == sorted(lines) and len(lines) == len(expected)
for line in lines:
    key, reference = line.split("=", 1)
    assert re.fullmatch("registry.example.test:5443/axern/" + expected[key] + r"@sha256:[a-f0-9]{64}", reference), line
creates = (root / "creates").read_text().splitlines()
assert len(creates) == len(expected)
for image in expected.values():
    calls = [call for call in creates if "/" + image + ":candidate-" in call]
    assert len(calls) == 1
    for arch in ("amd64", "arm64"):
        assert f"registry.example.test:5443/axern/{image}:v9.8.7-{arch}" in calls[0]
PY
cp "${temporary}/images.lock" "${temporary}/accepted.lock"
if TEST_MISSING_ARM=1 bash "${root}/scripts/release/build-local-image-lock.sh" "${temporary}/images.lock" >/dev/null 2>&1; then
  echo 'incomplete platform lock was accepted' >&2
  exit 1
fi
cmp "${temporary}/accepted.lock" "${temporary}/images.lock"
# Exercise the normal packaging entrypoint with a compiler that records exactly
# what would be embedded. Use the old distribution as input to its replacement.
dist="${temporary}/dist"
mkdir "${dist}"
cp "${temporary}/accepted.lock" "${dist}/images.lock"
cat >"${temporary}/bin/go" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
while [[ $# -gt 0 ]]; do
  case "$1" in
    -ldflags) flags="$2"; shift 2 ;;
    -o) output="$2"; shift 2 ;;
    *) shift ;;
  esac
done
printf '%s\n' "${flags}" >"${output}"
SH
chmod 0755 "${temporary}/bin/go"
export GO="${temporary}/bin/go" AXERN_RELEASE_DIST="${dist}" AXERN_LOCAL_IMAGE_LOCK_FILE="${dist}/images.lock"
bash "${root}/scripts/release/build-cli.sh" >/dev/null
cmp "${temporary}/accepted.lock" "${dist}/images.lock"
python3 - "${dist}" <<'PYTHON'
from pathlib import Path
import sys
import tarfile

dist = Path(sys.argv[1])
expected = sorted((dist / "images.lock").read_text().splitlines())
archives = list(dist.glob("*.tar.gz"))
assert len(archives) == 4
for archive in archives:
    with tarfile.open(archive) as bundle:
        flags = bundle.extractfile("axern").read().decode()
        value = flags.split("localbundle.imageLock=")[1].split()[0]
        assert sorted(value.split(";")) == expected, archive
PYTHON
cp "${temporary}/accepted.lock" "${temporary}/malformed.lock"
head -n 1 "${temporary}/accepted.lock" >>"${temporary}/malformed.lock"
if AXERN_LOCAL_IMAGE_LOCK_FILE="${temporary}/malformed.lock" bash "${root}/scripts/release/build-cli.sh" >/dev/null 2>&1; then
  echo 'invalid CLI image lock accepted' >&2
  exit 1
fi
cmp "${temporary}/accepted.lock" "${dist}/images.lock"
echo 'local_image_lock_test_ok=true'
