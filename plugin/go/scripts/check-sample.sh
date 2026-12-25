#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Runs `deal sample pay` and `deal sample over-limit` with a capsulectl-deal
# binary, such as a released one, in an empty HOME, and fails unless both show
# their result and leave that HOME empty (actionstate#3310 item 8).
#
#   plugin/go/scripts/check-sample.sh PATH/capsulectl-deal
set -euo pipefail
[ $# -eq 1 ] && [ -x "$1" ] || { echo "usage: check-sample.sh PATH/capsulectl-deal" >&2; exit 2; }
bin="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
home="$(mktemp -d)"
trap 'rm -rf "$home"' EXIT
for sample in pay over-limit; do
  want=PASSED
  [ "$sample" = pay ] || want="PAUSED FOR YOU"
  out="$(env -i PATH="$PATH" HOME="$home" "$bin" sample "$sample")"
  printf '== deal sample %s\n%s\n' "$sample" "$out"
  grep -qF "$want" <<<"$out" || { echo "check-sample: $sample did not show $want" >&2; exit 1; }
  [ "$(tail -n 1 <<<"$out")" = "This was a sample. Nothing was bought or recorded." ] ||
    { echo "check-sample: $sample does not end as a sample" >&2; exit 1; }
done
[ -z "$(find "$home" -mindepth 1)" ] || { echo "check-sample: the sample wrote to HOME" >&2; exit 1; }
echo "check-sample: passed"
