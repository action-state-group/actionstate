"""packs/inference-deals and its evaluator (evidencebook-skills#71).

Fixtures: vectors/skills/inference-deals/{payer,provider}.jsonl, the two
ledgers the Mesh plugin's own producer sealed for one scripted two-node run
(that directory's README). Each test hands the evaluator a node's records
as (book capsule id, payload) pairs, the shape compiler/evaluators/
inference_deals.py reads from a book; the book id here is the Mesh
capsule's own id. judge/tests/fresh_env_deals.sh runs the same records through a
real book, `report.sh --seal` and `report check`.
"""
import copy
import datetime
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(ROOT / "compiler" / "evaluators"))

import evidence_contract  # noqa: E402
import inference_deals as deals  # noqa: E402
import pack_compile  # noqa: E402
from test_compiled_bytes import compile_pack  # noqa: E402
import published_contracts  # noqa: E402
import packs  # noqa: E402

FIXTURES = ROOT / "vectors" / "skills" / "inference-deals"
SOURCE = ROOT / "packs" / "inference-deals" / "pack-source.yaml"
COMPILED = ROOT / "packs" / "inference-deals" / "compiled" / "compiled.json"
DATE = datetime.date(2026, 11, 1)  # the window ends 2026-11-02T00:00Z, after the fixtures' week
GENERATED_AT = "2026-11-01T23:59:59Z"

PAID, SERVED, MODEL = deals.PAID, deals.SERVED, deals.MODEL


def load(node):
    return [json.loads(line) for line in (FIXTURES / f"{node}.jsonl").read_text().splitlines()]


def records(capsules):
    return [(c["capsule_id"], c) for c in capsules]


def compiled():
    return json.loads(COMPILED.read_text())


def run(capsules, date=DATE, policy=None):
    return deals.build_result(records(capsules), compiled(), date, GENERATED_AT, policy)


def claims(doc):
    return {c["id"]: c for c in doc["claims"]}


def observation(capsule):
    return deals._attestation(capsule).get(deals.OBSERVATION)


def deal_records(capsules, exchange_id):
    return [c for c in capsules
            if (observation(c) or {}).get("exchange_id") == exchange_id
            or (deals._attestation(c).get(deals.EXCHANGE) or {}).get("serving_provenance", {})
            .get("exchange_id") == exchange_id]


class PackCompiles(unittest.TestCase):
    def test_validates_and_compiles_to_the_committed_file(self):
        source = pack_compile._strip_strings(__import__("yaml").safe_load(SOURCE.read_text()))
        self.assertEqual(pack_compile.validate_source(source), [])
        built, axes, prompt, presentation = compile_pack(source, "packs/inference-deals/compiled")
        self.assertEqual((axes, prompt, presentation), (None, None, None), "a deterministic pack has no judge files")
        self.assertNotIn("judge", built)
        self.assertEqual(json.dumps(built, indent=2) + "\n", COMPILED.read_text())
        self.assertEqual(sorted(p.name for p in COMPILED.parent.iterdir()), ["compiled.json"])

    def test_every_requirement_is_must_have_and_published(self):
        source = __import__("yaml").safe_load(SOURCE.read_text())
        contract = evidence_contract.from_pack(pack_compile._strip_strings(source))
        self.assertEqual([r["tier"] for r in contract["requirements"]], ["must_have"] * 3)
        self.assertTrue(all(r["backward_verdict"] == "DETERMINISTIC" for r in contract["requirements"]))
        published = json.loads((ROOT / "compiler" / "contracts" / "inference-deals" / "0.1.4.json").read_text())
        self.assertEqual(published, contract)
        # #798: every row may answer out_of_scope (the side of the deal the node was not on)
        self.assertTrue(all(r.get("out_of_scope_allowed") is True for r in contract["requirements"]))

    def test_packs_list_shows_it_on_card_settlement(self):
        entry = {p["name"]: p for p in packs.list_packs()}["inference-deals"]
        self.assertEqual(entry["card"], "settlement")
        self.assertEqual(entry["contract_ref"], "inference-deals@0.1.4")
        self.assertEqual(packs.require("inference-deals")[0], 0)

    def test_default_policy_is_the_nodes_service_history_policy(self):
        policy = compiled()["window"]["period_policy"]
        self.assertEqual(deals.policy_digest(policy),
                         "0d4b28af7ebfca01a49c1ad59e74b7d9bff0e6712dd3478b4ee35b8ff6af5150")


class DeterministicPackValidation(unittest.TestCase):
    def source(self):
        return pack_compile._strip_strings(__import__("yaml").safe_load(SOURCE.read_text()))

    def issues(self, source):
        return " | ".join(pack_compile.validate_source(source))

    def test_a_judge_is_refused(self):
        s = self.source()
        s["judge"] = {"model_id": "m"}
        self.assertIn("names an evaluator and no judge", self.issues(s))

    def test_a_judged_criterion_is_refused(self):
        s = self.source()
        s["checks"][0]["criteria"][2]["tier"] = "judged"
        self.assertIn("must be 'recomputed' in a deterministic pack", self.issues(s))

    def test_an_unknown_evaluator_is_refused(self):
        s = self.source()
        s["evaluator"] = "llm_judge"
        self.assertIn("evaluator must be one of", self.issues(s))

    def test_a_rolling_or_malformed_window_is_refused(self):
        for window, expected in (({"months": 12}, "exactly {months, period_policy}"),
                                 ({"months": 0, "period_policy": self.source()["window"]["period_policy"]},
                                  "positive integer"),
                                 ({"months": 12, "period_policy": {"length_s": 86400}}, "must have exactly")):
            s = self.source()
            s["window"] = window
            self.assertIn(expected, self.issues(s))

    def test_a_report_template_is_refused(self):
        s = self.source()
        s["report"] = {"template": "outcome-report/v1"}
        self.assertIn("no report template", self.issues(s))


class Window(unittest.TestCase):
    POLICY = {"epoch": "2026-01-05T00:00:00Z", "length_s": 604800, "min_length_s": 86400,
              "floor": 5, "suppression": "complementary"}

    def test_twelve_months_of_weeks_end_at_the_last_boundary(self):
        start, to, periods = deals.window_bounds(datetime.date(2026, 10, 29), 12, self.POLICY)
        self.assertEqual(to.isoformat(), "2026-10-26T00:00:00+00:00")  # Monday, the last closed week
        self.assertEqual(start.isoformat(), "2025-10-27T00:00:00+00:00")
        self.assertEqual(periods, 52)

    def test_the_window_moves_only_when_a_period_closes(self):
        bounds = {deals.window_bounds(datetime.date(2026, 10, d), 12, self.POLICY) for d in range(26, 32)}
        self.assertEqual(len(bounds), 1, "every day of one week gives the same window")
        self.assertNotEqual(deals.window_bounds(datetime.date(2026, 11, 1), 12, self.POLICY), bounds.pop())

    def test_a_record_in_the_open_period_is_not_read(self):
        with self.assertRaisesRegex(deals.DealsError, "no counted deal"):
            run(load("payer"), date=datetime.date(2026, 10, 31))

    def test_months_clamp_to_the_target_month(self):
        dt = datetime.datetime(2026, 3, 31, tzinfo=datetime.timezone.utc)
        self.assertEqual(deals._months_before(dt, 1).day, 28)

    def test_a_node_policy_replaces_the_default(self):
        daily = dict(self.POLICY, length_s=86400)
        doc, _ = run(load("payer"), policy=daily)
        self.assertEqual(doc["x-window"]["periods"], 365)
        self.assertEqual(doc["x-window"]["to"], "2026-11-02T00:00:00Z")
        self.assertNotEqual(doc["x-window"]["period_policy_digest"], deals.policy_digest(self.POLICY))


# What origin/main 48b37b92 committed as these goldens: a Result built from the 0.1.3 compiled pack
# keeps those bytes (#798, LegacyPack below).
LEGACY_GOLDEN_SHA256 = {
    "payer": "5219aa4405f1d11048cc54053842dcbb24f6fcebc42083f631e15b1f9df0d0b0",
    "provider": "17f3172203d0c1c4b663ed6c6b00a647221f0c26872c86b1a095905f722b9191",
}


class LegacyPack(unittest.TestCase):
    """A Result built from the 0.1.3 compiled pack is the one 0.1.3 always built: its out_of_scope
    rows stay NOT_APPLICABLE exclusions (result_v0.LEGACY_UNGRANTED_REFS)."""

    def test_the_0_1_3_compiled_pack_builds_its_old_bytes(self):
        legacy = dict(compiled(), contract_ref="inference-deals@0.1.3",
                      pack_source_digest=PackDigestCited.PINNED)
        for node, digest in LEGACY_GOLDEN_SHA256.items():
            with self.subTest(node=node):
                doc, _ = deals.build_result(records(load(node)), legacy, DATE, GENERATED_AT, None)
                body = (json.dumps(doc, indent=2) + "\n").encode()
                self.assertEqual(__import__("hashlib").sha256(body).hexdigest(), digest)


class OutOfScopeSide(unittest.TestCase):
    """#798: the side of a deal the node was not on is an out_of_scope claim, granted by the
    contract, citing the node's own records that show its role."""

    def test_each_out_of_scope_claim_cites_the_records_showing_the_role(self):
        for node, rows in (("payer", (SERVED, MODEL)), ("provider", (PAID,))):
            capsules = load(node)
            doc, _ = run(capsules)
            oos = [c for c in doc["claims"] if c["verdict"] == "out_of_scope"]
            with self.subTest(node=node):
                self.assertEqual({c["requirement_ref"] for c in oos}, set(rows))
                self.assertTrue(all(c["out_of_scope_allowed"] is True for c in doc["claims"]))
                by_id = {c["capsule_id"]: c for c in capsules}
                for c in oos:
                    cited = [by_id[e["digest"]] for e in c["evidence"]]
                    self.assertTrue(cited)
                    for record in cited:
                        obs = observation(record)
                        exch = deals._attestation(record).get(deals.EXCHANGE)
                        self.assertEqual(obs["observed_by"] if obs else deals.EXCHANGE_ROLES[exch["role"]], node)

    def test_a_pack_with_the_switch_off_is_refused_by_name(self):
        off = dict(compiled(), switches={"out_of_scope_verdict": False})
        with self.assertRaisesRegex(deals.DealsError, "out_of_scope_verdict true"):
            deals.build_result(records(load("payer")), off, DATE, GENERATED_AT, None)

    def test_out_of_scope_claims_are_never_met_nor_in_the_resolved_count(self):
        doc, _ = run(load("provider"))
        buckets = doc["aggregate"]["buckets"]
        self.assertFalse(set(buckets["out_of_scope"]) & set(buckets["met"]))
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)


