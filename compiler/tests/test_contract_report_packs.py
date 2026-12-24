"""#43: every report pack writes only the contract-report/v1 opt-in, and its
words are in its wording pack under the keys capsule-viewer
spec/contract-report-module-v1.md section 3 defines, and the chart wording the pack's views declare
(capsule-viewer docs/design/report-views.md; evidencebook#1845).

    python3 -m unittest discover -s compiler/tests -p 'test_contract_report_packs.py'
"""
import argparse
import copy
import hashlib
import json
import pathlib
import re
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import chart_views  # noqa: E402
import evidence_contract as ec  # noqa: E402
import pack_compile  # noqa: E402
from test_compiled_bytes import write_pack, build_axes_json, build_wording_pack  # noqa: E402
import pack_schema  # noqa: E402
import run_case_set  # noqa: E402
import wire_presentation  # noqa: E402
import wording_pack  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402

# pack_source_digest of each pack: the judge pin carries it, so a move loses the
# reuse of every record already judged. A move goes with a new pack version.
DIGESTS = {
    "airline-support-outcomes": "bf69edaf07dbb9625ee4b0fe8f33e7fa2a733201c18874725e6b9a134a3ba9f7",
    "buzz-moderation-rules": "5b4863deec5ff7d12c37bb54a255cdd71791c44dbb245b30d68e29d6caf887eb",
    "claims-outcomes": "3a3298f407a4234bc11c18e7f45dcb6fb51bea5e1bd4aa246dbb2309879c7831",
    "everyday-rules": "3f95319c1160ed6ea8ffd7a7e7635cdd3856b019a2816a838d18a27e7fb1b20f",
    "eu-ai-act-obligations": "3073d8908cca65ac417129d91faa8c5850e1d5134664d4d36b64f29c10d219e3",
}
LAYOUTS = {"airline-support-outcomes": "lines", "buzz-moderation-rules": "lines", "claims-outcomes": "lines",
           "everyday-rules": "lines",
           "eu-ai-act-obligations": "groups",
           "uk-fca-handbook-obligations": "groups"}

# Section 3's keys that carry a pack's own words, and the module's layout.grouping.
ID = r"[a-z0-9_]+"
REF = rf"{ID}\.{ID}"
SECTION_3 = re.compile("|".join((
    r"layout\.grouping",
    r"page\.title|groups\.kicker",
    r"report\.(title|summary|contract_ref|regulation|rubric_version|quality_protocol|quality_cadence|quality_note)",
    rf"group\.{ID}\.(title|citation|summary|method|applicability|judged_term\.[1-9][0-9]*)",
    rf"row\.{REF}\.(label|detail|not_evaluable|rule_id|finding_id|finding_owner|finding)",
)))


def source_of(name):
    return pack_compile.load_source((ROOT / "packs" / name / "pack-source.yaml").read_text())


def committed(name, file):
    return ROOT / "packs" / name / "compiled" / file


def entries_of(name):
    return json.loads(committed(name, "wording.en.json").read_text())["entries"]


