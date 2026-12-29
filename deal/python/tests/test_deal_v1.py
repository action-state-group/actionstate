# SPDX-License-Identifier: Apache-2.0
"""x-deal-v1 records, checks and start (evidencebook#461 PR 6d-1), held to
Go by the fixtures and vectors Go writes."""
from __future__ import annotations

import json
from pathlib import Path

import pytest

from actionstate_deal.v1 import (
    ABSENT, PLACEMENT_JOURNAL, STAGE_AGREEMENT, STAGE_CANONICALIZATION, STAGE_RECORD, STAGE_SCHEMA, BookRecord,
    FirstAct, GoTypeError, SealContext, StageError, StartBooks, StartInput, StartResult, check, check_agreement,
    check_dispute, check_ruling, check_sealed, decode, digest, encode, placement_of, profile_schema, ref_to,
    rows_digest, start, start_from_books,
)
from actionstate_deal.v1 import gotypes, verify_report_bundle
from actionstate_deal.v1.dispute_copy import verify_dispute_copy
from actionstate_deal.v1.report_bundle import _read, replacement_of
from actionstate_deal.v1.sent import verify_book

REPO = Path(__file__).resolve().parents[3]
FIXTURES = REPO / "deal" / "go" / "dealprofile" / "x-deal-v1" / "fixtures"
VECTORS = REPO / "testdata" / "deal-v1"


def text(v) -> bytes:
    return json.dumps(v).encode()


def fixture(path: str) -> dict:
    return json.loads((FIXTURES / path).read_text())


def digests() -> dict[str, str]:
    out = {}
    for line in (FIXTURES / "expected-digests.txt").read_text().splitlines():
        if line and not line.startswith("#"):
            d, p = line.split("  ", 1)
            out[p] = d
    return out


# -- the vendored files ----------------------------------------------------------------


def test_the_vendored_schema_is_the_profiles():
    assert profile_schema() == (REPO / "deal" / "go" / "dealprofile" / "x-deal-v1" / "x-deal-v1.schema.json").read_bytes()


def test_the_types_table_names_every_record_type():
    from actionstate_deal.v1.names import record_types

    assert sorted(gotypes.table()["bodies"]) == sorted(record_types())


# -- the fixtures ----------------------------------------------------------------------


POSITIVE = sorted(digests())


@pytest.mark.parametrize("path", POSITIVE)
def test_a_positive_fixture_passes_with_its_digest_and_placement(path):
    f = fixture(path)
    raw = text(f["record"])
    if f.get("seal_context"):
        check_sealed(raw, SealContext(**f["seal_context"]))
    else:
        check(raw)
    assert digest(raw) == digests()[path] == f["expected_digest"]
    assert placement_of(raw) == f["placement"]
    payload, d = encode(raw)
    assert d == f["expected_digest"] and json.loads(payload) == f["record"]
    # Decode reads it, and the types write it back as it was.
    assert decode(raw).value == f["record"]


def test_a_statement_that_commits_to_an_order_passes():
    # actionstate#3185: the same record the refusals are made from, without what each adds.
    record = fixture("negative/neg-statement-order-with-names.json")["record"]
    del record["body"]["names"]
    check(text(record))


NEGATIVE = sorted(str(p.relative_to(FIXTURES)) for p in (FIXTURES / "negative").glob("*.json"))
HELD = fixture("appendix-a/seller-book/01-agreement.json")["record_id"]


@pytest.mark.parametrize("path", NEGATIVE)
def test_a_negative_fixture_is_refused_at_its_stage(path):
    f = fixture(path)
    # A text no JSON value writes (a float, a member given twice) is held as
    # the text itself.
    raw = f["record_text"].encode() if "record_text" in f else text(f["record"])
    with pytest.raises(StageError) as exc:
        if f["check"] == "record":
            if f.get("seal_context"):
                check_sealed(raw, SealContext(**f["seal_context"]))
            else:
                check(raw)
        else:
            other = text(fixture(f["with"])["record"])
            {"agreement": lambda: check_agreement(raw, other, HELD), "dispute": lambda: check_dispute(raw, other),
             "ruling": lambda: check_ruling(raw, other)}[f["check"]]()
    assert exc.value.stage == f["expected_stage"]
    assert f["expected_error_contains"] in exc.value.detail