class DatedContract(unittest.TestCase):
    """#799: a row the published contract dates is dated on every claim (applies_from) and later
    before its date (Result v0 section 4.3). No published inference-deals version is dated, so this
    test dates one row of 0.1.4 in a contracts folder of its own."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = pathlib.Path(tmp.name)
        contract = json.loads((ROOT / "compiler" / "contracts" / "inference-deals" / "0.1.4.json").read_text())
        for req in contract["requirements"]:
            if req["id"] == PAID:
                req["clause"] = {"instrument": "test", "article": "1", "effective_from": "2026-11-02"}
        (root / "inference-deals").mkdir()
        (root / "inference-deals" / "0.1.4.json").write_text(json.dumps(contract))
        patcher = mock.patch.object(published_contracts, "CONTRACTS_DIR", root)
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_the_dated_row_is_later_before_its_date_and_in_force_on_it(self):
        import jsonschema
        for generated_at, later in ((GENERATED_AT, True), ("2026-11-02T00:00:00Z", False)):
            doc, _ = deals.build_result(records(load("payer")), compiled(), DATE, generated_at, None)
            dated = [c for c in doc["claims"] if c["requirement_ref"] == PAID]
            self.assertTrue(dated)
            self.assertEqual({c.get("applies_from") for c in doc["claims"]},
                             {"2026-11-02", None})
            self.assertTrue(all(c["applies_from"] == "2026-11-02" for c in dated))
            in_buckets = {i for ids in doc["aggregate"]["buckets"].values() for i in ids}
            self.assertEqual({c["id"] for c in dated} & in_buckets, set() if later else {c["id"] for c in dated})
            coverage = doc["aggregate"]["coverage"]
            self.assertEqual(coverage.get("not_yet_in_force"), len(dated) if later else None)
            self.assertEqual(coverage["evaluated_population"], len(doc["claims"]) - (len(dated) if later else 0))
            jsonschema.validate(doc, json.loads((ROOT / "vectors" / "skills" / "evidence-result-v0.json").read_text()))


class Goldens(unittest.TestCase):
    """The committed Results: self-attested and not_evaluable from the two
    ledgers, and a countersigned vector from the provider's ledger plus the
    payer's terms legs its payee legs name (no Mesh node holds those in its book
    today; see the fixtures README)."""

    def check(self, capsules, golden):
        doc, _ = run(capsules)
        expected = json.loads((FIXTURES / golden).read_text())
        self.assertEqual(doc, expected, f"regenerate {golden} only for an intended change")
        return doc

    def test_payer(self):
        doc = self.check(load("payer"), "golden-payer.json")
        got = {cid: (c["verdict"], c["grade"]) for cid, c in claims(doc).items() if c["verdict"] != "out_of_scope"}
        self.assertEqual(got, {
            f"d1::{PAID}": ("met", "self-attested"),            # settled for the invoiced amounts
            f"d2::{PAID}": ("not_met", "self-attested"),        # the wallet paid less than one invoice
            f"d3::{PAID}": ("not_evaluable", "self-attested"),  # terms_only
            f"d4::{PAID}": ("not_evaluable", "self-attested"),  # outcome_not_reported
        })
        # #798: terms 2 and 3 did not arise (the node paid): their own bucket, never met nor excluded
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)
        self.assertEqual(sorted(doc["aggregate"]["buckets"]["out_of_scope"]),
                         sorted(f"d{i}::{row}" for i in range(1, 5) for row in (SERVED, MODEL)))

    def test_provider(self):
        doc = self.check(load("provider"), "golden-provider.json")
        self.assertEqual(claims(doc)[f"d1::{SERVED}"]["verdict"], "met")
        self.assertEqual(claims(doc)[f"d4::{SERVED}"]["verdict"], "not_evaluable")
        model = {cid: (c["verdict"], c["x-reading"], c.get("x-adjudication"))
                 for cid, c in claims(doc).items() if cid.endswith(MODEL)}
        self.assertEqual(model, {
            f"d1::{MODEL}": ("met", "adjudicated", "corroborated"),             # the referee corroborated it
            f"d2::{MODEL}": ("not_met", "adjudicated", "contradicted"),
            f"d3::{MODEL}": ("met", "provider_states", None),
            f"d4::{MODEL}": ("met", "provider_states", None),
        })
        self.assertEqual(doc["x-window"]["adjudicated_deals"], 2)
        self.assertEqual({c["verdict"] for cid, c in claims(doc).items() if cid.endswith(PAID)}, {"out_of_scope"},
                         "a provider deal's payer row did not arise")

    def test_provider_countersigned(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        held = [c for c in payer if c["capsule_id"] in named]
        self.assertEqual(len(held), 4, "the payer's terms legs of the two settled deals")
        doc = self.check(provider + held, "vector-provider-countersigned.json")
        grades = {cid: c["grade"] for cid, c in claims(doc).items() if cid.endswith(SERVED)}
        self.assertEqual(grades, {f"d1::{SERVED}": "countersigned", f"d2::{SERVED}": "countersigned",
                                  f"d3::{SERVED}": "self-attested", f"d4::{SERVED}": "self-attested"})

    def test_one_countersigned_payment_of_two_is_not_countersigned(self):
        payer, provider = load("payer"), load("provider")
        settled = [c for c in provider if "settlement" in c][:2]  # deal-settled's two payee legs
        held = [c for c in payer if c["capsule_id"] == settled[0]["settlement"]["terms_ref"]]
        doc, _ = run(provider + held)
        self.assertEqual(claims(doc)[f"d1::{SERVED}"]["grade"], "self-attested")

    def test_a_settlement_without_a_hash_is_not_countersigned(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        held = [c for c in payer if c["capsule_id"] in named]
        for c in deal_records(provider, "p-deal-settled"):
            if observation(c) and observation(c)["phase"] == "output_settlement_observed":
                observation(c)["payment_hash"] = None  # joined to its invoice by segment
        row = claims(run(provider + held)[0])[f"d1::{SERVED}"]
        self.assertEqual((row["verdict"], row["grade"]), ("met", "self-attested"))

    def test_a_repeated_settlement_of_one_payment_stays_countersigned(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        held = [c for c in payer if c["capsule_id"] in named]
        again = copy.deepcopy(next(c for c in deal_records(provider, "p-deal-settled")
                                   if observation(c) and observation(c)["phase"] == "output_settlement_observed"))
        again["capsule_id"] = "b" * 64
        row = claims(run(provider + held + [again])[0])[f"d1::{SERVED}"]
        self.assertEqual((row["verdict"], row["grade"]), ("met", "countersigned"))

    def test_an_own_leg_without_a_key_is_not_a_countersignature(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        held = [c for c in payer if c["capsule_id"] in named]
        keyless = [{k: v for k, v in c.items() if k != "key_id"} if "settlement" in c else c for c in provider]
        doc, _ = run(keyless + held)
        self.assertTrue(all(c["grade"] == "self-attested" for c in doc["claims"]))

    def test_a_leg_under_the_nodes_own_key_is_not_a_countersignature(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        own_key = next(c["key_id"] for c in provider if "key_id" in c)
        forged = [dict(c, key_id=own_key) for c in payer if c["capsule_id"] in named]
        doc, _ = run(provider + forged)
        self.assertTrue(all(c["grade"] == "self-attested" for c in doc["claims"]))

    def test_results_validate_against_evidence_result_v0(self):
        import jsonschema
        schema = json.loads((ROOT / "vectors" / "skills" / "evidence-result-v0.json").read_text())
        for node in ("payer", "provider"):
            jsonschema.validate(run(load(node))[0], schema)

    def test_the_same_records_give_the_same_bytes(self):
        a, _ = run(load("provider"))
        b, _ = run(list(reversed(load("provider"))))
        self.assertEqual(json.dumps(a, sort_keys=True), json.dumps(b, sort_keys=True))


class SubjectBundles(unittest.TestCase):
    """capsule-viewer#353: with report.sh's receipts list, each deal's claims
    name that deal's receipt as `subject_bundle` (agent-action-capsule
    Evidence Result section 4.5), computed before the Result is sealed."""

    VECTORS = FIXTURES / "aac-subject-bundle-vectors.json"

    @staticmethod
    def exchange_ids(capsules):
        """{exchange_id: the payer's own exchange record's capsule id}"""
        out = {}
        for c in capsules:
            member = deals._attestation(c).get(deals.EXCHANGE)
            if member:
                out[member["serving_provenance"]["exchange_id"]] = c["capsule_id"]
        return out

    @staticmethod
    def receipt(seed):
        return {"bundle_kind": "evidence-bundle/v2", "bundle_version": "2", "root": seed, "records": []}

    def run_with(self, entries):
        payer = load("payer")
        receipts = deals.receipt_digests(entries)
        return deals.build_result(records(payer), compiled(), DATE, GENERATED_AT, None, receipts=receipts)[0]

    def test_the_bundle_digest_is_agent_action_capsules(self):
        # agent-action-capsule vectors/evidence-result/binding/subject-bundle.json at 4ed9a4c6, copied unchanged.
        vectors = json.loads(self.VECTORS.read_text())
        checked = 0
        for case in vectors["cases"]:
            if case.get("bundle_text") and "bundle_digest" in case:
                self.assertEqual(deals.bundle_digest(json.loads(case["bundle_text"])), case["bundle_digest"],
                                 case["name"])
                checked += 1
        self.assertGreaterEqual(checked, 7)

    def test_the_bundle_digest_matches_aacs_own_function(self):
        """A kept copy (the evaluator imports no AAC library), so it is compared with the one it copies."""
        aac = pathlib.Path(os.environ.get("AAC_CHECKOUT", pathlib.Path.home() / "Github" / "agent-action-capsule"))
        if not (aac / "python" / "agent_action_capsule" / "bundle.py").exists():
            self.skipTest("no agent-action-capsule checkout (set AAC_CHECKOUT)")
        sys.path.insert(0, str(aac / "python"))
        self.addCleanup(sys.path.remove, str(aac / "python"))
        from agent_action_capsule import bundle  # noqa: E402
        cases = [json.loads(c["bundle_text"]) for c in json.loads(self.VECTORS.read_text())["cases"]
                 if c.get("bundle_text") and "bundle_digest" in c]
        cases += [self.receipt("settled"), self.receipt("caf\u00e9 \U0001f4a1")]
        for case in cases:
            self.assertEqual(deals.bundle_digest(case), bundle.bundle_digest(case))

    def test_each_deal_names_its_own_receipt_and_no_other_claim_carries_one(self):
        ids = self.exchange_ids(load("payer"))
        settled, short = self.receipt("settled"), self.receipt("short")
        doc = self.run_with([
            {"exchange_capsule_id": ids["deal-settled"], "receipt": json.dumps(settled)},
            {"exchange_capsule_id": ids["deal-short"], "receipt": json.dumps(short)},
            {"exchange_capsule_id": ids["deal-terms"], "held": True},
        ])
        named = {cid: c["subject_bundle"] for cid, c in claims(doc).items() if "subject_bundle" in c}
        # every claim of the deal, its out_of_scope ones too (#798), carries the deal's bundle
        self.assertEqual(named, {
            f"{d}::{row}": {"digest_alg": "SHA-256", "digest": deals.bundle_digest(receipt)}
            for d, receipt in (("d1", settled), ("d2", short)) for row in (PAID, SERVED, MODEL)})

    def test_the_digest_is_of_the_receipt_the_list_gives_for_the_exchange(self):
        # The list is the node's own answer per exchange record; the evaluator
        # names exactly that bundle, so the page catches a builder that files
        # it under another deal. A wrong list is not caught here (the bundle
        # carries no exchange id to check it against).
        ids = self.exchange_ids(load("payer"))
        settled, short = self.receipt("settled"), self.receipt("short")
        doc = self.run_with([{"exchange_capsule_id": ids["deal-settled"], "receipt": json.dumps(short)}])
        digest = claims(doc)[f"d1::{PAID}"]["subject_bundle"]["digest"]
        self.assertEqual(digest, deals.bundle_digest(short))
        self.assertNotEqual(digest, deals.bundle_digest(settled))

    def test_it_keys_on_the_mesh_capsules_own_id_not_the_book_records(self):
        payer = load("payer")
        ids = self.exchange_ids(payer)
        booked = [("book-" + c["capsule_id"], c) for c in payer]
        receipts = deals.receipt_digests(
            [{"exchange_capsule_id": ids["deal-settled"], "receipt": json.dumps(self.receipt("s"))}])
        doc = deals.build_result(booked, compiled(), DATE, GENERATED_AT, None, receipts=receipts)[0]
        self.assertIn("subject_bundle", claims(doc)[f"d1::{PAID}"])

    def test_a_deal_whose_exchange_records_have_different_receipts_is_refused(self):
        payer = load("payer")
        settled = next(c for c in payer if (deals._attestation(c).get(deals.EXCHANGE) or {})
                       .get("serving_provenance", {}).get("exchange_id") == "deal-settled")
        twin = copy.deepcopy(settled)
        twin["capsule_id"] = "ee" * 32
        receipts = deals.receipt_digests([
            {"exchange_capsule_id": settled["capsule_id"], "receipt": json.dumps(self.receipt("a"))},
            {"exchange_capsule_id": twin["capsule_id"], "receipt": json.dumps(self.receipt("b"))}])
        with self.assertRaisesRegex(deals.DealsError, "exchange records have different receipts"):
            deals.build_result(records(payer + [twin]), compiled(), DATE, GENERATED_AT, None, receipts=receipts)

    def test_whitespace_key_order_and_countersignatures_do_not_change_it(self):
        bundle = self.receipt("settled")
        respaced = json.dumps(dict(reversed(list(bundle.items()))), indent=3)
        signed = dict(bundle, countersignatures=[{"kid": "k"}])
        digests = {deals.bundle_digest(json.loads(t)) for t in (json.dumps(bundle), respaced, json.dumps(signed))}
        self.assertEqual(len(digests), 1)

    def test_no_deal_and_refused_entries_name_no_bundle(self):
        entries = [{"exchange_capsule_id": "aa" * 32, "no_deal": True, "reason": "served"},
                   {"exchange_capsule_id": "bb" * 32, "refused": "padding"}]
        self.assertEqual(deals.receipt_digests(entries), {})
        for extra in ({"held": True}, {"no_deal": True}):
            with self.assertRaisesRegex(deals.DealsError, "is both"):
                deals.receipt_digests([{"exchange_capsule_id": "cc" * 32, "refused": "x", **extra}])
        with self.assertRaisesRegex(deals.DealsError, "also carries a receipt"):
            deals.receipt_digests([{"exchange_capsule_id": "cc" * 32, "no_deal": True, "receipt": "{}"}])
        for bad in ({"no_deal": True, "reason": "other"}, {"held": True, "reason": "served"}):
            with self.assertRaises(deals.DealsError):
                deals.receipt_digests([{"exchange_capsule_id": "dd" * 32, **bad}])

    def test_without_receipts_the_result_is_unchanged(self):
        self.assertEqual(self.run_with([]), run(load("payer"))[0])

    def test_the_result_with_subject_bundles_validates(self):
        import jsonschema
        schema = json.loads((ROOT / "vectors" / "skills" / "evidence-result-v0.json").read_text())
        ids = self.exchange_ids(load("payer"))
        jsonschema.validate(self.run_with(
            [{"exchange_capsule_id": ids["deal-settled"], "receipt": json.dumps(self.receipt("s"))}]), schema)

    def test_the_same_entry_twice_is_not_a_conflict(self):
        xid = self.exchange_ids(load("payer"))["deal-settled"]
        entry = {"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("a"))}
        self.assertEqual(deals.receipt_digests([entry, dict(entry)]), deals.receipt_digests([entry]))
        held = {"exchange_capsule_id": xid, "held": True}
        self.assertEqual(deals.receipt_digests([held, dict(held)]), {})
        closed = {"exchange_capsule_id": xid, "not_closed": True}
        self.assertEqual(deals.receipt_digests([closed, dict(closed)]), {})

    def test_a_not_closed_entry_is_a_state_with_no_receipt(self):
        # evidencebook#2440: the node emits `not_closed` for a deal with no
        # receipt yet; report.sh must not refuse a complete file that has one.
        ids = self.exchange_ids(load("payer"))
        entries = [{"exchange_capsule_id": ids["deal-settled"], "not_closed": True}]
        self.assertEqual(deals.receipt_digests(entries), {})
        self.assertNotIn("subject_bundle", claims(self.run_with(entries))[f"d1::{PAID}"])

    def test_an_unreadable_or_conflicting_receipts_list_is_refused(self):
        xid = self.exchange_ids(load("payer"))["deal-settled"]
        for entries in ("not a list",
                        [{"receipt": "{}"}],
                        [{"exchange_capsule_id": xid, "receipt": "not json"}],
                        [{"exchange_capsule_id": xid, "receipt": "[1]"}],
                        [{"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("a"))},
                         {"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("b"))}],
                        [{"exchange_capsule_id": xid, "held": True, "receipt": json.dumps(self.receipt("a"))}],
                        [{"exchange_capsule_id": xid, "not_closed": True, "receipt": json.dumps(self.receipt("a"))}],
                        [{"exchange_capsule_id": xid, "held": True, "not_closed": True}],
                        [{"exchange_capsule_id": xid, "held": True},
                         {"exchange_capsule_id": xid, "not_closed": True}],
                        [{"exchange_capsule_id": xid, "not_closed": True},
                         {"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("a"))}],
                        [{"exchange_capsule_id": xid, "held": True},
                         {"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("a"))}],
                        [{"exchange_capsule_id": xid, "receipt": json.dumps(self.receipt("a"))},
                         {"exchange_capsule_id": xid, "held": True}]):
            with self.assertRaises(deals.DealsError, msg=repr(entries)[:60]):
                deals.receipt_digests(entries)


class Negatives(unittest.TestCase):
    """Issue #71 acceptance 3: each of these must fail."""

    def test_a_free_exchange_is_never_judged(self):
        payer = load("payer")
        free = deal_records(payer, "free")
        self.assertEqual(len(free), 1, "the fixture's free exchange: one exchange record, no observation")
        doc, _ = run(payer)
        cited = {e["digest"] for c in doc["claims"] for e in c["evidence"]}
        self.assertNotIn(free[0]["capsule_id"], cited)
        self.assertEqual(doc["x-window"]["deals_counted"], 4)

    def test_a_shop_preauth_deal_is_not_counted(self):
        payer = load("payer")
        for target in deal_records(payer, "deal-short")[:2]:  # on one record or on several that agree
            target["counterparty_class"] = "shop_preauth"
        doc, _ = run(payer)
        self.assertEqual(doc["x-window"]["not_counted_shop_preauth"], 1)
        self.assertEqual(doc["x-window"]["deals_counted"], 3)
        self.assertNotIn("not_met", {c["verdict"] for c in doc["claims"]}, "the short deal is gone")

    def test_counterparty_classes_that_disagree_read_as_lacking_and_conflicting(self):
        payer = load("payer")
        first, second = deal_records(payer, "deal-short")[:2]
        first["counterparty_class"], second["counterparty_class"] = "shop_preauth", "person_agent"
        doc, _ = run(payer)
        self.assertEqual(doc["x-window"]["not_counted_shop_preauth"], 0)
        self.assertEqual((doc["x-window"]["class_missing"], doc["x-window"]["class_conflicting"]), (4, 1))

    def test_unreported_and_unseen_settlements_are_never_not_met(self):
        payer = load("payer")
        unreported = deal_records(payer, "deal-unreported")
        accounted = next(c for c in deal_records(payer, "deal-settled")
                         if observation(c) and observation(c)["phase"] == "final_accounted")
        unseen = copy.deepcopy(accounted)
        observation(unseen)["exchange_id"] = "deal-unreported"
        unseen["capsule_id"] = "f" * 64
        doc, summary = run(payer + [unseen])
        states = {c["x-state"]: c["verdict"] for c in doc["claims"] if c["verdict"] != "out_of_scope"}
        self.assertEqual(states["no_settlement_seen"], "not_evaluable")
        suff = {c["x-state"]: c["sufficiency"] for c in doc["claims"] if c["verdict"] == "not_evaluable"}
        self.assertEqual(suff["no_settlement_seen"], "INSUFFICIENT")  # the invoice was found
        doc, _ = run(payer)
        states = {c["x-state"]: c["verdict"] for c in doc["claims"] if c["verdict"] != "out_of_scope"}
        self.assertEqual(states["outcome_not_reported"], "not_evaluable")
        self.assertEqual(states["terms_only"], "not_evaluable")
        suff = {c["x-state"]: c["sufficiency"] for c in doc["claims"] if c["verdict"] == "not_evaluable"}
        self.assertEqual(suff["outcome_not_reported"], "INSUFFICIENT")  # the invoice was found
        self.assertEqual(suff["terms_only"], "GAP")  # no invoice and no settlement of any kind
        self.assertTrue(unreported)

    def test_terms_only_with_an_unmatched_settlement_is_insufficient_not_a_gap(self):
        payer = load("payer")
        settlement = copy.deepcopy(next(c for c in deal_records(payer, "deal-settled")
                                        if (observation(c) or {}).get("phase") == "input_settlement_observed"))
        settlement["capsule_id"] = "e" * 64
        observation(settlement)["exchange_id"] = "deal-terms"
        doc, _ = run(deal_records(payer, "deal-terms") + [settlement])
        rows = [c for c in doc["claims"] if c.get("x-state") == "terms_only"]
        self.assertTrue(rows)
        self.assertEqual({c["sufficiency"] for c in rows}, {"INSUFFICIENT"})  # a settlement was found, no invoice

    def test_a_provider_deal_without_its_served_record_states_terms_2_and_3_apart(self):
        provider = load("provider")

        def without_served(exchange_id):
            book = [c for c in deal_records(provider, exchange_id)
                    if (deals._attestation(c).get(deals.EXCHANGE) or {}).get("role") != "served"]
            doc, _ = run(book)
            return {cid.split("::", 1)[1]: (c["verdict"], c["sufficiency"]) for cid, c in claims(doc).items()
                    if c.get("x-state") == "no_served_record"}
        # payment records were found: term 2 is undecided; term 3 needs the served record, none found
        self.assertEqual(without_served("p-deal-settled"),
                         {SERVED: ("not_evaluable", "INSUFFICIENT"), MODEL: ("not_evaluable", "GAP")})
        # nothing of the payment found either: both are GAP
        self.assertEqual(without_served("p-deal-terms"),
                         {SERVED: ("not_evaluable", "GAP"), MODEL: ("not_evaluable", "GAP")})

    def test_the_peer_book_is_not_available_never_a_row(self):
        doc, _ = run(load("provider"))
        self.assertEqual(doc["x-window"]["peer_book"], "not_available")
        self.assertEqual({c["requirement_ref"] for c in doc["claims"] if c["verdict"] != "out_of_scope"},
                         {SERVED, MODEL})

    def test_an_unmatched_settlement_is_counted_not_graded(self):
        payer = load("payer")
        settlement = next(c for c in deal_records(payer, "deal-settled")
                          if observation(c) and observation(c)["phase"] == "output_settlement_observed")
        stray = copy.deepcopy(settlement)
        observation(stray)["payment_hash"] = "00" * 32
        stray["capsule_id"] = "e" * 64
        doc, _ = run(payer + [stray])
        self.assertEqual(doc["x-window"]["unmatched_settlements"], 1)
        self.assertEqual(claims(doc)[f"d1::{PAID}"]["verdict"], "met", "the stray settlement grades nothing")
        cited = {e["digest"] for e in claims(doc)[f"d1::{PAID}"]["evidence"]}
        self.assertIn(stray["capsule_id"], cited)

    def test_a_missing_amount_is_never_met(self):
        payer = load("payer")
        for c in deal_records(payer, "deal-settled"):
            if observation(c) and observation(c)["phase"] == "output_settlement_observed":
                del observation(c)["amount_msat"]
        row = claims(run(payer)[0])[f"d1::{PAID}"]
        self.assertEqual((row["verdict"], row["x-state"]), ("not_evaluable", "amount_missing"))
        self.assertEqual(row["sufficiency"], "INSUFFICIENT")  # the invoice and its settlement were found

    def test_served_records_that_disagree_decide_nothing(self):
        provider = load("provider")
        served = next(c for c in deal_records(provider, "p-deal-terms") if deals._attestation(c).get(deals.EXCHANGE))
        other = copy.deepcopy(served)
        other["capsule_id"] = "d" * 64
        deals._attestation(other)["invocation"]["resolved_model_id"] = "another-model"
        for book in (provider + [other], [other] + provider):  # either order
            row = claims(run(book)[0])[f"d3::{MODEL}"]
            self.assertEqual((row["verdict"], row["sufficiency"]), ("not_evaluable", "INSUFFICIENT"))

    def test_a_contradiction_naming_the_other_half_is_corroborated_for_this_node(self):
        provider = load("provider")
        adj = next(c for c in provider if "adjudication_received" in deals._attestation(c)
                   and deals._attestation(c)["adjudication_received"]["verdict"].startswith("contradicted:"))
        block = deals._attestation(adj)["adjudication_received"]
        block["verdict"] = "contradicted:" + block["half_node_ids"][1]  # the twin, not this node
        row = claims(run(provider)[0])[f"d2::{MODEL}"]
        self.assertEqual((row["verdict"], row["x-adjudication"]), ("met", "corroborated"))
        block["verdict"] = "contradicted:" + "7e" * 32  # a node outside the two halves
        row = claims(run(provider)[0])[f"d2::{MODEL}"]
        self.assertEqual((row["verdict"], row["x-adjudication"]), ("not_evaluable", "no_ruling"))
        self.assertEqual(row["sufficiency"], "INSUFFICIENT")  # the ruling was found and decides nothing about this node

    def test_a_verdict_without_exactly_two_halves_decides_nothing(self):
        provider = load("provider")
        adj = next(c for c in provider if "adjudication_received" in deals._attestation(c)
                   and deals._attestation(c)["adjudication_received"]["verdict"] == "corroborated")
        block = deals._attestation(adj)["adjudication_received"]
        for halves in (block["half_node_ids"][:1], block["half_node_ids"] + ["7e" * 32]):
            block["half_node_ids"] = halves
            row = claims(run(provider)[0])[f"d1::{MODEL}"]
            self.assertEqual((row["verdict"], row["x-adjudication"]), ("not_evaluable", "no_ruling"))

    def test_adjudications_that_disagree_decide_nothing(self):
        provider = load("provider")
        adj = next(c for c in provider if "adjudication_received" in deals._attestation(c))
        other = copy.deepcopy(adj)
        other["capsule_id"] = "c" * 64
        deals._attestation(other)["adjudication_received"]["verdict"] = "inconclusive"
        row = claims(run(provider + [other])[0])[f"d1::{MODEL}"]
        self.assertEqual((row["verdict"], row["x-adjudication"]), ("not_evaluable", "conflicting"))

    def test_a_provider_record_is_never_counted_in_the_payer_row(self):
        payer, provider = load("payer"), load("provider")
        mixed = copy.deepcopy(next(c for c in provider if (observation(c) or {}).get("phase") == "delivered"))
        observation(mixed)["exchange_id"] = "deal-settled"
        doc, _ = run(payer + [mixed])
        # One node is never both sides of one exchange: the deal's records
        # conflict, so no row is graded from them, the payer row least of all.
        rows = [c for cid, c in claims(doc).items() if cid.startswith("d1::")]
        self.assertEqual({(c["verdict"], c["x-state"]) for c in rows}, {("not_evaluable", "conflicting_roles")})
        self.assertEqual({c["sufficiency"] for c in rows}, {"INSUFFICIENT"})  # records found, they contradict

    def test_an_exchange_record_on_the_other_side_is_a_conflict(self):
        payer, provider = load("payer"), load("provider")
        served = copy.deepcopy(next(c for c in provider if (deals._attestation(c).get(deals.EXCHANGE) or {})
                                    .get("serving_provenance", {}).get("exchange_id") == "p-deal-settled"))
        deals._attestation(served)[deals.EXCHANGE]["serving_provenance"]["exchange_id"] = "deal-settled"
        rows = [c for cid, c in claims(run(payer + [served])[0]).items() if cid.startswith("d1::")]
        self.assertEqual({(c["verdict"], c["x-state"]) for c in rows}, {("not_evaluable", "conflicting_roles")})

    def test_a_payer_record_is_never_counted_in_the_provider_rows(self):
        payer, provider = load("payer"), load("provider")
        mixed = copy.deepcopy(next(c for c in payer if (observation(c) or {}).get("phase") == "final_accounted"))
        observation(mixed)["exchange_id"] = "p-deal-settled"
        doc, _ = run(provider + [mixed])
        rows = [c for cid, c in claims(doc).items() if cid.startswith("d1::")]
        self.assertEqual({(c["verdict"], c["x-state"]) for c in rows}, {("not_evaluable", "conflicting_roles")})

    def test_no_claim_carries_an_amount_a_node_id_or_a_payment_hash(self):
        for node in ("payer", "provider"):
            capsules = load(node)
            doc, _ = run(capsules)
            text = json.dumps({k: v for k, v in doc.items()})
            forbidden = set()
            for c in capsules:
                o = observation(c) or {}
                forbidden |= {o.get("payment_hash"), o.get("exchange_id")}
                prov = (deals._attestation(c).get(deals.EXCHANGE) or {}).get("serving_provenance") or {}
                forbidden |= {prov.get("served_by_node_id"), prov.get("requesting_party"), prov.get("exchange_id")}
                if "settlement" in c:
                    forbidden.add((c["settlement"].get("payment_ref") or {}).get("value"))
            # Ids and hashes only: a short placeholder such as "unknown" is no identifier.
            for value in sorted(v for v in forbidden if v and len(v) >= 12):
                self.assertNotIn(value, text, f"{node}: the Result carries {value!r}")
            self.assertNotRegex(text, r"amount|msat|payment_hash|peer_id|node_id")


