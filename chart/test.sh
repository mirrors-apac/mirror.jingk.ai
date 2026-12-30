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
expect 2 "terminationGracePeriodSeconds: 900"

for missing in host gateway.name gateway.namespace; do
  if helm template mirror "$chart" -f "$chart/example.yaml" --set "$missing=" > /dev/null 2>&1; then
    fail "rendered without $missing"
  fi
done

alias=(--set "aliases[0].host=mirror.example.net" --set "aliases[0].listeners.http=http-net" --set "aliases[0].listeners.https=https-net")
helm template mirror "$chart" -f "$chart/example.yaml" "${alias[@]}" > "$rendered"
expect 1 "- mirror.example.org"
expect 1 "- mirror.example.net"
expect 1 "sectionName: http-net"
expect 1 "sectionName: https-net"
for missing in host listeners.http listeners.https; do
  if helm template mirror "$chart" -f "$chart/example.yaml" "${alias[@]}" --set "aliases[0].$missing=" > /dev/null 2>&1; then
    fail "rendered an alias without $missing"
  fi
done
helm template mirror "$chart" -f "$chart/example.yaml" > "$rendered"

expect 1 "mirror.example.org{{end}}</a>"
expect 0 "MIRROR_HOST"
expect 1 "mailto:"
grep -q "Serving packages" "$rendered" && fail "serving since rendered while unset"
helm template mirror "$chart" -f "$chart/example.yaml" --set contact=mirror@example.org --set stats.servingSince=2021-08 --show-only templates/config.yaml > "$rendered"
expect 1 "rsync://mirror.example.org/"
expect 2 "mirror@example.org"
expect 1 '<a href="mailto:mirror@example.org">mirror@example.org</a>'
expect 1 "since August 2021"
expect 1 "[ SHARES ]"
grep -qE "comment = \.{5} .{77}\|$" "$rendered" || fail "share descriptions are not lined up"
helm template mirror "$chart" -f "$chart/example.yaml" > "$rendered"

web=$(awk '$1 == "image:" && $2 ~ /caddy/ {print $2; exit}' "$rendered")
expect 1 "- /etc/caddy/flush.sh"
flush=$(docker run -d -v "$chart/files:/etc/caddy:ro" "$web" sh /etc/caddy/flush.sh)
sleep 1
docker stop -t 5 "$flush" > /dev/null
code=$(docker inspect "$flush" --format '{{.State.ExitCode}}')
docker rm "$flush" > /dev/null
[ "$code" = 0 ] || fail "flush did not stop on its own when nothing was left to send"
docker run --rm -v "$chart/files:/etc/caddy:ro" "$web" caddy validate --config /etc/caddy/Caddyfile > /dev/null 2>&1 || fail "Caddyfile is not valid"

grep -q "mirror-stats" "$rendered" && fail "stats rendered while disabled"
with_stats=(--set stats.enabled=true --set stats.start=2026-12-27 --set stats.victoriaMetrics=http://vm:8428 --set stats.database.secret=stats-db)
helm template mirror "$chart" -f "$chart/example.yaml" "${with_stats[@]}" > "$rendered"
expect 1 "value: /stats"
expect 1 'href="/stats/"'
expect 1 "name: stats-db"
grep -q "MIRROR_STATS_SERVING_SINCE" "$rendered" && fail "serving since rendered while unset"
helm template mirror "$chart" -f "$chart/example.yaml" "${with_stats[@]}" --set stats.title=other.example.org --set stats.servingSince=2021-08 > "$rendered"
expect 1 "value: other.example.org"
expect 1 'value: "2021-08"'
helm template mirror "$chart" -f "$chart/example.yaml" "${with_stats[@]}" > "$rendered"
for missing in stats.start stats.victoriaMetrics stats.database.secret; do
  if helm template mirror "$chart" -f "$chart/example.yaml" "${with_stats[@]}" --set "$missing=" > /dev/null 2>&1; then
    fail "rendered stats without $missing"
  fi
done
docker run --rm -v "$chart/files:/etc/caddy:ro" "$web" caddy validate --config /etc/caddy/stats.Caddyfile --adapter caddyfile > /dev/null 2>&1 || fail "stats.Caddyfile is not valid"

page=$(docker run --rm -v "$chart/files:/etc/caddy:ro" "$web" sh -c '
  mkdir -p /srv/mirror/alpine
  caddy start --config /etc/caddy/Caddyfile > /dev/null 2>&1
  wget -q -O - --header "Host: mirror.example.org" http://127.0.0.1:8080/
')
grep -qF 'href="./alpine/"' <<< "$page" || fail "folder pages are empty on the mirror's own domain"

echo "chart ok"
