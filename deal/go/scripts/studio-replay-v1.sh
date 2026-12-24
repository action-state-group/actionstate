#!/usr/bin/env bash
# studio-replay-v1.sh seed   FIXTURE SELLER_HOME BUYER_HOME REFEREE_HOME
# studio-replay-v1.sh rule   FIXTURE SELLER_HOME BUYER_HOME REFEREE_HOME DEAL_ID
#
# The x-deal-v1 replay for the Terms Pack Studio (evidencebook#1344): the ten sticker trades of
# testdata/studio/sticker-trades.json, told with the verbs skills/deal/references/
# purchase.md and sale.md teach, into a seller's and a buyer's deal store, and a referee's
# profile that the offers name as their adjudicator. Same story as the x-deal-v0 replay: the
# seller sells a fox sticker ten times; in trade 7 the buyer pays 175 where the offer said 150.
#
# Each trade: the buyer's offer, the seller's `deal receive`, intent and admission on each side
# (the admission decision is capsule-engine's own output for the demo, testdata/studio/
# admission.json, with a nonce of its own per deal), the agreement both ways, the buyer's
# `deal settle` legs and the seller's payee leg, the seller's `deal perform` delivery, and a
# statement from each side. Every file one side sends, the other side keeps with `deal receive`.
#
# seed (the default seed, run by the Studio) leaves trade 7 open to dispute: the buyer's
# statement says the seller's row charged_as_agreed was not met, the seller's says it was
# (the payment itself is checked on the buyer's row paid_as_agreed, which the sides also read
# differently). It prints one JSON
# object per trade, then a summary object whose `disputable` is trade 7's deal id; each store is
# then checkpointed (`deal tick --now`), so `deal list` and `deal report` read it at once.
#
# rule runs on trade 7's deal, never in the seed: the buyer disputes charged_as_agreed (`deal dispute`),
# each party writes the adjudicator copy of its book, the referee rules (`deal ruling`, with the buyer's signed offer) and both
# parties keep the ruling (`deal receive`), and each store is checkpointed again. It prints one
# JSON object with the ruling's digest.
#
# Each home is an XDG_CONFIG_HOME holding the profile `deal`. A home with no `deal` profile gets
# one, with its store under <home>/deal-store (materiality builtin:neutral, no witness); the
# referee's profile checkpoints with its record key, as `deal ruling` needs. A home that already
# has a profile is used as it is. Seal times are the replay's own clock, so replay into fresh
# homes: running seed twice adds twenty trades.
#
# Needs capsulectl with the deal plugin on PATH, jq, openssl and shasum. Exit 1 on the first
# failed step.
set -euo pipefail

usage() {
  echo "usage: studio-replay-v1.sh seed|rule FIXTURE SELLER_HOME BUYER_HOME REFEREE_HOME [DEAL_ID]" >&2
  exit 2
}
[ $# -ge 5 ] || usage
mode=$1
fixture=$2
here=$(cd "$(dirname "$0")" && pwd)
admission_file=${STUDIO_ADMISSION:-$(dirname "$fixture")/admission.json}
for h in "$3" "$4" "$5"; do mkdir -p "$h"; done
seller_home=$(cd "$3" && pwd)
buyer_home=$(cd "$4" && pwd)
referee_home=$(cd "$5" && pwd)
case "$mode" in
seed) [ $# -eq 5 ] || usage ;;
rule) [ $# -eq 6 ] || usage ;;
*) usage ;;
esac
[ -s "$fixture" ] || { echo "no fixture at $fixture" >&2; exit 2; }
[ -s "$admission_file" ] || { echo "no admission decision at $admission_file" >&2; exit 2; }
for c in capsulectl jq openssl shasum; do
  command -v "$c" >/dev/null || { echo "$c is not on PATH" >&2; exit 2; }
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# side HOME VERB...: capsulectl deal VERB... on the profile `deal` under that config home.
side() {
  local home=$1
  shift
  XDG_CONFIG_HOME=$home capsulectl --profile deal deal "$@"
}
has_profile() { XDG_CONFIG_HOME=$1 capsulectl --profile deal profile show deal >/dev/null 2>&1; }
ensure_store() {
  local home=$1
  has_profile "$home" || side "$home" init --dir "$home/deal-store" --materiality builtin:neutral --no-witness >/dev/null 2>&1
}
ensure_referee() {
  local home=$1
  has_profile "$home" && return 0
  # `deal ruling` checkpoints with the referee's record key: one seed for both.
  ( umask 077; openssl rand -hex 32 >"$work/referee.seed" )
  side "$home" init --dir "$home/deal-store" --materiality builtin:neutral --no-witness \
    --signing-key-file "$work/referee.seed" --checkpoint-key-file "$work/referee.seed" >/dev/null 2>&1
}
# key_of HOME: the public key of that profile's record signing key, which an offer's `to` and
# adjudicator name.
key_of() {
  local seed
  seed=$(XDG_CONFIG_HOME=$1 capsulectl --profile deal profile show deal | jq -r .Signing.File)
  capsulectl key show-public "$seed" | jq -r .public_key
}
# fresh_admission OUT: the demo's capsule-engine admission decision with a nonce of its own: one
# engine output is sealed for one deal only.
fresh_admission() { jq --arg n "$(openssl rand -hex 32)" '.admit.nonce=$n' "$admission_file" >"$1"; }