class PackDigestCited(unittest.TestCase):
    """capsules-plugin#271: a deal whose records cite another inference-deals
    digest than the pack this evaluator runs is not judged, and the sealed
    Result says why."""

    def cite(self, capsules, digest):
        for c in capsules:
            m = deals._attestation(c).get(deals.EXCHANGE)
            if m is not None:
                m[deals.PACK_DIGEST_MEMBER] = digest

    PINNED = "f110746cc5be8c28509c3a6659e5876ce66be58b19bc457d7354f77261c0d958"  # the 0.1.3 pack
    PACK = "678aac6674049c5ad06a4fafb0c244068d6fbf0c4f30e40f2945da4d17e214d7"  # the 0.1.4 pack

    def test_the_packs_digest_and_the_one_the_plugin_pins(self):
        # Mesh-LLM/capsules-plugin crates/evidence-plugin/src/agreement.rs INFERENCE_DEALS_DIGEST
        # pins the 0.1.3 pack. 0.1.4 (#798) changes no row's meaning, only grants out_of_scope, so
        # this pack accepts exactly that one earlier digest; a later recompile does not inherit it.
        self.assertEqual(compiled()["pack_source_digest"], self.PACK)
        self.assertEqual(deals.ACCEPTED_EARLIER_DIGESTS, {self.PACK: frozenset({self.PINNED})})

    def test_records_citing_the_plugins_pin_are_judged_as_before(self):
        provider = load("provider")
        before, _ = run(provider)
        self.cite(provider, self.PINNED)
        after, _ = run(provider)
        self.assertEqual(after["claims"], before["claims"])
        self.assertNotIn("digest_mismatch_deals", after["x-window"])

    def test_a_later_pack_refuses_the_old_pin_and_still_refuses_an_unknown_one(self):
        for later in ("2" * 64, self.PINNED):
            provider = load("provider")
            self.cite(provider, self.PINNED if later != self.PINNED else self.PACK)
            changed = dict(compiled(), pack_source_digest=later)
            doc, _ = deals.build_result(records(provider), changed, DATE, GENERATED_AT, None)
            with self.subTest(pack=later):
                self.assertEqual(doc["x-window"]["digest_mismatch_deals"], doc["x-window"]["deals_counted"])

    def test_records_citing_the_packs_own_digest_are_judged_as_before(self):
        provider = load("provider")
        before, _ = run(provider)
        self.cite(provider, compiled()["pack_source_digest"])
        after, _ = run(provider)
        self.assertEqual([c["verdict"] for c in after["claims"]], [c["verdict"] for c in before["claims"]])
        self.assertNotIn("digest_mismatch_deals", after["x-window"])

    def test_records_citing_none_are_judged_as_before(self):
        doc, _ = run(load("provider"))
        self.assertNotIn("digest_mismatch_deals", doc["x-window"])
        self.assertNotIn(deals.MISMATCH, {c.get("x-reason") for c in doc["claims"]})

    def test_a_mismatched_digest_is_not_judged_and_carries_the_reason(self):
        provider = load("provider")
        self.cite(provider, "0" * 64)
        doc, summary = run(provider)
        rows = doc["claims"]
        self.assertTrue(rows)
        for row in rows:
            self.assertEqual((row["verdict"], row["x-reason"]), ("not_evaluable", deals.MISMATCH))
            self.assertEqual(row["x-cited-inference-deals-digests"], ["0" * 64])
            self.assertEqual(row["x-pack-digest"], compiled()["pack_source_digest"])
            self.assertEqual(row["sufficiency"], "INSUFFICIENT")  # records found, judged under another pack
        self.assertEqual(doc["x-window"]["digest_mismatch_deals"], doc["x-window"]["deals_counted"])
        self.assertEqual(summary["states"], {deals.MISMATCH: doc["x-window"]["deals_counted"]})

    def test_one_mismatching_record_is_enough(self):
        provider = load("provider")
        self.cite(provider, compiled()["pack_source_digest"])
        one = next(c for c in provider if deals._attestation(c).get(deals.EXCHANGE) is not None)
        deals._attestation(one)[deals.EXCHANGE][deals.PACK_DIGEST_MEMBER] = "1" * 64
        doc, _ = run(provider)
        self.assertEqual(doc["x-window"]["digest_mismatch_deals"], 1)


