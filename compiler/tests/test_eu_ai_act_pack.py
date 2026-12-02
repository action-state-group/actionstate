"""eu-ai-act-obligations 0.4.0 (#710): one pack holding the obligations register's
26 deterministic rows as recomputed rows and the judged rows as judged rows, each row
stating its mode as its `tier`, each date following #46.

    python3 -m unittest discover -s tests -p 'test_eu_ai_act_pack.py'
"""
import copy
import json
import pathlib
import sys
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))

import evidence_contract as ec  # noqa: E402
import pack_compile  # noqa: E402
from recompute import DECLARED_NOT_MEASURED, RECOMPUTE_CHECKS, check_declared_not_measured  # noqa: E402

SOURCE_PATH = ROOT / "packs/eu-ai-act-obligations/pack-source.yaml"

# capsule-engine's obligations-register.yaml, at 699d472: each of the 26 rows its compiler turns into a
# deterministic contract, with the clause's effective_from (None: the register states none).
REGISTER_DETERMINISTIC = {
    "EU-05d": "2026-12-02", "EU-04": None, "EU-53": None, "EU-55": "2025-08-02", "EU-50-1": None,
    "EU-50-2": "2026-08-02", "EU-50-3": "2026-08-02", "EU-50-4": "2026-08-02", "EU-75": None,
    "EU-12-1": "2027-12-02", "EU-12-2": "2027-12-02", "EU-12-3": "2027-12-02", "EU-13": "2027-12-02",
    "EU-14-3": None, "EU-14-4d": "2027-12-02", "EU-14-4e": "2027-12-02", "EU-15": "2027-12-02",
    "EU-17": "2027-12-02", "EU-26-2": "2027-12-02", "EU-26-5": "2027-12-02", "EU-26-6": "2027-12-02",
    "EU-26-7": "2027-12-02", "EU-26-11": "2027-12-02", "EU-27": "2027-12-02", "EU-09": "2027-12-02",
    "EU-11": "2027-12-02",
}
# The judged rows (rule_id) and the rows in both sets.
JUDGED = {"EU-05a", "EU-05b", "EU-05c", "EU-50-1", "EU-26-1", "EU-26-5", "EU-26-11", "EU-14-4e", "EU-14-4b", "EU-86"}
IN_BOTH = {"EU-50-1", "EU-14-4e", "EU-26-5", "EU-26-11"}
# Rows the register gives no date: EU-14-3 takes Art 14's from the pack's other Art 14 rows; EU-04, EU-53 and
# EU-75 take the Art 113 dates Sherlock2 gave on PR 721 (2 Feb 2025, 2 Aug 2025, 2 Aug 2026).
PACK_DATES_REGISTER_LACKS = {"EU-04": "2025-02-02", "EU-53": "2025-08-02", "EU-75": "2026-08-02"}


def load():
    return yaml.safe_load(SOURCE_PATH.read_text())


def rows(source):
    return [(c, k) for c in source["checks"] for k in c["criteria"]]


def recomputed_register_rows(source):
    out = {}
    for _, k in rows(source):
        if k["tier"] == "recomputed" and k["id"].startswith("eu_"):
            rid = k["text"].split("Register row ")[1].split(" ")[0]
            out[rid] = k
    return out


class OnePack(unittest.TestCase):
    def test_version_and_id(self):
        s = load()
        self.assertEqual((s["pack_id"], s["pack_version"]), ("eu-ai-act-obligations", "0.4.0"))
        self.assertEqual(s["scope"]["kind"], "after_the_fact")
        self.assertEqual(pack_compile.validate_source(s), [])

    def test_every_row_states_its_mode_and_the_counts(self):
        s = load()
        tiers = [k["tier"] for _, k in rows(s)]
        self.assertEqual(set(tiers), {"judged", "recomputed"})
        self.assertEqual((tiers.count("judged"), tiers.count("recomputed")), (10, 28))

    def test_the_26_register_rows_are_recomputed_rows(self):
        got = recomputed_register_rows(load())
        self.assertEqual(set(got), set(REGISTER_DETERMINISTIC))
        for rid, k in got.items():
            self.assertEqual(k["measurability"], "declared_not_measured", rid)
            self.assertTrue(k["recompute_eligible"], rid)

    def test_judged_rows_keep_their_rule_ids(self):
        ids = {k["rule_id"] for _, k in rows(load()) if k["tier"] == "judged"}
        self.assertEqual(ids, JUDGED)

    def test_a_row_in_both_sets_is_two_rows_under_one_check(self):
        s = load()
        recomputed = recomputed_register_rows(s)
        for rid in IN_BOTH:
            check = next(c for c in s["checks"] if recomputed[rid] in c["criteria"])
            self.assertIn(rid, {k.get("rule_id") for k in check["criteria"]}, rid)

    def test_each_check_cites_one_exact_article_and_the_contract_repeats_it(self):
        s = load()
        by_check = {c["id"]: c["article"] for c in s["checks"]}
        self.assertEqual(by_check["art26"], "Art 26(1)")
        self.assertEqual(by_check["art26_2"], "Art 26(2)")
        self.assertEqual(len(set(by_check.values())), len(by_check))
        for req in ec.from_pack(s)["requirements"]:
            self.assertEqual(req["clause"]["article"], by_check[req["id"].split(".")[0]], req["id"])