ensure_store "$seller_home"
ensure_store "$buyer_home"
ensure_referee "$referee_home"
seller_key=$(key_of "$seller_home")
referee_key=$(key_of "$referee_home")
pack_digest=$(jq -r .pack.digest "$admission_file")

item=$(jq -r .item "$fixture")
currency=$(jq -r .currency "$fixture")
rules_url=$(jq -r .referee.rules_url "$fixture")
rules_digest=$(jq -r .referee.rules_digest "$fixture")
forum=$(jq -r .referee.forum "$fixture")
network=eip155:8453

if [ "$mode" = rule ]; then
  deal=$6
  row=charged_as_agreed
  # Only the deal whose charge the two sides read differently is disputed: any other deal is
  # refused before anything is sealed.
  status=$(side "$buyer_home" report --deal "$deal" | jq -r --arg row "$row" '.report.rows[]|select(.id==$row)|.status')
  # (in_dispute: a run stopped after the dispute was sealed finds it again and goes on.)
  case "$status" in in_disagreement | in_dispute) ;; *)
    echo "deal $deal: row $row is $status, not in_disagreement; rule takes the disputable deal the seed printed" >&2
    exit 2
    ;;
  esac
  d="$work/ruling"
  mkdir -p "$d"
  side "$buyer_home" dispute --deal "$deal" --row "$row" --forum "$forum" --out "$d/dispute.json" >/dev/null
  side "$seller_home" receive "$d/dispute.json" >/dev/null
  # The referee reads each side's book from its adjudicator copy, as of a checkpoint that
  # covers the dispute.
  for who in buyer seller; do
    home=$buyer_home
    [ "$who" = seller ] && home=$seller_home
    side "$home" tick --now >/dev/null
    side "$home" report --deal "$deal" --share adjudicator --to "Studio referee" --bundle "$d/$who-copy.json" >/dev/null
  done
  # The referee needs the signed offer to know who owes the row: the buyer's keep copy carries
  # it, and its adjudicator copy does not.
  side "$buyer_home" report --deal "$deal" --share keep --bundle "$d/buyer-keep.json" >/dev/null
  jq -ec '.extensions["x-deal-v1"].book.offer' "$d/buyer-keep.json" >"$d/offer.json"
  ruling=$(side "$referee_home" ruling --deal "$deal" --row "$row" --value not_met --against seller --final \
    --offer "$d/offer.json" --dispute "$d/dispute.json" --copy "$d/buyer-copy.json" --copy "$d/seller-copy.json" --out "$d/ruling.json")
  side "$buyer_home" receive "$d/ruling.json" >/dev/null
  side "$seller_home" receive "$d/ruling.json" >/dev/null
  side "$buyer_home" tick --now >/dev/null
  side "$seller_home" tick --now >/dev/null
  jq -nc --arg deal "$deal" --arg ruling "$(jq -r .ruling <<<"$ruling")" --arg row "$row" \
    '{ruled:$deal,row:$row,value:"not_met",against:"seller",ruling:$ruling}'
  exit 0
fi

