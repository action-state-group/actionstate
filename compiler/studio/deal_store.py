#!/usr/bin/env python3
"""Read a seller's deal store into the transactions compiler/evaluators/transaction.py folds.

The shapes are evidencebook-deal's (testdata/studio/README.md, PR 142): `capsulectl
--profile deal deal list --json` names the closed deals (kind "deal"), and
`deal export --deal ID --output FILE` writes a JSON array of sealed records, each
with `at` (or `x-deal-v0.at`), `type` and `body`. Per deal:

    offered_price   the last action-record/v0 {action: "offer"} amount_minor
    accepted_price  the action-record/v0 {action: "commit"} amount_minor, or the
                    price of a detail_change record after the commit that moved the
                    price (x-deal-v0.record_type, body.changed has "price",
                    body.terms.price_minor): what the seller charged; on a
                    deal with no commit record, the action-outcome/v0
                    unchecked_action's attempted commit amount_minor (the price
                    the seller tried to charge, so a changed price is a miss
                    and not "not evaluable")
    offered_currency, accepted_currency
                    the currency stated by the record each of those amounts comes from.
                    A detail_change is a delta over the commit and replaces only what
                    body.changed names: a changed price keeps the currency in force (the
                    commit's, or an earlier change's), a changed currency
                    (body.terms.currency) replaces it
    paid_at         `at` of the evidence record with source x402_settle_response (x402)
                    or lightning_wallet (Lightning, `--pay lexe`): the two sources
                    `deal note --kind payment_received` seals
    delivered_at    `at` of the evidence record with source seller_handoff
    backfilled      true when every record carries provenance_mode.mode "backfilled"
                    (AAC 5.3(bis)): the sale was imported, not recorded as it happened
    contemporaneous true when every record carries provenance_mode.mode "contemporaneous":
                    the sale was recorded as it happened. A sale whose records state neither
                    (or mix modes) carries neither member: its provenance is unknown

A fact the records do not carry stays absent, and the fold reports not_evaluable.

An x-deal-v1 deal opens at agreement and never closes, and `deal export` refuses it: its
verifiable export is the deal book's Evidence Bundle (`deal report --deal ID --bundle FILE`, a
keep copy that cuts no checkpoint and seals nothing). `sale_from_bundle` reads that bundle with
the same sale members (evidencebook deal/go/internal/deal, deal_v1_list.go and deal_report.go):

    offered_price   the offer's terms.price_minor (extensions.x-deal-v1.book.offer)
    accepted_price  the amount the seller's own payee-observed settlement record says it
                    received (records[].settlement, leg payee_observed, status settled, in
                    minor units of the offer's currency, stated at that currency's own
                    assetScale: 11 for BTC (msat, the ARD demo's), else 2; a leg a later one
                    supersedes, a refund leg and a remedy leg are not the payment). Only a leg
                    the seller's key signed counts: the buyer records receiving what the seller
                    owes under the same leg name. The seller's key is the one the holder's own
                    agreement gives (x-deal-v1.book.agreement); without it there is no price. The leg's terms_ref is
                    the id of this offer's sent Capsule, and the offer has a payment row the buyer owes: a
                    payee leg is the other side's from the row's owing party (PROFILE.md, settle). On a v1 deal the seller's commit is the
                    agreed price, so a payment that differs from the offer is only visible
                    here: price_as_offered reads "the seller was paid the price offered"
    paid_at         that settlement record's observed_at
    delivered_at    the `at` of the perform record with act "deliver", or "delivered" as the
                    ARD demo's sellers record it (extensions.evidencebook/payloads,
                    x-deal-v1.record_type perform)

Each is absent unless exactly one such record exists. A v1 deal carries no provenance_mode.
"""
import base64
import hashlib
import json
import os
import pathlib
import re
import shlex
import subprocess
import tempfile


# `deal note --kind payment_received` seals the payee-observed leg as evidence with
# source x402_settle_response (x402) or lightning_wallet (Lightning)
# (evidencebook-deal internal/deal/deal_settlement.go).
PAYMENT_SOURCES = ("x402_settle_response", "lightning_wallet")

# The assetScale of an amount in minor units of a currency (evidencebook dealprofile.AssetScale): BTC is counted in
# msat, scale 11. Any other currency is read at scale 2 only, as before: a currency whose minor units differ (JPY) is
# not read, so its amount stays absent rather than wrong.
BTC_MSAT_SCALE = 11
DELIVER_ACTS = ("deliver", "delivered")