def test_every_fixture_is_read():
    assert len(POSITIVE) + len(NEGATIVE) == len([p for p in FIXTURES.rglob("*.json")])


# -- deal_id presence (testdata/deal-v1/records) ---------------------------------------


PRESENCE = json.loads((VECTORS / "records" / "deal-id-presence.json").read_text())["cases"]


@pytest.mark.parametrize("case", PRESENCE, ids=[c["name"] for c in PRESENCE])
def test_deal_id_presence(case):
    raw = text(case["record"])
    ctx = case.get("context")

    def run():
        if ctx:
            check_sealed(raw, SealContext(ctx.get("offer_exists", False), ctx.get("admission", False)))
        else:
            check(raw)

    if case["valid"]:
        run()
    else:
        with pytest.raises(StageError) as exc:
            run()
        assert exc.value.stage == case["stage"]


ADMIT_ROWS = json.loads((VECTORS / "records" / "admit-rows.json").read_text())["cases"]


@pytest.mark.parametrize("case", ADMIT_ROWS, ids=[c["name"] for c in ADMIT_ROWS])
def test_admit_rows(case):
    # An admit's rows are admission pack row ids, hyphens included
    # (capsule-engine#303).
    raw = text(case["record"])
    if case["valid"]:
        check(raw)
    else:
        with pytest.raises(StageError) as exc:
            check(raw)
        assert exc.value.stage == case["stage"]


ADMIT_NO_CARD = json.loads((VECTORS / "records" / "admit-no-card.json").read_text())["cases"]


@pytest.mark.parametrize("case", ADMIT_NO_CARD, ids=[c["name"] for c in ADMIT_NO_CARD])
def test_admit_no_card(case):
    # An admit's card_digest is required, a digest or null when no card was
    # received (evidencebook#1715).
    raw = text(case["record"])
    if case["valid"]:
        check(raw)
    else:
        with pytest.raises(StageError) as exc:
            check(raw)
        assert exc.value.stage == case["stage"]


SETTLE_RAIL = json.loads((VECTORS / "records" / "settle-rail.json").read_text())["cases"]


@pytest.mark.parametrize("case", SETTLE_RAIL, ids=[c["name"] for c in SETTLE_RAIL])
def test_settle_rail(case):
    # A settle record's optional rail is a token (evidencebook#1185).
    raw = text(case["record"])
    if case["valid"]:
        check(raw)
    else:
        with pytest.raises(StageError) as exc:
            check(raw)
        assert exc.value.stage == case["stage"]


SETTLE_CLASS = json.loads((VECTORS / "records" / "settle-counterparty-class.json").read_text())["cases"]


@pytest.mark.parametrize("case", SETTLE_CLASS, ids=[c["name"] for c in SETTLE_CLASS])
def test_settle_counterparty_class(case):
    # counterparty_class is a top-level member of a payer settle record of a
    # payment and of no other record (evidencebook#1349, SH section 7).
    raw = text(case["record"])
    if case["valid"]:
        check(raw)
        record = decode(raw)
        assert record.counterparty_class == case["record"]["counterparty_class"]
    else:
        with pytest.raises(StageError) as exc:
            check(raw)
        assert exc.value.stage == case["stage"]


@pytest.mark.parametrize("value", ["shop", "", "Shop_Preauth", None, 1])
def test_decode_refuses_a_counterparty_class_outside_the_three(value):
    # Go's Decode reads only the three values; a null reads as none and the
    # round trip refuses the text.
    record = json.loads(text(SETTLE_CLASS[0]["record"]))
    record["counterparty_class"] = value
    with pytest.raises(GoTypeError):
        decode(text(record))


# -- Decode as Go's types read a record ------------------------------------------------


def a_record() -> dict:
    return json.loads(json.dumps(fixture(POSITIVE[0])["record"]))


@pytest.mark.parametrize("change, why", [
    (lambda r: r["x-deal-v1"].__setitem__("Profile", "x"), "a member in another case"),
    (lambda r: r["x-deal-v1"].__setitem__("unknown", 1), "a member the types do not name"),
    (lambda r: r["x-deal-v1"].__setitem__("seq", 0), "a zero value omitzero leaves out"),
    (lambda r: r["x-deal-v1"].__setitem__("at", None), "a null where a string is held"),
    (lambda r: r["x-deal-v1"].__setitem__("seq", 1 << 63), "a number past int64"),
    (lambda r: r.__setitem__("extra", {}), "a third top-level member"),
    (lambda r: r.pop("body"), "no body"),
])
def test_decode_refuses_text_the_types_would_not_write_back(change, why):
    r = a_record()
    change(r)
    with pytest.raises(GoTypeError):
        decode(text(r))


