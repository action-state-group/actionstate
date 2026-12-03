#!/usr/bin/env bash
# install_capsulectl.sh -- capsulectl and its capsulectl-book plugin, from the latest release both capsule-cli and
# evidencebook have published (scripts/latest_release.sh), into ~/.local/bin. Needs gh signed in, curl, jq, shasum.
# Stops, and installs nothing, if GitHub cannot say which release or a checksum fails; installs nothing when that release
# is already installed. Run it with bash (demo/quickstart/setup.sh runs it for the runbook).
#
#   bash demo/quickstart/install_capsulectl.sh && export PATH=~/.local/bin:$PATH
set -euo pipefail
EC=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
. "$EC/scripts/latest_release.sh"; resolve_latest_capsulectl     # sets CAPSULECTL_VERSION
V=$CAPSULECTL_VERSION
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) P=darwin-arm64 ;; Linux-x86_64) P=linux-amd64 ;; Linux-aarch64|Linux-arm64) P=linux-arm64 ;;
  *) echo "no released capsulectl for this machine" >&2; exit 1 ;;
esac
# The book plugin capsulectl loads (through its own trust checks, never by running a launcher directly) is the one
# installed here, at this release, with the view it declares; a launcher on another plugin root would shadow it.
book_ok() {
  ~/.local/bin/capsulectl book --version 2>/dev/null | grep -qF "capsulectl-book $V (commit $EVIDENCEBOOK_COMMIT)" || return 1
  ~/.local/bin/capsulectl plugin ls 2>/dev/null | jq -e --arg path "$HOME/.local/lib/capsulectl/plugins/capsulectl-book" --arg v "$V" '
    [.plugins[] | select(.name == "book")] | length == 1 and .[0].path == $path and .[0].version == $v
      and (.[0].presentations_refused // [] | length == 0)
      and any(.[0].presentations[]?; .id | startswith("capsuleviewer.standard-history/"))' >/dev/null
}
# A plugin capsulectl refuses that is not this one is named, not fatal: the runbook needs only the book plugin.
refused_note() {
  ~/.local/bin/capsulectl plugin ls 2>/dev/null | jq -r '.refused // [] | .[] | "note: capsulectl refuses another plugin: \(.)"' >&2 || true
}
# A machine that already has this release, its plugin and the view it declares installs nothing again (evidencebook-skills#837).
installed() {
  ~/.local/bin/capsulectl --version 2>/dev/null | grep -qF "capsulectl $V (commit $CAPSULE_CLI_COMMIT)" || return 1
  [ -d ~/.local/lib/capsulectl/plugins/standard-history-module ] || return 1
  book_ok
}
if installed; then
  refused_note
  echo "capsulectl $V and the capsulectl-book plugin: already installed in ~/.local/bin"
  exit 0
fi
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT; mkdir "$D/book"
gh release download "$V" -R action-state-group/capsule-cli -D "$D" -p SHA256SUMS -p "capsulectl-$V-$P"
(cd "$D" && grep " capsulectl-$V-$P\$" SHA256SUMS | shasum -a 256 -c)
gh release download "capsulectl/$V" -R action-state-group/evidencebook -D "$D/book" -p SHA256SUMS -p "capsulectl-book-$V-$P" -p "standard-history-$V.tar.gz"
(cd "$D/book" && grep " capsulectl-book-$V-$P\$" SHA256SUMS | shasum -a 256 -c)
(cd "$D/book" && grep " standard-history-$V.tar.gz\$" SHA256SUMS | shasum -a 256 -c)
mkdir -p ~/.local/bin ~/.local/lib/capsulectl/plugins
# the view the plugin declares goes in first, so `capsulectl plugin ls` has nothing refused
tar -xzf "$D/book/standard-history-$V.tar.gz" -C ~/.local/lib/capsulectl/plugins
install -m 755 "$D/capsulectl-$V-$P" ~/.local/bin/capsulectl
~/.local/bin/capsulectl plugin install "$D/book/capsulectl-book-$V-$P" | jq -r .version_check
book_ok || { echo "capsulectl does not load the book plugin just installed at $V, or refuses its view (capsulectl plugin ls says why)" >&2; exit 1; }
refused_note
echo "capsulectl $V and the capsulectl-book plugin: installed in ~/.local/bin"