class StoreError(Exception):
    """A refusal, said in words."""


def _at(rec):
    at = rec.get("at")
    if at is None and isinstance(rec.get("x-deal-v0"), dict):
        at = rec["x-deal-v0"].get("at")
    return at


def _minor(v):
    return v if isinstance(v, int) and not isinstance(v, bool) else None


def _amount(body):
    v = body.get("amount_minor") if isinstance(body, dict) else None
    return v if isinstance(v, int) and not isinstance(v, bool) else None


def _currency(v):
    """The currency a record states, as written (the fold compares codes); None when it states none."""
    return v if isinstance(v, str) and v.strip() else None


def _priced(prefix, body):
    """{<prefix>_price, <prefix>_currency} as one record states them; the currency only when it states one."""
    out = {f"{prefix}_price": _amount(body)}
    if _currency(body.get("currency")):
        out[f"{prefix}_currency"] = body["currency"]
    return out


def sale_from_records(deal_id, records):
    """One normalized sale from a deal's exported records."""
    if not isinstance(records, list):
        raise StoreError(f"deal {deal_id}: the export is not a JSON array of records")
    sale = {"deal_id": deal_id}
    modes = []  # each record's provenance_mode.mode, None when it states none
    attempted = {}
    changed = {}  # what detail_change records after the commit replaced
    for rec in records:
        if not isinstance(rec, dict):
            modes.append(None)  # a record we cannot read states no mode, so the sale is not all-backfilled
            continue
        pm = rec.get("provenance_mode")
        modes.append(pm.get("mode") if isinstance(pm, dict) else None)
        body = rec.get("body") if isinstance(rec.get("body"), dict) else {}
        x = rec.get("x-deal-v0") if isinstance(rec.get("x-deal-v0"), dict) else {}
        # typed records carry `type`; x-deal-v0 records (evidence, baseline, close,
        # detail_change) carry none, their kind is x-deal-v0.record_type
        kind = rec.get("type") or x.get("record_type")
        if x.get("record_type") == "detail_change":
            # The seller moved a term after the commit: the price actually charged.
            terms = body.get("terms") if isinstance(body.get("terms"), dict) else {}
            names = body.get("changed") if isinstance(body.get("changed"), list) else []
            if "commit_seen" in sale:
                if "price" in names and _minor(terms.get("price_minor")) is not None:
                    changed["accepted_price"] = terms["price_minor"]
                if "currency" in names and _currency(terms.get("currency")):
                    changed["accepted_currency"] = terms["currency"]
        elif kind == "action-record/v0":
            if body.get("action") == "offer" and _amount(body) is not None:
                sale.pop("offered_currency", None)
                sale.update(_priced("offered", body))
            elif body.get("action") == "commit" and _amount(body) is not None:
                sale.pop("accepted_currency", None)
                sale.update(_priced("accepted", body))
                sale["commit_seen"] = True
                changed = {}  # a later commit supersedes an earlier change
        elif kind == "action-outcome/v0" and body.get("status") == "unchecked_action":
            att = body.get("attempted")
            if isinstance(att, dict) and att.get("action") == "commit" and _amount(att) is not None:
                attempted = _priced("accepted", att)
        elif kind == "evidence":
            if body.get("source") in PAYMENT_SOURCES and _at(rec):
                sale["paid_at"] = _at(rec)
            elif body.get("source") == "seller_handoff" and _at(rec):
                sale["delivered_at"] = _at(rec)
    if modes and all(m == "backfilled" for m in modes):
        sale["backfilled"] = True  # absent otherwise, so a sale's digest only changes when it states a mode
    elif modes and all(m == "contemporaneous" for m in modes):
        sale["contemporaneous"] = True
    sale.pop("commit_seen", None)
    if "accepted_price" not in sale:
        sale.update(attempted)
    sale.update(changed)
    return sale


# `deal list --json` states of an x-deal-v1 deal that has an agreement (deal_v1_list.go): the
# others (offered, offer_received, agreeing, declined, cancelled) have no agreement to rehearse.
V1_AGREED_STATES = ("open", "settled")


PAYLOADS_EXTENSION = "evidencebook/payloads"


def no_duplicate_keys(pairs):
    """A json.loads object_pairs_hook that refuses a name given twice: readers differ on which value they keep."""
    seen = set()
    for key, _ in pairs:
        if key in seen:
            said = (f"the file lists contents under {key[:8]} twice." if re.fullmatch(r"[0-9a-f]{64}", key)
                    else f"the file has the name {json.dumps(key)} twice.")
            raise ValueError(f"{said} Do not rely on this file: ask whoever sent it for the original.")
        seen.add(key)
    return dict(pairs)


