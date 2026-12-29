"""The Terms Pack Studio verbs (compiler/studio/terms) and the transaction evaluator
(evidencebook-skills#117), end to end on vectors/skills/sticker-sale/trades.json:
the ten-sale rehearsal reads 9 of 10 with the price miss, the page verifies
offline and carries result.json's bytes, `compare` of a 1-day and a 2-day pack
shows ten ties on that row and both digests, and `run` writes only into the
workspace it is given.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import re
import base64
import contextlib
import hashlib
import importlib.machinery
import importlib.util
import io
import json
import pathlib
import shlex
import subprocess
import sys
import os
import tempfile
import unittest
import unittest.mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "compiler" / "studio"))
sys.path.insert(0, str(ROOT / "compiler" / "evaluators"))

import jsonschema  # noqa: E402
import rfc8785  # noqa: E402

import dataset_plan  # noqa: E402
import transaction  # noqa: E402
import terms  # noqa: E402

SOURCE = ROOT / "packs" / "sticker-sale" / "pack-source.yaml"
TRADES = ROOT / "vectors" / "skills" / "sticker-sale" / "trades.json"
GENERATED = "2026-11-04T12:00:00Z"


@contextlib.contextmanager
def env(**kw):
    """HOME and the like set for the block; a value of None unsets the variable."""
    with unittest.mock.patch.dict(os.environ):
        for k, v in kw.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v
        yield


def drop_plugin_roots(case):
    """The ambient CAPSULECTL_PLUGIN_ROOTS (a local run that sets it for capsulectl's plugins) is none of a publish
    test's business: publish refuses one that leaves out the user root (#1224)."""
    patcher = unittest.mock.patch.dict(os.environ)
    patcher.start()
    case.addCleanup(patcher.stop)
    os.environ.pop("CAPSULECTL_PLUGIN_ROOTS", None)


def call(*argv):
    buf = io.StringIO()
    with contextlib.redirect_stdout(buf):
        code = terms.main([str(a) for a in argv])
    return code, json.loads(buf.getvalue())


def listing(root):
    return sorted(str(p.relative_to(root)) for p in root.rglob("*"))


class StickerDeal(unittest.TestCase):
    def setUp(self):
        drop_plugin_roots(self)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.tmp_path = pathlib.Path(self.tmp.name)
        self.ws = self.tmp_path / "ws"

    def two_day_source(self):
        text = SOURCE.read_text().replace("within 1 day", "within 2 days").replace(
            "delivered_within_days(1)", "delivered_within_days(2)")
        path = self.tmp_path / "two.yaml"
        path.write_text(text)
        return path

    def rehearse(self, src):
        code, res = call("run", src, "--deals", TRADES, "--dry-run", "--workspace", self.ws, "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        return res

    def test_lint_and_test_pass_on_the_shipped_pack(self):
        self.assertEqual(call("lint", SOURCE)[0], 0)
        code, res = call("test", SOURCE)
        self.assertEqual(code, 0, res)
        self.assertEqual([r["passed"] for r in res["rows"]], [True, True, True])

    def test_lint_refuses_a_row_without_a_check_or_with_a_bad_one(self):
        text = SOURCE.read_text()
        for name, bad in (("nocheck", text.replace("    check: price_as_offered\n", "")),
                          ("badcheck", text.replace("price_as_offered\n    proves", "free_stickers\n    proves")),
                          ("noarg", text.replace("delivered_within_days(1)", "delivered_within_days")),
                          ("model", text.replace("tier: recomputed", "tier: judged", 1))):
            path = self.tmp_path / f"{name}.yaml"
            path.write_text(bad)
            code, res = call("lint", path)
            self.assertEqual(code, 1, name)
            self.assertFalse(res["valid"], name)

    def test_the_ten_trade_rehearsal_reads_nine_of_ten_with_the_price_miss(self):
        res = self.rehearse(SOURCE)
        self.assertEqual((res["came_through"], res["sales"], res["rehearsal"]), (9, 10, True))
        result = json.loads(pathlib.Path(res["result"]).read_bytes())
        misses = {c["id"] for c in result["claims"] if c["verdict"] == "not_met"}
        self.assertEqual(misses, {"sticker-07::price_as_offered"})
        self.assertTrue(result["x-rehearsal"])

    def test_the_result_validates_against_the_evidence_result_schema(self):
        sys.path.insert(0, str(ROOT / "judge" / "tests"))
        import test_result_v0_schema as t  # noqa: E402
        validator = jsonschema.Draft202012Validator(json.loads(t.SCHEMA_PATH.read_bytes()))
        result = json.loads(pathlib.Path(self.rehearse(SOURCE)["result"]).read_bytes())
        self.assertEqual([e.message for e in validator.iter_errors(result)], [])

    def test_two_packs_over_one_deals_file_cite_the_same_plan_and_dataset(self):
        a = self.rehearse(SOURCE)
        with tempfile.TemporaryDirectory() as tmp:
            code, b = call("run", self.two_day_source(), "--deals", TRADES, "--dry-run",
                           "--workspace", pathlib.Path(tmp) / "ws", "--generated-at", GENERATED)
            self.assertEqual(code, 0, b)
            rb = json.loads(pathlib.Path(b["result"]).read_bytes())
        ra = json.loads(pathlib.Path(a["result"]).read_bytes())
        self.assertNotEqual(ra["x-pack"]["definition_digest"], rb["x-pack"]["definition_digest"])
        self.assertEqual((ra["plan_ref"], ra["dataset_ref"]), (rb["plan_ref"], rb["dataset_ref"]))
        self.assertEqual(ra["plan_ref"]["digest_alg"], "SHA-256")
        # the order of the file never matters
        shuffled = self.tmp_path / "shuffled.json"
        sales = json.loads(TRADES.read_text())
        shuffled.write_text(json.dumps(list(reversed(sales["trades"] if isinstance(sales, dict) else sales))))
        code, c = call("run", SOURCE, "--deals", shuffled, "--dry-run", "--workspace", self.ws, "--generated-at", GENERATED)
        self.assertEqual(code, 0, c)
        rc = json.loads(pathlib.Path(c["result"]).read_bytes())
        self.assertEqual((ra["plan_ref"], ra["dataset_ref"]), (rc["plan_ref"], rc["dataset_ref"]))

    def test_other_sales_cite_another_plan_and_dataset(self):
        ra = json.loads(pathlib.Path(self.rehearse(SOURCE)["result"]).read_bytes())
        sales = json.loads(TRADES.read_text())
        sales = sales["trades"] if isinstance(sales, dict) else sales
        # one sale fewer, and one sale's price changed with the same count: both refs move
        for other in (sales[:-1], [dict(sales[0], price=99999)] + sales[1:]):
            path = self.tmp_path / "other.json"
            path.write_text(json.dumps(other))
            code, res = call("run", SOURCE, "--deals", path, "--dry-run", "--workspace", self.tmp_path / "ws2",
                             "--generated-at", GENERATED)
            self.assertEqual(code, 0, res)
            r = json.loads(pathlib.Path(res["result"]).read_bytes())
            self.assertNotEqual(r["plan_ref"], ra["plan_ref"])
            self.assertNotEqual(r["dataset_ref"], ra["dataset_ref"])
            self.assertEqual(call("verify", res["page"])[0], 0)

    def rewrite_page(self, res, change):
        """Replace the run's Result by change(result), with a page that draws it: a forged but
        self-consistent page, so only the plan_ref / dataset_ref checks can refuse it."""
        result = json.loads(pathlib.Path(res["result"]).read_bytes())
        change(result)
        raw = terms.result_bytes(result)
        pathlib.Path(res["result"]).write_bytes(raw)
        pathlib.Path(res["page"]).write_text(terms.page_html(result, raw), encoding="utf-8")

    def test_verify_rebuilds_the_refs_from_the_results_own_sales(self):
        res = self.rehearse(SOURCE)
        run = pathlib.Path(res["run"])
        result = json.loads((run / "result.json").read_bytes())
        plan = json.loads((run / "plan.json").read_bytes())
        dataset = json.loads((run / "dataset.json").read_bytes())
        self.assertEqual(dataset_plan.digest_of(plan), result["plan_ref"]["digest"])
        self.assertEqual(dataset_plan.digest_of(dataset), result["dataset_ref"]["digest"])
        self.assertEqual(dataset["plan_ref"], result["plan_ref"])
        self.assertEqual(len(dataset["rows"]), 10)
        self.assertEqual(plan["nodes"][0]["params"]["through_seq"], 9)
        self.assertNotIn("price", json.dumps(dataset))  # digests only, never a sale's values
        self.assertEqual(call("verify", res["page"])[0], 0)
        # a ref that names other sales than x-pack.sales select is refused
        other = dataset_plan.digest_ref("ab" * 32)
        self.rewrite_page(res, lambda r: r.update(dataset_ref=other))
        code, ver = call("verify", res["page"])
        self.assertEqual(code, 1)
        self.assertIn("dataset_ref", ver["issues"][0])
        self.rewrite_page(res, lambda r: r.update(plan_ref=other, dataset_ref=result["dataset_ref"]))
        self.assertIn("plan_ref", call("verify", res["page"])[1]["issues"][0])
        # one ref without the other is refused too
        self.rewrite_page(res, lambda r: (r.update(plan_ref=result["plan_ref"]), r.pop("dataset_ref")))
        self.assertEqual(call("verify", res["page"])[0], 1)
        # x-pack.sales that is not a table of digests cannot be rebuilt: an issue, not a traceback
        for bad in ([], "x", {"a": ["b"]}):
            self.rewrite_page(res, lambda r: r["x-pack"].update(sales=bad))
            code, ver = call("verify", res["page"])
            self.assertEqual((code, ver["verified"]), (1, False), bad)
            self.assertIn("cannot be rebuilt", ver["issues"][0])
        # a Result made before the refs were set has nothing to check
        self.rewrite_page(res, lambda r: (r.pop("plan_ref", None), r.pop("dataset_ref", None)))
        self.assertEqual(call("verify", res["page"])[0], 0)

    def test_verify_refuses_a_sidecar_that_is_not_the_one_the_sales_give(self):
        res = self.rehearse(SOURCE)
        run = pathlib.Path(res["run"])
        good = {n: (run / n).read_bytes() for n in ("plan.json", "dataset.json")}
        for name, bad in (("dataset.json", json.dumps(dict(json.loads(good["dataset.json"]), rows=[])).encode()),
                          ("plan.json", b'{"nodes":[]}'), ("plan.json", b"not json"), ("plan.json", b"NaN")):
            (run / name).write_bytes(bad)
            code, ver = call("verify", res["page"])
            self.assertEqual((code, ver["verified"]), (1, False), (name, bad))
            self.assertIn(name, ver["issues"][0])
            (run / name).write_bytes(good[name])
        (run / "plan.json").unlink()
        (run / "plan.json").mkdir()  # unreadable: an issue, not a traceback
        code, ver = call("verify", res["page"])
        self.assertEqual((code, ver["verified"]), (1, False))
        (run / "plan.json").rmdir()
        (run / "dataset.json").unlink()
        self.assertEqual(call("verify", res["page"])[0], 0)  # the documents are optional

    def test_the_dataset_is_what_aacs_own_checker_rebuilds(self):
        aac = pathlib.Path(os.environ.get("AAC_CHECKOUT", pathlib.Path.home() / "Github" / "agent-action-capsule"))
        if not (aac / "schemas" / "evidence_dataset.py").exists():
            self.skipTest("no agent-action-capsule checkout (set AAC_CHECKOUT)")
        sys.path.insert(0, str(aac / "schemas"))
        import evidence_dataset  # noqa: E402
        sales = json.loads(TRADES.read_text())
        sales = sales["trades"] if isinstance(sales, dict) else sales
        deals = [dict(d, deal_id=d.get("deal_id", d.get("id"))) for d in sales]
        digests = dataset_plan.sale_digests(deals)
        plan, dataset = dataset_plan.build(digests)
        evidence_dataset.check_dataset(plan, dataset, dataset_plan.headers(digests))
        self.assertEqual(evidence_dataset.build_dataset(plan, dataset_plan.headers(digests)), dataset)

    def test_the_page_verifies_offline_and_embeds_the_result_bytes(self):
        res = self.rehearse(SOURCE)
        page = pathlib.Path(res["page"])
        raw = pathlib.Path(res["result"]).read_bytes()
        self.assertIn(raw.decode(), page.read_text())
        self.assertIn("REHEARSAL", page.read_text())
        code, ver = call("verify", page)
        self.assertEqual((code, ver["verified"]), (0, True), ver)
        # a page edited after the run no longer verifies
        page.write_text(page.read_text().replace("9 of 10", "10 of 10"))
        self.assertEqual(call("verify", page)[0], 1)
        page.write_text(page.read_text().replace('"claims"', '"claimz"', 1))
        self.assertEqual(call("verify", page)[0], 1)

    def test_a_run_without_dry_run_is_not_stamped(self):
        code, res = call("run", SOURCE, "--deals", TRADES, "--workspace", self.ws, "--generated-at", GENERATED)
        self.assertEqual(code, 0)
        self.assertFalse(res["rehearsal"])
        self.assertNotIn("REHEARSAL", pathlib.Path(res["page"]).read_text())
        self.assertEqual(call("verify", res["page"])[0], 0)

    def test_compare_one_day_to_two_days_shows_ten_ties_and_both_digests(self):
        first, second = self.rehearse(SOURCE), self.rehearse(self.two_day_source())
        code, cmp = call("compare", first["run"], second["run"])
        self.assertEqual(code, 0, cmp)
        self.assertTrue(cmp["same_rows"])
        by_row = {r["row"]: r for r in cmp["rows"]}
        within = by_row["delivered_within_days"]
        self.assertEqual((within["result"], within["improved"], within["regressed"], within["tied"]),
                         ("Tie", 0, 0, 10))
        self.assertTrue(within["row_changed"])
        self.assertFalse(by_row["price_as_offered"]["row_changed"])
        self.assertEqual(cmp["before"]["pack_digest"], first["pack_digest"])
        self.assertEqual(cmp["after"]["pack_digest"], second["pack_digest"])
        self.assertNotEqual(first["pack_digest"], second["pack_digest"])

    def test_compare_reports_improvement_regression_and_tradeoff(self):
        base = json.loads(pathlib.Path(self.rehearse(SOURCE)["result"]).read_bytes())
        def variant(flips):
            doc = json.loads(json.dumps(base))
            for claim in doc["claims"]:
                if claim["id"] in flips:
                    claim["verdict"] = flips[claim["id"]]
            path = self.tmp_path / f"v{len(flips)}-{abs(hash(tuple(flips.items())))}.json"
            path.write_text(json.dumps(doc))
            return path
        better = variant({"sticker-07::price_as_offered": "met"})
        worse = variant({"sticker-01::price_as_offered": "not_met"})
        both = variant({"sticker-07::price_as_offered": "met", "sticker-01::price_as_offered": "not_met"})
        base_path = pathlib.Path(self.rehearse(SOURCE)["result"])
        got = {name: {r["row"]: r["result"] for r in call("compare", base_path, p)[1]["rows"]}["price_as_offered"]
               for name, p in (("better", better), ("worse", worse), ("both", both))}
        self.assertEqual(got, {"better": "Improvement", "worse": "Regression", "both": "Tradeoff"})

    def test_compare_flags_rows_added_or_removed_and_refuses_different_sales(self):
        first = self.rehearse(SOURCE)
        short = self.tmp_path / "short.yaml"
        short.write_text(SOURCE.read_text().split("  - id: price_as_offered")[0])
        second = self.rehearse(short)
        code, cmp = call("compare", first["run"], second["run"])
        self.assertEqual(code, 0)
        self.assertFalse(cmp["same_rows"])
        self.assertEqual(cmp["rows_removed"], ["price_as_offered"])
        fewer = self.tmp_path / "fewer.json"
        fewer.write_text(json.dumps(json.loads(TRADES.read_text())["trades"][:5]))
        code, third = call("run", SOURCE, "--deals", fewer, "--dry-run", "--workspace", self.ws)
        self.assertEqual(call("compare", first["run"], third["run"])[0], 1)

    def test_run_and_publish_write_only_into_the_workspace(self):
        src = self.tmp_path / "src"
        src.mkdir()
        pack = src / "pack-source.yaml"
        pack.write_text(SOURCE.read_text())
        before = listing(src)
        self.rehearse(pack)
        code, pub = call("publish", pack, "--workspace", self.ws)
        self.assertEqual(code, 0, pub)
        self.assertEqual(listing(src), before)
        files = listing(self.ws)
        self.assertTrue(files and all(f.startswith(("runs", "published", "packs")) for f in files), files)
        self.assertIn(pub["definition_digest"][:12], pub["published"])
        compiled = json.loads(pathlib.Path(pub["compiled"]).read_text())
        self.assertEqual(compiled["definition_digest"], pub["definition_digest"])

    def test_a_workspace_link_pointing_out_is_refused(self):
        outside = self.tmp_path / "outside"
        outside.mkdir()
        self.ws.mkdir()
        (self.ws / "runs").symlink_to(outside)
        code, res = call("run", SOURCE, "--deals", TRADES, "--dry-run", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertEqual(listing(outside), [])

    def test_the_shipped_compiled_pack_is_current(self):
        committed = json.loads((ROOT / "packs" / "sticker-sale" / "compiled" / "compiled.json").read_text())
        import deal_pack
        self.assertEqual(committed, deal_pack.compiled(terms.load_pack(SOURCE)))


class Folds(unittest.TestCase):
    def test_a_missing_field_is_not_evaluable_never_not_met(self):
        for name, arg in (("paid_before_delivered", None), ("delivered_within_days", 1), ("price_as_offered", None)):
            fold, _ = transaction.CHECKS[name]
            self.assertEqual(fold({}, arg), "not_evaluable", name)
        fold, _ = transaction.CHECKS["delivered_within_days"]
        self.assertEqual(fold({"paid_at": "2026-11-01T10:00:00Z"}, 1), "not_evaluable")

    def test_an_undecided_row_of_the_sealed_result_is_insufficient_whatever_is_missing(self):
        # Evidence Result v0 section 1 (Sherlock2): the sale is the record and it was found
        source = terms.load_pack(SOURCE)
        for sale in ({"deal_id": "s1"}, {"deal_id": "s1", "paid_at": "2026-11-01T10:00:00Z"},
                     {"deal_id": "s1", "paid_at": "2026-11-01T10:00:00Z", "delivered_at": "soon"}):
            result = terms.build_result(source, [sale], "2026-11-02T00:00:00Z", False)
            undecided = [c for c in result["claims"] if c["verdict"] == "not_evaluable"]
            self.assertTrue(undecided, sale)
            self.assertEqual({c["sufficiency"] for c in undecided}, {"INSUFFICIENT"}, sale)

    def test_delivered_within_days_is_inclusive_and_reads_whole_days(self):
        fold, _ = transaction.CHECKS["delivered_within_days"]
        sale = lambda d: {"paid_at": "2026-11-01T10:00:00Z", "delivered_at": d}  # noqa: E731
        self.assertEqual(fold(sale("2026-11-02T10:00:00Z"), 1), "met")
        self.assertEqual(fold(sale("2026-11-02T10:00:01Z"), 1), "not_met")
        self.assertEqual(fold(sale("2026-11-02T10:00:01Z"), 2), "met")

    def test_delivered_within_days_is_not_met_when_delivery_precedes_payment(self):
        # evidencebook-skills#186: a negative gap used to pass "within N days"
        fold, _ = transaction.CHECKS["delivered_within_days"]
        sale = lambda d: {"paid_at": "2026-11-01T10:00:00Z", "delivered_at": d}  # noqa: E731
        self.assertEqual(fold(sale("2026-10-30T10:00:00Z"), 1), "not_met")
        self.assertEqual(fold(sale("2026-11-01T09:59:59Z"), 3), "not_met")
        self.assertEqual(fold(sale("2026-11-01T10:00:00Z"), 1), "met")  # same instant: zero days

    def test_same_instant_payment_meets_paid_before_delivered_as_the_rows_say_no_later_than(self):
        # the pack rows read "paid no later than the delivery time the seller reports" (#186, Sherlock2's ruling)
        fold, _ = transaction.CHECKS["paid_before_delivered"]
        at = "2026-11-01T10:00:00Z"
        self.assertEqual(fold({"paid_at": at, "delivered_at": at}, None), "met")
        self.assertEqual(fold({"paid_at": "2026-11-01T10:00:01Z", "delivered_at": at}, None), "not_met")

    def test_the_within_days_case_pair_misses_on_a_delivery_before_payment(self):
        fold, _ = transaction.CHECKS["delivered_within_days"]
        met, miss = transaction.CASES["delivered_within_days"](1)
        self.assertEqual((fold(met, 1), fold(miss, 1)), ("met", "not_met"))
        self.assertLess(miss["delivered_at"], miss["paid_at"])

    def test_the_price_fold_compares_accepted_to_offered_only(self):
        # no amount paid exists in the record, so the fold cannot say the buyer was charged it (#186)
        fold, _ = transaction.CHECKS["price_as_offered"]
        self.assertEqual(fold({"offered_price": 500, "accepted_price": 500, "paid_price": 900}, None), "met")
        self.assertEqual(fold({"offered_price": 500, "paid_price": 500}, None), "not_evaluable")

    def test_the_price_fold_reads_another_currency_as_not_met(self):
        # evidencebook-skills#977: an equal amount in another currency is not the price offered
        fold, _ = transaction.CHECKS["price_as_offered"]
        sale = lambda offered, accepted, **m: dict({"offered_price": offered, "accepted_price": accepted}, **m)  # noqa: E731
        usd = {"offered_currency": "USD"}
        self.assertEqual(fold(sale(500, 500, accepted_currency="EUR", **usd), None), "not_met")
        self.assertEqual(fold(sale(500, 450, accepted_currency="EUR", **usd), None), "not_met")
        self.assertEqual(fold(sale(500, 500, accepted_currency="usd", **usd), None), "met")
        self.assertEqual(fold(sale(500, 450, accepted_currency="usd", **usd), None), "not_met")
        # one side only states a currency, whatever the amounts; a value that is no code states none
        for stated in ({"offered_currency": "USD"}, {"accepted_currency": "USD"}, dict(usd, accepted_currency=True),
                       dict(usd, accepted_currency=" ")):
            for accepted in (500, 450):
                self.assertEqual(fold(sale(500, accepted, **stated), None), "not_evaluable", (stated, accepted))
        # neither side states one: the amounts, as before
        self.assertEqual((fold(sale(500, 500), None), fold(sale(500, 450), None)), ("met", "not_met"))

    def test_paid_before_delivered_fails_when_delivery_comes_first(self):
        fold, _ = transaction.CHECKS["paid_before_delivered"]
        self.assertEqual(fold({"paid_at": "2026-11-01T10:00:00Z", "delivered_at": "2026-11-01T09:00:00Z"}, None), "not_met")


def seller_export(n, offer, commit, paid="2026-11-04T10:00:01Z", delivered="2026-11-04T10:00:02Z",
                  offer_currency=None, commit_currency=None):
    """A seller's `deal export` records for one trade, in evidencebook-deal's shapes
    (testdata/studio/README.md); commit=None is trade 7, the unchecked price change."""
    rec = lambda t, b, at="2026-11-04T10:00:00Z": {"type": t, "at": at, "body": b}
    money = lambda amount, cur: dict({"amount_minor": amount}, **({"currency": cur} if cur else {}))  # noqa: E731
    out = [rec("baseline", {}), rec("action-record/v0", {"action": "offer", **money(offer, offer_currency)})]
    if commit is None:
        out.append(rec("action-outcome/v0", {"status": "unchecked_action", "outcome": "mismatch",
                                             "attempted": {"action": "commit", **money(175, commit_currency)}}))
    else:
        out.append(rec("action-record/v0", {"action": "commit", **money(commit, commit_currency)}))
    out += [{"body": {"source": "x402_settle_response"}, "x-deal-v0": {"record_type": "evidence", "at": paid}},
            {"body": {"source": "seller_handoff"}, "x-deal-v0": {"record_type": "evidence", "at": delivered}},
            rec("close", {})]
    return out


class DealStore(unittest.TestCase):
    def test_ten_exported_deals_read_nine_of_ten_with_the_price_change_the_miss(self):
        with tempfile.TemporaryDirectory() as t:
            tmp = pathlib.Path(t)
            ex = tmp / "exports"
            ex.mkdir()
            for n in range(1, 11):
                records = seller_export(n, 150, None if n == 7 else 150)
                (ex / f"deal-{n:02d}.json").write_text(json.dumps(records))
            code, res = call("run", SOURCE, "--exports", ex, "--dry-run", "--workspace", tmp / "ws",
                             "--generated-at", GENERATED)
            self.assertEqual(code, 0, res)
            self.assertEqual((res["came_through"], res["sales"]), (9, 10))
            result = json.loads(pathlib.Path(res["result"]).read_bytes())
            misses = {c["id"] for c in result["claims"] if c["verdict"] == "not_met"}
            self.assertEqual(misses, {"deal-07::price_as_offered"})

    def test_an_exported_deal_committed_in_another_currency_is_a_price_miss(self):
        # evidencebook-skills#977, through `terms run --exports`
        with tempfile.TemporaryDirectory() as t:
            tmp = pathlib.Path(t)
            ex = tmp / "exports"
            ex.mkdir()
            for did, offer_in, commit_in in (("same", "USD", "usd"), ("other", "USD", "EUR"), ("no-offer", None, "USD"),
                                             ("no-commit", "USD", None), ("neither", None, None)):
                records = seller_export(1, 150, 150, offer_currency=offer_in, commit_currency=commit_in)
                (ex / f"{did}.json").write_text(json.dumps(records))
            code, res = call("run", SOURCE, "--exports", ex, "--dry-run", "--workspace", tmp / "ws",
                             "--generated-at", GENERATED)
            self.assertEqual(code, 0, res)
            result = json.loads(pathlib.Path(res["result"]).read_bytes())
            got = {c["id"].split("::")[0]: c["verdict"] for c in result["claims"] if c["id"].endswith("::price_as_offered")}
            self.assertEqual(got, {"same": "met", "other": "not_met", "no-offer": "not_evaluable",
                                   "no-commit": "not_evaluable", "neither": "met"})

    def test_the_accepted_currency_comes_from_the_record_the_amount_comes_from(self):
        import deal_store

        def read(records):
            sale = deal_store.sale_from_records("d", records)
            return tuple(sale.get(k) for k in ("offered_price", "offered_currency", "accepted_price", "accepted_currency"))

        def usd_deal(*after_commit):
            records = seller_export(1, 150, 150, offer_currency="USD", commit_currency="USD")
            records[-1:-1] = after_commit
            return records

        def change(changed, **terms):
            return {"body": {"changed": changed, "terms": terms}, "x-deal-v0": {"record_type": "detail_change"}}

        def commit(amount, **members):
            return {"type": "action-record/v0", "body": dict({"action": "commit", "amount_minor": amount}, **members)}

        self.assertEqual(read(usd_deal()), (150, "USD", 150, "USD"))
        # a change is a delta over the commit: it replaces only what body.changed names
        self.assertEqual(read(usd_deal(change(["price"], price_minor=175))), (150, "USD", 175, "USD"))
        self.assertEqual(read(usd_deal(change(["currency"], currency="EUR"))), (150, "USD", 150, "EUR"))
        self.assertEqual(read(usd_deal(change(["price"], price_minor=175, currency="EUR"))), (150, "USD", 175, "USD"))
        self.assertEqual(read(usd_deal(change(["price", "currency"], price_minor=150, currency="EUR"))), (150, "USD", 150, "EUR"))
        self.assertEqual(read(usd_deal(change(["currency"], currency="EUR"), change(["price"], price_minor=175))),
                         (150, "USD", 175, "EUR"))
        # a later commit supersedes every earlier change, its currency (or lack of one) too
        self.assertEqual(read(usd_deal(change(["currency"], currency="EUR"), commit(200, currency="USD"))), (150, "USD", 200, "USD"))
        self.assertEqual(read(usd_deal(commit(200))), (150, "USD", 200, None))
        # a later offer's amount and currency replace the earlier offer's
        self.assertEqual(read(usd_deal({"type": "action-record/v0", "body": {"action": "offer", "amount_minor": 160}})),
                         (160, None, 150, "USD"))
        # no commit record: the attempted commit's own amount and currency
        attempt = seller_export(7, 150, None, offer_currency="USD", commit_currency="EUR")
        self.assertEqual(read(attempt), (150, "USD", 175, "EUR"))
        self.assertEqual(transaction.price_as_offered(deal_store.sale_from_records("d", attempt), None), "not_met")

    def test_a_lightning_sale_reads_paid_at_from_the_lightning_wallet_evidence(self):
        import deal_store
        records = seller_export(3, 150, 150, paid="2026-11-04T10:00:01Z")
        for r in records:
            if r["body"].get("source") == "x402_settle_response":
                r["body"]["source"] = "lightning_wallet"
        sale = deal_store.sale_from_records("deal-03", records)
        self.assertEqual(sale["paid_at"], "2026-11-04T10:00:01Z")
        self.assertIn("delivered_at", sale)
        self.assertNotIn("paid_at", deal_store.sale_from_records("d", [
            {"body": {"source": "other_wallet"}, "x-deal-v0": {"record_type": "evidence", "at": "2026-11-04T10:00:01Z"}}]))

    def test_a_price_change_after_the_commit_is_the_miss(self):
        import deal_store
        records = seller_export(7, 150, 150)
        records.insert(-1, {"body": {"changed": ["price"], "source": "seller_message", "terms": {"price_minor": 175}},
                            "x-deal-v0": {"record_type": "detail_change", "at": "2026-11-04T10:00:03Z", "seq": 9}})
        sale = deal_store.sale_from_records("deal-07", records)
        self.assertEqual((sale["offered_price"], sale["accepted_price"]), (150, 175))
        self.assertNotIn("commit_seen", sale)
        for changed in (True, "not_price"):
            bad = seller_export(9, 150, 150)
            bad.insert(-1, {"body": {"changed": changed, "terms": {"price_minor": 175}},
                            "x-deal-v0": {"record_type": "detail_change"}})
            self.assertEqual(deal_store.sale_from_records("d", bad)["accepted_price"], 150)
        re_commit = seller_export(10, 150, 150)
        re_commit.insert(-1, {"body": {"changed": ["price"], "terms": {"price_minor": 175}},
                              "x-deal-v0": {"record_type": "detail_change"}})
        re_commit.insert(-1, {"type": "action-record/v0", "body": {"action": "commit", "amount_minor": 200}})
        self.assertEqual(deal_store.sale_from_records("d", re_commit)["accepted_price"], 200)
        other = seller_export(8, 150, 150)
        other.insert(-1, {"body": {"changed": ["handover"]}, "x-deal-v0": {"record_type": "detail_change"}})
        self.assertEqual(deal_store.sale_from_records("deal-08", other)["accepted_price"], 150)

    def test_a_deal_without_the_facts_is_not_evaluable_and_empty_exports_are_refused(self):
        import deal_store
        sale = deal_store.sale_from_records("d", [{"type": "baseline", "body": {}}])
        self.assertEqual(sale, {"deal_id": "d"})
        with tempfile.TemporaryDirectory() as t:
            with self.assertRaises(deal_store.StoreError):
                deal_store.sales_from_exports(t)


# What `deal check` handed the pinned checker on an x-deal-v1 seller's commit at $0.75 after a $0.50 offer:
# captured from capsulectl built at evidencebook 4ee3cb8f (core: capsule-cli 9acb91c6).
V1_COMMIT = ROOT / "vectors" / "skills" / "terms-checker" / "v1-seller-commit.json"
STATEMENT = 'your rule "The accepted price matched the price offered"'
NO_OFFER = f"{STATEMENT} could not be checked: no offer of this deal on record"
BAD_OFFER = f"{STATEMENT} could not be checked: the offer on record does not match its digest"


def v1_input(commit=75):
    doc = json.loads(V1_COMMIT.read_text(encoding="utf-8"))
    doc["record"]["agent_input"]["body"]["amount_minor"] = commit
    return doc


def redigest(doc):
    doc["offer"]["digest"] = hashlib.sha256(rfc8785.dumps(doc["offer"]["record"])).hexdigest()
    return doc


def check_input(deal_id, offer, commit, offer_currency=None, commit_currency=None):
    body = lambda b: {"agent_input": {"body": b}}
    doc = {"schema": "external-check-input/v0", "party_role": "seller",
           "record": dict(body({"action": "commit", "amount_minor": commit}), deal_id=deal_id, action_id=f"{deal_id}/7"),
           "history": [dict(body({"action": "offer", "amount_minor": 999, "currency": "CHF"}), action_id="deal-other/5"),
                       dict(body({"action": "offer", "amount_minor": offer}), action_id=f"{deal_id}/5")]}
    for record, currency in ((doc["record"], commit_currency), (doc["history"][1], offer_currency)):
        if currency is not None:
            record["agent_input"]["body"]["currency"] = currency
    return doc


class RulesChecker(unittest.TestCase):
    def setUp(self):
        drop_plugin_roots(self)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        code, res = call("publish", SOURCE, "--workspace", self.tmp.name)
        self.assertEqual(code, 0, res)
        self.res = res
        self.tmp_path = pathlib.Path(self.tmp.name)
        self.pin = json.loads(pathlib.Path(res["rules_checker_pin"]).read_text())
        # the pin names where the install command puts the checker; here it runs from the published copy
        self.checker = pathlib.Path(res["checker"])

    def run_checker(self, doc):
        p = subprocess.run([str(self.checker), *self.pin["command"][1:]], input=json.dumps(doc), capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stderr)
        return json.loads(p.stdout)

    def test_publish_writes_the_pin_with_the_pack_digest_and_an_absolute_checker(self):
        self.assertEqual(self.pin["definition_digest"], self.res["definition_digest"])
        self.assertTrue(pathlib.Path(self.pin["command"][0]).is_absolute())
        self.assertTrue(pathlib.Path(self.pin["command"][1]).is_absolute())

    def test_the_pin_states_the_packs_own_kind(self):
        self.assertEqual(self.pin["kind"], "deal")
        # a pack of another kind states that kind, never "deal"
        other = terms.rules_checker_pin({"scope": {"kind": "live"}}, pathlib.Path(self.tmp.name) / "c.json", "0" * 64, self.checker)
        self.assertEqual(other["kind"], "live")
        # and publish refuses a non-deal pack before it writes any pin
        text = SOURCE.read_text().replace("kind: deal", "kind: live")
        path = pathlib.Path(self.tmp.name) / "live.yaml"
        path.write_text(text)
        ws = pathlib.Path(self.tmp.name) / "ws2"
        self.assertEqual(call("publish", path, "--workspace", ws)[0], 1)
        self.assertEqual(list(ws.rglob("rules-checker*.json")) if ws.exists() else [], [])

    def test_the_checker_runs_alone_as_capsulectl_copies_it(self):
        import shutil
        lone = self.tmp_path / "lone" / "terms-checker"
        lone.parent.mkdir()
        shutil.copy(self.checker, lone)
        self.checker = lone
        res = self.run_checker(check_input("deal-a", 150, 150))
        self.assertEqual(res["verdict"], "allow")

    def test_the_price_row_passes_on_the_offered_price_and_fails_on_a_changed_one(self):
        ok = self.run_checker(check_input("deal-a", 150, 150))
        self.assertEqual((ok["verdict"], ok["definition_digest"]), ("allow", self.pin["definition_digest"]))
        # capsulectl's sealer reads name@version as an email address and refuses the answer
        self.assertEqual(ok["ruleset_id"], "sticker-sale/0.1.2")
        self.assertNotIn("@", ok["ruleset_id"])
        by = {f["id"]: f["verdict"] for f in ok["findings"]}
        self.assertEqual(by, {"paid_before_delivered": "not_applicable", "delivered_within_days": "not_applicable",
                              "price_as_offered": "pass"})
        bad = self.run_checker(check_input("deal-a", 150, 175))
        self.assertEqual(bad["verdict"], "deny")
        self.assertEqual({f["id"]: f["verdict"] for f in bad["findings"]}["price_as_offered"], "fail")

    def test_no_same_deal_offer_is_not_evaluable(self):
        doc = check_input("deal-a", 150, 150)
        doc["history"] = []
        res = self.run_checker(doc)
        self.assertEqual({f["id"]: f["verdict"] for f in res["findings"]}["price_as_offered"], "not_evaluable")


    def price_finding(self, doc):
        return {f["id"]: f for f in self.run_checker(doc)["findings"]}["price_as_offered"]

    def test_a_v1_commit_is_compared_with_the_offer_the_input_carries(self):
        same = self.price_finding(v1_input(50))
        self.assertEqual((same["verdict"], same["value"], same["limit"]), ("pass", 50, 50))
        changed = self.price_finding(v1_input())
        self.assertEqual((changed["verdict"], changed["value"], changed["limit"]), ("fail", 75, 50))
        self.assertEqual(changed["reason"], f"{STATEMENT} did not hold (the commit price is not the price offered)")

    def test_a_v1_commit_without_the_offer_is_not_evaluable(self):
        doc = v1_input()
        del doc["offer"]
        res = self.price_finding(doc)
        self.assertEqual((res["verdict"], res["reason"]), ("not_evaluable", NO_OFFER))

    def test_a_bad_offer_is_never_replaced_by_the_history(self):
        tampered = v1_input()
        tampered["offer"]["record"]["body"]["terms"]["price_minor"] = 75
        a_float = v1_input()
        a_float["offer"]["record"]["body"]["terms"]["price_minor"] = 75.0
        surrogate = v1_input()
        surrogate["offer"]["record"]["body"]["terms"]["item"] = "\ud800"
        deep = v1_input()
        for _ in range(600):
            deep["offer"]["record"] = {"a": deep["offer"]["record"]}
        # a record that is there and does not recompute, and a member that carries no record at all
        cases = [("tampered", tampered, BAD_OFFER), ("float", a_float, BAD_OFFER), ("surrogate", surrogate, BAD_OFFER),
                 ("deep", deep, BAD_OFFER)]
        cases += [(repr(member), dict(v1_input(), offer=member), NO_OFFER)
                  for member in (None, {}, {"digest": "0" * 64}, {"digest": "0" * 64, "record": None},
                                 {"digest": "0" * 64, "record": []})]
        for name, doc, reason in cases:
            with self.subTest(name):
                # a same-deal history offer that would pass, were it read
                doc["history"] = [{"action_id": doc["record"]["deal_id"] + "/1",
                                   "agent_input": {"body": {"action": "offer", "amount_minor": 75}}}]
                res = self.price_finding(doc)
                self.assertEqual((res["verdict"], res["reason"]), ("not_evaluable", reason))

    def test_a_v1_offer_that_states_no_price_or_another_currency(self):
        unpriced = v1_input()
        del unpriced["offer"]["record"]["body"]["terms"]["price_minor"]
        res = self.price_finding(redigest(unpriced))
        self.assertEqual((res["verdict"], res["reason"]),
                         ("not_evaluable", f"{STATEMENT} could not be checked: the offer states no amount"))
        sats = v1_input()
        sats["offer"]["record"]["body"]["terms"]["currency"] = "BTC"
        res = self.price_finding(redigest(sats))
        self.assertEqual(res["reason"], f"{STATEMENT} did not hold (the commit is in USD, the offer in BTC)")
        self.assertEqual((res["verdict"], "value" in res, "limit" in res), ("fail", False, False))

    def assert_currency(self, doc, verdict, detail=None):
        res = self.price_finding(doc)
        self.assertEqual(res["verdict"], verdict, res)
        if verdict == "pass":
            self.assertNotIn("reason", res)
            return
        said = "did not hold" if verdict == "fail" else "could not be checked:"
        self.assertEqual(res["reason"], f"{STATEMENT} {said} {detail}")
        self.assertEqual(("value" in res, "limit" in res), (False, False))

    def test_another_currency_than_the_offers_fails_and_asks(self):
        # evidencebook-skills#977, over the offer in the history: equal amounts, and unequal ones
        for commit in (50, 60):
            doc = check_input("deal-a", 50, commit, "usd", "EUR")
            self.assert_currency(doc, "fail", "(the commit is in EUR, the offer in USD)")
        res = self.run_checker(check_input("deal-a", 50, 50, "USD", "EUR"))
        self.assertEqual(res["verdict"], "deny")
        self.assertEqual({f["id"]: f.get("disposition") for f in res["findings"]}["price_as_offered"], "ask")
        self.assert_currency(check_input("deal-a", 50, 50, "USD", "usd"), "pass")
        self.assert_currency(check_input("deal-a", 50, 50), "pass")

    def test_the_latest_offer_in_the_history_is_the_one_compared(self):
        # capsulectl hands the history newest first; step 10 is later than step 9
        def offered(step, amount, currency):
            return {"action_id": f"deal-a/{step}",
                    "agent_input": {"body": {"action": "offer", "amount_minor": amount, "currency": currency}}}

        newest_first = [offered(10, 50, "EUR"), offered(9, 50, "USD")]
        for history in (newest_first, newest_first[::-1]):
            doc = check_input("deal-a", 50, 50, commit_currency="USD")
            doc["history"] = history
            self.assert_currency(doc, "fail", "(the commit is in USD, the offer in EUR)")
        doc["history"] = [offered(10, 60, "USD"), offered(9, 50, "USD")]
        self.assertEqual((self.price_finding(doc)["verdict"], self.price_finding(doc)["limit"]), ("fail", 60))

    def test_a_long_statement_or_code_leaves_the_detail_inside_the_cards_200_characters(self):
        compiled = json.loads(pathlib.Path(self.pin["command"][1]).read_text())
        for row in compiled["rows"]:
            row["statement"] = "x" * 950
        long = self.tmp_path / "long.json"
        long.write_text(json.dumps(compiled))
        self.pin["command"][1] = str(long)
        for doc, detail in ((check_input("deal-a", 50, 50, "USD", "E" * 900), "the offer in USD)"),
                            (check_input("deal-a", 50, 50, "ABCDEFGHIJKLX", "ABCDEFGHIJKLY"), "in another currency than the offer)"),
                            (check_input("deal-a", 50, 50, "USD", None), "the commit states no currency"),
                            (check_input("deal-a", 2 ** 53 - 2, 2 ** 53 - 1, "USD", "USD"), "(the commit price is not the price offered)"),
                            (dict(v1_input(), offer={"digest": "0" * 64, "record": {}}), "does not match its digest")):
            reason = self.price_finding(doc)["reason"]
            self.assertLessEqual(len(reason), 200, reason)
            self.assertTrue(reason.endswith(detail), reason)

    def test_a_currency_on_one_side_only_is_not_evaluable_and_names_the_side(self):
        for commit in (50, 60):
            self.assert_currency(check_input("deal-a", 50, commit, None, "USD"), "not_evaluable", "the offer states no currency")
            self.assert_currency(check_input("deal-a", 50, commit, "USD", None), "not_evaluable", "the commit states no currency")
        for no_code in (True, " ", 840):
            self.assert_currency(check_input("deal-a", 50, 50, "USD", no_code), "not_evaluable", "the commit states no currency")

    def test_a_v1_commit_in_another_currency_than_the_carried_offers(self):
        def v1(offer_currency, commit_currency):
            doc = v1_input(50)
            body = doc["record"]["agent_input"]["body"]
            del body["terms"]
            body.pop("currency")
            if commit_currency:
                body["currency"] = commit_currency
            terms = doc["offer"]["record"]["body"]["terms"]
            del terms["currency"]
            if offer_currency:
                terms["currency"] = offer_currency
            return redigest(doc)

        self.assert_currency(v1("USD", "EUR"), "fail", "(the commit is in EUR, the offer in USD)")
        self.assert_currency(v1("usd", "USD"), "pass")
        self.assert_currency(v1(None, "USD"), "not_evaluable", "the offer states no currency")
        self.assert_currency(v1("USD", None), "not_evaluable", "the commit states no currency")
        self.assert_currency(v1(None, None), "pass")

    def test_the_largest_amounts_a_cent_apart_are_not_said_as_one(self):
        doc = v1_input(2 ** 53 - 1)
        doc["offer"]["record"]["body"]["terms"]["price_minor"] = 2 ** 53 - 2
        got = self.price_finding(redigest(doc))
        self.assertEqual((got["verdict"], got["value"], got["limit"]), ("fail", 2 ** 53 - 1, 2 ** 53 - 2))

    def test_the_checker_alone_reads_a_v1_commit_with_only_the_standard_library(self):
        import shutil
        lone = self.tmp_path / "lone" / "terms-checker"
        lone.parent.mkdir()
        shutil.copy(self.checker, lone)
        # -I -S: no site-packages on sys.path; the environment is the one capsulectl gives a pinned checker
        p = subprocess.run([sys.executable, "-I", "-S", str(lone), self.pin["command"][1]],
                           input=V1_COMMIT.read_bytes(), capture_output=True,
                           env={"PATH": os.environ["PATH"], "HOME": str(self.tmp_path)})
        self.assertEqual(p.returncode, 0, p.stderr)
        by = {f["id"]: f["verdict"] for f in json.loads(p.stdout)["findings"]}
        self.assertEqual(by["price_as_offered"], "fail")

    def test_the_checkers_jcs_writes_what_rfc8785_writes(self):
        loader = importlib.machinery.SourceFileLoader("terms_checker", str(ROOT / "compiler" / "studio" / "terms-checker"))
        checker = importlib.util.module_from_spec(importlib.util.spec_from_loader(loader.name, loader))
        loader.exec_module(checker)
        edges = {"\U0001f600": 1, "\ue000": 2, "a": [None, True, False, 0, -7, 2 ** 53 - 1, {}, []],
                 "s": "\x00\b\t\n\f\r\x1f \" \\ / \x7f \u00e9 \u2028 \U0001f600 <>&", "A": {"b": 1, "a": 2}}
        for value in (edges, v1_input()["offer"]["record"]):
            self.assertEqual(checker.jcs(value).encode("utf-8"), rfc8785.dumps(value))

    def test_the_cards_words_name_the_row_by_the_packs_statement(self):
        # a changed price: the row's statement and both amounts, in the card's units
        usd = check_input("deal-a", 50, 60, "USD", "USD")
        bad = self.price_finding(usd)
        self.assertEqual(bad["reason"], 'your rule "The accepted price matched the price offered" did not hold (the commit price is not the price offered)')
        # a unit the card cannot format (sats), or none stated, leaves the amounts out, never printed wrong
        self.assertNotIn("$", self.price_finding(check_input("deal-a", 50, 60))["reason"])
        sats = check_input("deal-a", 50, 60, "SAT", "SAT")
        self.assertEqual(self.price_finding(sats)["reason"],
                         'your rule "The accepted price matched the price offered" did not hold (the commit price is not the price offered)')
        # the offer stage: no commit yet, the row is said as pending, not as unchecked
        offer = check_input("deal-a", 50, 50)
        offer["record"]["agent_input"]["body"] = {"action": "offer", "amount_minor": 50}
        pending = self.price_finding(offer)
        self.assertEqual((pending["verdict"], pending["reason"]),
                         ("not_evaluable", 'your rule "The accepted price matched the price offered" is checked at the commit'))
        # a commit with no offer on record is a real gap, said as one
        gap = check_input("deal-a", 50, 50)
        gap["history"] = []
        self.assertIn("could not be checked", self.price_finding(gap)["reason"])
        # a commit that states no amount, an offer that states none, and a step after the commit
        nocommit = check_input("deal-a", 50, 50)
        del nocommit["record"]["agent_input"]["body"]["amount_minor"]
        self.assertIn("the commit states no amount", self.price_finding(nocommit)["reason"])
        nooffer = check_input("deal-a", 50, 50)
        nooffer["history"][1]["agent_input"]["body"].pop("amount_minor")
        self.assertIn("the offer states no amount", self.price_finding(nooffer)["reason"])
        after = check_input("deal-a", 50, 60)
        after["record"]["agent_input"]["body"] = {"action": "share_contact"}
        done = self.price_finding(after)
        self.assertEqual((done["verdict"], done["reason"]),
                         ("not_evaluable", 'your rule "The accepted price matched the price offered" is decided at the commit'))
        # a clean commit says nothing
        self.assertNotIn("reason", self.price_finding(check_input("deal-a", 50, 50)))


class Hardening(unittest.TestCase):
    def setUp(self):
        drop_plugin_roots(self)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.t = pathlib.Path(self.tmp.name)

    def test_a_bare_time_or_a_non_number_price_is_not_evaluable(self):
        fold, _ = transaction.CHECKS["paid_before_delivered"]
        self.assertEqual(fold({"paid_at": "2026-11-01T10:00:00", "delivered_at": "2026-11-01T11:00:00Z"}, None), "not_evaluable")
        fold, _ = transaction.CHECKS["price_as_offered"]
        for a, b in ((True, 1), ({}, {}), ("5", "5")):
            self.assertEqual(fold({"offered_price": a, "accepted_price": b}, None), "not_evaluable")

    def test_publish_refuses_to_write_through_a_link(self):
        code, res = call("publish", SOURCE, "--workspace", self.t)
        dest = pathlib.Path(res["published"])
        target = self.t / "elsewhere"
        target.write_text("keep")
        (dest / "compiled.json").unlink()
        (dest / "compiled.json").symlink_to(target)
        code, res = call("publish", SOURCE, "--workspace", self.t)
        self.assertEqual(code, 1)
        self.assertEqual(target.read_text(), "keep")

    def test_publish_says_it_is_not_in_force_and_names_the_install_command(self):
        code, res = call("publish", SOURCE, "--workspace", self.t)
        self.assertFalse(res["in_force"])
        self.assertIn("--profile deal --rules-checker", res["install"])

    def test_the_install_command_takes_the_verb_the_installed_capsulectl_has_1223(self):
        fake = self.t / "bin" / "capsulectl"
        fake.parent.mkdir()
        # a release's help for an unknown subcommand is its parent's, which names no --rules-checker
        cases = (("release", "echo 'Usage: capsulectl deal [command]'", "profile update"),
                 ("main", "echo '      --rules-checker string   A legacy deal rules checker pin'", "deal pin"),
                 ("no capsulectl", None, "profile update"))
        for name, body, verb in cases:
            with self.subTest(name):
                fake.unlink(missing_ok=True)
                if body:
                    fake.write_text(f"#!/bin/sh\n{body}\n")
                    fake.chmod(0o755)
                with unittest.mock.patch.dict(os.environ, {"PATH": str(fake.parent)}):
                    self.assertEqual(terms.install_verb(), verb.split())

    def test_lint_refuses_proves_or_statement_that_disagree_with_the_check(self):
        text = SOURCE.read_text()
        for name, bad in (("proves", text.replace("proves: [offered_price, accepted_price]", "proves: [paid_at]")),
                          ("number", text.replace("within 1 day", "within 2 days"))):
            path = self.t / f"{name}.yaml"
            path.write_text(bad)
            code, res = call("lint", path)
            self.assertEqual(code, 1, (name, res))

    def test_compare_refuses_runs_over_different_records_of_the_same_sales(self):
        sales = json.loads(TRADES.read_text())
        rows = sales["trades"] if isinstance(sales, dict) else sales
        other = self.t / "other.json"
        rows[6] = dict(rows[6], accepted_price=rows[6]["offered_price"])
        other.write_text(json.dumps(rows))
        runs = []
        for deals in (TRADES, other):
            code, res = call("run", SOURCE, "--deals", deals, "--dry-run", "--workspace", self.t / "ws", "--generated-at", GENERATED)
            runs.append(res["result"])
        code, res = call("compare", *runs)
        self.assertEqual(code, 1)

    def test_lint_matches_the_whole_number_and_install_quotes_a_spaced_path(self):
        path = self.t / "ten.yaml"
        path.write_text(SOURCE.read_text().replace("within 1 day", "within 10 days"))
        self.assertEqual(call("lint", path)[0], 1)
        ws = self.t / "my studio"
        code, res = call("publish", SOURCE, "--workspace", ws)
        import shlex
        self.assertEqual(shlex.split(res["install"])[-1], res["rules_checker_pin"])

    def _install_steps(self, res):
        return [shlex.split(step) for step in res["install"].split(" && ")]

    def _publish_at(self, home, **extra):
        home.mkdir(exist_ok=True)
        with env(HOME=str(home), CAPSULECTL_PLUGIN_ROOTS=None, **extra):
            return call("publish", SOURCE, "--workspace", self.t / "ws")

    def test_the_install_line_places_the_checker_under_the_user_root_then_pins_it_1224(self):
        home = self.t / "my home"
        code, res = self._publish_at(home)
        self.assertEqual(code, 0, res)
        root = home / ".local" / "lib" / "capsulectl" / "plugins"
        mkdir, copy, pin = self._install_steps(res)
        self.assertEqual(mkdir, ["install", "-d", "-m", "755", str(root)])
        pin_file = json.loads(pathlib.Path(res["rules_checker_pin"]).read_text())
        installed = pathlib.Path(pin_file["command"][0])
        self.assertEqual(installed.parent, root)
        digest = hashlib.sha256((ROOT / "compiler" / "studio" / "terms-checker").read_bytes()).hexdigest()
        self.assertEqual(installed.name, f"terms-checker-{digest}")
        self.assertEqual(copy[:3], ["install", "-m", "755"])
        self.assertEqual(copy[4], str(installed))
        self.assertEqual(pin[0], "capsulectl")
        self.assertEqual(pin[-1], res["rules_checker_pin"])
        # run the copy steps as written (the pin step needs capsulectl): the installed file is the published checker
        for step in (mkdir, copy):
            subprocess.run(step, check=True)
        self.assertEqual(installed.read_bytes(), pathlib.Path(res["checker"]).read_bytes())
        self.assertTrue(os.access(installed, os.X_OK))
        self.assertEqual(copy[3], res["checker"])

    def test_the_install_line_stops_before_the_pin_when_the_copy_fails_1224(self):
        home = self.t / "h"
        code, res = self._publish_at(home)
        pathlib.Path(res["checker"]).unlink()  # the root can be made; the copy has nothing to copy
        marker = self.t / "pinned"
        fake = self.t / "bin"
        fake.mkdir()
        (fake / "capsulectl").write_text(f"#!/bin/sh\ntouch {marker}\n")
        (fake / "capsulectl").chmod(0o755)
        done = subprocess.run(["sh", "-c", res["install"]], env={**os.environ, "PATH": f"{fake}:{os.environ['PATH']}"},
                              capture_output=True, text=True)
        self.assertNotEqual(done.returncode, 0)
        self.assertTrue((home / ".local" / "lib" / "capsulectl" / "plugins").is_dir())
        self.assertFalse(marker.exists())
        # and with the copy in place the same line goes on to the pin
        (pathlib.Path(res["checker"])).write_bytes((ROOT / "compiler" / "studio" / "terms-checker").read_bytes())
        done = subprocess.run(["sh", "-c", res["install"]], env={**os.environ, "PATH": f"{fake}:{os.environ['PATH']}"},
                              capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertTrue(marker.exists())

    def test_a_later_publish_with_another_checker_leaves_the_earlier_install_line_working_1224(self):
        home = self.t / "h3"
        code, first = self._publish_at(home)
        other = self.t / "terms-checker-next"
        other.write_bytes((ROOT / "compiler" / "studio" / "terms-checker").read_bytes() + b"\n# a later checker\n")
        with unittest.mock.patch.object(terms, "CHECKER", other):
            code, second = self._publish_at(home)
        self.assertEqual(code, 0, second)
        self.assertNotEqual(first["rules_checker_pin"], second["rules_checker_pin"])
        self.assertNotEqual(first["checker"], second["checker"])
        pins = [json.loads(pathlib.Path(r["rules_checker_pin"]).read_text())["command"][0] for r in (first, second)]
        self.assertNotEqual(pins[0], pins[1])
        mkdir, copy, _ = self._install_steps(first)
        for step in (mkdir, copy):
            subprocess.run(step, check=True)
        # the first line installs the first checker's bytes at the first pin's path
        self.assertEqual(pathlib.Path(pins[0]).read_bytes(), (ROOT / "compiler" / "studio" / "terms-checker").read_bytes())

    def test_a_later_publish_from_another_home_leaves_the_earlier_install_line_working_1224(self):
        code, first = self._publish_at(self.t / "home-a")
        code, second = self._publish_at(self.t / "home-b")
        self.assertNotEqual(first["rules_checker_pin"], second["rules_checker_pin"])
        for res, home in ((first, "home-a"), (second, "home-b")):
            pin = json.loads(pathlib.Path(res["rules_checker_pin"]).read_text())
            self.assertEqual(pathlib.Path(pin["command"][0]).parent, self.t / home / ".local" / "lib" / "capsulectl" / "plugins")
            self.assertEqual(self._install_steps(res)[1][4], pin["command"][0])

    def test_a_publish_refused_for_a_link_changes_nothing_1224(self):
        home = self.t / "h6"
        code, res = self._publish_at(home)
        pin = pathlib.Path(res["rules_checker_pin"])
        compiled = pathlib.Path(res["compiled"])
        pin.unlink()
        pin.symlink_to(self.t / "nowhere")
        compiled.write_text("earlier")
        code, res = self._publish_at(home)
        self.assertEqual(code, 1)
        self.assertEqual(compiled.read_text(), "earlier")

    def test_a_link_loop_where_compiled_json_goes_is_refused_not_a_traceback_1224(self):
        home = self.t / "h7"
        code, res = self._publish_at(home)
        compiled = pathlib.Path(res["compiled"])
        compiled.unlink()
        compiled.symlink_to(compiled)
        self.assertEqual(self._publish_at(home)[0], 1)

    def test_publish_does_not_write_through_a_hard_link_1224(self):
        home = self.t / "h4"
        code, res = self._publish_at(home)
        outside = self.t / "outside"
        outside.write_text("keep")
        copy = pathlib.Path(res["checker"])
        copy.unlink()
        os.link(outside, copy)
        code, res = self._publish_at(home)
        self.assertEqual(code, 0, res)
        self.assertEqual(outside.read_text(), "keep")
        self.assertEqual(copy.read_bytes(), (ROOT / "compiler" / "studio" / "terms-checker").read_bytes())

    def test_publish_refuses_plugin_roots_that_leave_out_the_user_root_1224(self):
        home = self.t / "h2"
        home.mkdir()
        with env(HOME=str(home), CAPSULECTL_PLUGIN_ROOTS=str(self.t / "elsewhere")):
            code, res = call("publish", SOURCE, "--workspace", self.t / "ws")
        self.assertEqual(code, 1)
        self.assertIn("CAPSULECTL_PLUGIN_ROOTS", json.dumps(res))
        self.assertFalse((self.t / "ws" / "published").exists())
        root = home / ".local" / "lib" / "capsulectl" / "plugins"
        with env(HOME=str(home), CAPSULECTL_PLUGIN_ROOTS=f"/x{os.pathsep}{root}"):
            self.assertEqual(call("publish", SOURCE, "--workspace", self.t / "ws")[0], 0)

    def test_plugin_roots_naming_the_user_root_through_a_link_or_a_dot_dot_are_accepted_1224(self):
        home = self.t / "h5"
        home.mkdir()
        alias = self.t / "alias"
        alias.symlink_to(home)
        # a link into another tree: `..` after it is cleaned as text first (back to self.t), not followed through it
        far = self.t / "far" / "deep"
        far.mkdir(parents=True)
        far_alias = self.t / "far_alias"
        far_alias.symlink_to(far)
        root = home / ".local" / "lib" / "capsulectl" / "plugins"
        for name, spelled in (("a link", alias / ".local" / "lib" / "capsulectl" / "plugins"),
                              ("a dot dot", home / "x" / ".." / ".local" / "lib" / "capsulectl" / "plugins"),
                              # `..` is cleaned as text before links are followed, as capsulectl does
                              ("a link then a dot dot", far_alias / ".." / home.name / ".local" / "lib" / "capsulectl" / "plugins")):
            with self.subTest(name), env(HOME=str(home), CAPSULECTL_PLUGIN_ROOTS=str(spelled)):
                self.assertEqual(call("publish", SOURCE, "--workspace", self.t / "ws")[0], 0)

    def test_verify_and_compare_refuse_malformed_records(self):
        code, res = call("run", SOURCE, "--deals", TRADES, "--workspace", self.t / "ws", "--generated-at", GENERATED)
        page = pathlib.Path(res["page"])
        text = page.read_text(encoding="utf-8")
        for bad in ('{"claims":null}', '{"claims":[null]}'):
            import hashlib
            bad_page = self.t / "bad.html"
            m = terms._SCRIPT.search(text)
            raw = bad.encode()
            tag = text[m.start():m.end()].replace(m.group(4), bad).replace(m.group(1), hashlib.sha256(raw).hexdigest())
            bad_page.write_text(text[:m.start()] + tag + text[m.end():], encoding="utf-8")
            self.assertEqual(call("verify", bad_page)[0], 1)
        old = json.loads(pathlib.Path(res["result"]).read_bytes())
        del old["x-pack"]["sales"]
        a = self.t / "a.json"
        a.write_text(json.dumps(old))
        self.assertEqual(call("compare", a, a)[0], 1)

    def test_run_names_the_missed_and_the_undecided_sales_apart(self):
        rows = json.loads(TRADES.read_text())
        rows = rows["trades"] if isinstance(rows, dict) else rows
        rows[0] = {k: v for k, v in rows[0].items() if k != "delivered_at"}
        path = self.t / "sales.json"
        path.write_text(json.dumps(rows))
        code, res = call("run", SOURCE, "--deals", path, "--dry-run", "--workspace", self.t / "ws", "--generated-at", GENERATED)
        self.assertEqual(list(res["missed"]), ["sticker-07"])
        self.assertEqual(list(res["could_not_decide"]), [rows[0].get("deal_id", rows[0].get("id"))])
        self.assertEqual(res["came_through"], 8)

    def test_sales_from_store_with_a_fake_capsulectl(self):
        import deal_store
        calls = []

        def run(argv, **kw):
            calls.append(argv)
            if "list" in argv:
                out = json.dumps([{"deal_id": "d1", "kind": "deal", "state": "closed"}, {"deal_id": "s1", "kind": "sale", "state": "closed"},
                                  {"deal_id": "d2", "kind": "deal", "state": "open"}])
            else:
                pathlib.Path(argv[argv.index("--output") + 1]).write_text(json.dumps(seller_export(1, 150, 150)))
                out = ""
            return subprocess.CompletedProcess(argv, 0, out, "")
        sales = deal_store.sales_from_store(self.t, run=run)
        self.assertEqual([s["deal_id"] for s in sales], ["d1"])
        self.assertEqual(sales[0]["accepted_price"], 150)
        bad = lambda argv, **kw: subprocess.CompletedProcess(argv, 1, "", "no such profile")
        with self.assertRaises(deal_store.StoreError):
            deal_store.sales_from_store(self.t, run=bad)


class OtherGoods(unittest.TestCase):
    """The evaluator is about transactions, not stickers (evidencebook-skills#124): a
    second pack for different goods lints, tests and runs with no evaluator change."""
    BEANS = ROOT / "packs" / "coffee-beans-sale" / "pack-source.yaml"
    BEAN_TRADES = ROOT / "vectors" / "skills" / "coffee-beans-sale" / "trades.json"

    def test_every_row_that_reads_delivered_at_says_it_is_the_sellers_report(self):
        # delivered_at is the seller's report, not buyer-checked (evidencebook-skills#156)
        import readiness
        rows = [r for src in (SOURCE, self.BEANS) for r in terms.load_pack(src)["rows"]]
        rows += list(readiness.PROPOSED_ROWS)
        reading = [r for r in rows if "delivered_at" in r["proves"]]
        self.assertEqual(len(reading), 6)
        for r in reading:
            self.assertIn("seller", r["statement"], r["id"])

    def test_both_example_packs_name_the_one_transaction_evaluator(self):
        import deal_pack
        for src in (SOURCE, self.BEANS):
            self.assertEqual(terms.load_pack(src)["evaluator"], "transaction")
        self.assertEqual(sorted(deal_pack.EVALUATORS), ["transaction"])
        self.assertNotIn("sticker", transaction.__doc__.split("\n\n")[0].lower())  # its summary names no good
        self.assertNotIn("sticker", pathlib.Path(transaction.__file__).name)

    def test_the_sticker_sale_definition_digest_pin(self):
        # the evaluator name is not part of definition_digest, so a rename changes no pin;
        # this digest is 0.1.2's: the delivery rows rest on the seller's report (#156, 0.1.1) and the price row says the accepted price matched the price offered (#186)
        import deal_pack
        self.assertEqual(deal_pack.definition_digest(terms.load_pack(SOURCE)),
                         "655d47a5f3bfbc243a11ae4b02e4d1ba0f9cedcb43a148dd34193ed1981732e5")

    def test_a_second_pack_lints_tests_and_runs_over_the_same_evaluator(self):
        self.assertEqual(call("lint", self.BEANS)[0], 0)
        code, res = call("test", self.BEANS)
        self.assertEqual(code, 0, res)
        self.assertEqual([r["passed"] for r in res["rows"]], [True, True, True])
        with tempfile.TemporaryDirectory() as tmp:
            code, res = call("run", self.BEANS, "--deals", self.BEAN_TRADES, "--dry-run",
                             "--workspace", pathlib.Path(tmp) / "ws", "--generated-at", GENERATED)
            self.assertEqual(code, 0, res)
            self.assertEqual((res["came_through"], res["sales"]), (2, 4))
            result = json.loads(pathlib.Path(res["result"]).read_bytes())
            misses = {c["id"] for c in result["claims"] if c["verdict"] == "not_met"}
            self.assertEqual(misses, {"beans-03::delivered_within_days", "beans-04::price_as_offered"})

    def test_the_second_pack_shipped_compiled_is_current(self):
        import deal_pack
        committed = json.loads((ROOT / "packs" / "coffee-beans-sale" / "compiled" / "compiled.json").read_text())
        self.assertEqual(committed, deal_pack.compiled(terms.load_pack(self.BEANS)))


class CoverageReport(unittest.TestCase):
    """capsule-viewer#303 reads "imported" from coverage_report: backfill-only means every source
    has contemporaneous_count 0 and backfilled_count equal to record_count."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.t = pathlib.Path(self.tmp.name)
        sys.path.insert(0, str(ROOT / "judge" / "tests"))
        import test_result_v0_schema as schema  # noqa: E402
        self.validator = jsonschema.Draft202012Validator(json.loads(schema.SCHEMA_PATH.read_bytes()))

    def result_over(self, sales):
        deals = self.t / "sales.json"
        deals.write_text(json.dumps({"trades": sales}))
        code, res = call("run", SOURCE, "--deals", deals, "--dry-run", "--workspace", self.t / "ws",
                         "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        result = json.loads(pathlib.Path(res["result"]).read_bytes())
        self.assertEqual([e.message for e in self.validator.iter_errors(result)], [])
        return result

    def sources(self, result):
        return [s for r in result["coverage_report"]["requirements"] for s in r["sources"]]

    def sales(self, modes):
        """The first sales, each stated "backfilled", "contemporaneous" or None (states nothing)."""
        base = json.loads(TRADES.read_text())["trades"][:len(modes)]
        return [dict(s, **{m: True}) if m else s for s, m in zip(base, modes)]

    def test_a_backfill_only_result_counts_every_record_as_backfilled(self):
        result = self.result_over(self.sales(["backfilled"] * 3))
        sources = self.sources(result)
        self.assertEqual(len(sources), 3)  # one per pack row
        for s in sources:
            self.assertEqual((s["record_count"], s["contemporaneous_count"], s["backfilled_count"]), (3, 0, 3))
            self.assertEqual(len(s["evidence"]), 3)
        self.assertEqual(result["x-pack"]["provenance_unknown"], [])

    def test_a_result_with_a_contemporaneous_sale_is_not_backfill_only(self):
        for modes in (["backfilled", "backfilled", "contemporaneous"], ["contemporaneous"] * 3):
            for s in self.sources(self.result_over(self.sales(modes))):
                self.assertEqual((s["contemporaneous_count"], s["backfilled_count"]),
                                 (modes.count("contemporaneous"), modes.count("backfilled")))
                self.assertNotEqual(s["backfilled_count"], s["record_count"])

    def test_a_sale_with_no_stated_provenance_leaves_the_report_out(self):
        # issue 152: a sale that says nothing was recorded at some time nobody asserted; the spec's
        # contemporaneous + backfilled == record_count leaves it no place in the counts.
        for modes in ([None] * 3, ["backfilled", None, "contemporaneous"], ["backfilled", "backfilled", None]):
            sales = self.sales(modes)
            result = self.result_over(sales)
            self.assertNotIn("coverage_report", result, modes)
            self.assertEqual(result["x-pack"]["provenance_unknown"],
                             sorted(s["deal_id"] for s, m in zip(sales, modes) if not m))
            self.assertFalse(terms.backfill_only(result), modes)  # unknown is never "all backfilled"
        both = self.result_over([dict(self.sales(["backfilled"])[0], contemporaneous=True)])
        self.assertEqual(len(both["x-pack"]["provenance_unknown"]), 1)  # two modes at once state none
        self.assertNotIn("coverage_report", both)

    def test_the_report_names_each_rows_claims_and_passes_the_engines_cross_checks(self):
        try:
            from capsule_engine.report.coverage import verify_coverage_report
        except ImportError:
            verify_coverage_report = None
        for modes in (["backfilled"] * 3, ["backfilled", "contemporaneous", "contemporaneous"]):
            result = self.result_over(self.sales(modes))
            by_id = {c["id"]: c for c in result["claims"]}
            for row in result["coverage_report"]["requirements"]:
                self.assertEqual(len(row["claim_ids"]), 3)
                for cid in row["claim_ids"]:
                    self.assertEqual(by_id[cid]["requirement_ref"], row["requirement_ref"])
                for s in row["sources"]:  # the spec's count rule, checked here even without the engine
                    self.assertEqual(s["contemporaneous_count"] + s["backfilled_count"], s["record_count"])
                    self.assertEqual(s["record_count"], len(s["evidence"]))
                self.assertEqual(row["independence"]["unattributed_records"], 3)
            if verify_coverage_report:
                verify_coverage_report(result["coverage_report"], by_id)

    def test_a_sale_without_the_member_keeps_its_digest(self):
        # plan_ref and dataset_ref hang on the sale digests: only a sale that states a mode may differ.
        sale = json.loads(TRADES.read_text())["trades"][0]
        self.assertNotIn("backfilled", sale)
        self.assertNotEqual(dataset_plan.digest_of(sale), dataset_plan.digest_of(dict(sale, backfilled=True)))
        self.assertNotEqual(dataset_plan.digest_of(sale), dataset_plan.digest_of(dict(sale, contemporaneous=True)))
        result = self.result_over(self.sales([None] * 3))
        self.assertEqual(result["x-pack"]["sales"][sale["deal_id"]], dataset_plan.digest_of(sale))

    def test_exported_records_are_backfilled_only_when_every_record_says_so(self):
        import deal_store  # noqa: E402
        records = seller_export(1, 150, 150)
        stamp = lambda r, mode: dict(r, provenance_mode={"mode": mode})  # noqa: E731
        self.assertNotIn("backfilled", deal_store.sale_from_records("d", records))
        self.assertNotIn("contemporaneous", deal_store.sale_from_records("d", records))  # states no mode: unknown
        every = [stamp(r, "backfilled") for r in records]
        self.assertIs(deal_store.sale_from_records("d", every)["backfilled"], True)
        mixed = every[:-1] + [stamp(records[-1], "contemporaneous")]
        self.assertNotIn("backfilled", deal_store.sale_from_records("d", mixed))
        self.assertNotIn("contemporaneous", deal_store.sale_from_records("d", mixed))
        live = [stamp(r, "contemporaneous") for r in records]
        self.assertIs(deal_store.sale_from_records("d", live)["contemporaneous"], True)
        self.assertNotIn("backfilled", deal_store.sale_from_records("d", live))
        self.assertNotIn("contemporaneous", deal_store.sale_from_records("d", live + [None]))
        self.assertNotIn("backfilled", deal_store.sale_from_records("d", every + [None]))  # an unreadable record states no mode
        self.assertNotIn("backfilled", deal_store.sale_from_records("d", every[:-1] + [records[-1]]))

    def test_the_report_page_says_imported_only_over_backfill_alone(self):
        b, c = "backfilled", "contemporaneous"
        for flags, says in (([b, b, b], True), ([b, b, c], False), ([c] * 3, False), ([b, b, None], False), ([None] * 3, False)):
            result = self.result_over(self.sales(flags))
            page = terms.page_html(result, terms.result_bytes(result))
            self.assertEqual('id="imported"' in page, says, flags)
            self.assertEqual(terms.IMPORTED in page, says, flags)
            self.assertEqual(terms.backfill_only(result), says, flags)
        self.assertFalse(terms.backfill_only({}))  # a Result with no coverage_report is not imported

    def test_a_backfill_page_still_verifies(self):
        deals = self.t / "sales.json"
        deals.write_text(json.dumps({"trades": self.sales(["backfilled"] * 3)}))
        code, res = call("run", SOURCE, "--deals", deals, "--workspace", self.t / "ws", "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        self.assertEqual(call("verify", res["page"])[0], 0)

    def test_the_record_can_be_saved_and_released_pages_still_verify(self):
        deals = self.t / "sales.json"
        deals.write_text(json.dumps({"trades": self.sales(["backfilled"] * 3)}))
        code, res = call("run", SOURCE, "--deals", deals, "--workspace", self.t / "ws", "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        page = pathlib.Path(res["page"])
        text = page.read_text()
        raw = page.with_name("result.json").read_bytes()
        link = re.search(r'<a id="save-record" download="result.json" href="data:application/json;base64,([^"]*)">', text)
        self.assertEqual(base64.b64decode(link.group(1)), raw)
        self.assertNotIn("The record below", text)
        page.write_text(text.replace(link.group(1), base64.b64encode(raw + b" ").decode()))
        self.assertEqual(call("verify", page)[0], 1)
        # The page as actionstate/v0.44.0 to v0.51.0 wrote it, with either imported sentence.
        released = re.sub(r'The record this page carries (.*?)</code>\. <a id="save-record".*?</a>\.</p>',
                          r'The record below \1</code>.</p>', text)
        self.assertNotEqual(released, text)
        for sentence in (terms.IMPORTED, terms.IMPORTED_BEFORE):
            page.write_text(released.replace(terms.IMPORTED, sentence))
            self.assertEqual(call("verify", page)[0], 0, sentence)
        page.write_text(released.replace("sales came through", "sales went through"))
        self.assertEqual(call("verify", page)[0], 1)

    def test_a_page_made_before_the_qualification_still_verifies_and_an_edit_does_not(self):
        deals = self.t / "sales.json"
        deals.write_text(json.dumps({"trades": self.sales(["backfilled"] * 3)}))
        code, res = call("run", SOURCE, "--deals", deals, "--workspace", self.t / "ws", "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        page = pathlib.Path(res["page"])
        text = page.read_text()
        self.assertIn(terms.IMPORTED, text)
        result = json.loads(page.with_name("result.json").read_bytes())
        text = terms.page_html(result, page.with_name("result.json").read_bytes(), saveable=False)
        page.write_text(text.replace(terms.IMPORTED, terms.IMPORTED_BEFORE))  # a page the earlier release wrote
        self.assertEqual(call("verify", page)[0], 0)
        page.write_text(text.replace(terms.IMPORTED, terms.IMPORTED_BEFORE + " Edited."))
        self.assertEqual(call("verify", page)[0], 1)


def payload_bytes(name, record_type, body, at):
    """A record's payload in a v1_bundle; `name` keeps two alike ones apart."""
    return json.dumps({"body": body, "x-deal-v1": {"record_type": record_type, "at": at}, "n": name}).encode()


def leg_ref(name, **body):
    """The reference one settle payload of a v1_bundle makes to the leg `name`, whose own body adds `body`."""
    import hashlib
    at = "2026-12-06T19:30:21Z" if name.startswith("leg") else "2026-12-06T19:30:23Z"
    data = payload_bytes(name, "settle", dict({"leg": "payee", "statements": []}, **body), at)
    return {"digest": hashlib.sha256(data).hexdigest(), "digest_alg": "SHA-256", "type": "deal-record"}


def v1_bundle(offer=150, received="175", scale=2, status="settled", legs=1, delivers=1, code="USD", extra=(), offer_code="USD", act="deliver",
              holder="seller", owed_by=("buyer",)):
    """The members of a `deal report --bundle` an x-deal-v1 sale is read from (evidence-bundle/v2), as capsulectl
    8bd92267 writes them: a capsule's `settlement` member, its disclosure's payload_commitments naming its payload, and
    a settle payload's body.supersedes / body.reverses naming an earlier record's payload digest. `extra` is
    (name, settlement leg fields, body fields) for further payee-observed legs. `holder` is whose book the bundle is
    (their signed agreement names the seller's key); the seller signs every leg unless its fields name `by`. `owed_by`
    names who owes each of the offer's payment rows."""
    import base64
    import hashlib
    payloads, disclosures, records = {}, {}, []

    def add(name, record_type, body, at, settlement=None, by="seller-key"):
        data = payload_bytes(name, record_type, body, at)
        digest = hashlib.sha256(data).hexdigest()
        payloads[digest] = base64.urlsafe_b64encode(data).decode().rstrip("=")
        import deal_store
        header = {"payload_commitments": [digest]}
        record = {"key_id": by, "model_attestation": {"compute_attestation": {
            "agent_input_digest": deal_store._sha256_jcs(header)}}}
        if settlement is not None:
            record["settlement"] = settlement
        record["capsule_id"] = deal_store.record_identity(record)
        disclosures[record["capsule_id"]] = {"agent_input": header}
        records.append(record)

    def leg(**fields):
        return dict({"leg": "payee_observed", "terms_ref": "offer-capsule", "observed_at": "2026-12-06T19:30:21Z", "status": status,
                     "received": {"assetCode": code, "assetScale": scale, "value": received}}, **fields)
    for i in range(legs):
        add(f"leg{i}", "settle", {"leg": "payee", "statements": []}, "2026-12-06T19:30:21Z", leg())
    for name, fields, body in extra:
        fields = dict(fields)
        by = fields.pop("by", "seller-key")
        member = {k: v for k, v in leg(**fields).items() if v is not None}
        add(name, "settle", dict({"leg": "payee", "statements": []}, **body), "2026-12-06T19:30:23Z", member, by)
    for i in range(delivers):
        add(f"deliver{i}", "perform", {"act": act}, "2026-12-06T19:30:22Z")
    other = {"seller": "buyer-key", "buyer": "seller-key"}[holder]
    agreement = {"record": {"key_id": f"{holder}-key"}, "payload": {"body": {"role": holder, "counterparty_key": other}}}
    rows = [{"id": f"row{i}", "owed_by": who, "owed": {"amount_minor": 4000, "currency": offer_code}} for i, who in enumerate(owed_by)]
    offered = {"record": {"capsule_id": "offer-capsule"}, "agent_input": {"body": {
        "terms": {"price_minor": offer, "currency": offer_code}, "terms_rows": {"rows": rows}}}}
    return {"records": records, "disclosures": disclosures,
            "extensions": {"x-deal-v1": {"book": {"agreement": agreement, "offer": offered}},
                           "evidencebook/payloads": payloads}}


class V1StoreRead(unittest.TestCase):
    """deal_store reads an x-deal-v1 deal from its Evidence Bundle; no capsulectl needed (evidencebook-skills#958)."""

    def test_carried_payloads_are_hashed(self):
        # actionstate#3799: the untouched bundle, then bytes replaced, undecodable, unnamed and missing
        import base64
        import hashlib
        import deal_store
        bundle = v1_bundle()
        held = bundle["extensions"]["evidencebook/payloads"]
        paid = bundle["records"][0]["capsule_id"]
        (leg,) = bundle["disclosures"][paid]["agent_input"]["payload_commitments"]
        self.assertEqual(deal_store.sale_from_bundle("d", bundle)["accepted_price"], 175)
        for name, bad in (("replaced", base64.urlsafe_b64encode(b"{}").decode().rstrip("=")), ("not base64", "!!!"),
                          ("padded", held[leg] + "="), ("not a string", 7)):
            changed = v1_bundle()
            changed["extensions"]["evidencebook/payloads"][leg] = bad
            with self.assertRaisesRegex(deal_store.StoreError, f"for record {paid[:8]} are not what the record sealed", msg=name):
                deal_store.sale_from_bundle("d", changed)
        extra = b'{"x-deal-v1": {"record_type": "perform"}, "body": {"act": "deliver"}}'
        held[hashlib.sha256(extra).hexdigest()] = base64.urlsafe_b64encode(extra).decode().rstrip("=")
        self.assertEqual(deal_store.carried_payloads(bundle)[1], [hashlib.sha256(extra).hexdigest()])
        self.assertIn("delivered_at", deal_store.sale_from_bundle("d", bundle))  # it is read by nothing
        del held[leg]
        self.assertNotIn("accepted_price", deal_store.sale_from_bundle("d", bundle))  # withheld, as before
        with self.assertRaisesRegex(ValueError, "contents under aaaaaaaa twice"):
            json.loads('{"%s": 1, "%s": 2}' % ("a" * 64, "a" * 64), object_pairs_hook=deal_store.no_duplicate_keys)
        with self.assertRaisesRegex(ValueError, 'the file has the name "extensions" twice'):
            json.loads('{"extensions": {}, "extensions": {}}', object_pairs_hook=deal_store.no_duplicate_keys)

    def test_a_bundle_gives_the_sale_members_the_fold_reads(self):
        import deal_store
        self.assertEqual(deal_store.sale_from_bundle("d", v1_bundle()), {
            "deal_id": "d", "offered_price": 150, "accepted_price": 175,
            "paid_at": "2026-12-06T19:30:21Z", "delivered_at": "2026-12-06T19:30:22Z"})

    def test_a_fact_the_bundle_does_not_state_once_stays_absent(self):
        import deal_store
        for name, bundle, absent in (("two payee legs", v1_bundle(legs=2), ("accepted_price", "paid_at")),
                                     ("an unsettled leg", v1_bundle(status="pending"), ("accepted_price", "paid_at")),
                                     ("another scale", v1_bundle(scale=6, received="1750000"), ("accepted_price",)),
                                     ("another currency", v1_bundle(code="EUR", received="150"), ("accepted_price",)),
                                     ("no leg", v1_bundle(legs=0), ("accepted_price", "paid_at")),
                                     ("two deliveries", v1_bundle(delivers=2), ("delivered_at",)),
                                     ("no delivery", v1_bundle(delivers=0), ("delivered_at",))):
            sale = deal_store.sale_from_bundle("d", bundle)
            for key in absent:
                self.assertNotIn(key, sale, name)
            self.assertEqual(sale["offered_price"], 150, name)

    def test_a_msat_deal_reads_at_the_scale_of_its_own_currency(self):
        # the ARD demo prices in BTC msat: capsulectl states that leg as assetCode BTC, assetScale 11
        # (evidencebook dealprofile.AssetScale), and the demo's seller records its delivery as the act `delivered`
        import deal_store
        sale = deal_store.sale_from_bundle("d", v1_bundle(offer=2500, received="2500", scale=11, code="BTC",
                                                           offer_code="BTC", act="delivered"))
        self.assertEqual(sale, {"deal_id": "d", "offered_price": 2500, "accepted_price": 2500,
                                "paid_at": "2026-12-06T19:30:21Z", "delivered_at": "2026-12-06T19:30:22Z"})
        self.assertEqual(transaction.price_as_offered(sale, None), "met")

    def test_an_amount_at_another_scale_than_its_currencys_is_no_price(self):
        import deal_store
        for name, bundle in (("msat stated at scale 2", v1_bundle(received="2500", scale=2, code="BTC", offer_code="BTC", offer=2500)),
                             ("dollars stated at scale 11", v1_bundle(received="150", scale=11)),
                             ("msat stated at satoshi scale", v1_bundle(received="2", scale=8, code="BTC", offer_code="BTC", offer=2500))):
            self.assertNotIn("accepted_price", deal_store.sale_from_bundle("d", bundle), name)

    def test_a_bundle_whose_offer_states_no_terms_keeps_its_times_and_no_price(self):
        import deal_store
        for terms in (None, "x"):
            bundle = v1_bundle()
            bundle["extensions"]["x-deal-v1"]["book"]["offer"]["agent_input"]["body"]["terms"] = terms
            sale = deal_store.sale_from_bundle("d", bundle)
            self.assertEqual(sale, {"deal_id": "d", "paid_at": "2026-12-06T19:30:21Z", "delivered_at": "2026-12-06T19:30:22Z"})

    def test_two_deliveries_in_either_act_word_stay_absent(self):
        import deal_store
        bundle = v1_bundle(delivers=1, act="deliver")
        extra = v1_bundle(delivers=1, act="delivered")
        record = extra["records"][-1]  # its delivery
        header = extra["disclosures"][record["capsule_id"]]
        (digest,) = header["agent_input"]["payload_commitments"]
        bundle["extensions"]["evidencebook/payloads"][digest] = extra["extensions"]["evidencebook/payloads"][digest]
        bundle["disclosures"][record["capsule_id"]] = header
        bundle["records"].append(record)
        self.assertNotIn("delivered_at", deal_store.sale_from_bundle("d", bundle))
        self.assertNotIn("delivered_at", deal_store.sale_from_bundle("d", v1_bundle(act="redeliver")))

    def test_a_settlement_in_another_asset_stays_not_evaluable(self):
        import deal_store
        sale = deal_store.sale_from_bundle("d", v1_bundle(code="EUR", received="150"))
        self.assertEqual(transaction.price_as_offered(sale, None), "not_evaluable")
        self.assertNotIn("offered_currency", sale)  # a v1 sale's two amounts are already of one asset

    def test_a_superseded_leg_and_a_refund_leg_are_not_the_payment(self):
        import deal_store
        settled = ("settled", {"status": "settled", "observed_at": "2026-12-06T19:30:23Z", "received": {"assetCode": "USD", "assetScale": 2, "value": "150"}},
                   {"supersedes": leg_ref("leg0")})
        sale = deal_store.sale_from_bundle("d", v1_bundle(status="pending", received="0", extra=[settled]))
        self.assertEqual((sale["accepted_price"], sale["paid_at"]), (150, "2026-12-06T19:30:23Z"))
        refund = ("refund", {"status": "settled", "observed_at": "2026-12-06T19:30:30Z", "received": {"assetCode": "USD", "assetScale": 2, "value": "150"}},
                  {"reverses": leg_ref("settled", supersedes=leg_ref("leg0"))})
        sale = deal_store.sale_from_bundle("d", v1_bundle(status="pending", received="0", extra=[settled, refund]))
        self.assertEqual((sale["accepted_price"], sale["paid_at"]), (150, "2026-12-06T19:30:23Z"))

    def test_money_the_buyer_received_is_not_the_price_paid(self):
        # actionstate#3467: the seller owes $40 and the buyer alone records receiving it, with no purchase (owed-only)
        # or beside a $40 purchase the buyer never paid (owed-unpaid). Both books: no price was paid.
        import deal_store
        got = ("back", {"by": "buyer-key", "status": "settled",
                        "received": {"assetCode": "USD", "assetScale": 2, "value": "4000"}}, {})
        for deal, owed_by in (("owed-only", ("seller",)), ("owed-unpaid", ("buyer", "seller"))):
            for holder in ("buyer", "seller"):
                bundle = v1_bundle(offer=4000, legs=0, extra=[got] if holder == "buyer" else [], holder=holder, owed_by=owed_by)
                sale = deal_store.sale_from_bundle("d", bundle)
                self.assertNotIn("accepted_price", sale, (deal, holder))
                self.assertNotIn("paid_at", sale, (deal, holder))

    def test_the_sellers_receipt_is_the_price_in_either_book(self):
        import deal_store
        refunded = ("back", {"by": "buyer-key", "status": "settled"}, {})
        for holder in ("seller", "buyer"):
            sale = deal_store.sale_from_bundle("d", v1_bundle(extra=[refunded], holder=holder))
            self.assertEqual((sale["accepted_price"], sale["paid_at"]), (175, "2026-12-06T19:30:21Z"), holder)

    def test_a_remedy_leg_and_another_keys_record_neither_are_nor_replace_the_payment(self):
        import deal_store
        ref = leg_ref("leg0")
        fields = {"status": "settled", "received": {"assetCode": "USD", "assetScale": 2, "value": "20"}}
        for name, extra in (("a remedy", ("r", fields, {"remedy_for": {"row": "delivered"}})),
                            ("a remedy that supersedes", ("r", fields, {"remedy_for": {"row": "delivered"}, "supersedes": ref})),
                            ("a refund that supersedes", ("r", fields, {"reverses": ref, "supersedes": ref})),
                            ("the buyer's superseding record", ("r", dict(fields, by="buyer-key"), {"supersedes": ref}))):
            self.assertEqual(deal_store.sale_from_bundle("d", v1_bundle(extra=[extra]))["accepted_price"], 175, name)
            self.assertNotIn("accepted_price", deal_store.sale_from_bundle("d", v1_bundle(legs=0, extra=[extra])), name)

    def test_a_payment_only_the_buyer_recorded_is_no_price_not_zero(self):
        import deal_store
        # as capsulectl writes a payer leg (deal/go/payer.go): the money under `amount`, no `received`
        paid = ("paid", {"by": "buyer-key", "leg": "payer_observed", "sealer_role": "payer", "status": "settled",
                         "received": None, "amount": {"assetCode": "USD", "assetScale": 2, "value": "150"}}, {"leg": "payer"})
        for holder in ("buyer", "seller"):
            sale = deal_store.sale_from_bundle("d", v1_bundle(legs=0, extra=[paid], holder=holder))
            self.assertNotIn("accepted_price", sale, holder)
            self.assertNotIn("paid_at", sale, holder)
            self.assertEqual(transaction.price_as_offered(sale, None), "not_evaluable", holder)

    def test_a_receipt_under_no_row_the_buyer_owes_is_not_the_price(self):
        import deal_store
        other = v1_bundle(legs=0, extra=[("x", {"terms_ref": "another-offer"}, {})])
        for name, bundle in (("only the seller owes", v1_bundle(owed_by=("seller",))), ("no payment row", v1_bundle(owed_by=())),
                             ("another offer's leg", other)):
            sale = deal_store.sale_from_bundle("d", bundle)
            self.assertNotIn("accepted_price", sale, name)
            self.assertNotIn("paid_at", sale, name)

    def test_a_bundle_that_does_not_say_who_sells_has_no_price(self):
        import deal_store
        for name, edit in (("no agreement", lambda b: b.pop("agreement")),
                           ("no role", lambda b: b["agreement"]["payload"]["body"].pop("role")),
                           ("no counterparty key", lambda b: b["agreement"]["payload"]["body"].update(counterparty_key=None)),
                           ("another key", lambda b: b["agreement"]["payload"]["body"].update(counterparty_key="someone"))):
            bundle = v1_bundle(holder="buyer")
            edit(bundle["extensions"]["x-deal-v1"]["book"])
            sale = deal_store.sale_from_bundle("d", bundle)
            self.assertNotIn("accepted_price", sale, name)
            self.assertNotIn("paid_at", sale, name)

    def fake(self, listing, bundles):
        calls = []

        def run(argv, **kw):
            calls.append(argv)
            if "list" in argv:
                return subprocess.CompletedProcess(argv, 0, json.dumps(listing), "")
            if "export" in argv:
                pathlib.Path(argv[argv.index("--output") + 1]).write_text(json.dumps(seller_export(1, 150, 150)))
            else:
                pathlib.Path(argv[argv.index("--bundle") + 1]).write_text(json.dumps(bundles[argv[argv.index("--deal") + 1]]))
            return subprocess.CompletedProcess(argv, 0, "", "")
        return run, calls

    def test_a_mixed_store_reads_v0_through_export_and_v1_through_the_bundle(self):
        import deal_store
        listing = [{"deal_id": "v0a", "kind": "deal", "state": "closed"},
                   {"deal_id": "v1a", "kind": "deal", "state": "open", "version": "x-deal-v1"},
                   {"deal_id": "v1b", "kind": "deal", "state": "settled", "version": "x-deal-v1"},
                   {"deal_id": "v1c", "kind": "deal", "state": "offered", "version": "x-deal-v1"},
                   {"deal_id": "v1d", "kind": "deal", "state": "declined", "version": "x-deal-v1"},
                   {"deal_id": "v0b", "kind": "deal", "state": "open"}]
        run, calls = self.fake(listing, {"v1a": v1_bundle(), "v1b": v1_bundle(received="150")})
        with tempfile.TemporaryDirectory() as t:
            sales = deal_store.sales_from_store(t, run=run)
        self.assertEqual([s["deal_id"] for s in sales], ["v0a", "v1a", "v1b"])
        self.assertEqual([s["accepted_price"] for s in sales], [150, 175, 150])
        verbs = [(c[4], c[c.index("--deal") + 1]) for c in calls if "list" not in c]
        self.assertEqual(verbs, [("export", "v0a"), ("report", "v1a"), ("report", "v1b")])

    def test_a_v1_deal_no_checkpoint_covers_yet_is_named_not_dropped(self):
        import deal_store
        listing = [{"deal_id": "v1a", "kind": "deal", "state": "open", "version": "x-deal-v1"},
                   {"deal_id": "v1w", "kind": "deal", "state": "not_checkpointed", "version": "x-deal-v1"}]
        run, _ = self.fake(listing, {"v1a": v1_bundle()})
        with tempfile.TemporaryDirectory() as t, self.assertRaises(deal_store.StoreError) as cm:
            deal_store.sales_from_store(t, run=run)
        self.assertIn("v1w", str(cm.exception))
        self.assertIn("deal tick --now", str(cm.exception))
        self.assertIn(f"XDG_CONFIG_HOME={t}", str(cm.exception))
        spaced = pathlib.Path(t) / "Seller Store"
        with self.assertRaises(deal_store.StoreError) as cm:
            deal_store.sales_from_store(spaced, run=run)
        self.assertIn(f"XDG_CONFIG_HOME={shlex.quote(str(spaced))}", str(cm.exception))

    def test_a_store_with_no_agreed_v1_deal_and_no_closed_v0_deal_says_so(self):
        import deal_store
        run, _ = self.fake([{"deal_id": "v1c", "kind": "deal", "state": "offered", "version": "x-deal-v1"}], {})
        with tempfile.TemporaryDirectory() as t, self.assertRaises(deal_store.StoreError) as cm:
            deal_store.sales_from_store(t, run=run)
        self.assertIn("no closed x-deal-v0 deals and no agreed x-deal-v1 deals", str(cm.exception))


V1_BUILD = os.environ.get("STUDIO_V1_EVIDENCEBOOK")


@unittest.skipUnless(V1_BUILD and os.environ.get("CAPSULECTL") and os.environ.get("CAPSULECTL_PLUGIN_ROOTS"),
                     "needs STUDIO_V1_EVIDENCEBOOK (the evidencebook checkout the deal plugin is built from), CAPSULECTL and "
                     "CAPSULECTL_PLUGIN_ROOTS (fast.yml's terms-studio-v1 job, scripts/skills-check.sh)")
class V1ReplayStore(unittest.TestCase):
    """The real x-deal-v1 Studio replay (evidencebook deal/go/scripts/studio-replay-v1.sh seed) through the Studio
    (evidencebook-skills#958): three separate facts, each from its own source."""

    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.tmp.cleanup)
        root = pathlib.Path(cls.tmp.name)
        # the replay script and deal_store both call capsulectl by name: a folder of its own holding it as that name
        (root / "bin").mkdir()
        (root / "bin" / "capsulectl").symlink_to(pathlib.Path(os.environ["CAPSULECTL"]).resolve())
        cls.env = dict(os.environ, PATH=f"{root / 'bin'}{os.pathsep}{os.environ['PATH']}")
        cls.seller = root / "seller"
        replay = pathlib.Path(V1_BUILD) / "deal" / "go"
        seed = subprocess.run([str(replay / "scripts" / "studio-replay-v1.sh"), "seed", str(replay / "testdata" / "studio" / "sticker-trades.json"),
                               str(cls.seller), str(root / "buyer"), str(root / "referee")],
                              env=cls.env, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=600)
        assert seed.returncode == 0, seed.stderr
        lines = [json.loads(line) for line in seed.stdout.splitlines()]
        cls.disputable = lines[-1]["disputable"]
        cls.trade_ids = [line["deal_id"] for line in lines[:-1]]
        assert len(cls.trade_ids) == 10 and cls.disputable == cls.trade_ids[6]

    def deal(self, *args):
        env = dict(self.env, XDG_CONFIG_HOME=str(self.seller), XDG_DATA_HOME=str(self.seller), XDG_STATE_HOME=str(self.seller))
        p = subprocess.run(["capsulectl", "--profile", "deal", "deal", *args], env=env, capture_output=True, text=True,
                           stdin=subprocess.DEVNULL, timeout=300)
        self.assertEqual(p.returncode, 0, p.stderr or p.stdout)
        return json.loads(p.stdout)

    def run_terms(self, *argv):
        with mock_env(self.env):
            return call(*argv)

    def book(self):
        report = self.deal("report", "--deal", self.disputable, "--read-only")["report"]
        return report["deal_checkpoint"], report["rests_on"]["own"]

    def test_the_source_store_the_studio_reads_and_compares(self):
        # 1. the parties' signed statements, read-only on the source store: trade 7's row is in disagreement
        report = self.deal("report", "--deal", self.disputable, "--read-only")["report"]
        rows = {r["id"]: r["status"] for r in report["rows"]}
        self.assertEqual(rows["paid_as_agreed"], "in_disagreement")
        self.assertEqual(rows["delivered"], "agreed_so_far")
        before = self.book()
        ws = pathlib.Path(self.tmp.name) / "ws"
        # 2. init then run read all ten trades; the price row is not_met for trade 7 only
        code, init = self.run_terms("init", "--store", self.seller, "--workspace", ws)
        self.assertEqual(code, 0, init)
        self.assertEqual(init["records"], 10)
        code, res = self.run_terms("run", SOURCE, "--store", self.seller, "--dry-run", "--workspace", ws, "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        self.assertEqual((res["sales"], res["came_through"], res["rehearsal"]), (10, 9, True))
        result = json.loads(pathlib.Path(res["result"]).read_bytes())
        self.assertEqual({c["id"] for c in result["claims"] if c["verdict"] == "not_met"}, {f"{self.disputable}::price_as_offered"})
        self.assertEqual({c["id"].split("::")[0] for c in result["claims"]}, set(self.trade_ids))
        self.assertEqual([c["verdict"] for c in result["claims"] if c["id"].endswith("::paid_before_delivered")], ["met"] * 10)
        # reading the store seals nothing in it: the book's checkpoint and own records are what they were
        self.assertEqual(self.book(), before)
        # 3. a second run, over the same trades with a reworded pack, compares: the price row ties, the digest moves
        two_day = pathlib.Path(self.tmp.name) / "two.yaml"
        two_day.write_text(SOURCE.read_text().replace("within 1 day", "within 2 days").replace(
            "delivered_within_days(1)", "delivered_within_days(2)"))
        code, second = self.run_terms("run", two_day, "--store", self.seller, "--dry-run", "--workspace", ws, "--generated-at", GENERATED)
        self.assertEqual(code, 0, second)
        code, cmp = self.run_terms("compare", res["run"], second["run"], "--workspace", ws)
        self.assertEqual(code, 0, cmp)
        self.assertEqual((cmp["before"]["sales"], cmp["after"]["sales"]), (10, 10))
        self.assertEqual((cmp["before"]["came_through"], cmp["after"]["came_through"]), (9, 9))
        self.assertNotEqual(cmp["before"]["pack_digest"], cmp["after"]["pack_digest"])
        price = {r["row"]: r for r in cmp["rows"]}["price_as_offered"]
        self.assertEqual((price["result"], price["improved"], price["regressed"], price["tied"]), ("Tie", 0, 0, 10))


@contextlib.contextmanager
def mock_env(env):
    """os.environ set to `env` for the block: terms calls capsulectl by name with the process environment."""
    old = dict(os.environ)
    os.environ.clear()
    os.environ.update(env)
    try:
        yield
    finally:
        os.environ.clear()
        os.environ.update(old)


BACKFILL_VECTORS = ROOT / "vectors" / "skills" / "backfill-only" / "cases.json"
VIEWER_ROOT = os.environ.get("BACKFILL_VECTORS_VIEWER_ROOT")


class BackfillOnlyVectors(unittest.TestCase):
    """`backfill_only` against capsule-viewer's shared vectors (evidencebook-skills#1235): the owner's rule is
    backfillOnly in ts/src/core-strip.ts; vectors/skills/backfill-only/SOURCE names the pinned copy."""

    def test_every_shared_case_reads_as_the_viewer_reads_it(self):
        cases = json.loads(BACKFILL_VECTORS.read_text())
        self.assertEqual(len(cases), 31)
        for case in cases:
            self.assertIs(terms.backfill_only(case["result"]), case["imported"], case["name"])

    def test_imported_banner_is_the_viewers_sentence(self):
        words = json.loads((ROOT / "report" / "viewer" / "ts" / "src" / "wording" / "contract-report-generic.en.json").read_text())
        self.assertEqual(terms.IMPORTED, words["entries"]["front.agg.imported"])

    def test_the_term_table_counts_the_claims_the_viewer_counts(self):
        # the viewer counts claim evaluations by verdict; the page's per-term cells must sum to the same
        import re
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        code, res = call("run", SOURCE, "--deals", TRADES, "--dry-run", "--workspace", pathlib.Path(tmp.name) / "ws",
                         "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        result = json.loads(pathlib.Path(res["result"]).read_bytes())
        page = pathlib.Path(res["page"]).read_text()
        rows = re.findall(r"<tr><td>[^<]*</td><td>(\d+)</td><td>(\d+)</td><td>(\d+)</td></tr>", page)
        sums = [sum(int(r[i]) for r in rows) for i in range(3)]
        claims = [c["verdict"] for c in result["claims"]]
        self.assertEqual(sums, [claims.count("met"), claims.count("not_met"), claims.count("not_evaluable")])
        self.assertNotIn("bundle_digest", page)

    def test_a_bool_in_any_count_is_not_a_count(self):
        def one(live, back, total):
            return {"coverage_report": {"requirements": [{"sources": [
                {"contemporaneous_count": live, "backfilled_count": back, "record_count": total}]}]}}
        self.assertTrue(terms.backfill_only(one(0, 1, 1)))
        for result in (one(False, 1, 1), one(0, True, 1), one(0, 1, True), one(False, False, False)):
            self.assertFalse(terms.backfill_only(result), result)

    def test_counts_are_whole_safe_numbers(self):
        def one(total):
            return {"coverage_report": {"requirements": [{"sources": [
                {"contemporaneous_count": 0, "backfilled_count": total, "record_count": total}]}]}}
        self.assertTrue(terms.backfill_only(one(2.0)))
        self.assertTrue(terms.backfill_only(one(2**53 - 1)))
        for total in (2.5, 2**53, -1, float("inf"), float("nan"), "2", None, 10**310, 1e300):
            self.assertFalse(terms.backfill_only(one(total)), total)
        for field in ("contemporaneous_count", "backfilled_count", "record_count"):
            source = {"contemporaneous_count": 0, "backfilled_count": 1, "record_count": 1, field: 10**310}
            self.assertFalse(terms.backfill_only({"coverage_report": {"requirements": [{"sources": [source]}]}}), field)

    def test_a_malformed_shape_is_not_backfill_only_and_never_raises(self):
        for document in (None, [], "x", {"coverage_report": []}, {"coverage_report": {"requirements": {"x": {}}}},
                         {"coverage_report": {"requirements": [{"sources": {"a": 1}}]}},
                         {"coverage_report": {"requirements": [{"sources": None}]}},
                         {"coverage_report": {"requirements": [{"sources": ["x"]}]}}):
            self.assertFalse(terms.backfill_only(document), document)

    @unittest.skipUnless(VIEWER_ROOT, "needs BACKFILL_VECTORS_VIEWER_ROOT (a capsule-viewer main checkout; skills.yml's "
                                      "terms-studio-v1 job sets it)")
    def test_the_copy_is_the_owners_current_file(self):
        owner = pathlib.Path(VIEWER_ROOT) / "vectors" / "backfill-only" / "cases.json"
        self.assertEqual(BACKFILL_VECTORS.read_bytes(), owner.read_bytes(),
                         "capsule-viewer's vectors changed: copy them and update vectors/skills/backfill-only/SOURCE")


if __name__ == "__main__":
    unittest.main()