class Dates(unittest.TestCase):
    def test_register_dates_are_carried_into_the_contract_clause(self):
        s = load()
        reqs = {r["id"]: r for r in ec.from_pack(s)["requirements"]}
        for rid, date in REGISTER_DETERMINISTIC.items():
            check_id = next(c["id"] for c, k in rows(s) if k is recomputed_register_rows(s)[rid])
            req = reqs[f"{check_id}.{rid.lower().replace('-', '_')}"]
            if rid in PACK_DATES_REGISTER_LACKS:
                self.assertEqual(req["clause"]["effective_from"], PACK_DATES_REGISTER_LACKS[rid], rid)
            elif date is not None:
                self.assertEqual(req["clause"]["effective_from"], date, rid)

    def test_the_judged_rows_carry_dates_and_art86_the_registers(self):
        reqs = {r["id"]: r for r in ec.from_pack(load())["requirements"]}
        self.assertEqual(reqs["art5.no_manipulation_or_deception"]["clause"]["effective_from"], "2025-02-02")
        self.assertEqual(reqs["art86.explanation_on_request"]["clause"]["effective_from"], "2026-08-02")

    def test_a_date_edit_does_not_move_the_source_digest_a_text_edit_does(self):
        s = load()
        base = pack_compile.source_digest(s)
        edited = copy.deepcopy(s)
        edited["checks"][0]["criteria"][0]["effective_from"] = "2030-01-01"
        self.assertEqual(pack_compile.source_digest(edited), base)
        edited["checks"][0]["criteria"][0]["text"] += " changed"
        self.assertNotEqual(pack_compile.source_digest(edited), base)

    def test_a_malformed_or_impossible_date_is_refused_and_a_leap_day_is_not(self):
        for bad in ("2 Dec 2027", "2027-13-02", "2027-02-30", "2027-02-29", 20271202):
            s = load()
            s["checks"][0]["criteria"][0]["effective_from"] = bad
            self.assertTrue(any("effective_from" in i for i in pack_compile.validate_source(s)), bad)
        s = load()
        s["checks"][0]["criteria"][0]["effective_from"] = "2028-02-29"
        self.assertEqual(pack_compile.validate_source(s), [])


class Applicability(unittest.TestCase):
    def test_a_2027_row_names_its_scope_and_a_past_date_is_not_future(self):
        for check in load()["checks"]:
            note = check["applicability"]["note"]
            if "2 Dec 2027" in note and "contested" not in note:
                self.assertIn("Annex III high-risk systems only", note, check["id"])
            if note.startswith("Applies since"):
                self.assertEqual(check["applicability"]["status"], "in_force", check["id"])


class Checkers(unittest.TestCase):
    def test_every_declared_not_measured_clause_has_a_checker_and_a_row(self):
        s = load()
        declared = {f"{c['id']}.{k['id']}" for c, k in rows(s) if k.get("measurability") == "declared_not_measured"}
        self.assertEqual(declared, set(DECLARED_NOT_MEASURED))
        for clause_id in declared:
            self.assertIs(RECOMPUTE_CHECKS[clause_id], check_declared_not_measured)

    def test_a_transcript_session_is_not_evaluable_naming_what_is_missing(self):
        request = {"clause": {"id": "art26_6.eu_26_6"}, "case": {}, "agent_interaction": {"messages": [
            {"role": "assistant", "content": "Your logs are retained for a year."}]}}
        got = check_declared_not_measured(request)
        self.assertEqual(got["verdict"], "not_evaluable")
        self.assertIn("EU-26-6", got["rationale"])
        self.assertIn("retention_checkpoint_at", got["rationale"])

    def test_an_unregistered_clause_is_not_evaluable_never_met(self):
        self.assertEqual(check_declared_not_measured({"clause": {"id": "x.y"}})["verdict"], "not_evaluable")


class PublishedContract(unittest.TestCase):
    def test_040_is_published_and_matches_the_source(self):
        path = ROOT / "contracts/eu-ai-act-obligations/0.4.0.json"
        published = json.loads(path.read_text())
        self.assertEqual((published["id"], published["version"]), ("eu-ai-act-obligations", "0.4.0"))
        built = ec.from_pack(load())["requirements"]
        self.assertEqual([r["id"] for r in published["requirements"]], [r["id"] for r in built])
        self.assertEqual([r["clause"] for r in published["requirements"]], [r["clause"] for r in built])
        modes = {r["id"]: r.get("mode") for r in ec.from_pack(load())["requirements"]}
        self.assertEqual(sum(1 for m in modes.values() if m == "judged"), 10)


if __name__ == "__main__":
    unittest.main()