def _jcs_order(value):
    """`value` with every object's keys in JCS order, which is by UTF-16 code units, not by code points."""
    if isinstance(value, dict):
        return {k: _jcs_order(value[k]) for k in sorted(value, key=lambda k: k.encode("utf-16-be", "surrogatepass"))}
    return [_jcs_order(v) for v in value] if isinstance(value, list) else value


def _sha256_jcs(value):
    """sha256 of the JCS bytes, as a record seals a member and names itself (integers and strings only)."""
    return hashlib.sha256(json.dumps(_jcs_order(value), separators=(",", ":"), ensure_ascii=False).encode(
        "utf-8", "surrogatepass")).hexdigest()


def record_identity(record):
    """The capsule_id a record's own content gives."""
    return _sha256_jcs({k: v for k, v in record.items() if k not in ("capsule_id", "signature", "key_id")})


def sealed_members(bundle):
    """{record id: the disclosed members its record sealed}. ValueError when a record seals a digest and the member
    disclosed for it, or the record itself, is not what that digest and its capsule_id name. A record that seals no
    digest seals no member. Signatures and checkpoints are `capsulectl deal verify`'s to check, not this."""
    records = bundle.get("records") if isinstance(bundle.get("records"), list) else []
    disclosures = bundle.get("disclosures") if isinstance(bundle.get("disclosures"), dict) else {}
    out = {}
    for record in records:
        ident = record.get("capsule_id") if isinstance(record, dict) else None
        entry = disclosures.get(ident) if isinstance(ident, str) and ident else None
        if not isinstance(entry, dict):
            continue
        attestation = record.get("model_attestation")
        sealed = attestation.get("compute_attestation") if isinstance(attestation, dict) else None
        for member in ("agent_input", "agent_output"):
            want = sealed.get(member + "_digest") if isinstance(sealed, dict) else None
            if member not in entry or want is None:
                continue
            if _sha256_jcs(entry[member]) != want or record_identity(record) != ident:
                raise ValueError(f"the contents this file carries for record {ident[:8]} are not what the record "
                                 "sealed. Do not rely on this file: ask whoever sent it for the original.")
            out.setdefault(ident, {})[member] = entry[member]
    return out


def committed_payloads(bundle):
    """{payload digest: the record that commits to it}, from the headers the bundle's records sealed."""
    committed = {}
    for record, members in sorted(sealed_members(bundle).items()):
        header = members.get("agent_input")
        commitments = header.get("payload_commitments") if isinstance(header, dict) else None
        for digest in commitments if isinstance(commitments, list) else ():
            if isinstance(digest, str):
                committed.setdefault(digest, record)
    return committed


def carried_payloads(bundle):
    """(bytes by digest, digests no record names) of the payloads a bundle carries (actionstate#3799). Each is
    filed under the sha256 of its bytes as base64url without padding, and a disclosed record header's
    payload_commitments names that digest (only a header its record sealed names anything). ValueError when
    a disclosed member is not what its record sealed, or bytes are present and do not hash to their name; a
    payload a record names and the bundle leaves out is withheld, which is not an error."""
    committed = committed_payloads(bundle)  # first: a changed header is refused whether or not bytes are carried
    extensions = bundle.get("extensions") if isinstance(bundle.get("extensions"), dict) else {}
    if PAYLOADS_EXTENSION not in extensions:
        return {}, []
    held = extensions[PAYLOADS_EXTENSION]
    if not isinstance(held, dict):
        raise ValueError("the file's carried contents are not readable. Ask whoever sent it for the file again.")
    verified, unnamed = {}, []
    for digest, text in sorted(held.items()):
        data = None
        if isinstance(text, str) and re.fullmatch(r"[A-Za-z0-9_-]*", text) and len(text) % 4 != 1:
            data = base64.urlsafe_b64decode(text + "=" * (-len(text) % 4))
            if base64.urlsafe_b64encode(data).decode().rstrip("=") != text:
                data = None  # unused bits set: not the encoding the producer files
        if data is None or hashlib.sha256(data).hexdigest() != digest:
            if digest in committed:
                wrong = f"the contents this file carries for record {committed[digest][:8]} are not what the record sealed"
            else:
                wrong = f"the contents filed as {digest[:8]} do not match that fingerprint"
            raise ValueError(f"{wrong}. Do not rely on this file: ask whoever sent it for the original.")
        if digest in committed:
            verified[digest] = data
        else:
            unnamed.append(digest)
    return verified, unnamed


