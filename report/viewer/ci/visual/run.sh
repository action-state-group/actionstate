#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Run the pixel goldens of the nine page kinds (capsule-viewer#879) in the one
# pinned render environment, ci/visual/env. On a host (a Mac, or CI before its
# container starts) it starts that image with Docker and runs itself inside;
# inside it, it installs ts/'s dependencies into a volume of the container's
# own (the host's node_modules never enter), checks the Chromium build
# playwright-core 1.64.0 pins through playwright-core's own CLI, and runs
# vitest on test/visual/ (ts/vitest.config.ts). Arguments go to vitest; UPDATE_GOLDENS=1 passes
# through and is the only way to rewrite a golden. docs/visual-goldens.md.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
# shellcheck source=/dev/null
. "$here/env"

if [ "${CV_VISUAL_INSIDE:-}" != 1 ]; then
  # Failure images are this run's only: an earlier run's are gone before
  # Docker starts, so a run that fails before drawing leaves none behind.
  rm -rf "$repo/ts/test/visual/out"
  command -v docker >/dev/null || {
    echo "error: the pixel goldens run in the pinned image ($VISUAL_IMAGE) through Docker; install Docker Desktop or Colima (docs/visual-goldens.md)" >&2
    exit 1
  }
  # The Docker VM needs room for the suite (capsule-viewer#951): in a 2 GiB
  # VM with no swap the kernel OOM-kills Chrome mid-run (11 of 20 runs on
  # #949's head), while a 4 GiB VM passed 10 of 10 with the container peaking
  # at 1.28 GiB beside about 0.7 GiB of dockerd. 3.5 GiB admits a
  # `colima start --memory 4` VM, which reports a little under 4 GiB.
  min_mem=3758096384
  # One docker info answer gives both, so the context the error names is the
  # one measured.
  info="$(docker info --format '{{.MemTotal}} {{.ClientInfo.Context}}')" || {
    echo "error: docker info failed, so the Docker VM's memory is unknown (docs/visual-goldens.md)" >&2
    exit 1
  }
  mem="${info%% *}" context="${info#* }"
  if ! [[ "$mem" =~ ^[0-9]+$ ]]; then
    echo "error: docker info gave no memory size ('$mem'), so the Docker VM's memory is unknown (docs/visual-goldens.md)" >&2
    exit 1
  fi
  if [ "$mem" -lt "$min_mem" ]; then
    echo "error: the Docker VM of context '$context' has $mem bytes of memory; the pixel goldens need at least 3.5 GiB, or the kernel kills Chrome mid-run (capsule-viewer#951)." >&2
    echo "  Give that VM 4 GiB: for a Colima profile, colima stop <profile> and colima start <profile> --memory 4 (the default profile's context is 'colima'; profile P's is 'colima-P'); for Docker Desktop, its memory setting. Or run with DOCKER_CONTEXT=<context> naming a local arm64 VM of 4 GiB that mounts this checkout at the same path (docs/visual-goldens.md)." >&2
    exit 1
  fi
  # The container runs as root (its ts/node_modules is a fresh Docker volume,
  # which only root may write) and hands what it wrote in the checkout back to
  # the host user (HOST_OWNER) on exit.
  exec docker run --rm --init --platform "linux/$VISUAL_ARCH" \
    --ipc=host \
    -v "$repo:/work" -v /work/ts/node_modules -w /work/ts \
    -e HOST_OWNER="$(id -u):$(id -g)" \
    -e CV_VISUAL_INSIDE=1 -e UPDATE_GOLDENS="${UPDATE_GOLDENS:-}" -e CI="${CI:-}" \
    -e HOME=/tmp/home -e npm_config_cache=/tmp/npm-cache \
    "$VISUAL_IMAGE" bash /work/ci/visual/run.sh "$@"
fi

# Inside the image. No core files: a crashed renderer would leave hundreds of
# megabytes in ts/ (the failure itself is reported by the test).
ulimit -c 0
case "$(uname -m)" in
  aarch64 | arm64) ;;
  *) echo "error: the pixel goldens are drawn on arm64 only (ci/visual/env); this is $(uname -m)" >&2; exit 1 ;;
esac
# What this run writes in the checkout belongs to the host user: the failure
# images, and the goldens only when UPDATE_GOLDENS=1 rewrote them (a compare
# run leaves the goldens' owner as it found them).
give_back() {
  [ -n "${HOST_OWNER:-}" ] || return 0
  [ -e "$repo/ts/test/visual/out" ] && chown -R "$HOST_OWNER" "$repo/ts/test/visual/out"
  [ "${UPDATE_GOLDENS:-}" = 1 ] && chown -R "$HOST_OWNER" "$repo/ts/test/goldens/visual"
  return 0
}
trap give_back EXIT
# Inside too, for a run that starts here directly.
rm -rf "$repo/ts/test/visual/out"
export FONTCONFIG_FILE="$here/fonts.conf"
export TZ=America/Chicago LANG=C.UTF-8
export CV_VISUAL_ENV="$VISUAL_IMAGE"
# Build the font cache before any page opens, so no page waits on a font scan
# while it lays out (a late font changes the layout a page has already measured).
fc-cache -f >/dev/null
cd "$repo/ts"
# --ignore-scripts: a native addon some dependency carries (better-sqlite3)
# would build from source here, and nothing the pages draw needs one.
npm ci --ignore-scripts --no-audit --no-fund --loglevel=error
# The browser playwright-core 1.64.0 pins, through its own CLI: the image ships
# it, so this only confirms it is there (and installs it if the image lost it).
node node_modules/playwright-core/cli.js install chromium
npx vitest run "$@"