def deal_capsule_ids(capsules, exchange_id, kind=None):
    """Book ids of a deal's records; kind "obs" or "exch" narrows them."""
    ids = []
    for c in deal_records(capsules, exchange_id):
        is_obs = observation(c) is not None
        if kind is None or (kind == "obs") == is_obs:
            ids.append(c["capsule_id"])
    return ids


class SignaturesVerifiedPerDeal(unittest.TestCase):
    """evidencebook-skills#187: a capsule that does not verify makes its deal
    evidence unavailable for that deal alone, and the run still gives a Result."""

    def test_no_unverified_capsule_changes_nothing(self):
        provider = load("provider")
        plain, _ = run(provider)
        same, _ = deals.build_result(records(provider), compiled(), DATE, GENERATED_AT, None, {})
        self.assertEqual(json.dumps(plain, sort_keys=True), json.dumps(same, sort_keys=True))
        for key in ("unverified_capsules", "signature_unverified_deals", "signer_untrusted_deals"):
            self.assertNotIn(key, plain["x-window"])

    def judged(self, unverified, capsules=None):
        capsules = capsules or load("provider")
        return deals.build_result(records(capsules), compiled(), DATE, GENERATED_AT, None, unverified)

    def test_a_book_with_no_trusted_signer_reports_no_deal_and_says_why(self):
        provider = load("provider")
        everything = {cid: deals.UNTRUSTED for cid, _ in records(provider)}
        with self.assertRaises(deals.DealsError) as ctx:
            self.judged(everything, provider)
        self.assertIn("did not verify under the trusted keys", str(ctx.exception))
        self.assertIn("does not mean the node made no deals", str(ctx.exception))

    def test_a_tampered_observation_makes_only_its_deal_unavailable(self):
        provider = load("provider")
        victim = deal_capsule_ids(provider, "p-deal-settled", "obs")[0]
        before, _ = run(provider)
        doc, summary = self.judged({victim: deals.UNVERIFIED})
        self.assertEqual(doc["x-window"]["signature_unverified_deals"], 1)
        self.assertEqual(doc["x-window"]["unverified_capsules"], 1)
        self.assertEqual(summary["states"][deals.UNVERIFIED], 1)
        bad = [c for c in doc["claims"] if c.get("reason") == deals.UNVERIFIED]
        self.assertEqual({c["verdict"] for c in bad}, {"not_evaluable"})
        self.assertEqual({tuple(c["x-unverified-capsules"]) for c in bad}, {(victim,)})
        # every other deal is judged exactly as before
        bad_deals = {c["id"].split("::")[0] for c in bad}
        self.assertEqual(len(bad_deals), 1)
        other = [(c["id"], c["verdict"]) for c in doc["claims"] if c["id"].split("::")[0] not in bad_deals]
        expected = [(c["id"], c["verdict"]) for c in before["claims"] if c["id"].split("::")[0] not in bad_deals]
        self.assertEqual(other, expected)
        self.assertTrue(other)

    def test_an_untrusted_signer_is_unavailable_and_not_called_tampered(self):
        provider = load("provider")
        victim = deal_capsule_ids(provider, "p-deal-short", "obs")[0]
        doc, summary = self.judged({victim: deals.UNTRUSTED})
        reasons = {c.get("reason") for c in doc["claims"]}
        self.assertIn(deals.UNTRUSTED, reasons)
        self.assertNotIn(deals.UNVERIFIED, reasons)
        self.assertEqual(doc["x-window"]["signer_untrusted_deals"], 1)
        self.assertNotIn("signature_unverified_deals", doc["x-window"])
        self.assertEqual(summary["states"][deals.UNTRUSTED], 1)

    def test_a_mixed_run_counts_each_kind_and_a_deal_with_both_reads_tampered(self):
        provider = load("provider")
        a = deal_capsule_ids(provider, "p-deal-settled", "obs")[0]
        b = deal_capsule_ids(provider, "p-deal-settled", "exch")[0]
        c = deal_capsule_ids(provider, "p-deal-short", "obs")[0]
        doc, summary = self.judged({a: deals.UNTRUSTED, b: deals.UNVERIFIED, c: deals.UNTRUSTED})
        self.assertEqual(doc["x-window"]["signature_unverified_deals"], 1)  # settled: tampered wins
        self.assertEqual(doc["x-window"]["signer_untrusted_deals"], 1)      # short
        self.assertEqual(doc["x-window"]["unverified_capsules"], 3)
        self.assertEqual(summary["states"][deals.UNVERIFIED], 1)
        self.assertEqual(summary["states"][deals.UNTRUSTED], 1)
        self.assertGreater(sum(summary["states"].values()), 2, "the other deals are still judged")

    def test_unverified_wins_over_a_digest_mismatch(self):
        provider = load("provider")
        for cap in provider:
            m = deals._attestation(cap).get(deals.EXCHANGE)
            if m is not None:
                m[deals.PACK_DIGEST_MEMBER] = "0" * 64
        victim = deal_capsule_ids(provider, "p-deal-settled", "obs")[0]
        doc, _ = self.judged({victim: deals.UNVERIFIED}, provider)
        settled = {c.get("reason") for c in doc["claims"] if c.get("reason") == deals.UNVERIFIED}
        self.assertEqual(settled, {deals.UNVERIFIED})
        self.assertEqual(doc["x-window"]["digest_mismatch_deals"] + 1, doc["x-window"]["deals_counted"])

    def test_a_tampered_payer_record_makes_a_payer_deal_unavailable(self):
        payer = load("payer")
        victim = deal_capsule_ids(payer, "deal-settled", "obs")[0]
        before, _ = run(payer)
        doc, _ = self.judged({victim: deals.UNVERIFIED}, payer)
        paid = [c for c in doc["claims"] if c["id"].endswith("paid_as_agreed")
                and c.get("reason") == deals.UNVERIFIED]
        self.assertEqual(len(paid), 1)
        self.assertEqual(paid[0]["verdict"], "not_evaluable")
        bad_deal = paid[0]["id"].split("::")[0]
        self.assertEqual([(c["id"], c["verdict"]) for c in doc["claims"] if not c["id"].startswith(bad_deal)],
                         [(c["id"], c["verdict"]) for c in before["claims"] if not c["id"].startswith(bad_deal)])

    def test_a_tampered_record_never_moves_a_verified_deals_window_or_creates_a_deal(self):
        provider = load("provider")
        before, _ = run(provider)
        ids = deal_capsule_ids(provider, "p-deal-settled", "obs")
        by_id = {c["capsule_id"]: c for c in provider}
        unverified = {}
        # a backdated record, a future one and one with no readable time, all unverified
        by_id[ids[0]]["timestamp"] = "2001-01-01T00:00:00Z"
        by_id[ids[1]]["timestamp"] = "2999-01-01T00:00:00Z"
        by_id[ids[2]].pop("timestamp")
        unverified.update({i: deals.UNVERIFIED for i in ids[:3]})
        # a new exchange id named only by an unverified record: no phantom deal
        phantom = copy.deepcopy(by_id[ids[3]])
        phantom["capsule_id"] = "phantom"
        observation(phantom)["exchange_id"] = "p-deal-phantom"
        provider.append(phantom)
        unverified["phantom"] = deals.UNVERIFIED
        doc, _ = self.judged(unverified, provider)
        self.assertEqual(doc["x-window"]["deals_counted"], before["x-window"]["deals_counted"])
        self.assertEqual(doc["x-window"]["unverified_capsules"], 3)  # the future-dated one is not read
        self.assertEqual(doc["x-window"]["signature_unverified_deals"], 1)

    def test_an_unverified_record_dated_after_the_window_decides_nothing(self):
        provider = load("provider")
        plain, _ = run(provider)
        late = copy.deepcopy(next(c for c in provider if observation(c)
                                  and observation(c).get("exchange_id") == "p-deal-settled"))
        late["capsule_id"], late["timestamp"] = "late", "2999-01-01T00:00:00Z"
        provider.append(late)
        doc, _ = self.judged({"late": deals.UNTRUSTED}, provider)
        self.assertEqual(doc, plain)

    def test_a_malformed_unverified_record_never_stops_the_run(self):
        provider = load("provider")
        provider.append({"capsule_id": "junk1", "model_attestation": [1, 2]})
        provider.append({"capsule_id": "junk2", "model_attestation": {"compute_attestation": "x"}})
        junk3 = copy.deepcopy(next(c for c in provider if any(b in deals._attestation(c)
                                                              for b in deals.ADJUDICATION_BLOCKS)))
        junk3["capsule_id"] = "junk3"
        for block in deals.ADJUDICATION_BLOCKS:
            if block in deals._attestation(junk3):
                deals._attestation(junk3)[block]["halves"] = 5
        provider.append(junk3)
        doc, _ = self.judged({"junk1": deals.UNVERIFIED, "junk2": deals.UNVERIFIED, "junk3": deals.UNVERIFIED},
                             provider)
        self.assertEqual(doc["x-window"]["unverified_capsules"], 3)
        self.assertNotIn("signature_unverified_deals", doc["x-window"])

    def test_a_tampered_record_cannot_exclude_a_deal_as_shop_preauth_or_change_other_grades(self):
        provider = load("provider")
        victim = deal_capsule_ids(provider, "p-deal-short", "obs")[0]
        by_id = {c["capsule_id"]: c for c in provider}
        by_id[victim]["counterparty_class"] = "shop_preauth"
        by_id[victim]["key_id"] = "f" * 64
        trusted, _ = self.judged({}, copy.deepcopy(provider))  # were the forged class believed
        self.assertEqual(trusted["x-window"]["not_counted_shop_preauth"], 1)
        doc, _ = self.judged({victim: deals.UNVERIFIED}, provider)
        plain, _ = run(load("provider"))
        self.assertEqual(doc["x-window"]["not_counted_shop_preauth"], 0)
        self.assertEqual(doc["x-window"]["deals_counted"], plain["x-window"]["deals_counted"])
        # the forged key_id on the unverified record is not one of the node's own keys
        self.assertEqual([(c["id"], c.get("grade")) for c in doc["claims"] if c.get("reason") is None],
                         [(c["id"], c.get("grade")) for c in plain["claims"] if not c["id"].startswith("d2::")])

    def test_a_leg_that_does_not_verify_never_makes_a_payment_countersigned(self):
        payer, provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in provider if "settlement" in c}
        book = provider + [c for c in payer if c["capsule_id"] in named]
        plain, _ = run(book)
        self.assertIn("countersigned", {c.get("grade") for c in plain["claims"]}, "fixture has a countersigned row")
        legs = {c["capsule_id"]: deals.UNVERIFIED for c in book if isinstance(c.get("settlement"), dict)}
        doc, _ = self.judged(legs, book)
        self.assertNotIn("countersigned", {c.get("grade") for c in doc["claims"]})
        self.assertEqual(doc["x-window"]["unverified_capsules"], len(legs))
        self.assertNotIn("signature_unverified_deals", doc["x-window"])

    def test_an_unverified_adjudication_is_not_read_as_adjudicated(self):
        provider = load("provider")
        plain, _ = run(provider)
        self.assertGreater(plain["x-window"]["adjudicated_deals"], 0, "fixture has an adjudicated deal")
        adjudications = {c["capsule_id"]: deals.UNVERIFIED for c in provider
                         if any(b in deals._attestation(c) for b in deals.ADJUDICATION_BLOCKS)}
        doc, _ = self.judged(adjudications)
        self.assertEqual(doc["x-window"]["adjudicated_deals"], 0)
        self.assertGreaterEqual(doc["x-window"]["signature_unverified_deals"], 1)