class ShippedPacks(unittest.TestCase):
    def test_no_compiled_pack_writes_an_earlier_block(self):
        found = list(ROOT.glob("packs/*/compiled/presentation.json"))
        self.assertEqual({path.parent.parent.name for path in found}, set(LAYOUTS))
        for path in found:
            with self.subTest(path.parent.parent.name):
                presentation = json.loads(path.read_text())
                self.assertEqual(presentation["contract-report/v1"], {})
                self.assertFalse(set(presentation) - {"contract-report/v1", "chart-views/v1"})

    def test_the_pack_source_digest_did_not_move(self):
        for name, digest in DIGESTS.items():
            with self.subTest(name):
                self.assertEqual(pack_compile.source_digest(source_of(name)), digest)
                self.assertEqual(json.loads(committed(name, "compiled.json").read_text())["pack_source_digest"], digest)

    def test_the_wording_pack_is_pinned_and_names_its_contract_and_layout(self):
        for name, layout in LAYOUTS.items():
            with self.subTest(name):
                digest = committed(name, "wording.en.sha256").read_text().strip()
                pack = wording_pack.check(committed(name, "wording.en.json"), digest)
                compiled = json.loads(committed(name, "compiled.json").read_text())
                self.assertEqual(pack["entries"]["report.contract_ref"], compiled["contract_ref"])
                self.assertEqual(pack["entries"]["layout.grouping"], layout)

    def test_every_key_is_one_section_3_defines(self):
        for name in DIGESTS:
            with self.subTest(name):
                # a pack's chart words are the one other kind of key: exactly the ones it declares (#1233)
                declared = chart_views.declared_wording(name)
                self.assertEqual([k for k in entries_of(name) if not SECTION_3.fullmatch(k) and k not in declared], [])

    def test_every_check_and_rule_of_the_source_has_its_words(self):
        for name, layout in LAYOUTS.items():
            with self.subTest(name):
                entries = entries_of(name)
                for check in source_of(name)["checks"]:
                    title = check["question"] if layout == "lines" else check["title"]
                    self.assertEqual(entries[f"group.{check['id']}.title"], title)
                    for crit in check["criteria"]:
                        row = f"row.{check['id']}.{crit['id']}"
                        if layout == "groups":
                            detail = crit.get("card_detail") or crit["text"]
                            if pack_compile._sentence(detail) == pack_compile._sentence(entries[f"{row}.label"]):
                                self.assertNotIn(f"{row}.detail", entries)
                            else:
                                self.assertEqual(entries[f"{row}.detail"], detail)
                        self.assertEqual(entries[f"{row}.label"],
                                         (layout == "groups" and crit.get("card_label")) or crit["label"])
                        self.assertEqual(f"{row}.not_evaluable" in entries,
                                         layout == "groups" and bool(crit.get("not_evaluable_note")))

    def test_no_description_only_says_the_label_again(self):
        for name in LAYOUTS:
            entries = entries_of(name)
            for key, detail in entries.items():
                if key.startswith("row.") and key.endswith(".detail"):
                    with self.subTest(name=name, key=key):
                        label = entries[key[:-len("detail")] + "label"]
                        self.assertNotEqual(pack_compile._sentence(detail), pack_compile._sentence(label))

    def test_no_words_hold_an_author_note_or_an_internal_id(self):
        for name in LAYOUTS:
            for key, text in entries_of(name).items():
                with self.subTest(name=name, key=key):
                    self.assertNotRegex(
                        text, r"`|decision_note|Register row|\b(not_met|not_evaluable|out_of_scope|not_applicable)\b")

    def test_a_lines_pack_never_repeats_the_rules_own_text(self):
        # The page draws the sealed rule text and then `detail`, so an equal one is printed twice.
        for name, layout in LAYOUTS.items():
            if layout != "lines":
                continue
            entries = entries_of(name)
            for check in source_of(name)["checks"]:
                for crit in check["criteria"]:
                    ref = f"{check['id']}.{crit['id']}"
                    with self.subTest(name=name, ref=ref):
                        detail = entries.get(f"row.{ref}.detail", "")
                        self.assertNotEqual(" ".join(detail.split()), " ".join(crit["text"].split()))

    def test_every_obligation_text_of_the_eu_pack_is_there(self):
        entries = entries_of("eu-ai-act-obligations")
        source = source_of("eu-ai-act-obligations")
        self.assertEqual(entries["report.regulation"], source["regulation"])
        self.assertEqual(entries["report.quality_protocol"], source["quality_protocol"]["protocol"])
        for check in source["checks"]:
            group = f"group.{check['id']}"
            self.assertEqual(entries[f"{group}.citation"], check.get("article") or check["no_citation"])
            self.assertEqual(entries[f"{group}.summary"], check["plain"])
            self.assertEqual(entries[f"{group}.method"], check["method"])
            self.assertEqual(entries[f"{group}.applicability"], check["applicability"]["note"])
            for i, term in enumerate(check.get("judged_terms") or [], 1):
                self.assertEqual(entries[f"{group}.judged_term.{i}"], term)
            for crit in check["criteria"]:
                if crit.get("finding"):
                    row = f"row.{check['id']}.{crit['id']}"
                    self.assertEqual((entries[f"{row}.finding_id"], entries[f"{row}.finding"],
                                      entries[f"{row}.finding_owner"]),
                                     tuple(crit["finding"][k] for k in ("id", "observed", "owner_due")))

    def test_compiling_is_deterministic_and_the_digest_file_pins_the_bytes(self):
        for name in DIGESTS:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                out = pathlib.Path(tmp)
                write_pack(source_of(name), out, f"packs/{name}/compiled")
                raw = (out / "wording.en.json").read_bytes()
                self.assertEqual(raw, committed(name, "wording.en.json").read_bytes())
                self.assertEqual((out / "wording.en.sha256").read_text(), hashlib.sha256(raw).hexdigest() + "\n")