def _payloads(bundle):
    """The bundle's payloads a record names, by digest, as JSON objects; one that is not one is left out."""
    out = {}
    for digest, data in carried_payloads(bundle)[0].items():
        try:
            out[digest] = json.loads(data)
        except ValueError:
            continue
    return {d: p for d, p in out.items() if isinstance(p, dict)}


def _one(items):
    return items[0] if len(items) == 1 else None


def _seller_key(book):
    """The seller's record key as the holder's own signed agreement gives it: its signer when the holder
    sells, else the counterparty it names; None when it names none."""
    agreement = book.get("agreement") or {}
    body = (agreement.get("payload") or {}).get("body") or {}
    if body.get("role") == "seller":
        key = (agreement.get("record") or {}).get("key_id")
    elif body.get("role") == "buyer":
        key = body.get("counterparty_key")
    else:
        return None
    return key if isinstance(key, str) and key else None


def _buyer_owes(offer):
    """Whether the offer has a row the buyer owes a payment on."""
    rows = (((offer.get("agent_input") or {}).get("body") or {}).get("terms_rows") or {}).get("rows") or []
    return any(isinstance(r, dict) and r.get("owed_by") == "buyer" and isinstance(r.get("owed"), dict)
               and _minor(r["owed"].get("amount_minor")) is not None and _currency(r["owed"].get("currency")) for r in rows)


def sale_from_bundle(deal_id, bundle):
    """One normalized sale from an x-deal-v1 deal's Evidence Bundle (`deal report --bundle`)."""
    if not isinstance(bundle, dict):
        raise StoreError(f"deal {deal_id}: the bundle is not a JSON object")
    sale = {"deal_id": deal_id}
    ext = bundle.get("extensions") if isinstance(bundle.get("extensions"), dict) else {}
    book = (ext.get("x-deal-v1") or {}).get("book") or {}
    terms = (((book.get("offer") or {}).get("agent_input") or {}).get("body") or {}).get("terms")
    if isinstance(terms, dict) and _minor(terms.get("price_minor")) is not None:
        sale["offered_price"] = terms["price_minor"]
    # The deal's payment: the seller's payee-observed legs a later one of them has not superseded (a pending
    # leg replaced by its settled one) and that are neither a refund nor a remedy. A settle payload names what
    # it supersedes or reverses in body.supersedes / body.reverses, by the digest of that record's payload; a
    # capsule's own payload is the one its disclosure's payload_commitments names.
    try:
        by_digest = _payloads(bundle)
    except ValueError as e:
        raise StoreError(f"deal {deal_id}: {e}")
    disclosures = bundle.get("disclosures") if isinstance(bundle.get("disclosures"), dict) else {}
    offer = book.get("offer") or {}
    offer_capsule = (offer.get("record") or {}).get("capsule_id")
    seller = _seller_key(book) if offer_capsule and _buyer_owes(offer) else None

    def payload_of(record):
        commits = (((disclosures.get(record.get("capsule_id")) or {}).get("agent_input") or {}).get("payload_commitments")) or []
        return commits[0] if len(commits) == 1 else None
    own = []  # (payload digest, body, settlement) of each leg that can be the payment
    for r in bundle.get("records") or []:
        if not isinstance(r, dict) or not isinstance(r.get("settlement"), dict) or r["settlement"].get("leg") != "payee_observed":
            continue
        if seller is None or r.get("key_id") != seller or r["settlement"].get("terms_ref") != offer_capsule:
            continue
        digest = payload_of(r)
        if digest is None or digest not in by_digest:
            continue  # a leg whose payload the bundle does not carry cannot be told from a replaced or refund one
        body = by_digest[digest].get("body") or {}
        if not body.get("reverses") and not body.get("remedy_for"):
            own.append((digest, body, r["settlement"]))
    replaced = {(body.get("supersedes") or {}).get("digest") for _, body, _ in own}
    legs = [settlement for digest, _, settlement in own if digest not in replaced]
    leg = _one(legs)
    if leg and leg.get("status") == "settled":
        got = leg.get("received") if isinstance(leg.get("received"), dict) else {}
        value = got.get("value")
        # the offer's price is in minor units of the offer's own currency: another asset's amount is no price
        same = isinstance(terms, dict) and got.get("assetCode") == terms.get("currency")
        scale = BTC_MSAT_SCALE if got.get("assetCode") == "BTC" else 2
        if same and got.get("assetScale") == scale and isinstance(value, str) and value.isdigit():
            sale["accepted_price"] = int(value)
        if isinstance(leg.get("observed_at"), str):
            sale["paid_at"] = leg["observed_at"]
    delivered = [p for p in by_digest.values() if isinstance(p, dict)
                 and (p.get("x-deal-v1") or {}).get("record_type") == "perform"
                 and (p.get("body") or {}).get("act") in DELIVER_ACTS]
    d = _one(delivered)
    if d and isinstance((d["x-deal-v1"]).get("at"), str):
        sale["delivered_at"] = d["x-deal-v1"]["at"]
    return sale


