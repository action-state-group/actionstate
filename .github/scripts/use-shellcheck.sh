#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# The one shellcheck every CI job that runs shellcheck tests calls. Pinned,
# because a new release adds checks and would turn every pull request red with
# no change here (0.12.0 added SC2337, evidencebook-skills#1129, #1130, #1138),
# and the runner images ship whatever they ship. To upgrade, change the version
# and both SHA-256 values below in one pull request (shellcheck publishes no
# checksum file; they are of the release's .tar.gz archives).
#
#   use-shellcheck.sh          downloads it, verifies it and puts it first on
#                              PATH for the later steps (through $GITHUB_PATH)
#   use-shellcheck.sh --check  in a later step: prints the shellcheck the tests
#                              call and fails if it is any other binary
set -euo pipefail
version=0.12.0
dir="$RUNNER_TEMP/shellcheck-v$version"

if [[ ${1:-} == --check ]]; then
  # the path first: any other binary is refused without being run
  found=$(command -v shellcheck) || found="not found"
  [[ $found == "$dir/shellcheck" ]] || { echo "::error::shellcheck on PATH is $found, not $dir/shellcheck" >&2; exit 1; }
  printed=$("$found" --version)
  echo "$printed"
  grep -Fx "version: $version" <<<"$printed" >/dev/null || { echo "::error::$found is not version $version" >&2; exit 1; }
  exit 0
fi

case "$(uname -s) $(uname -m)" in
  "Linux x86_64") platform=linux.x86_64 sha256=11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e ;;
  "Darwin arm64") platform=darwin.aarch64 sha256=c014f7e5f766d68c9ce6f2cd322f8c2b7e531dc7ad7f008b30ec76b6d606a307 ;;
  *) echo "::error::no pinned shellcheck for $(uname -s) $(uname -m)" >&2; exit 1 ;;
esac
archive="shellcheck-v$version.$platform.tar.gz"
curl -sSfL --retry 3 -o "$RUNNER_TEMP/$archive" \
  "https://github.com/koalaman/shellcheck/releases/download/v$version/$archive"
echo "$sha256  $RUNNER_TEMP/$archive" | shasum -a 256 -c -
tar -xzf "$RUNNER_TEMP/$archive" -C "$RUNNER_TEMP"
echo "$dir" >> "$GITHUB_PATH"