def test_a_case_variant_member_is_refused_at_the_schema_stage():
    r = a_record()
    r["x-deal-v1"]["Profile"] = r["x-deal-v1"]["profile"]
    with pytest.raises(StageError) as exc:
        check(text(r))
    assert exc.value.stage == STAGE_SCHEMA


def test_null_and_zero_values_are_read_as_go_reads_them():
    t = gotypes.block_type()
    blk = gotypes.read({"profile": "x-deal-v1", "seen": None, "refs": None, "seq": None}, t)
    assert blk["seen"] is None, "Null[string]: present and null"
    assert blk["refs"] is None and blk["seq"] == 0
    assert gotypes.read({"profile": "x"}, t)["seen"] is ABSENT
    written = gotypes.write(blk, t)
    assert written["seen"] is None and "refs" not in written and "seq" not in written
    assert gotypes.write(gotypes.read({"refs": []}, t), t)["refs"] == [], "an empty list is not nil"


# -- the text --------------------------------------------------------------------------


@pytest.mark.parametrize("raw, detail", [
    (b'{"a": 1, "a": 2}', 'member "a" given twice'),
    (b'{"a": "\\ud800"}', "an escaped surrogate outside a pair"),
    (b'{"a": "\\udc00\\ud800"}', "an escaped surrogate outside a pair"),
    (b'{"a": "\xff"}', "invalid UTF-8"),
])
def test_the_text_check_refuses_what_a_decoder_would_read_otherwise(raw, detail):
    with pytest.raises(StageError) as exc:
        check(raw)
    assert exc.value.stage == STAGE_CANONICALIZATION and exc.value.detail == detail


def test_a_float_and_a_missing_block_are_canonicalization_refusals():
    r = a_record()
    r["x-deal-v1"]["seq"] = 1.5
    with pytest.raises(StageError) as exc:
        check(text(r))
    assert exc.value.stage == STAGE_CANONICALIZATION and exc.value.detail.startswith("a float at $.x-deal-v1.seq")
    with pytest.raises(StageError) as exc:
        check(b'{"body": {}}')
    assert exc.value.detail == "no x-deal-v1 block"


def test_a_pattern_end_is_the_text_end_as_go_reads_it():
    r = a_record()
    r["x-deal-v1"]["at"] += "\n"
    with pytest.raises(StageError) as exc:
        check(text(r))
    assert exc.value.stage == STAGE_SCHEMA


@pytest.mark.parametrize("at", ["2026-02-30T10:00:00Z", "2026-11-01T24:00:00Z", "0000-01-01T00:00:00Z"])
def test_a_time_that_names_no_instant_is_refused(at):
    r = a_record()
    r["x-deal-v1"]["at"] = at
    with pytest.raises(StageError) as exc:
        check(text(r))
    assert exc.value.stage == STAGE_RECORD
    assert exc.value.detail == f'"{at}" is not a UTC time to the second that exists'


def test_ref_to_and_rows_digest():
    offer = fixture("appendix-a/buyer-journal/05-offer.json")["record"]
    assert ref_to("ab") == {"type": "deal-record", "digest_alg": "SHA-256", "digest": "ab"}
    agreement = fixture("appendix-a/buyer-book/01-agreement.json")["record"]
    assert rows_digest(text(offer["body"]["terms_rows"])) == agreement["body"]["rows_digest"]
    assert placement_of(text(offer)) == PLACEMENT_JOURNAL


def test_check_agreement_reads_the_held_acceptor_agreement():
    offer = text(fixture("appendix-a/buyer-journal/05-offer.json")["record"])
    offerer = text(fixture("appendix-a/buyer-book/01-agreement.json")["record"])
    check_agreement(offerer, offer, HELD)
    with pytest.raises(StageError) as exc:
        check_agreement(offerer, offer, "another")
    assert exc.value.stage == STAGE_AGREEMENT


# -- start (testdata/deal-v1/start) ----------------------------------------------------


def start_input(v: dict) -> StartInput:
    v = dict(v)
    if v.get("first_act") is not None:
        v["first_act"] = FirstAct(v["first_act"].get("time"))
    return StartInput(**v)


