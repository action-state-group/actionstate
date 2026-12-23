#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Container smoke of the hosted seller image (DESIGN.md 7b; CI job hosted-image in .github/workflows/fast.yml): seed one seller
# inside the image into a throwaway volume (witness off, no network beyond the build's), serve it, and check what Cloud Run would
# serve (the signed check needs python3 with `mcp` and `cryptography`). No registry, no credentials, no deploy. Usage: smoke.sh <image> <commit the image was built from>
set -euo pipefail
IMAGE=$1 SHA=$2 SELLER=kestrel PUBLIC_HOST=smoke.test
NAME=ard-hosted-smoke-$$ VOL=ard-hosted-smoke-vol-$$
cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; docker volume rm "$VOL" >/dev/null 2>&1 || true; }
trap cleanup EXIT
fail() { echo "SMOKE FAILED: $*" >&2; docker logs "$NAME" 2>&1 | tail -20 >&2 || true; exit 1; }

docker volume create "$VOL" >/dev/null
docker run --rm --user 0 --entrypoint chown -v "$VOL":/bucket "$IMAGE" 10001 /bucket
echo "seed $SELLER in the image ..."
docker run --rm -v "$VOL":/bucket -e ARD_HOSTED_STORE_DIR=/bucket -e ARD_WITNESS=off "$IMAGE" seed "$SELLER"
# ARD_HOSTED_ORIGIN is https: the container is served as Cloud Run serves it, a public https host whose TLS ended in front
# (the signed check below sends that Host and signs that https target; /health and /build.json need no signature)
# Docker picks the host port and keeps it: none is chosen here and bound later, so no other process can take it (#2835)
docker run -d --name "$NAME" -p 127.0.0.1::8080 -v "$VOL":/bucket -e ARD_HOSTED_STORE_DIR=/bucket \
  -e ARD_HOSTED_ORIGIN="https://$PUBLIC_HOST" -e ARD_HOSTED_HOSTS="$PUBLIC_HOST" "$IMAGE" serve "$SELLER" >/dev/null
PORT=$(docker port "$NAME" 8080/tcp | sed -n '1s/.*://p')
[ -n "$PORT" ] || fail "docker published no port"
for _ in $(seq 1 60); do curl -fsS -m 3 "http://127.0.0.1:$PORT/health" >/dev/null 2>&1 && break; sleep 1; done
[ "$(curl -fsS -m 5 "http://127.0.0.1:$PORT/health")" = ok ] || fail "/health did not answer ok"
build=$(curl -fsS -m 5 "http://127.0.0.1:$PORT/build.json")
case "$build" in *"evidencebook-skills: $SHA"*) ;; *) fail "/build.json does not name commit $SHA: $build" ;; esac
case "$build" in *"capsulectl: v"*) ;; *) fail "/build.json names no capsulectl version: $build" ;; esac
case "$build" in *"capsule-engine: capsule-engine-v"*) ;; *) fail "/build.json names no capsule-engine release asset: $build" ;; esac
# the engine the container runs (the file CAPSULE_ENGINE points at) is the asset its build record names: the record's asset is the
# capsulectl version's asset for the image's own architecture, and its digest is that of the file
arch=$(docker image inspect --format '{{.Architecture}}' "$IMAGE")
read -r ver want_asset want_digest < <(printf '%s' "$build" | python3 -c '
import json, sys
lines = json.load(sys.stdin)["build"]
v = next(l.split(": ", 1)[1] for l in lines if l.startswith("capsulectl: "))
es = [l.split(": ", 1)[1].split() for l in lines if l.startswith("capsule-engine: ")]
if len(es) != 1 or len(es[0]) != 2:
    sys.exit("exactly one capsule-engine line of two fields")
print(v, es[0][0], es[0][1])')
[ "$want_asset" = "capsule-engine-$ver-linux-$arch" ] || fail "/build.json names the engine $want_asset, not capsule-engine-$ver-linux-$arch"
have=$(docker run --rm --entrypoint sh "$IMAGE" -c 'sha256sum "$CAPSULE_ENGINE"' | cut -d' ' -f1)
[ "$want_digest" = "$have" ] || fail "/build.json names capsule-engine $want_digest, the image's engine is $have"
ard=$(curl -fsS -m 5 "http://127.0.0.1:$PORT/.well-known/ard.json") && grep -q '"entries"' <<<"$ard" || fail "the public ard.json is not served"
code=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' -X POST "http://127.0.0.1:$PORT/mcp" -H 'content-type: application/json' -d '{}')
[ "$code" = 401 ] || fail "an unsigned MCP request got $code, not 401"
# a signed deal_list and ard_get as a buyer sends them, to the public https host (the check the first deploy lacked)
python3 "$(dirname "$0")/signed_check.py" "http://127.0.0.1:$PORT" --as-host "$PUBLIC_HOST" || fail "the signed check failed"
uid=$(docker exec "$NAME" id -u)
[ "$uid" != 0 ] || fail "the process runs as root"
echo "SMOKE OK: $IMAGE ($(docker image inspect --format '{{.Architecture}}' "$IMAGE")): health ok, build.json names $SHA, ard.json served, unsigned MCP 401, signed deal_list ok, uid $uid"
