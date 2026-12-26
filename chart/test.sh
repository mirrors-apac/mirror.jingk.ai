#!/usr/bin/env bash
set -euo pipefail

chart=$(cd "$(dirname "$0")" && pwd)
rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

expect() {
  local found
  found=$(grep -cF -- "$2" "$rendered" || true)
  [ "$found" = "$1" ] || fail "expected $1 of '$2', found $found"
}

helm lint --quiet "$chart" -f "$chart/example.yaml"
helm template mirror "$chart" -f "$chart/example.yaml" > "$rendered"

for mirror in alpine debian; do
  expect 2 "mountPath: /srv/mirror/$mirror"
  expect 2 "claimName: $mirror-ro"
  expect 1 "    [$mirror]"
done
expect 1 "- mirror.example.org"
expect 2 "checksum/config: "

for missing in host gateway.name gateway.namespace; do
  if helm template mirror "$chart" -f "$chart/example.yaml" --set "$missing=" > /dev/null 2>&1; then
    fail "rendered without $missing"
  fi
done

web=$(awk '$1 == "image:" && $2 ~ /caddy/ {print $2}' "$rendered")
docker run --rm -v "$chart/files:/etc/caddy:ro" "$web" caddy validate --config /etc/caddy/Caddyfile > /dev/null 2>&1 || fail "Caddyfile is not valid"

page=$(docker run --rm -v "$chart/files:/etc/caddy:ro" "$web" sh -c '
  mkdir -p /srv/mirror/alpine
  caddy start --config /etc/caddy/Caddyfile > /dev/null 2>&1
  wget -q -O - --header "Host: mirror.example.org" http://127.0.0.1:8080/
')
grep -qF 'href="./alpine/"' <<< "$page" || fail "folder pages are empty on the mirror's own domain"

echo "chart ok"