def sales_from_exports(directory):
    """Sales from a directory of `deal export` files, one per deal, named <deal id>.json."""
    d = pathlib.Path(directory)
    files = sorted(d.glob("*.json")) if d.is_dir() else []
    if not files:
        raise StoreError(f"{directory} holds no deal exports (*.json, one per deal, from `deal export`)")
    sales = []
    for f in files:
        try:
            records = json.loads(f.read_text())
        except (OSError, ValueError) as e:
            raise StoreError(f"cannot read {f}: {e}")
        sales.append(sale_from_records(f.stem, records))
    return sales


def sales_from_store(home, profile="deal", capsulectl="capsulectl", run=subprocess.run, tmp=None):
    """Sales from a live store: `deal list --json`, then per deal `deal export` (a closed x-deal-v0
    deal) or `deal report --bundle` (an agreed x-deal-v1 deal, see the module docstring).
    `home` is the store's XDG_HOME (the replay script's SELLER_XDG_HOME)."""
    env = dict(os.environ, XDG_CONFIG_HOME=str(home), XDG_DATA_HOME=str(home), XDG_STATE_HOME=str(home))
    base = [capsulectl, "--profile", profile, "deal"]

    def call(args):
        p = run(base + args, env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
        if p.returncode != 0:
            raise StoreError(f"{' '.join(base + args)} failed: {p.stderr.strip() or p.stdout.strip()}")
        return p.stdout

    try:
        listing = json.loads(call(["list", "--json"]))
    except ValueError as e:
        raise StoreError(f"deal list --json is not JSON: {e}")
    items = listing.get("deals", listing) if isinstance(listing, dict) else listing
    # `deal list --json` entries: {"deal_id": ..., "kind": "deal", "state": "closed", "version": "x-deal-v1", ...}
    deals = [i for i in items if isinstance(i, dict) and i.get("kind") == "deal"
             and isinstance(i.get("deal_id"), str) and i["deal_id"]]
    ids = [(i["deal_id"], "v1" if i.get("version") == "x-deal-v1" else "v0") for i in deals
           if (i.get("version") == "x-deal-v1" and i.get("state") in V1_AGREED_STATES)
           or (i.get("version") != "x-deal-v1" and i.get("state") == "closed")]
    waiting = [i["deal_id"] for i in deals if i.get("version") == "x-deal-v1" and i.get("state") == "not_checkpointed"]
    if waiting:
        raise StoreError(f"{len(waiting)} x-deal-v1 deal(s) have records no checkpoint covers yet ({', '.join(waiting)}): "
                         f"run `XDG_CONFIG_HOME={shlex.quote(str(home))} XDG_DATA_HOME={shlex.quote(str(home))} "
                         f"XDG_STATE_HOME={shlex.quote(str(home))} capsulectl --profile {profile} deal tick --now`, "
                         "then read the store again")
    if any("/" in d or ".." in d for d, _ in ids):
        raise StoreError("a deal id in the listing is not a plain id")
    if not ids:
        raise StoreError(f"{home} holds no closed x-deal-v0 deals and no agreed x-deal-v1 deals")
    sales = []
    with tempfile.TemporaryDirectory(prefix="terms-export-", dir=tmp) as t:
        for n, (did, kind) in enumerate(ids):
            out_file = pathlib.Path(t) / f"{n}.json"
            if kind == "v1":
                call(["report", "--deal", did, "--bundle", str(out_file)])
                try:
                    bundle = json.loads(out_file.read_text(), object_pairs_hook=no_duplicate_keys)
                except ValueError as e:
                    raise StoreError(f"deal {did}: {e}")
                sales.append(sale_from_bundle(did, bundle))
            else:
                call(["export", "--deal", did, "--output", str(out_file)])
                sales.append(sale_from_records(did, json.loads(out_file.read_text())))
    return sales