class NotEvaluableNotes(unittest.TestCase):
    """#1172: a reader is told in plain words what could not be checked and why."""

    def test_every_note_has_no_field_name_or_rendering_instruction(self):
        notes = {k: v for k, v in entries_of("eu-ai-act-obligations").items() if k.endswith(".not_evaluable")}
        self.assertEqual(len(notes), 25)
        for key, note in notes.items():
            with self.subTest(key):
                self.assertRegex(note, r"^(A conversation transcript does not|The first message in these conversations is) ")
                self.assertNotRegex(note, r"[a-z]_[a-z]|TRACE|[Rr]endered|sealed field")


class RowDescriptions(unittest.TestCase):
    """The EU row descriptions a reader sees carry no note to the pack's author."""

    def setUp(self):
        self.source = source_of("eu-ai-act-obligations")
        self.entries = entries_of("eu-ai-act-obligations")
        self.rows = {f"{c['id']}.{k['id']}": k for c in self.source["checks"] for k in c["criteria"]}

    def test_a_register_note_is_in_the_compiled_claim_and_never_on_the_page(self):
        noted = {ref: k["register_note"] for ref, k in self.rows.items() if k.get("register_note")}
        self.assertEqual(len(noted), 24)
        claims = {c["id"]: c["claim"] for c in pack_compile.build_clauses(self.source)}
        words = "\n".join(self.entries.values())
        for ref, note in noted.items():
            with self.subTest(ref):
                self.assertTrue(claims[ref].endswith(" " + note))
                self.assertNotIn(note, words)

    def test_no_description_names_the_register_or_the_test_data(self):
        for ref in self.rows:
            with self.subTest(ref):
                self.assertNotRegex(self.entries.get(f"row.{ref}.detail", ""),
                                    r"Register row|tau2|heuristic|benchmark runner")

    def test_a_card_detail_changes_the_page_and_nothing_the_judge_or_the_contract_reads(self):
        changed = copy.deepcopy(self.source)
        check = next(c for c in changed["checks"] if c["id"] == "art86")
        check["criteria"][0]["card_detail"] = "New words."
        entries = build_wording_pack(changed, "x@1")["entries"]
        self.assertEqual(entries["row.art86.explanation_on_request.detail"], "New words.")
        self.assertEqual(pack_compile.build_clauses(changed), pack_compile.build_clauses(self.source))
        self.assertEqual(build_axes_json(changed), build_axes_json(self.source))
        self.assertEqual(ec.from_pack(changed), ec.from_pack(self.source))
        del check["criteria"][0]["card_detail"]
        entries = build_wording_pack(changed, "x@1")["entries"]
        self.assertEqual(entries["row.art86.explanation_on_request.detail"], check["criteria"][0]["text"])

    def test_the_new_fields_must_be_non_empty_strings(self):
        for field in ("card_detail", "register_note"):
            for bad in ("", "  ", 3):
                with self.subTest(field=field, bad=bad):
                    changed = copy.deepcopy(self.source)
                    changed["checks"][0]["criteria"][0][field] = bad
                    self.assertTrue(any(field in issue for issue in pack_compile.validate_source(changed)))
                    self.assertTrue(any(field in issue for issue in pack_schema.schema_issues(changed)))
        self.assertEqual(pack_schema.schema_issues(self.source), [])