START = json.loads((VECTORS / "start" / "vectors.json").read_text())["cases"]


@pytest.mark.parametrize("case", START, ids=[c["name"] for c in START])
def test_start_vectors(case):
    assert start(start_input(case["input"])).value() == case["expect"]


BOOKS = json.loads((VECTORS / "start" / "books.json").read_text())["cases"]


@pytest.mark.parametrize("case", BOOKS, ids=[c["name"] for c in BOOKS])
def test_start_from_books_vectors(case):
    b = case["books"]

    def book(rs):
        return [BookRecord(r["record"], r["record_id"], r.get("times") or {}) for r in rs]

    inp, res = start_from_books(StartBooks(b["at"], b["offer"], book(b["own"]), book(b.get("counterpart") or [])))
    assert inp.value() == case["input"]
    assert res.value() == case["expect"]


@pytest.mark.parametrize("inp, detail", [
    (StartInput(at="2026-11-01T10:00:00+01:00", side="offerer"), 'at "2026-11-01T10:00:00+01:00" is not'),
    (StartInput(at="2026-11-01T10:00:00Z", side="lender"), 'side "lender" is neither offerer nor acceptor'),
    (StartInput(at="2026-11-01T10:00:00Z", side="acceptor", counterparty_layer=True, agree_by="x"),
     'agree_by "x" is not'),
    (StartInput(at="2026-11-01T10:00:00Z", side="acceptor", counterparty_layer=True,
                agree_by="2026-11-02T00:00:00Z", counterpart_agreement_held=True), "a held counterpart agreement"),
    (StartInput(at="2026-11-01T10:00:00Z", side="offerer", first_act=FirstAct("late")),
     'first_act.time "late" is not'),
])
def test_start_refuses(inp, detail):
    with pytest.raises(ValueError) as exc:
        start(inp)
    assert detail in str(exc.value)


def test_start_without_the_layer_is_the_first_act():
    base = StartInput(at="2026-11-01T10:00:00Z", side="acceptor")
    assert start(base) == StartResult("not_started")
    assert start(StartInput(at=base.at, side="acceptor", first_act=FirstAct())) == StartResult(
        "started", True, "first_act")


def test_start_from_books_refuses_books_out_of_order():
    b = BOOKS[0]["books"]
    own = [BookRecord(r["record"], r["record_id"]) for r in b["own"]]
    with pytest.raises(ValueError) as exc:
        start_from_books(StartBooks(b["at"], b["offer"], list(reversed(own)) if len(own) > 1 else own * 2))
    assert "start from books" in str(exc.value)
    with pytest.raises(ValueError) as exc:
        start_from_books(StartBooks(b["at"], b["offer"], []))
    assert str(exc.value) == "xdealv1: start from books: the holder's book is empty"
    with pytest.raises(ValueError) as exc:
        start_from_books(StartBooks(b["at"], b["own"][0]["record"], own))
    assert "the offer is not a propose but a agree record" in str(exc.value)


# -- review round 1 (#545) -------------------------------------------------------------


def a_verdict_with_a_null_limit() -> dict:
    v = fixture("appendix-a/buyer-journal/07-verdict-pass.json")["record"]
    v["body"]["rules"] = {"status": "ran", "findings": [{"id": "r1", "verdict": "pass", "limit": None}]}
    return v


def test_a_raw_member_written_null_is_kept_as_go_keeps_it():
    # json.RawMessage holds the text null, which is not zero: omitzero keeps it.
    v = a_verdict_with_a_null_limit()
    assert decode(text(v)).value == v
    del v["x-deal-v1"]["deal_id"]
    with pytest.raises(StageError) as exc:
        check(text(v))
    assert (exc.value.stage, exc.value.detail) == (STAGE_RECORD, "a verdict record carries deal_id")
    t = {"struct": "dealprofile.VerdictBodyRulesFindingsItem"}
    assert "limit" not in gotypes.write(gotypes.read({"id": "x", "verdict": "pass"}, t), t), "absent stays absent"


