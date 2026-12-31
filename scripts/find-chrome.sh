#!/usr/bin/env bash
# Prints the path of a Chrome for Testing for the deal browser tests
# (scripts/pre-push.sh, evidencebook#1636): $CAPSULECTL_CHROME, else the newest
# build in the cache .github/act/chrome.sh fills. It looks only and never
# downloads: a check that fetched a browser would be a surprise. With none, it
# says how to get one and exits 1.
set -uo pipefail
# A CDPATH would make `cd` print the directory too.
unset CDPATH
root=$(cd "$(dirname "$0")/.." && pwd)
pin=$(awk '/chrome-version:/ { print $2; exit }' "$root/.github/workflows/capsulectl.yml" 2> /dev/null)
pin=${pin:-155.0.8059.39}
if [[ -n "${CAPSULECTL_CHROME:-}" ]]; then
  [[ -x "$CAPSULECTL_CHROME" ]] || { echo "CAPSULECTL_CHROME=$CAPSULECTL_CHROME is not an executable" >&2; exit 1; }
  # Absolute: the tests run from capsulectl/, not from where this was called.
  case $CAPSULECTL_CHROME in /*) printf '%s\n' "$CAPSULECTL_CHROME" ;; *) printf '%s/%s\n' "$PWD" "${CAPSULECTL_CHROME#./}" ;; esac
  exit 0
fi
case "$(uname -s)/$(uname -m)" in
  Darwin/arm64) plat=mac-arm64 ;;
  Darwin/x86_64) plat=mac-x64 ;;
  *) plat="" ;;
esac
if [[ -n "$plat" ]]; then
  cache=${EB_CI_CACHE:-$HOME/Library/Caches/evidencebook-ci}
  case $cache in /*) ;; *) cache=$PWD/${cache#./} ;; esac
  # The newest build that runs: a half-installed, emptied or broken one must not hide an older good one. A build
  # runs when --version succeeds and names the version its folder is named for.
  c=$(for f in "$cache"/chrome/*-"$plat"/chrome-"$plat"/"Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"; do
    # A path holding a newline would be read back as two other paths: it is not a candidate.
    [[ $f != *$'\n'* && -f "$f" && -s "$f" && -x "$f" ]] && printf '%s\n' "$f"
  done | sort -rV | while IFS= read -r f; do
    v=${f#"$cache"/chrome/}
    v=${v%%-"$plat"/*}
    if out=$("$f" --version 2> /dev/null < /dev/null) && [[ " $out " == *" $v "* ]]; then printf '%s\n' "$f"; break; fi
  done)
  if [[ -n "$c" ]]; then printf '%s\n' "$c"; exit 0; fi
fi
{
  echo "no Chrome for Testing found for the deal browser tests (evidencebook#1636)."
  echo "Get one: on macOS run .github/act/chrome.sh $pin, which installs it where this check looks;"
  echo "elsewhere install Chrome for Testing $pin (npx @puppeteer/browsers install chrome@$pin)"
  echo "and set CAPSULECTL_CHROME to its executable."
} >&2
exit 1
