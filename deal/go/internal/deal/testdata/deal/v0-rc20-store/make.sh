#!/usr/bin/env bash
# Writes an x-deal-v0 deal store the way capsulectl-deal v0.1.0-rc20 does (a
# release from before deals on books, which could still start an x-deal-v0
# deal), for the test that such a store still opens, verifies and finishes its
# deal (evidencebook#656).
#
# The store holds one purchase, checked and paid: `deal open`, `deal check`,
# `deal note --kind act`. ids.json names it.
#
# Usage: make.sh CAPSULECTL_RC20 PLUGIN_RC20 [OUT_DIR], the two release files
# of capsule-cli v0.1.0-rc20:
# capsulectl-v0.1.0-rc20-<os>-<arch> and
# capsulectl-v0.1.0-rc20-plugin-deal-<os>-<arch>.
#
# OUT_DIR defaults to this directory. The store directory in deal.yaml is
# written as @STORE@, which the test replaces with its copy of the store. Keys
# and ids are fresh on every run, so a rebuild rewrites every file; the keys
# are this fixture's only.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$1" plugin="$2" out="${3:-$here}"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
export HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config" XDG_DATA_HOME="$work/home/.data" CAPSULE_DEAL_CHECK_URL=
mkdir -p "$HOME"
cp "$plugin" "$work/capsulectl-deal"; chmod +x "$work/capsulectl-deal"
"$bin" plugin install "$work/capsulectl-deal" >/dev/null
c() { "$bin" --profile deal deal "$@"; }
j() { printf '%s' "$2" >"$work/$1"; echo "$work/$1"; }
c init --dir "$HOME/store" --no-witness >/dev/null 2>&1
id=$(c open --input "$(j open.json '{"type":"purchase","channel":"web","demo":true,
 "intent":{"verbatim":"buy me a funny otter sticker for at most 5 dollars","max_total_minor":500,"allowed":["pay"]},
 "who":{"name":"Sticker Marketplace","domain":"stickers.example"},
 "terms":{"item":"otter sticker","price_minor":454,"currency":"USD"},
 "recourse":{"rail":"card","refundable":true}}')" | jq -er .deal_id)
c check --deal "$id" --input "$(j pay.json '{"action":"pay","amount_minor":454,"authorized_max_minor":454,"terms":{"item":"otter sticker","price_minor":454,"currency":"USD"}}')" >/dev/null
c note --deal "$id" --kind act --input "$(j act.json '{"action":"pay","amount_minor":454}')" >/dev/null

mkdir -p "$out/store"
for f in deal.db signing.seed checkpoint.seed; do cp "$HOME/store/$f" "$out/store/$f"; done
sed -e "s|$HOME/store|@STORE@|g" "$XDG_CONFIG_HOME/capsule/profiles/deal.yaml" >"$out/deal.yaml"
jq -n --arg deal "$id" '{deal: $deal}' >"$out/ids.json"
