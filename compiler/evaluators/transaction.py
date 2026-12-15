#!/usr/bin/env python3
"""The transaction evaluator: three recomputed folds over a seller's
transactions (a deal between a buyer and a seller, whatever is sold), decided
from each transaction's own record with no model and no key.

A deal pack (`scope.kind: deal`; packs/sticker-sale and
packs/coffee-beans-sale are the example packs) names this module as its
`evaluator: transaction`; compiler/studio/terms.py runs it (`terms run`, `terms test`).
Terms Pack Studio first demo, evidencebook-skills#117.

A transaction is one normalized dict, the fields the deal store's records carry once
read (the field names are the replay fixture's, evidencebook-deal#136):

    deal_id          the transaction's id
    offered_price    the asking price the goods were offered at (minor units)
    accepted_price   the price the buyer accepted and the seller committed to
    offered_currency, accepted_currency
                     the currency each of the two prices is stated in, when the record
                     states one
    paid_at          when the payment was received (RFC 3339 UTC)
    delivered_at     when the seller reports the goods were delivered (RFC 3339 UTC)

The folds, each met / not_met / not_evaluable. A fold that lacks a field it
needs is not_evaluable, never not_met: a transaction that is not delivered yet has not
missed a delivery term.

    paid_before_delivered      paid_at is not after delivered_at. The packs' rows say
                               "paid no later than the delivery time the seller
                               reports" (Sherlock2's ruling on evidencebook-skills#194),
                               so payment at the very instant of the reported delivery
                               meets it
    delivered_within_days(N)   delivered_at - paid_at is between zero and N whole days
                               (N is written in the row's `check`, so the
                               number a seller edits lives inside the row); a
                               delivery reported before payment is not_met, never a
                               pass, so a row read alone cannot hide it
    price_as_offered           accepted_price equals offered_price, in the same currency
                               (codes compared without regard to case, never converted):
                               two different currencies are not_met, a currency on one side
                               only is not_evaluable, and with none on either side the
                               amounts alone decide (Sherlock2's ruling on
                               evidencebook-skills#977). An x-deal-v0 record
                               carries no amount actually paid, so there this says the
                               seller accepted the price offered, not that the buyer was
                               charged it; an x-deal-v1 sale's accepted_price is the amount
                               the seller's own payee-observed settlement record says it
                               received (compiler/studio/deal_store.py), so there it says
                               the seller was paid the price offered

`CHECKS` is the closed list of check names a row may use; `CASES` builds the two
transactions per check (one met, one not) that `terms test` runs.
"""
import datetime
import re

CHECK_RE = re.compile(r"\A([a-z_]+)(?:\((\d+)\))?\Z")


def parse_check(check):
    """('name', arg_or_None) from a row's check string, or None when it is not
    one name with at most one whole-number argument."""
    m = CHECK_RE.match(check) if isinstance(check, str) else None
    if not m:
        return None
    return m.group(1), (int(m.group(2)) if m.group(2) is not None else None)


def _time(value):
    if not isinstance(value, str):
        return None
    try:
        t = datetime.datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        return None
    return t if t.tzinfo is not None else None  # RFC 3339 carries an offset; a bare time is no time


def _minor(value):
    """A price in minor units: a whole number, never a bool, string or object."""
    return value if isinstance(value, int) and not isinstance(value, bool) else None


def _currency(value):
    """A currency code, upper-cased; None unless the value is a non-blank string."""
    return value.strip().upper() if isinstance(value, str) and value.strip() else None


def paid_before_delivered(deal, arg):
    paid, delivered = _time(deal.get("paid_at")), _time(deal.get("delivered_at"))
    if paid is None or delivered is None:
        return "not_evaluable"
    return "met" if paid <= delivered else "not_met"


def delivered_within_days(deal, arg):
    paid, delivered = _time(deal.get("paid_at")), _time(deal.get("delivered_at"))
    if paid is None or delivered is None:
        return "not_evaluable"
    gap = delivered - paid
    return "met" if datetime.timedelta(0) <= gap <= datetime.timedelta(days=arg) else "not_met"


def price_as_offered(deal, arg):
    offered, accepted = _minor(deal.get("offered_price")), _minor(deal.get("accepted_price"))
    if offered is None or accepted is None:
        return "not_evaluable"
    offered_in, accepted_in = _currency(deal.get("offered_currency")), _currency(deal.get("accepted_currency"))
    if (offered_in is None) != (accepted_in is None):
        return "not_evaluable"
    return "met" if offered == accepted and offered_in == accepted_in else "not_met"


# name -> (fold, takes a whole-number argument)
CHECKS = {
    "paid_before_delivered": (paid_before_delivered, False),
    "delivered_within_days": (delivered_within_days, True),
    "price_as_offered": (price_as_offered, False),
}

# name -> the transaction fields the fold reads: what a row's `proves` must list
READS = {
    "paid_before_delivered": ("paid_at", "delivered_at"),
    "delivered_within_days": ("paid_at", "delivered_at"),
    "price_as_offered": ("offered_price", "accepted_price"),
}

_PAID = datetime.datetime(2026, 11, 1, 10, 0, 0, tzinfo=datetime.timezone.utc)


def _stamp(dt):
    return dt.strftime("%Y-%m-%dT%H:%M:%SZ")


def _delivered_after(delta):
    return {"paid_at": _stamp(_PAID), "delivered_at": _stamp(_PAID + delta)}


# name -> fn(arg) -> (a transaction that meets the row, one that misses it)
CASES = {
    "paid_before_delivered": lambda arg: (_delivered_after(datetime.timedelta(hours=2)),
                                          _delivered_after(datetime.timedelta(hours=-1))),
    # the miss is a delivery reported before payment (#186: it used to pass); the
    # N days + 1 second edge is pinned in compiler/tests/test_terms_studio.py
    "delivered_within_days": lambda arg: (_delivered_after(datetime.timedelta(days=arg)),
                                          _delivered_after(datetime.timedelta(days=-arg))),
    "price_as_offered": lambda arg: ({"offered_price": 500, "accepted_price": 500},
                                     {"offered_price": 500, "accepted_price": 450}),
}


def row_check(row):
    """(fold, arg) for a row, or raises ValueError naming why it has none."""
    parsed = parse_check(row.get("check"))
    if parsed is None or parsed[0] not in CHECKS:
        raise ValueError(f"row {row.get('id')!r}: check {row.get('check')!r} must be one of {sorted(CHECKS)}")
    name, arg = parsed
    fold, takes_arg = CHECKS[name]
    if takes_arg and (arg is None or arg < 1):
        raise ValueError(f"row {row.get('id')!r}: {name} needs a whole number of days, as {name}(2)")
    if not takes_arg and arg is not None:
        raise ValueError(f"row {row.get('id')!r}: {name} takes no argument")
    return fold, arg


def undecided_state(deal, row):
    """The evidence state (Evidence Result v0 section 1) of a row whose fold is not_evaluable on this deal: GAP when
    a field the fold reads is absent (the record of it was not found), INSUFFICIENT when every field is there but
    cannot be read or compared (found, not decidable: an unreadable time or amount, a currency on one side only)."""
    name, _ = parse_check(row.get("check"))
    return "GAP" if any(deal.get(field) is None for field in READS[name]) else "INSUFFICIENT"


def evaluate(rows, deals):
    """{deal_id: {row_id: verdict}} for every transaction and every row."""
    folds = [(row["id"], *row_check(row)) for row in rows]
    return {deal["deal_id"]: {rid: fold(deal, arg) for rid, fold, arg in folds} for deal in deals}
