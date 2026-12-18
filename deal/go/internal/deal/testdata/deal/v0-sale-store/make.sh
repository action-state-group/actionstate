#!/usr/bin/env bash
# Writes an x-deal-v0 deal store holding sales, the way capsulectl-deal
# v0.1.4 (the last release with `deal open` and `deal sale`) does, for the
# tests of what an existing x-deal-v0 sale can still do after those commands
# were removed (evidencebook#1279):
#
# - sale "live": a listing posted on marketplace.example (condition, price)
#   and still live; a listing posted on other.example (price) and taken down
#   with `deal sale unpost`; two buyers' threads (buyer-a.example and
#   buyer-b.example); its sale bundle (sale-bundle.json) and its export
#   (sale-export.json).
# - sale "closed": a sale closed with `deal sale close`, no thread.
# - sale "checked": one buyer's thread (buyer-c.example) checked between
#   listing steps: an offer check before any post; a post on
#   marketplace.example (condition, price), an offer check; a re-post there
#   stating no class, an offer check; a post on other-market.example
#   (condition, price), a commit check; both listings taken down, the sale
#   closed. Its log and the thread's records are exported
#   (checked-sale-export.json, checked-thread-export.json) for the profile
#   checker's listing_classes rules.
#
# Usage: make.sh CAPSULECTL_V014 PLUGIN_ROOT_V014 [OUT_DIR], where
# CAPSULECTL_V014 is capsule-cli's capsulectl at v0.1.4 and PLUGIN_ROOT_V014
# a directory holding only capsulectl-deal built from capsulectl/v0.1.4:
#
#   GOBIN=$bin go install github.com/action-state-group/capsule-cli/cmd/capsulectl@v0.1.4
#   GOBIN=$plugins go install github.com/action-state-group/evidencebook/capsulectl/cmd/capsulectl-deal@v0.1.4
#
# OUT_DIR defaults to this directory; only the files listed below are
# replaced in it. The store directory in deal.yaml is written as @STORE@,
# which a test replaces with its copy of the store, and the example
# materiality predicate's path as @NEUTRAL@. Keys and ids are fresh on
# every run, so a rebuild rewrites every file.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$1" plugins="$2" out="${3:-$here}"
neutral="$(cd "$here/../../../../../.." && pwd)/dealprofile/x-deal-v0/materiality-predicate/neutral.json"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
export HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config" CAPSULECTL_PLUGIN_ROOTS="$plugins" CAPSULE_DEAL_CHECK_URL=
mkdir -p "$HOME"
c() { "$bin" --profile deal deal "$@"; }
j() { printf '%s' "$2" >"$work/$1"; echo "$work/$1"; }
"$bin" deal init --profile deal --dir "$HOME/store" --no-witness --materiality "$neutral" >/dev/null 2>&1
c set-version x-deal-v0 >/dev/null

sale_in=$(j sale.json '{"type": "purchase", "demo": true,
 "intent": {"verbatim": "Sell my example bicycle; ask 1900, not under 1700", "min_total_minor": 170000,
            "asked": {"item": "example bicycle", "quantity": 1}, "allowed": ["offer", "commit"]},
 "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 190000, "currency": "USD"},
 "recourse": {"rail": "card", "refundable": false}}')

# post SALE PLATFORM TEXT CLASSES_JSON: the check, the user's "post it" on its
# card, then the post act.
post() {
  local posting check
  posting=$(jq -cn --arg text "$3" --arg platform "$2" --argjson classes "$4" '{text: $text, classes: $classes, platform: $platform}')
  check=$(c check --deal "$1" --input "$(j post-check.json "{\"action\":\"post\",\"posting\":$posting}")")
  jq -r .card <<<"$check" >"$work/card.txt"
  c note --deal "$1" --kind approval --check "$(jq -r .check_id <<<"$check")" --choice proceed --said "post it" --shown-card "$work/card.txt" >/dev/null
  c note --deal "$1" --kind act --input "$(j post-act.json "{\"action\":\"post\",\"posting\":$posting}")" >/dev/null
}
thread() {
  c open --sale "$1" --input "$(j thread.json "{\"channel\": \"marketplace\", \"who\": {\"name\": \"Example Buyer\", \"domain\": \"$2\"}, \"terms\": {\"price_minor\": 190000}}")" | jq -er .deal_id
}

live=$(c sale new --input "$sale_in" | jq -er .sale_id)
post "$live" marketplace.example "Example bicycle, ridden twice, no scratches. Asking \$1,900." '["condition","price"]'
post "$live" other.example "Example bicycle. Asking \$1,900." '["price"]'
c sale unpost --sale "$live" --platform other.example >/dev/null
a=$(thread "$live" buyer-a.example)
b=$(thread "$live" buyer-b.example)
c sale bundle --sale "$live" --out "$work/sale-bundle.json" >/dev/null
c sale export --sale "$live" --output "$work/sale-export.json" >/dev/null

closed=$(c sale new --input "$sale_in" | jq -er .sale_id)
c sale close --sale "$closed" >/dev/null

offer=$(j offer.json '{"action":"offer","amount_minor":190000,"terms":{"item":"example bicycle","quantity":1,"price_minor":190000}}')
commit=$(j commit.json '{"action":"commit","amount_minor":190000,"terms":{"item":"example bicycle","quantity":1,"price_minor":190000}}')
checked=$(c sale new --input "$sale_in" | jq -er .sale_id)
t=$(thread "$checked" buyer-c.example)
# The profile checker orders the sale's log and the thread's by second: each
# step here is a second after the one before (no capsulectl build takes a
# clock), so none is reported as not independently established.
s() { sleep 1.1; }
s; c check --deal "$t" --input "$offer" >/dev/null
s; post "$checked" marketplace.example "Example bicycle, ridden twice, no scratches. Asking \$1,900." '["condition","price"]'
s; c check --deal "$t" --input "$offer" >/dev/null
s; post "$checked" marketplace.example "Example bicycle." '[]'
s; c check --deal "$t" --input "$offer" >/dev/null
s; post "$checked" other-market.example "Example bicycle, no scratches, \$1,900." '["condition","price"]'
s; c check --deal "$t" --input "$commit" >/dev/null
s; c sale unpost --sale "$checked" --platform marketplace.example >/dev/null
c sale unpost --sale "$checked" --platform other-market.example >/dev/null
c sale close --sale "$checked" >/dev/null
c sale export --sale "$checked" --output "$work/checked-sale-export.json" >/dev/null
c export --deal "$t" --output "$work/checked-thread-export.json" >/dev/null

mkdir -p "$out/store"
for f in deal.db signing.seed checkpoint.seed deal_version; do cp "$HOME/store/$f" "$out/store/$f"; done
sed -e "s|$HOME/store|@STORE@|g" -e "s|$neutral|@NEUTRAL@|g" "$XDG_CONFIG_HOME/capsule/profiles/deal.yaml" >"$out/deal.yaml"
cp "$work/sale-bundle.json" "$work/sale-export.json" "$work/checked-sale-export.json" "$work/checked-thread-export.json" "$out/"
jq -n --arg live "$live" --arg a "$a" --arg b "$b" --arg closed "$closed" --arg checked "$checked" --arg c "$t" \
  '{live: $live, thread_a: $a, thread_b: $b, closed: $closed, checked: $checked, thread_c: $c}' >"$out/sales.json"
