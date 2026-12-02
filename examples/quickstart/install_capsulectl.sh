#!/usr/bin/env bash
# install_capsulectl.sh -- capsulectl and its capsulectl-book plugin, from the latest release both capsule-cli and
# evidencebook have published (scripts/latest_release.sh), into ~/.local/bin. Needs gh signed in, curl, jq, shasum.
# Stops, and installs nothing, if GitHub cannot say which release or a checksum fails. Run it with bash.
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
~/.local/bin/capsulectl plugin ls | jq -e '(.plugins[] | select(.name == "book")) and ([.plugins[] | .presentations_refused // empty] | length == 0)' >/dev/null
echo "capsulectl $V and the capsulectl-book plugin: installed in ~/.local/bin"
