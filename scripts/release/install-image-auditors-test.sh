#!/usr/bin/env bash
set -euo pipefail

release_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT
# Native provenance invokes the tooling checkout from a different working directory.
mkdir -p "${scratch}"/{tooling/scripts/release,archives,commands,candidate}
cp "${release_dir}"/{install-image-auditors.sh,audit-tools.json} "${scratch}/tooling/scripts/release/"
cd "${scratch}/candidate"
pins="../tooling/scripts/release/audit-tools.json"
installer="../tooling/scripts/release/install-image-auditors.sh"
export AUDIT_ARCHIVES="${scratch}/archives" AUDIT_REQUESTS="${scratch}/requests"
export PATH="${scratch}/commands:${PATH}" TEST_MACHINE=x86_64 TEST_SYSTEM=Linux
cat > "${scratch}/commands/uname" <<'SH'
#!/usr/bin/env bash
case "$1" in -s) echo "${TEST_SYSTEM}";; -m) echo "${TEST_MACHINE}";; *) exit 1;; esac
SH
cat > "${scratch}/commands/curl" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
while [[ "$1" != --output ]]; do shift; done
printf '%s\n' "$3" >> "${AUDIT_REQUESTS}"
cp "${AUDIT_ARCHIVES}/${3##*/}" "$2"
SH
chmod +x "${scratch}"/commands/{uname,curl}

# Supply local archives and their real hashes only in the copied test lock.
while read -r profile tool version platform; do
  printf '%s\n' "${tool} ${version} ${platform}" > "${tool}"
  archive="${AUDIT_ARCHIVES}/${tool}_${version}_${platform}.tar.gz"
  tar czf "${archive}" "${tool}"
  sum="$(sha256sum "${archive}" | cut -d' ' -f1)"
  jq --arg p "${profile}" --arg t "${tool}" --arg a "${platform}" --arg d "${sum}" \
    '.[$p][$t][$a] = $d' "${pins}" > "${pins}.tmp"
  mv "${pins}.tmp" "${pins}"
done < <(jq -r 'to_entries[] as $p | $p.value | to_entries[] as $t | $t.value | keys[] |
  select(startswith("linux_")) | [$p.key, $t.key, $t.value.version, .] | @tsv' "${pins}")

check_tool() {
  local destination="$1" profile="$2" tool="$3" arch="$4" version
  version="$(jq -er --arg p "${profile}" --arg t "${tool}" '.[$p][$t].version' "${pins}")"
  test -x "${destination}/${tool}"
  test "$(cat "${destination}/${tool}")" = "${tool} ${version} linux_${arch}"
  grep -Fxq "https://github.com/anchore/${tool}/releases/download/v${version}/${tool}_${version}_linux_${arch}.tar.gz" "${AUDIT_REQUESTS}"
}
CDPATH=. bash "${installer}" source source
check_tool source source syft amd64
test ! -e source/grype
bash "${installer}" image
check_tool image delivery syft amd64
check_tool image delivery grype amd64
bash "${installer}" native-amd64 syft
check_tool native-amd64 delivery syft amd64
test ! -e native-amd64/grype
TEST_MACHINE=aarch64 bash "${installer}" native syft
check_tool native delivery syft arm64
test ! -e native/grype

for triple in 'Linux aarch64 all' 'Linux aarch64 source' 'Linux x86_64 invalid' 'Darwin x86_64 syft'; do
  read -r system machine selection <<< "${triple}"
  if TEST_SYSTEM="${system}" TEST_MACHINE="${machine}" bash "${installer}" rejected "${selection}"; then
    echo "unexpectedly accepted ${triple}" >&2; exit 1
  fi
done
test ! -e rejected
version="$(jq -er '.source.syft.version' "${pins}")"
printf 'changed bytes' >> "${AUDIT_ARCHIVES}/syft_${version}_linux_amd64.tar.gz"
if bash "${installer}" mismatch source; then
  echo "unexpectedly installed archive with the wrong digest" >&2; exit 1
fi
test ! -e mismatch/syft
echo audit_tool_install_contract_ok=true
