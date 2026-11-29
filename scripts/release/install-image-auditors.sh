#!/usr/bin/env bash
set -euo pipefail

destination="${1:?usage: install-image-auditors.sh BIN_DIRECTORY [all|syft|source]}"
pins="$(dirname -- "${BASH_SOURCE[0]}")/audit-tools.json"
selection="${2-all}"
profile=delivery
tools=(syft)
case "$(uname -s)/$(uname -m)/${selection}" in
  Linux/x86_64/all) arch=amd64; tools+=(grype) ;;
  Linux/x86_64/syft) arch=amd64 ;;
  Linux/aarch64/syft) arch=arm64 ;;
  Linux/x86_64/source) arch=amd64; profile=source ;;
  *)
    echo "Use Linux amd64 for all or source, or Linux amd64/arm64 for syft." >&2
    exit 1
    ;;
esac
mkdir -p -- "${destination}"
destination="$(CDPATH= cd -- "${destination}" && pwd -P)"
download_dir="$(mktemp -d)"
trap 'rm -rf "${download_dir}"' EXIT

install_auditor() {
  local name="$1" pin version checksum archive
  pin="$(jq -er --arg profile "${profile}" --arg name "${name}" --arg platform "linux_${arch}" \
    '.[$profile][$name] | [.version, .[$platform]] | select(all(.[]; type == "string")) | @tsv' "${pins}")"
  IFS=$'\t' read -r version checksum <<< "${pin}"
  archive="${download_dir}/${name}_${version}_linux_${arch}.tar.gz"
  curl --proto '=https' --proto-redir '=https' --fail --location --retry 3 \
    --output "${archive}" "https://github.com/anchore/${name}/releases/download/v${version}/${archive##*/}"
  printf '%s  %s\n' "${checksum}" "${archive}" | sha256sum --check --strict
  tar -xzf "${archive}" -C "${download_dir}" "${name}"
  install -m 0755 "${download_dir}/${name}" "${destination}/${name}"
}

for tool in "${tools[@]}"; do
  install_auditor "${tool}"
done