FAKE_CAPSULECTL = r'''#!/usr/bin/env python3
"""A capsulectl that serves one book from $FAKE_BOOK: {"records": [...], "verify": {capsule_id: mode}}.
Messages are the ones capsule-cli prints (cli/command.go, cli/verify_capsule.go)."""
import json, os, pathlib, sys
book = json.load(open(os.environ["FAKE_BOOK"]))
by_id = {r["capsule_id"]: r for r in book["records"]}
a = sys.argv[1:]
def opt(name):
    return a[a.index(name) + 1]
if a[:2] == ["cll", "list"]:
    after = int(opt("--after"))
    entries = [{"capsule_id": r["capsule_id"]} for r in book["records"][after:]]
    print(json.dumps({"entries": entries, "next_after": len(book["records"])}))
elif a[0] == "get" and "--raw" in a:
    cid = opt("--capsule-id")
    if book["verify"].get(cid) == "get_fails":
        print("boom", file=sys.stderr); sys.exit(1)
    pathlib.Path(opt("--output")).write_text(json.dumps(by_id[cid]))
elif a[0] == "get":
    print(json.dumps({"artifacts": [{"name": "payload", "content": by_id[opt("--capsule-id")]}]}))
elif a[0] == "verify":
    stem = pathlib.Path(opt("--capsule")).stem
    # A settlement leg's own signature is checked from a bare-capsule file named leg-<id>.
    mode = book["verify"].get("leg:" + stem[4:], "ok") if stem.startswith("leg-") else book["verify"].get(stem, "ok")
    if mode == "ok":
        print(json.dumps({"producer_signature_and_trust": "passed"}))
    elif mode == "bad":
        print(json.dumps({"producer_signature": "failed"}))
        print("capsule verification failed: the signature does not verify under the capsule's key_id", file=sys.stderr); sys.exit(1)
    elif mode == "untrusted_bare":
        print("capsule verification failed: the signature verifies, but its key_id is not among the profile's trusted keys", file=sys.stderr); sys.exit(1)
    elif mode == "untrusted_record":
        print("producer is not authorized by the profile trusted_keys", file=sys.stderr); sys.exit(1)
    elif mode == "compact_bad":  # what capsulectl v0.1.0-rc44 prints for a flipped signature
        print('{"capsule_identity":"passed","producer_signature":"failed: the signature does not verify under the capsule\'s key_id","shape":"capsule","voice":"report"}')
        print("capsulectl: operation failed; check input, selected profile, permissions and service availability (sensitive details suppressed)", file=sys.stderr); sys.exit(1)
    elif mode == "compact_untrusted":  # rc44: a signature that verifies under a key the profile does not trust
        print('{"capsule_identity":"passed","producer_signature_and_trust":"failed: the signature verifies, but its key_id is not among the profile\'s trusted keys","shape":"capsule"}')
        print("capsulectl: operation failed; check input, selected profile, permissions and service availability (sensitive details suppressed)", file=sys.stderr); sys.exit(1)
    elif mode == "compact_tampered":  # rc44: the body no longer hashes to its capsule_id
        print('{"capsule_identity":"failed: capsule_id_mismatch","shape":"capsule"}')
        print("capsulectl: operation failed; check input, selected profile, permissions and service availability (sensitive details suppressed)", file=sys.stderr); sys.exit(1)
    elif mode == "unsigned":  # rc44: a bare capsule with no signature and no key_id
        print('{"capsule_identity":"passed","producer_signature":"absent: the capsule carries no signature and key_id","shape":"capsule"}')
        print("capsulectl: verification incomplete or required originals unavailable", file=sys.stderr); sys.exit(3)
    elif mode == "crash":
        print("operation failed; check input, selected profile, permissions and service availability (sensitive details suppressed)", file=sys.stderr); sys.exit(1)
    elif mode == "no_trusted_key":
        print(json.dumps({"producer_signature": "passed", "producer_trust": "not_performed: no trusted key"})); sys.exit(3)
'''


