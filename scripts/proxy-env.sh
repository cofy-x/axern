#!/usr/bin/env bash

# Rewrite only the URL's authority. Preserve credentials, port and path verbatim.
container_proxy_url() (
  local raw="${1:-}"
  local loopback='^([[:alpha:]][[:alnum:]+.-]*://([^/?#@]*@)?)(localhost|127\.0\.0\.1|\[::1\])([:/?#].*|$)'
  [ -n "${raw}" ] || return 0
  shopt -s nocasematch
  if [[ "${raw}" =~ ${loopback} ]]; then
    raw="${BASH_REMATCH[1]}host.docker.internal${BASH_REMATCH[4]}"
  fi
  printf '%s\n' "${raw}"
)

append_no_proxy_entries() {
  local raw="${1:-}"
  local extras="${2:-}"
  python3 - "${raw}" "${extras}" <<'PY'
import sys

parts = []
seen = set()
for raw in sys.argv[1:]:
    if not raw:
        continue
    for item in raw.split(","):
        value = item.strip()
        if not value or value in seen:
            continue
        seen.add(value)
        parts.append(value)
print(",".join(parts))
PY
}