def test_rows_digest_reads_rows_through_their_type():
    offer = fixture("appendix-a/buyer-journal/05-offer.json")["record"]
    want = fixture("appendix-a/buyer-book/01-agreement.json")["record"]["body"]["rows_digest"]
    assert rows_digest(decode(text(offer)).body["terms_rows"]) == want, "the Go value, zero fields included"
    rows = json.loads(json.dumps(offer["body"]["terms_rows"]))
    rows["rows"][1]["recomputed"] = False  # a row with no recomputed member
    assert rows_digest(rows) == want, "a zero value omitzero leaves out is left out"
    assert rows_digest(text(offer["body"]["terms_rows"])) == want


def test_a_record_is_checked_and_digested_as_it_is_now():
    offer = fixture("appendix-a/buyer-journal/05-offer.json")["record"]
    r = decode(text(offer))
    before = digest(r)
    r.body["agree_by"] = "2026-11-03T23:59:59Z"
    changed = json.loads(json.dumps(offer))
    changed["body"]["agree_by"] = "2026-11-03T23:59:59Z"
    assert digest(r) == digest(text(changed)) != before
    assert encode(r)[1] == digest(r)
    r.body["agree_by"] = "2026-02-30T00:00:00Z"
    with pytest.raises(StageError) as exc:
        check(r)
    assert exc.value.stage == STAGE_RECORD


def test_text_nested_past_the_bound_is_a_canonicalization_refusal():
    deep = '{"x-deal-v1": {"profile": "x-deal-v1", "canonicalization": "jcs"}, "body": ' + "[" * 200 + "]" * 200 + "}"
    with pytest.raises(StageError) as exc:
        check(deep.encode())
    assert exc.value.stage == STAGE_CANONICALIZATION
    with pytest.raises(StageError):
        decode(deep.encode())


@pytest.mark.parametrize("platform", ["shop x.example", "a\u000bb.example"])
def test_a_schema_white_space_class_is_re2s(platform):
    # RE2's \s is [\t\n\f\r ]: Go passes a platform with another space in it.
    rec = {"x-deal-v1": {"profile": "x-deal-v1", "canonicalization": "jcs", "record_type": "sale_unpost",
                         "at": "2026-11-01T10:00:00Z"}, "body": {"platform": platform}}
    check(text(rec))
    rec["body"]["platform"] = "shop x.example"
    with pytest.raises(StageError) as exc:
        check(text(rec))
    assert exc.value.stage == STAGE_SCHEMA


def test_decode_refuses_a_float_as_go_s_round_trip_does():
    offer = fixture("appendix-a/buyer-journal/05-offer.json")["record"]
    raw = text(offer).replace(b'"amount_minor": 6000', b'"amount_minor": 1e400', 1)
    assert raw != text(offer)
    with pytest.raises(GoTypeError):
        decode(raw)


def test_a_float_set_on_a_record_by_hand_is_a_canonicalization_refusal():
    r = decode(text(fixture("appendix-a/buyer-journal/05-offer.json")["record"]))
    r.body["terms_rows"]["rows"][0]["owed"] = {"a": float("inf")}
    with pytest.raises(StageError) as exc:
        check(r)
    assert exc.value.stage == STAGE_CANONICALIZATION


# -- challenge_by (evidencebook#2006) ---------------------------------------------------

# The port is frozen (evidencebook#782): a ruling that carries challenge_by passes
# when its schema accepts the member (RFC 3339 UTC to the second with Z), and the
# later-than-at and existing-date checks of Go's xdealv1.Check are not applied.
CHALLENGE_BY = json.loads((REPO / "testdata" / "deal-v1" / "records" / "challenge-by.json").read_text())["cases"]
PYTHON_REFUSES = {"no-z", "fraction", "empty"}


@pytest.mark.parametrize("case", CHALLENGE_BY, ids=lambda c: c["name"])
def test_challenge_by_in_the_frozen_port(case):
    raw = text(case["record"])
    if case["name"] in PYTHON_REFUSES:
        with pytest.raises(StageError) as exc:
            check(raw)
        assert exc.value.stage == "schema"
    else:
        check(raw)


DISPUTE_FIELDS = json.loads((REPO / "testdata" / "deal-v1" / "records" / "dispute-fields.json").read_text())["cases"]


@pytest.mark.parametrize("case", DISPUTE_FIELDS, ids=lambda c: c["name"])
def test_dispute_field_records(case):
    raw = text(case["record"])
    if case["valid"]:
        check(raw)
        return
    with pytest.raises(StageError) as exc:
        check(raw)
    assert exc.value.stage == case["stage"]