class ReadBookVerifiesEveryCapsule(unittest.TestCase):
    """read_book and main against a fake capsulectl: the verdicts above come
    from `capsulectl verify`, and one bad capsule never costs the whole run."""

    def setUp(self):
        import tempfile
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        d = pathlib.Path(self.tmp.name)
        self.ctl = d / "capsulectl"
        self.ctl.write_text(FAKE_CAPSULECTL)
        self.ctl.chmod(0o755)
        self.book = d / "book.json"
        self.provider = load("provider")

    def start(self, verify):
        self.book.write_text(json.dumps({"records": self.provider, "verify": verify}))
        os.environ["FAKE_BOOK"] = str(self.book)
        self.addCleanup(os.environ.pop, "FAKE_BOOK", None)

    def read(self, verify):
        self.start(verify)
        return deals.read_book(str(self.ctl), "p")

    def test_every_capsule_verified_gives_no_unverified(self):
        records_, unverified, legs = self.read({})
        self.assertEqual(len(records_), len(self.provider))
        self.assertEqual((unverified, legs), ({}, {}))

    def test_each_failure_is_classified(self):
        ids = deal_capsule_ids(self.provider, "p-deal-settled", "obs")
        _, unverified, _ = self.read({ids[0]: "bad", ids[1]: "untrusted_bare", ids[2]: "untrusted_record",
                                   ids[3]: "no_trusted_key"})
        self.assertEqual(unverified, {ids[0]: deals.UNVERIFIED, ids[1]: deals.UNTRUSTED,
                                      ids[2]: deals.UNTRUSTED, ids[3]: deals.UNTRUSTED})

    def test_a_record_that_is_no_mesh_capsule_is_not_verified(self):
        self.provider.append({"capsule_id": "other", "kind": "a sealed Result"})
        _, unverified, _ = self.read({"other": "bad"})
        self.assertEqual(unverified, {})

    def test_a_capsulectl_that_cannot_get_a_capsule_stops_the_run(self):
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        with self.assertRaises(deals.EvidenceUnavailable):
            self.read({victim: "get_fails"})

    def run_main(self, verify):
        self.start(verify)
        out = pathlib.Path(self.tmp.name) / "out"
        proc = subprocess.run([sys.executable, str(ROOT / "compiler" / "evaluators" / "inference_deals.py"),
                               "--profile", "p", "--spec", str(COMPILED), "--capsulectl", str(self.ctl),
                               "--date", "2026-11-01", "--generated-at", GENERATED_AT, "--out", str(out),
                               "--now", "2026-12-01T00:00:00Z"],
                              capture_output=True, text=True, env={**os.environ, "FAKE_BOOK": str(self.book)})
        return proc, out

    def test_a_run_with_one_tampered_and_one_untrusted_capsule_still_gives_a_result(self):
        a = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        b = deal_capsule_ids(self.provider, "p-deal-short", "obs")[0]
        proc, out = self.run_main({a: "bad", b: "untrusted_bare"})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        summary = json.loads(proc.stdout)
        self.assertEqual(summary["window"]["signature_unverified_deals"], 1)
        self.assertEqual(summary["window"]["signer_untrusted_deals"], 1)
        self.assertEqual(summary["window"]["unverified_capsules"], 2)
        self.assertTrue(list(out.glob("result-v0-*.json")))

    def test_a_run_with_everything_verified_is_the_unverified_free_result(self):
        proc, _ = self.run_main({})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertNotIn("unverified_capsules", json.loads(proc.stdout)["window"])

    def test_a_malformed_capsule_that_does_not_verify_is_set_aside_and_one_that_does_stops_nothing_new(self):
        junk = {"capsule_id": "junk", "model_attestation": [1, 2]}
        self.provider.append(junk)
        proc, _ = self.run_main({"junk": "bad"})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(json.loads(proc.stdout)["window"]["unverified_capsules"], 1)

    def test_a_verify_that_gives_no_verdict_is_a_tool_failure_not_a_finding(self):
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        proc, _ = self.run_main({victim: "crash"})
        self.assertEqual(proc.returncode, 2)
        self.assertIn("no verdict", json.loads(proc.stdout)["error"])

    def test_a_capsulectl_that_cannot_get_one_exits_2(self):
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        proc, _ = self.run_main({victim: "get_fails"})
        self.assertEqual(proc.returncode, 2)
        self.assertIn("error", json.loads(proc.stdout))