class EuReaderWords(unittest.TestCase):
    """#1179, #1180, #1181: what the EU report page says."""

    def setUp(self):
        self.source = source_of("eu-ai-act-obligations")
        self.entries = entries_of("eu-ai-act-obligations")

    def test_each_high_risk_note_states_its_articles_own_scope(self):
        covered = "(this pack covers Annex III only; for Annex I products, from 2 Aug 2028)"
        general = f"High-risk systems {covered}"
        scopes = dict.fromkeys(("art26_5", "art14e", "art12_1", "art12_2", "art13", "art14_3", "art14d", "art15",
                                "art17", "art26_2", "art26_6", "art9"), general)
        # Narrower in the law itself (Reg (EU) 2024/1689 Arts 12(3), 26(7), 26(11), 27(1), 86(1)).
        scopes.update({
            "art12_3": "Remote biometric identification systems only (Annex III, point 1(a))",
            "art26_7": f"Employers using a high-risk system at the workplace {covered}",
            "art26_11": "Annex III high-risk systems that make or help make decisions about people",
            "art27": "Annex III high-risk systems except critical infrastructure, when used by public bodies or "
                     "private providers of public services, or by anyone to assess creditworthiness or credit "
                     "scores, or to assess risk and set prices in life and health insurance",
        })
        for check, scope in scopes.items():
            with self.subTest(check):
                self.assertEqual(self.entries[f"group.{check}.applicability"], f"Applies from 2 Dec 2027 · {scope}")
        art86 = self.entries["group.art86.applicability"]
        self.assertTrue(art86.startswith("Applies from 2 Aug 2026"))
        for part in ("2 Dec 2027", "Annex III", "except critical infrastructure", "legal or similarly significant"):
            self.assertIn(part, art86)
        self.assertNotIn("contested", " ".join(self.entries.values()).lower())

    def test_the_precondition_names_the_one_gated_row_with_an_earlier_date(self):
        text = " ".join(self.source["precondition"]["changes_if"].split())
        self.assertIn("except Art 86, dated 2 Aug 2026", text)
        dates = {f"{c['id']}.{k['id']}": k["effective_from"] for c in self.source["checks"]
                 for k in c["criteria"] if k.get("applies_if")}
        self.assertEqual({r for r, d in dates.items() if str(d) != "2027-12-02"}, {"art86.explanation_on_request"})
        self.assertEqual(str(dates["art86.explanation_on_request"]), "2026-08-02")

    def test_the_quality_note_names_no_script_path_or_field(self):
        note = self.entries["report.quality_note"]
        self.assertNotRegex(note, r"[a-z]_[a-z]|\.py|skills/|stratum")
        for part in ("Blind re-grades", "from each verdict", "the rater the user designates",
                     "does not see the judge's answer"):
            self.assertIn(part, note)

    def test_no_obligation_prints_one_sentence_as_its_summary_and_a_row_label(self):
        def sentences(text):
            return {pack_compile._sentence(s) for s in re.split(r"(?<=\.)\s+(?=[A-Z])", " ".join(text.split()))}

        for check in self.source["checks"]:
            summary = self.entries[f"group.{check['id']}.summary"]
            for crit in check["criteria"]:
                row = f"row.{check['id']}.{crit['id']}"
                label = self.entries[f"{row}.label"]
                with self.subTest(row):
                    self.assertNotEqual(pack_compile._sentence(summary), pack_compile._sentence(label))
                    # Nor does the summary open with the label and go on.
                    self.assertFalse(sentences(summary) & sentences(label))

    def test_a_gated_judged_row_says_when_the_judge_decides_it_and_when_it_does_not(self):
        gated = [f"{c['id']}.{k['id']}" for c in self.source["checks"] for k in c["criteria"]
                 if k.get("applies_if") and k["tier"] == "judged"]
        self.assertEqual(gated, ["art26_11.ai_decision_notice", "art86.explanation_on_request"])
        for ref in gated:
            with self.subTest(ref):
                detail = self.entries[f"row.{ref}.detail"]
                # #1190: the page prints this as the row's conditions while it is not yet in force, so
                # the scope comes first, in the words of the applicability note.
                note = self.entries[f"group.{ref.split('.')[0]}.applicability"]
                self.assertTrue(detail.startswith(f"Applies to {note.split(' · ', 1)[1]}. "), detail)
                self.assertIn("A judge decides it only when the system is declared high-risk", detail)
                self.assertIn("otherwise a fixed check marks it not applicable, and the row shows as recomputed", detail)