def _held(log_id, digest, at, position=1, sender="s"):
    from datetime import datetime, timezone
    from types import SimpleNamespace

    return SimpleNamespace(
        received=SimpleNamespace(sender_key=sender, log_id=log_id, position=position, digest=digest),
        record=b"", received_at=datetime(2026, 12, 20, 9, 0, at, tzinfo=timezone.utc))


@pytest.mark.parametrize("first,second", [("deal/ff", "deal/00"), ("deal/00", "deal/ff")])
def test_the_counterparty_log_is_the_first_received_not_the_lowest_id(monkeypatch, first, second):
    from actionstate_deal.v1 import naming

    monkeypatch.setattr(naming, "agreement_logs", lambda held, sender: sorted({h.received.log_id for h in held}))
    held = [_held(first, "d1", 1), _held(second, "d2", 2)]
    assert naming.counterparty_agreement_log(held, "s", []) == (first, [second])
    # a record the holder's own records name in seen settles it, whatever the order
    assert naming.counterparty_agreement_log(held, "s", ["d2"]) == (second, [first])
    assert naming.counterparty_agreement_log(held, "s", ["not held"]) == (first, [second])
    # stamps equal to the nanosecond fall to the lower log id
    tied = [_held(first, "d1", 1), _held(second, "d2", 1)]
    assert naming.counterparty_agreement_log(tied, "s", [])[0] == min(first, second)
    # the basis: first_received, or named only when the named log is not the first received
    assert naming.choose_counterparty_log(held, "s", []) == (first, [second], "first_received")
    assert naming.choose_counterparty_log(held, "s", ["d1"]) == (first, [second], "first_received")
    assert naming.choose_counterparty_log(held, "s", ["d2"]) == (second, [first], "named")
    assert naming.choose_counterparty_log(held[:1], "s", []) == (first, [], "")


def test_the_counterparty_log_of_one_agreement_has_no_others(monkeypatch):
    from actionstate_deal.v1 import naming

    monkeypatch.setattr(naming, "agreement_logs", lambda held, sender: sorted({h.received.log_id for h in held}))
    assert naming.counterparty_agreement_log([], "s", []) == ("", [])
    assert naming.counterparty_agreement_log([_held("deal/aa", "d", 1)], "s", []) == ("deal/aa", [])


# -- the sharing term (actionstate#3416) ----------------------------------------------

_SHARING = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/sharing/vectors.json").read_text())


@pytest.mark.parametrize("case", _SHARING["match"], ids=[c["name"] for c in _SHARING["match"]])
def test_sharing_match_vectors(case):
    from actionstate_deal.v1.check import match_ask

    given = dict(case["input"])
    given["request"] = given["request"].encode()
    assert match_ask(**given) == case["want"]


def test_sharing_replay_vectors():
    from actionstate_deal.v1.check import distinct_asks, match_ask

    for case in _SHARING["distinct"]:
        got = distinct_asks(case["asks"], case["at"])
        assert got == case["want"], case["name"]
        i = case.get("match")
        if not i:
            continue
        read = match_ask(deal_id=i["deal_id"], offer=i["offer"], counterparty=i["counterparty"],
                         adjudicator=i["adjudicator"], holder=i["holder"], ask=case["asks"][got[0]],
                         at=case["at"][got[0]], request=i["request"].encode(), named=i["named"])
        assert read["result"] == case["result"], case["name"]


@pytest.mark.parametrize("case", _SHARING["records"], ids=[c["name"] for c in _SHARING["records"]])
def test_sharing_record_vectors(case):
    from actionstate_deal.v1.check import StageError, check

    raw = json.dumps(case["record"]).encode()
    if case["valid"]:
        check(raw)
        return
    with pytest.raises(StageError) as refused:
        check(raw)
    assert refused.value.stage == case["stage"]


_WORDS = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/own-words/cases.json").read_text())
# The chain of a deal's intents (actionstate#3472).
_CHAIN = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/own-words/chain.json").read_text())


@pytest.mark.parametrize("case", _WORDS + _CHAIN, ids=[c["name"] for c in _WORDS + _CHAIN])
def test_own_words_vectors(case):
    from actionstate_deal.v1.report_bundle import verify_words

    args = (case["words"], case["audience"], case["deal_id"], case["checkpoint_key"], case["intent"],
            case.get("agreed_at", ""))
    if case["ok"]:
        verify_words(*args)
        return
    with pytest.raises(ValueError):
        verify_words(*args)