class ReportShFlags(unittest.TestCase):
    def report_sh(self, *args):
        # A capsulectl that only answers its help (report.sh asks it for --owner-page) and fails every call.
        with tempfile.TemporaryDirectory() as tmp:
            stub = pathlib.Path(tmp) / "capsulectl"
            stub.write_text('#!/bin/sh\ncase "$*" in *--help) echo --owner-page; exit 0 ;; esac\nexit 1\n')
            stub.chmod(0o755)
            return subprocess.run(["bash", str(ROOT / "judge" / "report.sh"), "--profile", "p",
                                   "--out", "/dev/null", "--capsulectl", str(stub), *args],
                                  capture_output=True, text=True,
                                  env={**os.environ, "PATH": f"{pathlib.Path(sys.executable).parent}:{os.environ['PATH']}"})

    def test_to_is_refused_for_a_deterministic_pack(self):
        proc = self.report_sh("--spec", str(COMPILED), "--date", "2026-10-01", "--to", "2026-10-31")
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("--to does not apply to a deterministic pack", proc.stderr)

    def test_window_flags_are_refused_for_any_other_spec(self):
        spec = ROOT / "compiler" / "specs" / "tau2-airline-no-judge.yaml"
        for flag, value in (("--period-policy", "/dev/null"), ("--now", "2026-11-02T00:00:00Z")):
            proc = self.report_sh("--spec", str(spec), "--date", "2026-10-01", flag, value)
            self.assertNotEqual(proc.returncode, 0)
            self.assertIn("apply only to a deterministic pack", proc.stderr)


class CounterpartyLegSignature(unittest.TestCase):
    """evidencebook-skills#207: `countersigned` is awarded only when the other
    side's leg verified under the reader's trusted keys; a leg that did not
    leaves the row self-attested with the reason, and its verdict unchanged."""

    def setUp(self):
        self.payer, self.provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in self.provider if "settlement" in c}
        self.held = [c for c in self.payer if c["capsule_id"] in named]  # the payer's terms legs (the counterparty's)
        self.book = self.provider + self.held

    def judged(self, leg_unverified=None, book=None, unverified=None):
        return deals.build_result(records(book or self.book), compiled(), DATE, GENERATED_AT, None,
                                  unverified or {}, leg_unverified or {})

    def terms_leg_of(self, exchange_id):
        """Book ids of the payer's terms legs that deal's own payee legs name."""
        refs = {c["settlement"]["terms_ref"] for c in self.provider if "settlement" in c
                and c["settlement"].get("payment_ref", {}).get("value") in self.hashes(exchange_id)}
        return sorted(c["capsule_id"] for c in self.held if c["capsule_id"] in refs)

    def hashes(self, exchange_id):
        return {observation(c)["payment_hash"] for c in deal_records(self.provider, exchange_id)
                if observation(c) and observation(c).get("payment_hash")}

    def row(self, doc, case="d1"):
        return claims(doc)[f"{case}::{SERVED}"]

    def test_a_verified_leg_is_countersigned(self):
        doc, _ = self.judged({})
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["grade"]), ("met", "countersigned"))
        self.assertNotIn("reason", row)
        for key in ("leg_signature_unverified_rows", "leg_signer_untrusted_rows"):
            self.assertNotIn(key, doc["x-window"])

    def test_no_leg_signature_problem_leaves_the_result_byte_identical(self):
        self.assertEqual(self.judged({})[0], run(self.book)[0])

    def test_a_tampered_leg_is_not_countersigned_and_says_why(self):
        bad = self.terms_leg_of("p-deal-settled")
        self.assertTrue(bad)
        doc, _ = self.judged({bad[0]: deals.UNVERIFIED})
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["grade"]), ("met", "self-attested"))
        self.assertEqual(row["reason"], deals.LEG_UNVERIFIED)
        self.assertIn(bad[0], json.dumps(row), "the row cites the leg that failed")
        self.assertEqual(doc["x-window"]["leg_signature_unverified_rows"], 1)
        self.assertEqual(self.row(doc, "d2")["grade"], "countersigned", "another deal's leg is not touched")
        self.assertNotIn("signature_unverified_deals", doc["x-window"], "the deal's own records verified")

    def test_a_leg_signed_by_an_untrusted_key_is_not_countersigned_and_says_why(self):
        bad = self.terms_leg_of("p-deal-settled")
        doc, _ = self.judged({bad[0]: deals.UNTRUSTED})
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["grade"], row["reason"]),
                         ("met", "self-attested", deals.LEG_UNTRUSTED))
        self.assertEqual(doc["x-window"]["leg_signer_untrusted_rows"], 1)
        self.assertNotIn("leg_signature_unverified_rows", doc["x-window"])

    def test_a_missing_leg_is_self_attested_with_no_reason(self):
        gone = [c for c in self.book if c["capsule_id"] not in self.terms_leg_of("p-deal-settled")]
        doc, _ = self.judged({}, gone)
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["grade"]), ("met", "self-attested"))
        self.assertNotIn("reason", row)
        self.assertNotIn("leg_signature_unverified_rows", doc["x-window"])

    def test_two_failing_legs_with_both_reasons_give_the_signature_failure(self):
        legs = self.terms_leg_of("p-deal-settled")
        self.assertEqual(len(legs), 2)
        doc, _ = self.judged({legs[0]: deals.UNTRUSTED, legs[1]: deals.UNVERIFIED})
        self.assertEqual(self.row(doc)["reason"], deals.LEG_UNVERIFIED)

    def test_one_failing_leg_of_two_payments_is_not_countersigned(self):
        legs = self.terms_leg_of("p-deal-settled")
        doc, _ = self.judged({legs[1]: deals.UNTRUSTED})
        row = self.row(doc)
        self.assertEqual((row["grade"], row["reason"]), ("self-attested", deals.LEG_UNTRUSTED))

    def test_a_bad_copy_under_a_good_leg_id_does_not_replace_the_good_leg(self):
        bad = self.terms_leg_of("p-deal-settled")[0]
        forged = copy.deepcopy(next(c for c in self.held if c["capsule_id"] == bad))
        forged["capsule_id"] = bad  # a second book record claiming the same capsule id
        book = self.book + [dict(forged, key_id="e" * 64)]
        doc, _ = self.judged({}, book)
        self.assertEqual(self.row(doc)["grade"], "countersigned")

    def test_a_not_met_row_keeps_its_verdict_when_its_leg_fails(self):
        payer_book = self.payer + [c for c in self.provider if "settlement" in c]
        before, _ = self.judged({}, payer_book)
        short = [cid for cid, c in claims(before).items()
                 if c["verdict"] == "not_met" and c["grade"] == "countersigned"]
        self.assertTrue(short, "the payer's short deal is countersigned by the payee's legs")
        legs = [c["capsule_id"] for c in self.provider if "settlement" in c]
        after, _ = self.judged({i: deals.UNVERIFIED for i in legs}, payer_book)
        for cid in short:
            row = claims(after)[cid]
            self.assertEqual((row["verdict"], row["grade"], row["reason"]),
                             ("not_met", "self-attested", deals.LEG_UNVERIFIED))

    def test_a_payer_node_downgrades_on_the_payees_leg(self):
        payer_book = self.payer + [c for c in self.provider if "settlement" in c]
        before, _ = self.judged({}, payer_book)
        graded = [cid for cid, c in claims(before).items() if c["grade"] == "countersigned"]
        if not graded:
            self.skipTest("the payer fixture holds no payee leg for a settled payment")
        legs = [c["capsule_id"] for c in self.provider if "settlement" in c]
        after, _ = self.judged({i: deals.UNTRUSTED for i in legs}, payer_book)
        for cid in graded:
            self.assertEqual(claims(after)[cid]["reason"], deals.LEG_UNTRUSTED)

    def test_a_bad_leg_under_the_nodes_own_key_is_not_the_counterpartys(self):
        own = [c["capsule_id"] for c in self.provider if "settlement" in c]
        doc, _ = self.judged({i: deals.UNVERIFIED for i in own})
        self.assertEqual(self.row(doc)["grade"], "countersigned")
        self.assertNotIn("reason", self.row(doc))

    def test_a_deal_whose_own_record_failed_shows_one_reason(self):
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        leg = self.terms_leg_of("p-deal-settled")[0]
        doc, _ = self.judged({leg: deals.UNVERIFIED}, None, {victim: deals.UNVERIFIED})
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["reason"]), ("not_evaluable", deals.UNVERIFIED))
        self.assertNotIn("leg_signature_unverified_rows", doc["x-window"])

    def test_an_unsigned_counterparty_leg_with_no_key_still_gives_the_reason(self):
        bad = self.terms_leg_of("p-deal-settled")
        book = [{k: v for k, v in c.items() if k not in ("key_id", "signature")} if c["capsule_id"] in bad else c
                for c in self.book]
        doc, _ = self.judged({i: deals.UNVERIFIED for i in bad}, book)
        row = self.row(doc)
        self.assertEqual((row["verdict"], row["grade"], row["reason"]),
                         ("met", "self-attested", deals.LEG_UNVERIFIED))

    def test_a_malformed_leg_that_did_not_verify_never_stops_the_run(self):
        bad = self.terms_leg_of("p-deal-settled")
        broken = []
        for c in self.book:
            if c["capsule_id"] in bad:
                c = dict(c, settlement=dict(c["settlement"], payment_ref="not-an-object", terms_ref=5))
            broken.append(c)
        doc, _ = self.judged({i: deals.UNVERIFIED for i in bad}, broken)
        self.assertNotIn("reason", self.row(doc))

    def test_a_malformed_leg_under_the_nodes_own_key_or_with_a_bad_key_never_stops_the_run(self):
        own = [c["capsule_id"] for c in self.provider if "settlement" in c]
        junk = []
        for c in self.book:
            if c["capsule_id"] in own[:2]:  # the node's own key, a payment_ref that is no object
                c = dict(c, settlement=dict(c["settlement"], payment_ref="not-an-object"))
            elif c["capsule_id"] in own[2:3]:  # a key_id that is no string
                c = dict(c, key_id=[])
            junk.append(c)
        doc, _ = self.judged({i: deals.UNVERIFIED for i in own[:3]}, junk)
        self.assertEqual(self.row(doc, "d3")["verdict"], "not_evaluable")

    def test_a_row_cites_only_the_legs_that_failed_for_it(self):
        own = [c["capsule_id"] for c in self.provider if "settlement" in c]
        bad = self.terms_leg_of("p-deal-settled")[0]
        doc, _ = self.judged({bad: deals.UNVERIFIED, **{i: deals.UNVERIFIED for i in own}})
        cited = json.dumps(self.row(doc))
        self.assertIn(bad, cited)
        self.assertNotIn(own[0], cited, "the node's own leg did not cause the downgrade")

    def test_an_unreadable_row_gets_no_reason(self):
        bad = self.terms_leg_of("p-deal-settled")
        doc, _ = self.judged({bad[0]: deals.UNVERIFIED})
        for case in ("d3", "d4"):  # no settled payment: never a countersigned candidate
            self.assertNotIn("reason", self.row(doc, case))


