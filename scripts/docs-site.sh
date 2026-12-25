#!/usr/bin/env bash
# The Go code's documentation site: pkgsite serving the server, the push
# relay and the HTTP signature library from this checkout.
#
# Usage:
#   scripts/docs-site.sh           serve it at http://localhost:8080
#   scripts/docs-site.sh check     serve it on a spare port, check that every
#                                  package's page renders, then stop
#
# pkgsite itself is installed with:
#   go install golang.org/x/pkgsite/cmd/pkgsite@v0.8.0
set -euo pipefail

cd "$(dirname "$0")/.."
modules=(libs/httpsignature apps/push-relay apps/server)
mode="${1:-serve}"

if [[ "$mode" == "serve" ]]; then
  exec pkgsite -list=false "$(IFS=,; echo "${modules[*]}")"
fi

if [[ "$mode" != "check" ]]; then
  echo "usage: $0 [check]" >&2
  exit 2
fi

address="localhost:${DOCS_SITE_PORT:-6061}"
log="$(mktemp)"
pkgsite -list=false -http="$address" "$(IFS=,; echo "${modules[*]}")" >"$log" 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true; rm -f "$log"' EXIT

for _ in $(seq 1 120); do
  if curl -fsS -o /dev/null "http://${address}/" 2>/dev/null; then
    break
  fi
  if ! kill -0 "$server" 2>/dev/null; then
    cat "$log" >&2
    exit 1
  fi
  sleep 1
done

checked=0
failed=0
for module in "${modules[@]}"; do
  while read -r package; do
    checked=$((checked + 1))
    page="$(mktemp)"
    status="$(curl -sS -o "$page" -w '%{http_code}' "http://${address}/${package}")"
    # A page that rendered names its package in the documentation heading.
    if [[ "$status" != "200" ]] || ! grep -q "UnitHeader" "$page"; then
      echo "docs page for ${package} failed (HTTP ${status})" >&2
      failed=$((failed + 1))
    fi
    rm -f "$page"
  done < <(cd "$module" && go list ./...)
done

echo "Checked ${checked} package pages; ${failed} failed."
[[ "$failed" == "0" ]]