class CaseSetPage(unittest.TestCase):
    """judge/run_case_set.py, the case-book path of report.sh, passes the pack's
    own wording unless one is given, and refuses before judging."""

    def args(self, wording=None, digest=None):
        return argparse.Namespace(card=None, wording=wording, wording_digest=digest, capsulectl=None)

    def test_the_packs_own_wording_is_the_default(self):
        args = self.args()
        spec = committed("eu-ai-act-obligations", "compiled.json")
        presentation, card = run_case_set.pack_page(args, spec)
        self.assertEqual(presentation, committed("eu-ai-act-obligations", "presentation.json"))
        self.assertEqual(card, "obligation")
        self.assertEqual(args.wording, committed("eu-ai-act-obligations", "wording.en.json"))
        self.assertEqual(args.wording_digest, committed("eu-ai-act-obligations", "wording.en.sha256").read_text().strip())

    def test_a_given_wording_replaces_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            mine = pathlib.Path(tmp) / "mine.json"
            mine.write_text(json.dumps({"wording_pack_version": wording_pack.VERSION, "id": "m/v0", "locale": "en",
                                        "entries": {"layout.grouping": "lines"}}))
            args = self.args(mine, hashlib.sha256(mine.read_bytes()).hexdigest())
            _, card = run_case_set.pack_page(args, committed("eu-ai-act-obligations", "compiled.json"))
            self.assertEqual((args.wording, card), (mine, "outcome"))

    def test_a_bad_wording_flag_is_refused_before_anything_is_written(self):
        # A report spec has no presentation.json, so the check cannot wait for pack_page.
        with tempfile.TemporaryDirectory() as tmp, self.assertRaises(SystemExit) as stopped:
            run_case_set.main(["--profile", "none", "--spec", "compiler/specs/agent-activity-starter.yaml",
                               "--out", str(pathlib.Path(tmp) / "out"), "--holder-checkpoint-key", "00",
                               "--date", "2026-11-30", "--generated-at", "2026-11-30T00:00:00Z",
                               "--wording", str(pathlib.Path(tmp) / "missing.json"), "--wording-digest", "0" * 64])
        self.assertEqual(stopped.exception.code, 2)

    def test_a_pack_compiled_before_this_format_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            spec = pathlib.Path(tmp) / "compiled.json"
            (pathlib.Path(tmp) / "presentation.json").write_text(json.dumps({"outcome-report/v1": {"enabled": True}}))
            with self.assertRaisesRegex(EvidenceUnavailable, "recompile the pack"):
                run_case_set.pack_page(self.args(), spec)

    def test_a_missing_wording_pack_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            spec = pathlib.Path(tmp) / "compiled.json"
            (pathlib.Path(tmp) / "presentation.json").write_text(
                json.dumps({wire_presentation.CONTRACT_REPORT_KEY: {}}))
            with self.assertRaisesRegex(EvidenceUnavailable, "recompile the pack"):
                run_case_set.pack_page(self.args(), spec)


if __name__ == "__main__":
    unittest.main()