class LegSignatureRead(unittest.TestCase):
    """read_book verifies each leg's own signature with `capsulectl verify` on
    the leg as a bare capsule, and classifies what capsulectl prints."""

    def setUp(self):
        import tempfile
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        d = pathlib.Path(self.tmp.name)
        self.ctl = d / "capsulectl"
        self.ctl.write_text(FAKE_CAPSULECTL)
        self.ctl.chmod(0o755)
        self.book = d / "book.json"
        self.provider = load("provider")
        self.legs = [c["capsule_id"] for c in self.provider if "settlement" in c]

    def read(self, verify):
        self.book.write_text(json.dumps({"records": self.provider, "verify": verify}))
        os.environ["FAKE_BOOK"] = str(self.book)
        self.addCleanup(os.environ.pop, "FAKE_BOOK", None)
        return deals.read_book(str(self.ctl), "p")

    def classified(self, modes):
        _, unverified, legs = self.read({"leg:" + cid: mode for cid, mode in zip(self.legs, modes)})
        self.assertEqual(unverified, {})
        self.assertEqual(legs, dict(zip(self.legs, modes.values())))

    def test_each_refusal_is_a_signature_failure(self):
        # fake modes -> reason: capsule-cli's bare-capsule messages, rc44's compact JSON (a flipped
        # signature, a body that no longer hashes to its id) and a capsule with no signature at all
        self.classified({"bad": deals.UNVERIFIED, "compact_bad": deals.UNVERIFIED,
                         "compact_tampered": deals.UNVERIFIED, "unsigned": deals.UNVERIFIED})

    def test_each_untrusted_signer_is_a_trust_failure(self):
        self.classified({"untrusted_bare": deals.UNTRUSTED, "compact_untrusted": deals.UNTRUSTED,
                         "no_trusted_key": deals.UNTRUSTED, "untrusted_record": deals.UNTRUSTED})

    def test_a_record_that_failed_its_own_check_is_not_asked_twice(self):
        outer = self.legs[0]
        _, unverified, legs = self.read({outer: "bad", "leg:" + outer: "bad"})
        self.assertEqual(unverified, {outer: deals.UNVERIFIED})
        self.assertNotIn(outer, legs)

    def test_a_leg_check_with_no_verdict_is_a_tool_failure(self):
        with self.assertRaises(deals.EvidenceUnavailable):
            self.read({"leg:" + self.legs[0]: "crash"})

    def test_a_non_leg_capsule_is_not_checked_as_a_leg(self):
        obs = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        _, _, legs = self.read({"leg:" + obs: "bad"})
        self.assertEqual(legs, {})

    def test_a_run_with_a_bad_leg_still_gives_a_result_that_says_which_rows(self):
        sub = ReadBookVerifiesEveryCapsule("run_main")
        sub.setUp()
        self.addCleanup(sub.tmp.cleanup)
        sub.provider = self.provider
        proc, _ = sub.run_main({"leg:" + self.legs[0]: "compact_bad", "leg:" + self.legs[1]: "compact_untrusted"})
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        window = json.loads(proc.stdout)["window"]
        self.assertNotIn("unverified_capsules", window)
        self.assertEqual(window.get("deals_counted"), 4)


class EvaluatorRefusesAnOpenPeriod(unittest.TestCase):
    def test_an_anchor_after_now_is_refused(self):
        proc = subprocess.run([sys.executable, str(ROOT / "compiler" / "evaluators" / "inference_deals.py"),
                               "--profile", "p", "--spec", str(COMPILED), "--capsulectl", "/bin/false",
                               "--date", "2026-11-01", "--generated-at", GENERATED_AT, "--out", "/dev/null",
                               "--now", "2026-11-01T12:00:00Z"], capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2)
        self.assertIn("that period has not closed", proc.stdout)


class ReasonMember(unittest.TestCase):
    """AAC evidence-result-v0 section 4.4: the claim member `reason` carries the four registered
    tokens, only where the schema allows each; every other code stays an `x-` member; and it is
    display-only (evidencebook-skills#209)."""

    @classmethod
    def setUpClass(cls):
        import jsonschema
        schema = json.loads((ROOT / "vectors" / "skills" / "evidence-result-v0.json").read_text())
        cls.validator = jsonschema.Draft202012Validator(schema)

    def setUp(self):
        self.payer, self.provider = load("payer"), load("provider")
        named = {c["settlement"]["terms_ref"] for c in self.provider if "settlement" in c}
        self.book = self.provider + [c for c in self.payer if c["capsule_id"] in named]

    def judged(self, leg_unverified=None, unverified=None):
        return deals.build_result(records(self.book), compiled(), DATE, GENERATED_AT, None,
                                  unverified or {}, leg_unverified or {})[0]

    def errors(self, doc):
        return [e.message for e in self.validator.iter_errors(doc)]

    def leg(self):
        refs = {c["settlement"]["terms_ref"] for c in self.provider if "settlement" in c}
        return sorted(c["capsule_id"] for c in self.payer if c["capsule_id"] in refs)[0]

    def reasons(self, doc):
        return {c["reason"] for c in doc["claims"] if "reason" in c}

    def test_each_registered_token_validates_on_the_claim_its_row_allows(self):
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        for token, doc in ((deals.UNVERIFIED, self.judged(unverified={victim: deals.UNVERIFIED})),
                           (deals.UNTRUSTED, self.judged(unverified={victim: deals.UNTRUSTED})),
                           (deals.LEG_UNVERIFIED, self.judged({self.leg(): deals.UNVERIFIED})),
                           (deals.LEG_UNTRUSTED, self.judged({self.leg(): deals.UNTRUSTED}))):
            with self.subTest(token=token):
                self.assertEqual(self.reasons(doc), {token})
                self.assertEqual(self.errors(doc), [])
                for c in doc["claims"]:
                    if "reason" in c and token in (deals.UNVERIFIED, deals.UNTRUSTED):
                        # the token says a record the row needs was there but not used (Sherlock2, 2026-12-15)
                        self.assertEqual((c["sufficiency"], c["verdict"]), ("INSUFFICIENT", "not_evaluable"))
                    elif "reason" in c:
                        self.assertEqual((c["verdict"], c["grade"]), ("met", "self-attested"))
                    self.assertNotIn("x-reason", c)

    def test_an_unregistered_code_stays_an_x_member_and_validates(self):
        provider = load("provider")
        for c in provider:
            m = deals._attestation(c).get(deals.EXCHANGE)
            if m is not None:
                m[deals.PACK_DIGEST_MEMBER] = "0" * 64
        doc, _ = run(provider)
        self.assertEqual(self.errors(doc), [])
        for c in doc["claims"]:
            self.assertEqual(c["x-reason"], deals.MISMATCH)
            self.assertNotIn("reason", c)

    def test_a_leg_token_on_a_countersigned_claim_fails_the_schema(self):
        doc = self.judged()
        served = next(c for c in doc["claims"] if c["grade"] == "countersigned")
        served["reason"] = deals.LEG_UNVERIFIED
        self.assertNotEqual(self.errors(doc), [])

    def test_a_result_stays_valid_with_reason_removed(self):
        # ER 4.4: with `reason` removed from every claim the document is still valid (display-only)
        victim = deal_capsule_ids(self.provider, "p-deal-settled", "obs")[0]
        for doc in (self.judged({self.leg(): deals.UNVERIFIED}),
                    self.judged(unverified={victim: deals.UNVERIFIED})):
            bare = copy.deepcopy(doc)
            for c in bare["claims"]:
                c.pop("reason", None)
            self.assertTrue(self.reasons(doc))
            self.assertEqual(self.errors(bare), [])

if __name__ == "__main__":
    unittest.main()


def test_the_owners_page_line_names_the_exchange_and_the_result_never_does():
    """actionstate#2908: number, date, side, other side, model, amount; kept out of the Result."""
    member = {"serving_provenance": {"served_by_node_id": "node-a", "requesting_party": "node-b"}}
    body = {"model_attestation": {"compute_attestation": {"invocation": {"resolved_model_id": "qwen3"}}}}
    deal = deals.Deal("x")
    deal.first = deals._time("2026-12-01T10:00:00Z")
    deal.exchanges = [("c", body, {**member, "role": "requested"})]
    invoice = {"observed_by": "payer", "phase": "input_invoice_issued", "payment_hash": "h", "amount_msat": 300}
    deal.observations = [("i", invoice)]
    line = deals.exchange_line("d6", deal)
    assert line == "d6 · 2026-12-01 · bought from node-a · qwen3 · 300 msat invoiced"
    deal.observations.append(("s", {"observed_by": "payer", "phase": "input_settlement_observed",
                                    "source": "wallet_reported", "payment_hash": "h", "amount_msat": 300}))
    assert deals.exchange_line("d6", deal).endswith("300 msat paid")
    # One payment stated with two amounts, in either order: no amount.
    conflicting = {**deal.observations[1][1], "amount_msat": 301}
    for observations in ([*deal.observations, ("t", conflicting)], [("t", conflicting), *deal.observations]):
        other = deals.Deal("x")
        other.first, other.exchanges, other.observations = deal.first, deal.exchanges, observations
        assert deals.exchange_line("d6", other).endswith("qwen3")
    # The same payment seen again without its segment counts once.
    again = [(c, {k: v for k, v in m.items() if k != "segment"}) for c, m in deal.observations]
    deal.observations = [(c, {**m, "segment": 0}) for c, m in deal.observations] + again
    assert deals.exchange_line("d6", deal).endswith("qwen3 · 300 msat paid")
    # And one invoice recorded twice, once without its hash, is one payment, paid or not.
    hashed = {"observed_by": "payer", "phase": "input_invoice_issued", "payment_hash": "h", "segment": 0, "amount_msat": 300}
    bare = {k: v for k, v in hashed.items() if k != "payment_hash"}
    wallet = {**hashed, "phase": "input_settlement_observed", "source": "wallet_reported"}
    for observations, said in (([bare, hashed, wallet], "paid"), ([bare, hashed], "invoiced")):
        twice = deals.Deal("x")
        twice.first, twice.observations = deal.first, [("o", m) for m in observations]
        assert deals.exchange_line("d6", twice).endswith(f"bought · 300 msat {said}")
    # A record whose members are not objects names nothing and stops nothing.
    odd = {"model_attestation": {"compute_attestation": {"invocation": "x"}}}
    deal.exchanges = [("c", odd, {"role": "requested", "serving_provenance": "x"})]
    assert deals.exchange_line("d6", deal) == "d6 · 2026-12-01 · bought · 300 msat paid"
    cited = deals.Deal("x")
    cited.exchanges = [("c", {}, {deals.PACK_DIGEST_MEMBER: {"amount_msat": 300}})]
    assert deals.cited_pack_digests(cited) == ["not a digest"]
    deal.exchanges, deal.observations = [("c", {}, {"role": "served"})], [("i", {"observed_by": "provider"})]
    assert deals.exchange_line("d1", deal) == "d1 · 2026-12-01 · sold"