def test_the_shared_copy_with_words_is_read():
    from actionstate_deal.v1 import verify_report_bundle

    copied = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/own-words/copy.json").read_text())
    report, ext = (json.dumps(copied["extensions"][name], separators=(",", ":"), ensure_ascii=False).encode()
                   for name in ("x-deal-report/v0", "x-deal-v1"))
    assert b'"words"' in ext
    verify_report_bundle(report, ext)


def test_a_copy_with_null_words_reads_as_one_without():
    from actionstate_deal.v1 import verify_report_bundle

    copied = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/own-words/copy-null-words.json").read_text())
    book = copied["extensions"]["x-deal-v1"]["book"]
    assert book["words"] is None

    def read():
        report, ext = (json.dumps(copied["extensions"][name], separators=(",", ":"), ensure_ascii=False).encode()
                       for name in ("x-deal-report/v0", "x-deal-v1"))
        return verify_report_bundle(report, ext)

    null = read()
    del book["words"]
    assert read() == null


def test_an_opening_text_that_is_not_text_is_refused(monkeypatch):
    # Its commitment is made to match, so only the type refuses it: the
    # vector of a numeric text is refused by the commitment too.
    from actionstate_deal.v1 import report_bundle

    case = next(c for c in _WORDS if c["ok"])
    words = json.loads(json.dumps(case["words"]))
    words["lines"][0]["openings"][0]["text"] = 7

    class Matches:
        def __ne__(self, other):
            return False

    monkeypatch.setattr(report_bundle, "commit_text", lambda nonce, text: Matches())
    with pytest.raises(ValueError, match="does not open"):
        report_bundle.verify_words(words, case["audience"], case["deal_id"], case["checkpoint_key"], case["intent"])


@pytest.mark.parametrize("name", ["dispute-case-book.json", "dispute-case-record-other-log.json"])
def test_a_dispute_copy_with_a_case_book_record_is_refused(name):
    """A dispute copy carries deal-book records only (Go ``TestDisputeCopyRefusesACaseBookRecord``)."""
    bundle = (Path(__file__).parents[3] / "testdata/deal-v1/report-bundle" / name).read_bytes()
    with pytest.raises(Exception, match="is a case book record"):
        verify_dispute_copy(bundle)


# A replacement of an agreement on the old deal's report (actionstate#3809),
# written by Go's TestReportReplacement.
_REPLACED = json.loads((VECTORS / "replaced" / "vectors.json").read_text())["cases"]


@pytest.mark.parametrize("case", _REPLACED, ids=[c["name"] for c in _REPLACED])
def test_replaced_vector(case):
    report = bytes.fromhex(case["report"])
    ext = json.dumps(case["extension"], separators=(",", ":"), ensure_ascii=False).encode()
    want = case["want"]
    if "key_id" in want:
        assert verify_report_bundle(report, ext).key_id == want["key_id"]
        return
    with pytest.raises(StageError) as exc:
        verify_report_bundle(report, ext)
    assert exc.value.stage == want["stage"]
    assert want["error"] in str(exc.value)


def test_replacement_of_counts_one_or_neither():
    case = next(c for c in _REPLACED if c["name"] == "replaced, the holder's offer")
    ext = json.dumps(case["extension"], separators=(",", ":"), ensure_ascii=False).encode()
    read = verify_report_bundle(bytes.fromhex(case["report"]), ext)
    book = _read(ext)
    first = verify_book(book[1].encode())
    agreed = book[-1]
    offered = dict(agreed, agreements=None)

    def state(*held):
        member, records = replacement_of(first, first.record.body, list(held))
        assert (member is None) == (records is None)
        return member

    assert state((agreed, False)) == read.report["replacement"]
    assert state((offered, False))["state"] == "not_agreed"
    assert state((offered, False), (offered, False))["state"] == "not_agreed"  # one offer, held twice
    for held in ([(offered, False), (agreed, False)], [(agreed, False), (offered, False)]):
        assert state(*held) == read.report["replacement"]  # the fuller read stands for the offer
    assert state((offered, True))["state"] == "not_agreed"
    assert state((dict(agreed, agreements=agreed["agreements"][:1]), False))["state"] == "not_agreed"
    assert state((dict(agreed, offer=b"{}"), False)) is None