count=$(jq '.trades | length' "$fixture")
disputable=""
# The seller's x402 receiving address, one for the shop: digits written as letters, as below.
shop_address=0x$(printf 'studio-shop' | shasum -a 256 | cut -c1-40 | tr 0-9 a-fa-d)
for i in $(seq 0 $((count - 1))); do
  t=$(jq -c ".trades[$i]" "$fixture")
  n=$(jq -r .n <<<"$t")
  offer=$(jq -r .offer_minor <<<"$t")
  commit=$(jq -r .commit_minor <<<"$t")
  paid=$(jq -r .paid_minor <<<"$t")
  changed=$(jq -r '.price_change_minor // empty' <<<"$t")
  domain=$(jq -r .buyer_domain <<<"$t")
  name=$(jq -r .buyer_name <<<"$t")
  f="$work/t$n"
  mkdir -p "$f"
  terms=$(jq -nc --arg item "$item" --arg cur "$currency" --argjson p "$offer" '{item:$item,quantity:1,price_minor:$p,currency:$cur}')
  # The rail's reference for the payment: a transaction hash made from the trade number, its
  # digits written as the hex letters a-f, since a run of digits in a reference reads as a phone
  # number and is refused.
  ref=0x$(printf 'studio-order-%s' "$n" | shasum -a 256 | cut -d' ' -f1 | tr 0-9 a-fa-d)

  # Buyer: the offer, to the seller, naming the referee who rules a dispute.
  jq -n --arg to "$seller_key" --argjson terms "$terms" --arg pack "$pack_digest" --argjson p "$offer" --arg cur "$currency" \
    --arg adj "$referee_key" --arg rurl "$rules_url" --arg rdig "$rules_digest" --arg forum "$forum" '{
      role:"buyer",to:$to,terms:$terms,pack_digest:$pack,agree_by:"2099-11-30T00:00:00Z",
      terms_rows:{rows:[
        {id:"paid_as_agreed",owed_by:"buyer",owed:{amount_minor:$p,currency:$cur},due:{at:"2099-11-20T00:00:00Z"},window_end:{at:"2099-12-01T00:00:00Z"},recomputed:true},
        {id:"charged_as_agreed",owed_by:"seller",owed:{price_minor:$p,currency:$cur},due:{at:"2099-11-20T00:00:00Z"},window_end:{at:"2099-12-01T00:00:00Z"}},
        {id:"delivered",owed_by:"seller",owed:{},due:{at:"2099-11-25T00:00:00Z"},window_end:{at:"2099-12-01T00:00:00Z"}}
      ],named:{}},
      adjudicator:{key_id:$adj,rules_digest:$rdig,rules_url:$rurl},forums:[$forum],witnesses:[]}' >"$f/offer.json"
  made=$(side "$buyer_home" offer --input "$f/offer.json" --out "$f/offer.sent.json")
  deal=$(jq -r .deal_id <<<"$made")
  offer_id=$(jq -r .offer <<<"$made")

  # Seller: keeps the offer, seals what the user asked (the opening names the buyer), admits the buyer, agrees.
  side "$seller_home" receive "$f/offer.sent.json" >/dev/null
  jq -n --arg item "$item" --argjson p "$commit" '{verbatim:("Sell my "+$item+" for "+($p|tostring)),party_role:"seller",min_total_minor:100,asked:{item:$item,quantity:1},allowed:["commit"]}' >"$f/seller-intent.json"
  jq -n --arg name "$name" --arg d "$domain" '{type:"purchase",who:{name:$name,domain:$d},recourse:{rail:"x402",refundable:false}}' >"$f/seller-opening.json"
  side "$seller_home" note --deal "$deal" --kind intent --input "$f/seller-intent.json" --opening "$f/seller-opening.json" >/dev/null
  fresh_admission "$f/seller-admission.json"
  s_admit=$(side "$seller_home" admit --deal "$deal" --input "$f/seller-admission.json" | jq -r .admit)
  side "$seller_home" agree "$offer_id" --admit "$s_admit" --out "$f/seller-agreement.json" >/dev/null

  # Buyer: keeps the seller's agreement, seals what the user asked, admits the seller, agrees; the seller keeps it.
  side "$buyer_home" receive "$f/seller-agreement.json" >/dev/null
  jq -n --arg item "$item" --argjson p "$paid" '{verbatim:("Buy a "+$item+" for up to "+($p|tostring)),party_role:"buyer",max_total_minor:$p,asked:{item:$item,quantity:1},allowed:["pay"]}' >"$f/buyer-intent.json"
  echo '{"type":"purchase","who":{"name":"Sticker Shop","domain":"seller.example"},"recourse":{"rail":"x402","refundable":false}}' >"$f/buyer-opening.json"
  side "$buyer_home" note --deal "$deal" --kind intent --input "$f/buyer-intent.json" --opening "$f/buyer-opening.json" >/dev/null
  fresh_admission "$f/buyer-admission.json"
  b_admit=$(side "$buyer_home" admit --deal "$deal" --input "$f/buyer-admission.json" | jq -r .admit)
  side "$buyer_home" agree "$offer_id" --admit "$b_admit" --out "$f/buyer-agreement.json" >/dev/null
  side "$seller_home" receive "$f/buyer-agreement.json" >/dev/null

  # The payment's x402 nonce, which the check names; the transaction above comes after it.
  nonce=0x$(printf 'studio-nonce-%s' "$n" | shasum -a 256 | cut -d' ' -f1 | tr 0-9 a-fa-d)

  # Buyer: checks the payment, settles in two calls, sends the payer leg; seller: the payee leg.
  jq -n --argjson p "$paid" --arg item "$item" --arg cur "$currency" --arg ref "$nonce" --arg to "$shop_address" \
    '{action:"pay",who:{payee:$to},amount_minor:$p,authorized_max_minor:$p,terms:{item:$item,quantity:1,price_minor:$p,currency:$cur},payment_ref:$ref}' >"$f/pay-check.json"
  checked=$(side "$buyer_home" check --deal "$deal" --input "$f/pay-check.json")
  pay_check=$(jq -r .check_id <<<"$checked")
  payee_paused=$(jq '[.differences[] | select(.rule == "payee_or_contact_changed")] | length > 0' <<<"$checked")
  if [ "$(jq -r .proceed <<<"$checked")" != true ]; then
    # The check paused (trade 7: the price is not the one agreed): the buyer sees the card and answers.
    jq -r .card <<<"$checked" >"$f/card.txt"
    side "$buyer_home" note --deal "$deal" --kind approval --check "$pay_check" --choice proceed \
      --said "yes, pay $paid" --shown-card "$f/card.txt" >/dev/null
  fi
  side "$buyer_home" settle --deal "$deal" --sent --check "$pay_check" --payment-ref-type x402.transaction --payment-ref-network "$network" >/dev/null
  side "$buyer_home" settle --deal "$deal" --check "$pay_check" --status settled --payment-ref "$ref" --payment-ref-network "$network" --out "$f/payer-leg.json" >/dev/null
  side "$seller_home" receive "$f/payer-leg.json" >/dev/null
  side "$seller_home" settle --deal "$deal" --received "$paid" --receive-fee 0 --status settled \
    --payment-ref-type x402.transaction --payment-ref "$ref" --payment-ref-network "$network" --out "$f/payee-leg.json" >/dev/null
  side "$buyer_home" receive "$f/payee-leg.json" >/dev/null

  # Seller: checks the commitment at the agreed price and delivers; the buyer keeps the act.
  jq -n --argjson p "$commit" --arg item "$item" --arg cur "$currency" \
    '{action:"commit",amount_minor:$p,terms:{item:$item,quantity:1,price_minor:$p,currency:$cur,handover:"shipped"}}' >"$f/commit-check.json"
  commit_check=$(side "$seller_home" check --deal "$deal" --input "$f/commit-check.json" | jq -r .check_id)
  side "$seller_home" perform --deal "$deal" --act deliver --check "$commit_check" --observed carrier_scan --out "$f/perform.json" >/dev/null
  side "$buyer_home" receive "$f/perform.json" >/dev/null

  # How it went, each side. A price raised after the agreement is where the sides differ: the
  # buyer says neither the payment nor the charge was as agreed, the seller says both were.
  b_price=met
  [ -n "$changed" ] && b_price=not_met
  side "$buyer_home" statement --deal "$deal" --statement "paid_as_agreed=$b_price" --statement "charged_as_agreed=$b_price" --statement delivered=met --out "$f/buyer-statement.json" >/dev/null
  side "$seller_home" statement --deal "$deal" --statement paid_as_agreed=met --statement charged_as_agreed=met --statement delivered=met --out "$f/seller-statement.json" >/dev/null
  side "$seller_home" receive "$f/buyer-statement.json" >/dev/null
  side "$buyer_home" receive "$f/seller-statement.json" >/dev/null

  [ -n "$changed" ] && disputable=$deal
  jq -nc --argjson n "$n" --arg deal "$deal" --argjson offer "$offer" --argjson commit "$commit" --argjson paid "$paid" --argjson payee_paused "$payee_paused" \
    '{trade:$n,deal_id:$deal,offer_minor:$offer,commit_minor:$commit,paid_minor:$paid,payee_paused:$payee_paused}'
done
# A checkpoint over each book, so `deal report` and `deal list` read it at once.
side "$buyer_home" tick --now >/dev/null
side "$seller_home" tick --now >/dev/null
jq -nc --argjson n "$count" --arg d "$disputable" '{replayed:$n,disputable:$d}'
