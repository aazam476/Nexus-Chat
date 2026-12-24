#!/usr/bin/env bash
# The two-instance federation suite (docs/federation-protocol.md §11):
# home.test and other.test, each with a certificate from a throwaway test
# CA that both trust for federation, then a real browser for a user of
# each (tests/e2e/specs/federation.spec.ts).
#
# Usage: tests/federation/run.sh <server image>
# Needs: Docker, openssl, and the e2e workspace installed (pnpm). Set
# KEEP=1 to leave the instances running afterwards.
set -euo pipefail

image="$1"
here="$(cd "$(dirname "$0")" && pwd)"
repository_root="$(cd "$here/../.." && pwd)"
work="$here/work"
project=nexus-federation
compose() { NEXUS_IMAGE="$image" docker compose -p "$project" -f "$here/compose.yml" --profile media "$@"; }

step() { echo "== $*"; }
fail() { echo "FAIL: $*"; compose logs --no-color home other || true; exit 1; }
cleanup() { [ "${KEEP:-0}" = 1 ] || compose down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT

compose down -v --remove-orphans >/dev/null 2>&1 || true # a fresh start

step "Make a test CA and a certificate for each instance"
rm -rf "$work" && mkdir -p "$work/home" "$work/other"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 60 -subj "/CN=Nexus federation test CA" \
  -addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign \
  -keyout "$work/ca-key.pem" -out "$work/ca.pem" 2>/dev/null
for domain in home other; do
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=$domain.test" \
    -keyout "$work/$domain/key.pem" -out "$work/$domain.csr" 2>/dev/null
  openssl x509 -req -in "$work/$domain.csr" -CA "$work/ca.pem" -CAkey "$work/ca-key.pem" -CAcreateserial -days 60 \
    -extfile <(printf "subjectAltName=DNS:%s.test\nextendedKeyUsage=serverAuth" "$domain") \
    -out "$work/$domain/leaf.pem" 2>/dev/null
  cat "$work/$domain/leaf.pem" "$work/ca.pem" > "$work/$domain/cert.pem"
  rm "$work/$domain/leaf.pem"
done
chmod -R a+rX "$work" # read by the server's own user

step "Start both instances"
compose create postgres home other --quiet-pull >/dev/null || fail "could not create the instances"
for domain in home other; do
  compose cp "$work/$domain/." "$domain:/data/tls/" || fail "could not give $domain its certificate"
done
compose up -d --wait --wait-timeout 180 postgres home other || fail "the instances did not become healthy"

step "Start other.test's LiveKit"
# As other.test wrote it, with media on the container's fixed address.
compose cp other:/data/livekit/livekit.yaml "$work/livekit.yaml" >/dev/null || fail "other.test wrote no LiveKit configuration"
sed -i 's/use_external_ip: true/use_external_ip: false\n  node_ip: 172.29.86.10/' "$work/livekit.yaml"
chmod a+r "$work/livekit.yaml"
compose up -d other-livekit || fail "LiveKit did not start"

token_of() {
  for _ in $(seq 1 30); do
    token=$(compose logs --no-color "$1" 2>/dev/null | grep -o '"setup_token":"[^"]*"' | head -1 | cut -d'"' -f4)
    [ -n "$token" ] && { echo "$token"; return; }
    sleep 1
  done
  fail "no setup token in $1's logs"
}
home_token=$(token_of home)
other_token=$(token_of other)

# Chromium trusts the test CA's key, so the pages stay secure contexts.
spki=$(openssl x509 -in "$work/ca.pem" -pubkey -noout | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64)
for domain in home other; do
  key=$(openssl x509 -in "$work/$domain/cert.pem" -pubkey -noout | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64)
  spki="$spki,$key"
done

step "Two people on two instances, in a real browser"
# The test domains exist only here, so never through an HTTP proxy.
(cd "$repository_root" && env \
  NO_PROXY="home.test,other.test${NO_PROXY:+,$NO_PROXY}" no_proxy="home.test,other.test${no_proxy:+,$no_proxy}" \
  NEXUS_E2E_HOME_URL=https://home.test NEXUS_E2E_OTHER_URL=https://other.test \
  NEXUS_E2E_HOME_TOKEN="$home_token" NEXUS_E2E_OTHER_TOKEN="$other_token" \
  NEXUS_E2E_HOST_RULES="MAP home.test 127.0.0.2, MAP other.test 127.0.0.3" NEXUS_E2E_TRUSTED_SPKI="$spki" \
  pnpm --filter @nexus-chat/e2e federation) || fail "the federation test failed"
step "Passed"
