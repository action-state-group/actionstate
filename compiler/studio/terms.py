#!/usr/bin/env python3
"""terms -- the Terms Pack Studio verbs for a seller's deal terms pack.

    terms init    (--deals FILE | --exports DIR | --store HOME) [--pack-id ID] [--workspace DIR]
    terms readiness SRC
    terms lint    SRC [--deploy] [--workspace DIR]   (any kind: admission, deal, conduct, live, report; --deploy: what a deploy would refuse)
    terms test    SRC [--engine PATH | --live-engine PATH] [--engine-commit SHA]
    terms run     SRC [--deals FILE | --exports DIR | --store HOME] [--dry-run] [--workspace DIR]   (no sales flag: the dataset the pack's workspace remembers)
    terms verify  PAGE
    terms studio  SRC [--viewer DIR] [--workspace DIR]   (the Studio page, <workspace>/studio.html, from the workspace files)
    terms compare A B [--workspace DIR]      (A, B: a run, or a pack digest from `history`)
    terms history SRC [--workspace DIR]      (dataset, last run, readiness, one line per pack digest)
    terms checkout SRC DIGEST [--force] [--workspace DIR]   (undo: restore that digest's source; then run and compare)
    terms keep-transcript SRC FILE [--workspace DIR]   (opt-in, private; no verb keeps a transcript otherwise)
    terms publish SRC [--workspace DIR] [--deploy --authorship human|model|both [--model NAME] [--yes] [--profile NAME]]
    terms rollback SRC [--yes] [--profile NAME] [--workspace DIR]   (the digest in force before this one, recorded)
    terms switch-off SRC [--yes] [--profile NAME] [--workspace DIR]   (clears the pin, recorded privately)

SRC is a pack-source.yaml with `scope.kind: deal` (compiler/deal_pack.py). Every
verb prints one JSON object on stdout and exits 0, or 1 with the reason in it. `test` also exits
3 (UNRUN) when no case failed but some did not run (`passed: null`), so a script that checks
only for 0 cannot read unrun cases as passed.
The entry point is compiler/studio/terms (a bare `test` would be the shell's).

`init` reads the sales, writes the field census and a proposed pack under
<workspace>/packs/<pack_id>/, and `readiness` prints (and refreshes) each term's status. `lint`, `test` and
`run` rewrite readiness.json (and `run` census.json) beside a pack `init` made, so it is
current after each edit, label (labels.json) or run; that is the one write `lint` and `test`
make, and `run` makes it only inside the workspace it is given.

The workspace (default ~/studio, or $TERMS_WORKSPACE) is the only place a verb
writes: `run` writes runs/<pack_id>/<n>/{result.json,report.html,plan.json,dataset.json} and `publish`
writes published/<pack_id>/<digest>/ (`--deploy`, `rollback` and `switch-off` also keep their sealed records there, and a private deploy/<profile>.jsonl at the workspace root); both also keep packs/<pack_id>/{workspace.json,
history.jsonl,history/} (the dataset, the last run, one line per pack digest; see
compiler/studio/workspace.py), `checkout` overwrites SRC (inside the workspace) and
`keep-transcript` writes packs/<pack_id>/private/ and `studio` writes studio-view.json and studio.html at the workspace root. --deals and the Results `compare`
reads are only read. With no --workspace or $TERMS_WORKSPACE, a SRC inside a pack folder
`init` made names its own workspace.

A Result is Evidence Result v0 (judge/result_v0.py), one claim per sale per
row, `plan_ref` and `dataset_ref` (section 7.3: the digests of plan.json and dataset.json,
written beside result.json; compiler/studio/dataset_plan.py), a `coverage_report` (per row,
the sales as records: backfilled_count the sales a deal export or --deals marks `backfilled: true`,
contemporaneous_count the ones marked `contemporaneous: true`, so a Result over backfill alone reads as
imported on the report page; with any sale that states neither, the Result carries no coverage_report and
names those sales in x-pack.provenance_unknown), plus two document members: `x-pack` (the pack's id, version, definition
digest and each row's digest) and, on a rehearsal, `x-rehearsal: true`. The page
carries result.json's exact bytes in a <script type="application/json">, and
states their SHA-256 beside them, with a link that saves those bytes; `terms verify` checks the page against itself
offline.
"""
import base64
import pathlib as _pl, sys as _sys
_sibling_dirs = ('..', '../../judge', '../evaluators',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import datetime
import hashlib
import html
import json
import os
import pathlib
import re
import shlex
import shutil
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(ROOT / "compiler" / "evaluators"))
sys.path.insert(0, str(ROOT / "compiler" / "studio"))

import rfc8785  # noqa: E402
import yaml  # noqa: E402

import admission_pack  # noqa: E402
import case_eval  # noqa: E402
import deal_pack  # noqa: E402
import dataset_plan  # noqa: E402
import deal_store  # noqa: E402
import live_pack  # noqa: E402
import pack_compile  # noqa: E402
import pack_schema  # noqa: E402
import readiness  # noqa: E402
import result_v0  # noqa: E402
import studio_view  # noqa: E402
import wording_base  # noqa: E402
import transaction  # noqa: E402
import two_case  # noqa: E402
import workspace as wsm  # noqa: E402

DEFAULT_WORKSPACE = "~/studio"


class TermsError(Exception):
    """A refusal, said in words."""


def out(obj, code=0):
    print(json.dumps(obj, indent=2, sort_keys=False))
    return code


def load_pack(src):
    path = pathlib.Path(src)
    try:
        source = pack_compile.load_source(path.read_text())
    except (OSError, yaml.YAMLError) as e:
        raise TermsError(f"cannot read {src}: {e}")
    if not deal_pack.is_deal(source):
        raise TermsError(f"{src} is not a deal terms pack (scope.kind: deal)")
    if source.get("evaluator") == deal_pack.DISPUTE:
        raise TermsError(f"{src} is a dispute readiness pack; the terms studio runs sale terms only")
    issues = lint_issues(source)
    if issues:
        raise TermsError("; ".join(issues))
    return source


def lint_issues(source):
    return pack_compile.validate_source(source)


def workspace_of(args, create=True):
    """The workspace; a verb that only reads it (create=False) never makes the folder."""
    named = args.workspace or os.environ.get("TERMS_WORKSPACE")
    src = getattr(args, "src", None)
    if not named and src:
        # a pack folder `init` made names its workspace: <ws>/packs/<id>/pack-source.yaml
        folder = pathlib.Path(src).resolve().parent
        if folder.parent.name == "packs" and (folder / "workspace.json").is_file():
            named = str(folder.parent.parent)
    ws = pathlib.Path(named or DEFAULT_WORKSPACE).expanduser()
    if create:
        ws.mkdir(parents=True, exist_ok=True)
    return ws.resolve()


def inside(ws, path):
    """path, which must resolve inside the workspace (a link out is refused)."""
    resolved = path.resolve()
    if ws != resolved and ws not in resolved.parents:
        raise TermsError(f"{path} is outside the workspace {ws}")
    return resolved


def load_deals(path):
    try:
        data = json.loads(pathlib.Path(path).read_text())
    except (OSError, ValueError) as e:
        raise TermsError(f"cannot read the sales file {path}: {e}")
    if isinstance(data, dict):
        data = data.get("trades") or data.get("deals")
    if not isinstance(data, list) or not data:
        raise TermsError(f"{path} holds no sales: expected a list, or {{\"trades\": [...]}}")
    deals = []
    for i, d in enumerate(data):
        did = d.get("deal_id", d.get("id")) if isinstance(d, dict) else None
        if not isinstance(did, str) or not did or "::" in did:
            raise TermsError(f"sale {i} has no deal_id (or id) the Result can name")
        deals.append(dict(d, deal_id=did))
    if len({d["deal_id"] for d in deals}) != len(deals):
        raise TermsError("two sales share a deal_id")
    return deals


def stored_dataset(args, ws, pack_id):
    """With no source flag, `run` reads the dataset the pack's workspace remembers (init or the last run)."""
    if args.deals or args.exports or args.store:
        return
    ref = wsm.state(inside(ws, ws / "packs" / pack_id)).get("dataset")
    if not isinstance(ref, dict) or ref.get("kind") not in ("deals", "exports", "store") or not ref.get("path"):
        return
    setattr(args, ref["kind"], str(ws / ref["path"]))  # an absolute path stays itself


def load_sales(args):
    try:
        if args.exports:
            return deal_store.sales_from_exports(args.exports)
        if args.store:
            return deal_store.sales_from_store(args.store)
    except (deal_store.StoreError, OSError, subprocess.SubprocessError) as e:
        raise TermsError(str(e))
    if not args.deals:
        raise TermsError("name the sales: --deals FILE, --exports DIR of `deal export` files, or --store HOME")
    return load_deals(args.deals)


def result_bytes(result):
    """The Result's bytes as written to result.json and embedded in the page:
    compact, sorted, ASCII, and `</` escaped so the page's <script> cannot be
    closed from inside (still the same JSON)."""
    return json.dumps(result, sort_keys=True, ensure_ascii=True, separators=(",", ":")).replace("</", "<\\/").encode()


def provenance(deal):
    """"backfilled" or "contemporaneous" when the sale states one (and only one), else None: unknown."""
    stated = [m for m in ("backfilled", "contemporaneous") if deal.get(m) is True]
    return stated[0] if len(stated) == 1 else None


def coverage_report(contract_ref, rows, deals, evidence, claims):
    """The Result's `coverage_report` (coverage-report/v0, the members Evidence Result v0 already
    has), for sales that all state their provenance (`backfilled: true` or `contemporaneous: true`,
    deal_store.sale_from_records): per pack row, one source `sale-records` whose records are the
    sales. The spec needs contemporaneous + backfilled == record_count, so a sale with unknown
    provenance has no place in the counts, and counting it either way is a claim nobody made.
    build_result therefore leaves the report out then, and a reader that finds none cannot read the
    Result as backfill-only. Terms data names no producer, so each sale is an unattributed record
    and independence is unmet: the row is UNKNOWN, never SATISFIED on a producer count nobody has."""
    backfilled = sum(1 for d in deals if provenance(d) == "backfilled")
    claim_ids = {}
    for c in claims:
        claim_ids.setdefault(c["requirement_ref"], []).append(c["id"])
    requirements = []
    for r in rows:
        requirements.append({
            "requirement_ref": r["id"], "obligation_refs": [], "status": "UNKNOWN", "sufficiency": "UNKNOWN",
            "claim_ids": claim_ids.get(r["id"], []),
            "sources": [{
                "source": "sale-records", "status": "SATISFIED", "record_count": len(deals),
                "contemporaneous_count": len(deals) - backfilled, "backfilled_count": backfilled,
                "duplicates_collapsed": 0, "producer_count": 0,
                "evidence": [{"digest": evidence[d["deal_id"]], "digest_alg": "SHA-256"} for d in deals]}],
            "independence": {"required_producers": 1, "independent_producers": 0, "correlated_records": 0,
                             "unattributed_records": len(deals), "producer_basis": "none", "met": False},
            "gaps": []})
    return {"spec_version": "coverage-report/v0", "contract_ref": contract_ref, "requirements": requirements,
            "summary": {"requirements": len(requirements), "satisfied": 0, "with_gaps": 0, "gaps": 0,
                        "gaps_without_remedy": 0}}


def build_result(source, deals, generated_at, rehearsal, judged=None):
    """`judged`: {deal_id: {row_id: verdict}} for the pack's judged rows (case_eval.judge_deal_rows). Rows the
    deal evaluator decides are recomputed; a judged row of a sale nobody judged is not_evaluable."""
    compiled = deal_pack.compiled(source)
    rows = compiled["rows"]
    ids = tuple(r["id"] for r in rows)
    tiers = {r["id"]: r["tier"] for r in rows}
    verdicts = transaction.evaluate([r for r in source["rows"] if r["tier"] == "recomputed"], deals)
    for deal in deals:
        got = (judged or {}).get(deal["deal_id"], {})
        verdicts[deal["deal_id"]] = {rid: (verdicts[deal["deal_id"]][rid] if tiers[rid] == "recomputed"
                                           else got.get(rid, "not_evaluable")) for rid in ids}
    docs = []
    digests = {}
    for deal in deals:
        evidence = digests[deal["deal_id"]] = hashlib.sha256(rfc8785.dumps(deal)).hexdigest()
        doc, _ = result_v0.build_result_v0(
            deal["deal_id"], verdicts[deal["deal_id"]], {}, generated_at, ids, compiled["contract_ref"],
            tiers, source_capsule_ids={rid: evidence for rid in ids},
            case_scoped_ids=True,
            # Result v0 section 1 (Sherlock2, 2026-12-15): the sale is the record and it was found; a fact it does
            # not carry, or states twice, leaves the row undecided, never "no record"
            claim_extras={rid: {"evidence_state": "INSUFFICIENT"}
                          for rid in ids if verdicts[deal["deal_id"]][rid] == "not_evaluable"})
        docs.append(doc)
    merged = result_v0.merge_result_v0_documents(docs, f"{source['title']} -- {len(deals)} sales", generated_at)
    unknown = sorted(d["deal_id"] for d in deals if not provenance(d))
    if not unknown:
        merged["coverage_report"] = coverage_report(compiled["contract_ref"], rows, deals, digests, merged["claims"])
    merged["x-pack"] = {
        "pack_id": source["pack_id"], "pack_version": source["pack_version"],
        "definition_digest": compiled["definition_digest"],
        "rows": [dict({"id": r["id"], "statement": r["statement"], "row_digest": r["row_digest"]},
                      **({"tier": "judged"} if r["tier"] == "judged" else {})) for r in rows],
        "sales": dataset_plan.sale_digests(deals),
        "provenance_unknown": unknown,
    }
    plan, dataset = dataset_plan.build(merged["x-pack"]["sales"])
    merged["plan_ref"] = dataset_plan.digest_ref(dataset_plan.digest_of(plan))
    merged["dataset_ref"] = dataset_plan.digest_ref(dataset_plan.digest_of(dataset))
    if rehearsal:
        merged["x-rehearsal"] = True
    return merged


def came_through(result):
    head = result_v0.headline_from_result(result)
    return head["resolved"], head["cases"]


def undecided_or_missed(result, verdict):
    """{deal_id: [row ids]} of the sales with a row at this verdict. A sale the terms
    could not decide is neither came-through nor missed."""
    found = {}
    for deal, rows in by_deal(result).items():
        hit = sorted(r for r, v in rows.items() if v == verdict)
        if hit:
            found[deal] = hit
    return found


def by_deal(result):
    """{deal_id: {row_id: verdict}} from a Result's claims."""
    table = {}
    for claim in result["claims"]:
        deal_id, _, row_id = claim["id"].rpartition("::")
        table.setdefault(deal_id, {})[row_id] = claim["verdict"]
    return table


def _count(value):
    """A count as the viewer reads one (`Number.isSafeInteger`): a JSON number with a whole value inside
    +-(2**53 - 1), 2.0 and 2e0 included. A bool is not a number there, though Python's True == 1."""
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return None
    if abs(value) > 2**53 - 1 or isinstance(value, float) and not value.is_integer():
        return None  # the range first: a 310-digit int cannot go through float() (OverflowError); inf and nan fail it
    return value


def backfill_only(result):
    """Whether the Result rests on backfill alone, as capsule-viewer's `backfillOnly` (ts/src/core-strip.ts)
    reads it and its shared vectors (vectors/skills/backfill-only/cases.json) pin: at least one record, and
    every source in `coverage_report.requirements[].sources[]` has contemporaneous_count 0 and backfilled_count
    equal to record_count, a whole non-negative number. Anything else, a malformed shape included and a missing
    report (a Result with a sale of unknown provenance carries none), is not."""
    report = result.get("coverage_report") if isinstance(result, dict) else None
    requirements = report.get("requirements") if isinstance(report, dict) else None
    if not isinstance(requirements, list):
        return False
    records = 0
    for requirement in requirements:
        if not isinstance(requirement, dict):
            return False
        sources = requirement.get("sources")
        if sources is None and "sources" not in requirement:
            continue
        if not isinstance(sources, list):
            return False
        for source in sources:
            if not isinstance(source, dict):
                return False
            live, back, total = (_count(source.get(k)) for k in
                                 ("contemporaneous_count", "backfilled_count", "record_count"))
            if live != 0 or total is None or total < 0 or back != total:
                return False
            records += total
    return records > 0


# The viewer's own sentence, `front.agg.imported` (report/viewer/ts/src/wording/contract-report-generic.en.json), qualification included;
# BackfillOnlyVectors.test_imported_banner_is_the_viewers_sentence keeps the two equal.
IMPORTED = ("Imported: the records behind this result were all backfilled after the fact; none was recorded at the time. "
            "Other records may exist that this result does not cover.")


# The sentence pages carried before it took the viewer's qualification: `terms verify` still accepts such a page.
# So `terms verify` does not protect this sentence: deleting the qualification from a new page still verifies, because the embedded
# Result is unchanged and earlier pages must keep verifying. Do not rely on `verify` to keep the qualification on a page.
IMPORTED_BEFORE = "Imported: the records behind this result were all backfilled after the fact; none was recorded at the time."


def page_html(result, raw, imported_text=IMPORTED, saveable=True):
    """`saveable=False` draws the page released versions wrote, with no way to save the record: `terms verify`
    accepts such a page too."""
    pack = result["x-pack"]
    met, total = came_through(result)
    table = by_deal(result)
    rehearsal = bool(result.get("x-rehearsal"))
    rows = pack["rows"]
    esc = html.escape
    counts = []
    for r in rows:
        v = [table[d][r["id"]] for d in table]
        counts.append((r, v.count("met"), v.count("not_met"), v.count("not_evaluable")))
    misses = [(d, r) for d in table for r in rows if table[d][r["id"]] == "not_met"]
    cells = "".join(
        f"<tr><td>{esc(r['statement'])}</td><td>{m}</td><td>{n}</td><td>{u}</td></tr>" for r, m, n, u in counts)
    missed = "".join(f"<li>{esc(d)}: {esc(r['statement'])}</li>" for d, r in misses) or "<li>none</li>"
    banner = ('<p id="stamp" class="stamp">REHEARSAL: nothing was switched on; these terms were tried over past sales.</p>'
              if rehearsal else "")
    digest = hashlib.sha256(raw).hexdigest()
    imported = f'<p id="imported" class="stamp">{imported_text}</p>\n' if backfill_only(result) else ""
    if saveable:
        saved = base64.b64encode(raw).decode()
        record_line = (f'The record this page carries is the same bytes as <code>result.json</code>; its SHA-256 is '
                       f'<code id="result-digest">{digest}</code>. <a id="save-record" download="result.json" '
                       f'href="data:application/json;base64,{saved}">Save the record</a>.</p>')
    else:
        record_line = (f'The record below is the same bytes as <code>result.json</code>; its SHA-256 is '
                       f'<code id="result-digest">{digest}</code>.</p>')
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{esc(result['view']['title'])}</title>
<style>body{{font:16px/1.5 system-ui,sans-serif;margin:0 auto;max-width:44rem;padding:1rem 16px}}
.stamp{{background:#fde68a;color:#1f1300;padding:.5rem .75rem;font-weight:600}}
table{{border-collapse:collapse;width:100%}}td,th{{border-bottom:1px solid #8884;padding:.35rem .5rem;text-align:left}}
code{{overflow-wrap:anywhere}}</style></head><body>
{banner}
<h1>{esc(pack['pack_id'])} {esc(pack['pack_version'])}</h1>
<p id="headline" data-came-through="{met}" data-total="{total}"><strong>{met} of {total}</strong> sales came through.</p>
{imported}<table><tr><th>Term</th><th>{wording_base.title('met')}</th><th>{wording_base.title('not_met')}</th><th>{wording_base.title('not_evaluable')}</th></tr>{cells}</table>
<h2>{wording_base.title('not_met')}</h2><ul>{missed}</ul>
<p>Pack digest <code id="pack-digest">{pack['definition_digest']}</code><br>
{record_line}
<script type="application/json" id="terms-result" data-sha256="{digest}" data-rehearsal="{str(rehearsal).lower()}" data-pack-digest="{pack['definition_digest']}">{raw.decode()}</script>
</body></html>
"""


def lint_source(path, engine=None, live_engine=None):
    """(kind, issues) of a pack source of any kind: the schema first, naming each
    field that breaks it, then the kind's own cross-field rules on a source the
    schema accepts (so no rule is reported twice)."""
    text = path.read_text()
    try:
        source = pack_compile.load_source(text)
    except yaml.YAMLError as e:
        return None, [f"cannot read {path}: {e}"]
    kind = pack_schema.kind_of(source)
    issues = pack_schema.schema_issues(source)
    if not issues:
        issues = pack_compile.validate_source(source, path.parent, engine=engine, live_engine=live_engine)
        if admission_pack.is_admission(source):
            issues = admission_pack.text_issues(text) + issues
    return kind, issues


def cmd_lint(args):
    path = pathlib.Path(args.src)
    try:
        kind, issues = lint_source(path)
    except OSError as e:
        return out({"valid": False, "issues": [f"cannot read {args.src}: {e}"]}, 1)
    if getattr(args, "deploy", False) and not issues:
        # what `publish --deploy` would refuse, said before anything is published (evidencebook#2152)
        if kind != "deal":
            issues = [f"{args.src} is a {kind} pack: only a deal terms pack is deployed"]
        else:
            source = pack_compile.load_source(path.read_text())
            issues = deploy_issues(source, workspace_of(args, create=False), deal_pack.compiled(source)["definition_digest"])
    return out({"valid": not issues, "kind": kind, "issues": issues}, 0 if not issues else 1)


UNRUN = 3  # `terms test`: nothing failed, but some case did not run
MIN_COMMIT_PREFIX = 7


def cmd_test(args):
    """Lint, then run the two cases (met, not met) of every row, on any kind."""
    path = pathlib.Path(args.src)
    try:
        kind, issues = lint_source(path, args.engine, args.live_engine)
    except OSError as e:
        return out({"passed": False, "issues": [f"cannot read {args.src}: {e}"]}, 1)
    # A loader that could not run refused nothing: the cases below then report themselves not run (exit 3).
    if any(not isinstance(i, live_pack.EngineMissing) for i in issues):
        return out({"passed": False, "kind": kind, "issues": issues}, 1)
    if kind == "deal":
        return test_deal(load_pack(args.src), path, args.judge)
    if kind == "disclosure":
        return out({"passed": False, "kind": kind,
                    "issues": ["a disclosure pack has no rows to run cases on; `terms lint` is its check"]}, 1)
    source = pack_compile.load_source(path.read_text())
    cases, issues = two_case.read_cases(path, source)
    if issues:
        return out({"passed": False, "kind": kind, "issues": issues}, 1)
    if args.engine_commit is not None and len(args.engine_commit) < MIN_COMMIT_PREFIX:
        return out({"passed": False, "kind": kind, "issues": [
            f"--engine-commit needs at least {MIN_COMMIT_PREFIX} characters of the commit; {args.engine_commit!r} could match any engine"]}, 1)
    rows = case_eval.run(kind, source, cases, args.engine, args.engine_commit, live_engine=args.live_engine, src=path, judge=args.judge)
    failed = any(r["evaluated"] and not r["passed"] for r in rows)
    unrun = sum(r["evaluated"] is False for r in rows)
    # `passed` is true only when every row ran and passed; a row that was not run is not a pass, so
    # `null` says "not known", and the exit code is UNRUN (3), never 0, which a script reads as a pass.
    passed = False if failed else (None if unrun else True)
    ran = [r for r in rows if r["evaluated"]]
    return out({"passed": passed, "fixtures_valid": True, "kind": kind, "cases": len(cases),
                "evaluated": 2 * len(ran), "not_evaluated": len(cases) - 2 * len(ran), "rows": rows},
               1 if failed else UNRUN if unrun else 0)


def test_deal(source, src=None, judge=None):
    """Every recomputed row's two cases, and every judged row's labelled sales (run only with --judge live)."""
    results, failed, unrun, executed = [], False, 0, 0
    for row in source["rows"]:
        if row["tier"] == "judged":
            continue
        name, arg = transaction.parse_check(row["check"])
        met_case, miss_case = transaction.CASES[name](arg)
        fold, _ = transaction.row_check(row)
        got = (fold(met_case, arg), fold(miss_case, arg))
        ok = got == ("met", "not_met")
        failed |= not ok
        executed += 2
        results.append({"row": row["id"], "check": row["check"], "passed": ok,
                        "met_case": got[0], "miss_case": got[1], "evaluated": True})
    if any(r["tier"] == "judged" for r in source["rows"]):
        cases, issues = two_case.read_labeled(src, source)
        if issues:
            return out({"passed": False, "kind": "deal", "issues": issues}, 1)
        for report in case_eval.run_labeled(source, cases, os.environ, consent=judge == "live"):
            results.append(report)
            executed += report["executed"]
            if report["evaluated"]:
                failed |= not report["passed"]
            else:
                unrun += 1
    passed = False if failed else (None if unrun else True)
    return out({"passed": passed, "kind": "deal", "executed": executed, "rows": results},
               1 if failed else UNRUN if unrun else 0)


PACK_FILES = ("pack-source.yaml", "census.json", "candidates.json", "readiness.json", "workspace.json", "history.jsonl")


def refresh_readiness(src, sales=None, ws=None):
    """Rewrite readiness.json beside a pack `terms init` made (the folder holds census.json). `sales`,
    when a verb has just read them, replace the census. A folder without census.json is not a workspace
    pack and is not touched; with `ws`, neither is a folder outside it. A pack that does not lint has no
    table (lint says why), and the last table stays."""
    path = pathlib.Path(src).resolve()
    folder = path.parent
    if not (folder / "census.json").is_file():
        return None
    if ws is not None:
        inside(ws, folder)
    for name in ("census.json", "readiness.json"):
        if (folder / name).is_symlink():
            raise TermsError(f"{folder / name} is a link; refusing to write through it")
    source = rated_source(path)
    if sales is not None:
        (folder / "census.json").write_text(json.dumps(readiness.census(sales), indent=2) + "\n")
    table = readiness_table(folder, source)
    (folder / "readiness.json").write_text(json.dumps(table, indent=2) + "\n")
    return table


def rated_source(path):
    """The pack source at `path`, which must lint: the table never rates a row the checker would refuse."""
    try:
        kind, issues = lint_source(path)
        source = pack_compile.load_source(path.read_text())
    except (OSError, yaml.YAMLError) as e:
        raise TermsError(f"cannot read {path}: {e}")
    if issues or kind != "deal":
        raise TermsError(f"{path} does not lint as a deal pack, so it has no readiness: " + ("; ".join(issues) or f"kind {kind}"))
    return source


def refresh_or_say(src, sales=None, ws=None):
    """refresh_readiness after a verb has printed its answer: a failure goes to stderr, never into the
    verb's JSON or its exit code."""
    try:
        refresh_readiness(src, sales, ws)
    except (TermsError, OSError, ValueError) as e:
        print(f"terms: readiness.json not refreshed: {e}", file=sys.stderr)


def readiness_table(folder, source):
    try:
        census_doc = readiness.read_json(folder / "census.json", {"records": 0, "fields": []})
        candidates = readiness.read_json(folder / "candidates.json", [])
        labels = readiness.read_json(folder / "labels.json", {})
    except ValueError as e:
        raise TermsError(f"a file beside the pack is not JSON: {e}")
    if not (isinstance(census_doc, dict) and isinstance(census_doc.get("fields"), list)):
        raise TermsError(f"{folder / 'census.json'} is not a field census")
    if not isinstance(candidates, list) or not all(isinstance(c, dict) and {"id", "statement", "tier", "reads", "side"} <= set(c) for c in candidates):
        raise TermsError(f"{folder / 'candidates.json'} is not a list of candidate terms (id, statement, tier, reads, side)")
    if not isinstance(labels, dict):
        raise TermsError(f"{folder / 'labels.json'} is not a map of term id to labelled sales")
    try:
        return readiness.readiness(source, census_doc, candidates, labels)
    except (KeyError, TypeError, AttributeError, ValueError) as e:
        # valid JSON of the wrong shape, anywhere inside: one refusal, never a traceback
        raise TermsError(f"a file beside the pack (census.json, candidates.json or labels.json) has the wrong shape: {type(e).__name__} {e}")


def cmd_readiness(args):
    path = pathlib.Path(args.src).resolve()
    if not (path.parent / "census.json").is_file():
        raise TermsError(f"no field census beside {args.src}: start the pack with `terms init`")
    try:
        return out(refresh_readiness(path))
    except OSError as e:
        raise TermsError(str(e))


def cmd_init(args):
    if not re.fullmatch(r"[a-z][a-z0-9_-]*", args.pack_id):
        raise TermsError("--pack-id must be lowercase letters, digits, - and _")
    sales = load_sales(args)
    ws = workspace_of(args)
    folder = inside(ws, ws / "packs" / args.pack_id)
    taken = [n for n in PACK_FILES if (folder / n).exists() or (folder / n).is_symlink()]
    if taken:
        raise TermsError(f"{folder} already holds {', '.join(taken)}: edit it, then `terms readiness` (init never overwrites)")
    folder.mkdir(parents=True, exist_ok=True)
    source = {"scope": {"kind": "deal"}, "pack_id": args.pack_id, "pack_version": "0.1.0",
              "title": args.title or f"{args.pack_id} terms",
              "statement": "A sale came through when it met every row of these terms.",
              "evaluator": "transaction", "rows": [dict(r, proves=list(r["proves"])) for r in readiness.PROPOSED_ROWS]}
    issues = lint_issues(source)
    if issues:
        raise TermsError("the proposed pack does not lint: " + "; ".join(issues))
    census_doc = readiness.census(sales)
    ref = wsm.dataset_ref(args, sales, ws)  # may refuse (data JCS cannot digest): before anything is written
    (folder / "pack-source.yaml").write_text(yaml.safe_dump(source, sort_keys=False, width=100), encoding="utf-8")
    (folder / "census.json").write_text(json.dumps(census_doc, indent=2) + "\n")
    (folder / "candidates.json").write_text(json.dumps(readiness.propose_candidates(), indent=2) + "\n")
    table = readiness_table(folder, source)
    (folder / "readiness.json").write_text(json.dumps(table, indent=2) + "\n")
    wsm.save_state(folder, {"pack_id": args.pack_id, "dataset": ref, "last_run": None})
    return out({"pack": str(folder / "pack-source.yaml"), "census": str(folder / "census.json"),
                "readiness": str(folder / "readiness.json"), "records": census_doc["records"],
                "fields": len(census_doc["fields"]), "counts": table["counts"], "terms": table["terms"]})


def next_run_dir(ws, pack_id):
    base = inside(ws, ws / "runs" / pack_id)
    base.mkdir(parents=True, exist_ok=True)
    n = 1 + max([int(p.name) for p in base.iterdir() if p.name.isdigit()] or [0])
    run = base / f"{n:03d}"
    run.mkdir()
    return run


def cmd_run(args):
    source = load_pack(args.src)
    ws = workspace_of(args)
    stored_dataset(args, ws, source["pack_id"])
    deals = load_sales(args)
    generated_at = args.generated_at or datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    judged, record = judge_rows(args, source, deals)
    result = build_result(source, deals, generated_at, args.dry_run, judged)
    raw = result_bytes(result)
    run = next_run_dir(ws, source["pack_id"])
    (run / "result.json").write_bytes(raw)
    asks = evidence_requests(source, record)
    if record is not None:
        # Not sealed: which model judged this rehearsal is a local record beside the run, read by `compare`.
        (run / JUDGE_FILE).write_text(json.dumps(record, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    if asks:
        (run / "asks.json").write_text(json.dumps(asks, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    (run / "report.html").write_text(page_html(result, raw), encoding="utf-8")
    plan, dataset = dataset_plan.build(result["x-pack"]["sales"])  # the documents plan_ref and dataset_ref name
    (run / "plan.json").write_bytes(dataset_plan.canonical_bytes(plan))
    (run / "dataset.json").write_bytes(dataset_plan.canonical_bytes(dataset))
    met, total = came_through(result)
    folder = inside(ws, ws / "packs" / source["pack_id"])
    folder.mkdir(parents=True, exist_ok=True)
    rel = run.relative_to(ws).as_posix()  # relative, so the folder can move or be mounted elsewhere
    digest = result["x-pack"]["definition_digest"]
    if args.dry_run:
        # a workspace from before `real_runs`: its history's real run is about to be replaced by this rehearsal
        before = next((e for e in wsm.history(folder) if e["digest"] == digest), None)
        if before and before.get("run") and not before.get("rehearsal"):
            old_state = wsm.state(folder)
            old_state.setdefault("real_runs", {}).setdefault(digest, before["run"])
            wsm.save_state(folder, old_state)
    wsm.record(folder, args.src, result["x-pack"]["definition_digest"], source["pack_version"], generated_at,
               run=rel, rehearsal=args.dry_run)
    st = wsm.state(folder)
    ref = wsm.dataset_ref(args, deals, ws) or st.get("dataset")
    changed = bool(st.get("dataset")) and st["dataset"].get("sales_digest") != ref.get("sales_digest")
    st.update(pack_id=source["pack_id"], dataset=ref,
              last_run={"run": rel, "digest": result["x-pack"]["definition_digest"], "at": generated_at})
    if not args.dry_run:
        # history keeps one run per digest, and a later rehearsal replaces it: the model capture a deploy needs
        # is the latest real one
        st.setdefault("real_runs", {})[result["x-pack"]["definition_digest"]] = rel
    wsm.save_state(folder, st)
    refresh_or_say(args.src, deals, ws)
    return out({"dataset_changed": changed, "run": str(run), "result": str(run / "result.json"), "page": str(run / "report.html"),
                "rehearsal": bool(args.dry_run), "came_through": met, "sales": total,
                "missed": undecided_or_missed(result, "not_met"),
                "could_not_decide": undecided_or_missed(result, "not_evaluable"),
                "pack_digest": result["x-pack"]["definition_digest"],
                "result_sha256": hashlib.sha256(raw).hexdigest(),
                **({"judge": record} if record is not None else {}), **({"asks": asks} if asks else {})})


JUDGE_FILE = "judge.json"


def judge_rows(args, source, deals):
    """(verdicts, record) of the pack's judged rows. Before any call is made the plan is said on stderr: how many
    sales go to the model, how many calls, about how long. Without --judge live nothing is sent."""
    consent = args.judge == "live"
    plan = case_eval.judge_plan(source, deals, args.all_sales)
    ready = bool(os.environ.get("TYPESAFE_API_KEY") or os.environ.get("OPENROUTER_API_KEY"))
    if plan["judged_rows"] and consent and ready:
        print(f"terms: sending {plan['sales_sent']} of {plan['sales_total']} sales to the judge: "
              f"{plan['calls']} model calls, about {plan['about_seconds']} seconds", file=sys.stderr)
    elif plan["judged_rows"] and consent:
        print("terms: no sale is sent: the judge has no key (TYPESAFE_API_KEY, or OPENROUTER_API_KEY)", file=sys.stderr)
    return case_eval.judge_deal_rows(source, deals, os.environ, consent=consent, everything=args.all_sales)


def evidence_requests(source, record):
    """The Evidence Requests a judged row asks for (`ask:`): one per sale whose row the judge itself answered
    not_evaluable, to the counterparty. A sale never sent to the judge (no consent, not in the sample, no key, a
    failed call), a row that decided and a row that names no ask produce none."""
    rows = {r["id"]: r for r in source["rows"] if r["tier"] == "judged"}
    found = []
    for deal_id, row_id in sorted((record or {}).get("undecided", [])):
        ask = case_eval.ask_for(rows[row_id], "not_evaluable", deal_id, "counterparty")
        if ask:
            found.append(ask)
    return found


_SCRIPT = re.compile(r'<script type="application/json" id="terms-result" data-sha256="([0-9a-f]{64})" '
                     r'data-rehearsal="(true|false)" data-pack-digest="([0-9a-f]{64})">(.*?)</script>', re.S)


def cited_documents(result, folder):
    """Issues with plan_ref and dataset_ref, which a verifier can rebuild from the Result's own
    x-pack.sales (compiler/studio/dataset_plan.py), and with plan.json and dataset.json beside the
    page, which are optional: one that is there must be the canonical bytes of that rebuild. A
    Result with neither ref (made before they were set) has nothing to check."""
    if "plan_ref" not in result and "dataset_ref" not in result:
        return []
    try:
        plan, dataset = dataset_plan.build(result["x-pack"]["sales"])
    except (KeyError, TypeError, AttributeError, ValueError):
        return ["the Result's plan_ref and dataset_ref cannot be rebuilt: x-pack.sales is not a table of sale digests"]
    issues = []
    for member, document in (("plan_ref", plan), ("dataset_ref", dataset)):
        if result.get(member) != dataset_plan.digest_ref(dataset_plan.digest_of(document)):
            issues.append(f"the Result's {member} is not the digest of the {member[:-4]} its x-pack.sales select")
    for name, document in (("plan.json", plan), ("dataset.json", dataset)):
        try:
            path = folder / name
            if path.exists() and path.read_bytes() != dataset_plan.canonical_bytes(document):
                issues.append(f"{name} beside the page is not the document the Result's sales give")
        except OSError as e:
            issues.append(f"cannot read {name} beside the page: {e}")
    return issues


def cmd_verify(args):
    page = pathlib.Path(args.page)
    try:
        text = page.read_text(encoding="utf-8")
    except OSError as e:
        return out({"verified": False, "issues": [f"cannot read {args.page}: {e}"]}, 1)
    m = _SCRIPT.search(text)
    if not m and studio_view.snapshot(text) is not None:
        return verify_studio(text)
    if not m:
        return out({"verified": False, "issues": ["the page carries no terms-result record"]}, 1)
    declared, rehearsal, pack_digest, body = m.groups()
    raw = body.encode()
    issues = []
    if hashlib.sha256(raw).hexdigest() != declared:
        issues.append("the embedded record does not match the digest the page states")
    try:
        result = json.loads(raw)
        met, total = came_through(result)
    except (ValueError, KeyError, TypeError, AttributeError, result_v0.RollupError) as e:
        return out({"verified": False, "issues": issues + [f"the embedded record is not a Result: {e}"]}, 1)
    try:
        edited = not issues and text != page_html(result, raw) and text not in (
            page_html(result, raw, sentence, saveable=False) for sentence in (IMPORTED, IMPORTED_BEFORE))
    except (KeyError, TypeError, AttributeError):
        return out({"verified": False, "issues": issues + ["the embedded record is not a terms Result"]}, 1)
    if edited:
        issues.append("the page is not what the embedded record draws: it was edited")
    sibling = page.with_name("result.json")
    if sibling.exists() and sibling.read_bytes() != raw:
        issues.append("result.json beside the page is not the same bytes")
    issues += cited_documents(result, page.parent)
    return out({"verified": not issues, "issues": issues, "came_through": met, "sales": total,
                "rehearsal": bool(result.get("x-rehearsal")), "pack_digest": pack_digest,
                "result_sha256": declared}, 1 if issues else 0)


def verify_studio(text):
    """A Studio page checks against itself and nothing more: its embedded input against the digest it prints."""
    declared, actual, view = studio_view.snapshot(text)
    issues = [] if declared == actual else ["the embedded studio input does not match the digest the page states"]
    if view is None:
        issues.append("the embedded studio input is not a JSON object")
    return out({"verified": not issues, "scope": "snapshot", "issues": issues,
                "note": "checks the snapshot only: the page's own embedded input against its printed digest. "
                        "The workspace files it was made from are not sealed evidence, and no report page was checked.",
                "active": (view or {}).get("active"), "snapshot_sha256": declared}, 1 if issues else 0)


def result_path(arg, ws=None):
    path = pathlib.Path(arg)
    if ws is not None and not path.is_absolute() and (ws / path).exists():
        path = ws / path  # a run as `history` prints it, relative to the workspace
    elif ws is not None and not path.exists():
        path = wsm.run_of_digest(ws, arg)
    if path.is_dir():
        path = path / "result.json"
    return path


def judge_of(arg, ws=None):
    """What judged a run: the (model, route, instruction template) its judge.json beside the result names, or None
    for a run with no judge record (a run with no judged row, or one that sent nothing to a model)."""
    try:
        record = json.loads((result_path(arg, ws).parent / JUDGE_FILE).read_text())
    except (OSError, ValueError):
        return None
    if not record.get("sent"):
        return None
    return {k: record.get(k) for k in ("model_id", "model", "route", "instruction_template_digest")}


def judged_answers(arg, ws=None):
    """{row id: the sales the judge answered for it} of a run (its judge.json); empty for a run with no record. A
    sale that was never sent, or whose call failed, is not in it: nothing was judged there."""
    try:
        record = json.loads((result_path(arg, ws).parent / JUDGE_FILE).read_text())
    except (OSError, ValueError):
        return {}
    found = {}
    for deal_id, row_id in record.get("answered") or []:
        found.setdefault(row_id, set()).add(deal_id)
    return found


def read_result(arg, ws=None):
    path = result_path(arg, ws)
    try:
        result = json.loads(path.read_text())
        result["x-pack"]["rows"]
    except (OSError, ValueError, KeyError) as e:
        raise TermsError(f"{arg} is not a terms Result: {e}")
    return result


def cmd_compare(args):
    ws = workspace_of(args, create=False)
    a, b = read_result(args.a, ws), read_result(args.b, ws)
    ta, tb = by_deal(a), by_deal(b)
    if set(ta) != set(tb):
        raise TermsError("the two runs are over different sales; compare runs over the same sales")
    sales_a, sales_b = a["x-pack"].get("sales"), b["x-pack"].get("sales")
    if not isinstance(sales_a, dict) or not isinstance(sales_b, dict) or set(sales_a) != set(ta):
        raise TermsError("a run does not record its sales' digests; run both again, then compare")
    if sales_a != sales_b:
        raise TermsError("the two runs read different records for the same sales; compare runs over the same records")
    rows_a = {r["id"]: r for r in a["x-pack"]["rows"]}
    rows_b = {r["id"]: r for r in b["x-pack"]["rows"]}
    common = [r for r in rows_a if r in rows_b]
    rows, lines = [], []
    said_a, said_b = judged_answers(args.a, ws), judged_answers(args.b, ws)
    for rid in common:
        # A judged row counts only the sales its judge answered; a recomputed row counts every sale. Each side
        # says its own, so a row that changed tier is still compared where both sides decided it. A bigger sample
        # or a failed call would otherwise show an improvement or a regression that is only coverage.
        judged_a, judged_b = rows_a[rid].get("tier") == "judged", rows_b[rid].get("tier") == "judged"
        cover_a = said_a.get(rid, set()) if judged_a else set(ta)
        cover_b = said_b.get(rid, set()) if judged_b else set(tb)
        over = sorted(set(ta) & cover_a & cover_b)
        improved = sum(1 for d in over if tb[d][rid] == "met" and ta[d][rid] != "met")
        regressed = sum(1 for d in over if ta[d][rid] == "met" and tb[d][rid] != "met")
        ties = len(over) - improved - regressed
        kind = ("Incomparable" if not over else "Tradeoff" if improved and regressed else "Improvement" if improved else
                "Regression" if regressed else "Tie")
        changed = rows_a[rid]["row_digest"] != rows_b[rid]["row_digest"]
        entry = {"row": rid, "result": kind, "improved": improved, "regressed": regressed, "tied": ties,
                 "row_changed": changed}
        line = f"{rid}: {kind} ({improved} improved, {regressed} regressed, {ties} ties)"
        if judged_a or judged_b:
            entry["judged_sales"] = {"before": len(cover_a), "after": len(cover_b), "compared": len(over)}
            line += f", compared on {len(over)} sales both runs covered ({len(cover_a)} before, {len(cover_b)} after)"
        rows.append(entry)
        lines.append(line + (", row reworded or changed" if changed else ""))
    added, removed = sorted(set(rows_b) - set(rows_a)), sorted(set(rows_a) - set(rows_b))
    same_rows = not added and not removed
    (ma, na), (mb, nb) = came_through(a), came_through(b)
    ja, jb = judge_of(args.a, ws), judge_of(args.b, ws)
    judge_changed = ja != jb
    if judge_changed:
        # Said before any row difference: a judged row that moved may have moved because the model did, not the term.
        said = lambda j: j and f"{j.get('model') or j['model_id']} via {j.get('route') or 'unknown route'}"  # noqa: E731
        lines.insert(0, f"judge changed: {said(ja)} before, {said(jb)} after; "
                        "a judged row that differs may differ because of the model, not the term")
    lines.append(f"sales that came through: {ma} of {na} before, {mb} of {nb} after")
    return out({
        "judge_changed": judge_changed, "judge_before": ja, "judge_after": jb,
        "same_rows": same_rows, "rows_added": added, "rows_removed": removed, "rows": rows,
        "before": {"pack_digest": a["x-pack"]["definition_digest"], "came_through": ma, "sales": na,
                   "rehearsal": bool(a.get("x-rehearsal"))},
        "after": {"pack_digest": b["x-pack"]["definition_digest"], "came_through": mb, "sales": nb,
                  "rehearsal": bool(b.get("x-rehearsal"))},
        "summary": lines})


def install_verb():
    """The verb of the installed capsulectl that pins a rules checker file with no protocol: its deal plugin's own
    `deal pin` where it has one (a build from main, whose `profile update` refuses such a file, capsule-cli#838),
    else `profile update`, which a published release takes (evidencebook-skills#1223). Asking for help writes nothing;
    with no capsulectl to ask, the release's verb."""
    try:
        done = subprocess.run(["capsulectl", "deal", "pin", "--help"], capture_output=True, text=True, timeout=30,
                              stdin=subprocess.DEVNULL, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return ["profile", "update"]
    return ["deal", "pin"] if "--rules-checker" in done.stdout else ["profile", "update"]


CHECKER = pathlib.Path(__file__).resolve().parent / "terms-checker"


def user_plugin_root():
    """capsulectl's per-user trusted plugin root, the only one a person can write without a system step.
    A CAPSULECTL_PLUGIN_ROOTS that leaves it out replaces the default roots, so a checker copied there is refused
    when pinned: say so before anything is printed (evidencebook-skills#1224)."""
    root = pathlib.Path.home() / ".local" / "lib" / "capsulectl" / "plugins"
    roots = os.environ.get("CAPSULECTL_PLUGIN_ROOTS")
    # capsulectl makes each root absolute (cleaning `..` as text) and then follows its links; the same order here
    def settled(path):
        return os.path.realpath(os.path.abspath(path))
    if roots and settled(root) not in [settled(r) for r in roots.split(os.pathsep) if r]:
        raise TermsError(f"CAPSULECTL_PLUGIN_ROOTS ({roots}) leaves out {root}, the root the checker is installed "
                         "into; unset it, or add that folder to it, and publish again")
    return root


def rules_checker_pin(source, compiled_path, digest, checker):
    """The pin file `--rules-checker` reads (:func:`install_verb`). `command` names `checker`, where the install
    command puts it. `kind` is the pack's own scope.kind, never assumed: capsulectl shares a pin with the
    counterparty only when it states "deal"."""
    return {"command": [str(checker), str(compiled_path.resolve())],
            "timeout": "10s", "definition_digest": digest, "kind": source["scope"]["kind"]}


def write_new(path, data, mode):
    """`path` holds `data`: written to a file of its own in the same folder (so two publishes never share one) and
    renamed over `path`, so a name that is a hard link to a file elsewhere is never written through."""
    fd, name = tempfile.mkstemp(dir=path.parent, prefix=path.name + ".")
    try:
        with os.fdopen(fd, "wb") as handle:
            handle.write(data)
            os.fchmod(handle.fileno(), mode)
        os.replace(name, path)
    except BaseException:
        pathlib.Path(name).unlink(missing_ok=True)
        raise


def cmd_publish(args):
    source = load_pack(args.src)
    ws = workspace_of(args)
    root = user_plugin_root()
    compiled = deal_pack.compiled(source)
    if args.deploy:
        # Refused before anything is written: a deploy that cannot go on the record changes nothing.
        if not args.authorship:
            raise TermsError("--deploy needs --authorship human, model or both: who wrote the terms the record states")
        if (args.authorship == "human") == bool(args.model):
            raise TermsError("--model names the writing model and goes with --authorship model or both, which need it")
        problems = deploy_issues(source, ws, compiled["definition_digest"])
        if problems:
            raise TermsError("; ".join(problems))
    elif args.authorship or args.yes or args.model:
        raise TermsError("--authorship, --model and --yes go with --deploy")
    dest = inside(ws, ws / "published" / source["pack_id"] / compiled["definition_digest"][:12])
    dest.mkdir(parents=True, exist_ok=True)
    # capsulectl runs a checker only from a trusted plugin root, and pins it by its bytes: the checker is copied
    # here, and the printed `install` copies this file to a path named by its own SHA-256. The copy and the pin
    # file carry that digest too, so a later publish with another checker never rewrites what an earlier printed
    # command refers to.
    checker_bytes = CHECKER.read_bytes()
    checker_digest = hashlib.sha256(checker_bytes).hexdigest()
    copy = dest / f"terms-checker-{checker_digest}"
    # every link is refused before anything is written, so a refused publish changes nothing (the pin's path below
    # resolves compiled.json, which a link loop would turn into a traceback, so these come first)
    for name in (dest / "compiled.json", dest / "pack-source.yaml", copy):
        if name.is_symlink():
            raise TermsError(f"{name} is a link; refusing to write through it")
    installed = root / f"terms-checker-{checker_digest}"
    pin = rules_checker_pin(source, dest / "compiled.json", compiled["definition_digest"], installed)
    pin_bytes = (json.dumps(pin, indent=2) + "\n").encode()
    # the pin file is named by its own bytes: it states the folder the checker goes to, so a publish with another
    # home never rewrites the pin an earlier printed line reads
    pin_path = dest / f"rules-checker-{hashlib.sha256(pin_bytes).hexdigest()}.json"
    if pin_path.is_symlink():
        raise TermsError(f"{pin_path} is a link; refusing to write through it")
    (dest / "compiled.json").write_text(json.dumps(compiled, indent=2) + "\n", encoding="utf-8")
    shutil.copyfile(args.src, dest / "pack-source.yaml")
    write_new(copy, checker_bytes, 0o755)
    write_new(pin_path, pin_bytes, 0o644)
    folder = inside(ws, ws / "packs" / source["pack_id"])
    folder.mkdir(parents=True, exist_ok=True)
    wsm.record(folder, args.src, compiled["definition_digest"], source["pack_version"],
               wsm.now_utc().strftime("%Y-%m-%dT%H:%M:%SZ"), published=dest.relative_to(ws).as_posix())
    # One line, each step only when the one before succeeded: the person (or the agent, after the seller's yes)
    # runs it; it is the only write outside the workspace.
    steps = install_steps(root, copy, installed, pin_path, args.profile)
    if args.deploy:
        return deploy(args, ws, source, compiled, dest, steps,
                      {"published": dest.relative_to(ws).as_posix(), "root": str(root), "copy": str(copy),
                       "installed": str(installed), "pin": str(pin_path), "checker_sha256": checker_digest})
    return out({"pack_id": source["pack_id"], "pack_version": source["pack_version"],
                "definition_digest": compiled["definition_digest"], "published": str(dest),
                "compiled": str(dest / "compiled.json"), "rules_checker_pin": str(pin_path), "checker": str(copy),
                "in_force": False, "install": " && ".join(shlex.join(step) for step in steps)})


AUTHORSHIPS = ("human", "model", "both")


def install_steps(root, copy, installed, pin_path, profile):
    """The commands that put a published checker in force; each runs only when the one before succeeded. Installing
    is the only write outside the workspace, and the pin is the user's policy: a person (or the agent, after the
    user's yes) runs them."""
    return [["install", "-d", "-m", "755", str(root)],
            ["install", "-m", "755", str(copy), str(installed)],
            ["capsulectl", *install_verb(), "--profile", profile, "--rules-checker", str(pin_path)]]


def model_capture(ws, source, digest):
    """What judged the latest real (not rehearsal) run of this pack digest in the workspace: its judge.json's
    model, route and instruction template. None when there is no such run, or it sent nothing to a model."""
    folder = ws / "packs" / source["pack_id"]
    try:
        run = wsm.state(folder).get("real_runs", {}).get(digest)
        if run is None:  # a workspace from before `real_runs`: the history's run, when it was not a rehearsal
            entry = next((e for e in wsm.history(folder) if e["digest"] == digest), None)
            run = entry["run"] if entry and entry.get("run") and not entry.get("rehearsal") else None
        record = json.loads((ws / run / JUDGE_FILE).read_text()) if run else None
    except (wsm.WorkspaceError, OSError, ValueError, AttributeError):
        return None
    if not record:
        return None
    capture = {k: record.get(k) for k in ("model_id", "model", "route", "instruction_template_digest")}
    return capture if record.get("sent") and capture["model_id"] and capture["instruction_template_digest"] else None


def deploy_issues(source, ws, digest):
    """Why this pack cannot be deployed yet: a judged row with no model capture (evidencebook#2152), one issue per
    row. A rehearsal's judge record is not a capture, so nothing is promoted from a rehearsal."""
    judged = [r["id"] for r in source["rows"] if r["tier"] == "judged"]
    if not judged or model_capture(ws, source, digest) is not None:
        return []
    return [f"row {rid} is judged but there is no model capture to deploy it with: `terms run --judge live` the "
            f"pack (not --dry-run) at digest {digest[:12]} first" for rid in judged]


def digest_of(obj):
    return hashlib.sha256(json.dumps(obj, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def run_steps(steps):
    for step in steps:
        try:
            done = subprocess.run(step, capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL, check=False)
        except (OSError, subprocess.TimeoutExpired) as e:
            raise TermsError(f"{shlex.join(step)} did not run: {e}")
        if done.returncode != 0:
            raise TermsError(f"{shlex.join(step)} failed (exit {done.returncode}): {(done.stderr or done.stdout).strip()[:300]}")


def seal(profile, capsule, model=None):
    """Seal one decision with the profile's own key (capsulectl seal: Action State never holds it) and return
    (capsule_id, the record's bytes)."""
    request = {"spec_version": "capsule-seal-request/v1", "capsule": capsule}
    if model:
        request["model"] = model
    with tempfile.TemporaryDirectory() as tmp:
        req, rec = pathlib.Path(tmp, "request.json"), pathlib.Path(tmp, "record.json")
        req.write_text(json.dumps(request))
        try:
            done = subprocess.run(["capsulectl", "seal", "--profile", profile, "--request", str(req), "--output", str(rec)],
                                  capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL, check=False)
        except (OSError, subprocess.TimeoutExpired) as e:
            raise TermsError(f"capsulectl seal did not run: {e}")
        if done.returncode != 0:
            raise TermsError(f"capsulectl seal failed (exit {done.returncode}): {(done.stderr or done.stdout).strip()[:300]}")
        try:
            return json.loads(done.stdout)["capsule_id"], rec.read_bytes()
        except (ValueError, KeyError, OSError) as e:
            raise TermsError(f"capsulectl seal wrote no readable record: {e}")


def read_log(ws, profile):
    """The deploys, rollbacks and switch-offs made on one capsulectl profile, oldest first. The log is per profile
    because the pin is: a profile holds one rules checker, so what is in force is the log's last entry."""
    path = ws / "deploy" / f"{profile}.jsonl"
    try:
        return [json.loads(l) for l in path.read_text(encoding="utf-8").splitlines() if l.strip()]
    except FileNotFoundError:
        return []
    except (OSError, ValueError) as e:
        raise TermsError(f"{path} is not readable: {e}")


def append_log(ws, profile, entry):
    folder = inside(ws, ws / "deploy")
    folder.mkdir(mode=0o700, exist_ok=True)
    folder.chmod(0o700)
    fd = os.open(folder / f"{profile}.jsonl", os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, "a", encoding="utf-8") as handle:
        handle.write(json.dumps(entry, sort_keys=True) + "\n")


def in_force(log):
    """The log's last entry when it is a deploy or a rollback: a switch-off after it leaves nothing in force."""
    return log[-1] if log and log[-1]["event"] != "switch_off" else None


def pin_steps(entry, profile):
    """The one command that pins the checker `entry` installed (its install is already in place)."""
    return install_steps(*(pathlib.Path(entry[k]) for k in ("root", "copy", "installed", "pin")), profile)[2:]


def clear_step(profile):
    return ["capsulectl", *install_verb(), "--profile", profile, "--rules-checker", ""]


def put_back(prior, profile):
    """After a failure past the pin: the earlier checker pinned again, or no pin when there was none."""
    run_steps(pin_steps(prior, profile) if prior else [clear_step(profile)])


def decision(event, pack_id, digest, authorship, references, at):
    """One sealed decision. The Developer is who wrote the terms (`authorship`); the Disposition is always the
    user's own yes, which every deploy, rollback and switch-off waits for (`--yes`)."""
    stamp = at.replace("-", "").replace(":", "")
    return {"ActionID": f"terms-{event}-{pack_id}-{digest[:12]}-{stamp}", "ActionType": "decide",
            "Operator": "terms-pack-studio", "Developer": authorship, "Timestamp": at,
            "Domain": "action", "Provenance": "gate",
            "Disposition": {"Decision": "accept", "Approver": "human", "HumanDisposed": True, "VerdictClass": "executed"},
            "References": [{"Type": "application/json", "DigestAlg": "sha256", "Digest": d, "CitationPurpose": p}
                           for p, d in references]}


def keep_private(ws, pack_id, name, raw):
    """A sealed record or its statement, in the pack's published folder under its own digest, readable by the owner
    only: the deploy history is the owner's book (Steven, 2026-12-19)."""
    folder = inside(ws, ws / "published" / pack_id)
    folder.mkdir(parents=True, exist_ok=True)
    path = folder / f"{name}-{hashlib.sha256(raw).hexdigest()[:12]}.json"
    write_new(path, raw, 0o600)
    return path


ERC8004_OFFER = ("Your node's own ERC-8004 entry could list this pack's digest; `terms` writes no listing, so "
                 "nothing was changed there.")


def sealed_change(args, ws, prior, event, pack_id, digest, authorship, refs, model, after, statement=None):
    """Seal the decision and keep it, with `after` (the log entry's own fields); any failure past the pin puts the
    earlier pin back, so the log and the profile never disagree. `statement` (when given) is built from the time and
    written before the log line: a record without the statement it cites is not verifiable."""
    at = wsm.now_utc().strftime("%Y-%m-%dT%H:%M:%SZ")
    kept = []
    try:
        capsule_id, raw = seal(args.profile, decision(event, pack_id, digest, authorship, refs(at), at), model)
        record = keep_private(ws, pack_id, event, raw)
        kept.append(record)
        if statement is not None:
            kept.append(keep_private(ws, pack_id, f"{event}-statement", statement(at)))
            after = {**after, "statement": kept[-1].name}
        append_log(ws, args.profile, {"event": event.replace("-", "_"), "pack_id": pack_id, "digest": digest, "at": at,
                                      "capsule_id": capsule_id, "record": record.name, "authorship": authorship, **after})
    except (TermsError, OSError) as e:
        left = []
        for path in kept:  # a record of a change that did not happen is not left behind
            try:
                path.unlink(missing_ok=True)
            except OSError as gone:
                left.append(f"{path} ({gone})")  # the pin is put back below regardless
        try:
            put_back(prior, args.profile)
            said = "the earlier pin was put back" if prior else "the pin was cleared"
        except TermsError as again:
            said = f"the pin could not be put back ({again}); run `terms switch-off` or pin by hand"
        raise TermsError(f"{e}; {said}; " + ("but these files could not be removed and are not on the record: " + ", ".join(left)
                                             if left else "nothing is on the record"))
    return at, capsule_id, record, after


def statement_bytes(statement):
    return (json.dumps(statement, indent=2, sort_keys=True) + "\n").encode()


def deploy(args, ws, source, compiled, dest, steps, where):
    pack_id, digest = source["pack_id"], compiled["definition_digest"]
    capture = model_capture(ws, source, digest)
    plan = " && ".join(shlex.join(step) for step in steps)
    if not args.yes:
        return out({"pack_id": pack_id, "definition_digest": digest, "deployed": False, "in_force": False, "plan": plan,
                    "next": "run again with --yes to install the checker, put it in force and seal the record"})
    prior = in_force(read_log(ws, args.profile))
    run_steps(steps)
    authorship = {"by": args.authorship, "model": args.model}
    instruments = {"checker_sha256": where["checker_sha256"], "capture": capture}
    judge_pin = source.get("judge")
    # the model the judge reported (OpenRouter's build is not the pinned patch version, case_eval.pinned_judge)
    model = ({"Provider": capture.get("route") or "unknown", "ModelID": capture.get("model") or capture["model_id"]}
             if capture else None)

    def statement(at):
        return {"pack_id": pack_id, "pack_version": source["pack_version"], "definition_digest": digest,
                "judge_pin": judge_pin, "instruments": instruments, "authorship": authorship,
                "previous_digest": prior["digest"] if prior and prior["pack_id"] == pack_id else None, "at": at}

    def refs(at):
        return [("pack_digest", digest), ("judge_pin", digest_of(judge_pin)), ("instruments", digest_of(instruments)),
                ("authorship", digest_of(authorship)), ("method_freeze", digest_of(statement(at)))]

    at, capsule_id, record, kept = sealed_change(args, ws, prior, "deploy", pack_id, digest, args.authorship, refs, model, where,
                                           lambda at: statement_bytes(statement(at)))
    return out({"pack_id": pack_id, "definition_digest": digest, "deployed": True, "in_force": True,
                "capsule_id": capsule_id, "record": str(record), "statement": str(record.with_name(kept["statement"])),
                "authorship": authorship, "model_capture": capture, "erc8004": ERC8004_OFFER})


def live_pin(profile):
    """(checker sha256, definition digests) the profile pins now, read from `capsulectl doctor`, or None when it
    pins no rules checker or the answer cannot be read."""
    try:
        done = subprocess.run(["capsulectl", "doctor", "--profile", profile], capture_output=True, text=True, timeout=60,
                              stdin=subprocess.DEVNULL, check=False)
        checker = json.loads(done.stdout)["profile"]["rules_checker"]
        return checker["sha256"], list(checker.get("definition_digests") or [])
    except (OSError, subprocess.TimeoutExpired, ValueError, KeyError, TypeError):
        return None


def log_state(args):
    """(workspace, pack_id, the profile's log, what is in force on it); the pack must be the one in force."""
    ws = workspace_of(args, create=False)
    source = load_pack(args.src)
    log = read_log(ws, args.profile)
    now = in_force(log)
    if not now:
        raise TermsError(f"nothing is in force on profile {args.profile}")
    if now["pack_id"] != source["pack_id"]:
        raise TermsError(f"profile {args.profile} has {now['pack_id']} in force, not {source['pack_id']}")
    # the log says what a deploy put there; the profile says what is pinned now (a plain install can have replaced it)
    pinned = live_pin(args.profile)
    if pinned is None or pinned[0] != now["checker_sha256"] or pinned[1] != [now["digest"]]:
        raise TermsError(f"profile {args.profile} no longer pins the checker deployed as {now['digest'][:12]}: "
                         "it was changed outside `terms`, so nothing is rolled back or switched off")
    return ws, source["pack_id"], log, now


def published_intact(ws, entry):
    """True when the installed checker, the workspace copy, the pin file and compiled.json are still what the deploy
    wrote: the checker's bytes and the pin file's bytes by their digests, compiled.json by deriving it again from the
    published pack source."""
    try:
        sha = lambda path: hashlib.sha256(pathlib.Path(path).read_bytes()).hexdigest()  # noqa: E731
        folder = ws / entry["published"]
        compiled = deal_pack.compiled(pack_compile.load_source((folder / "pack-source.yaml").read_text()))
        return (sha(entry["copy"]) == sha(entry["installed"]) == entry["checker_sha256"]
                and pathlib.Path(entry["pin"]).name == f"rules-checker-{sha(entry['pin'])}.json"
                and compiled["definition_digest"] == entry["digest"]
                and json.loads((folder / "compiled.json").read_text()) == compiled)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, yaml.YAMLError):
        return False


def cmd_rollback(args):
    """Put the digest that was in force before this one back, and record it."""
    ws, pack_id, log, now = log_state(args)
    earlier = [e for e in log[:log.index(now)] if e["pack_id"] == pack_id and e["event"] in ("deploy", "rollback")
               and e["digest"] != now["digest"]]
    if not earlier:
        raise TermsError(f"{pack_id} has no earlier deployed digest to go back to")
    target = earlier[-1]
    # the logged files are re-read and re-derived: only what the deploy installed and published may go back in force
    if not published_intact(ws, target):
        raise TermsError(f"the published files of {target['digest'][:12]} no longer match what was deployed; publish it again")
    steps = pin_steps(target, args.profile)
    if not args.yes:
        return out({"pack_id": pack_id, "from": now["digest"], "to": target["digest"], "rolled_back": False,
                    "plan": shlex.join(steps[0]), "next": "run again with --yes"})
    run_steps(steps)
    refs = lambda at: [("pack_digest", target["digest"]), ("rolled_back_from", now["digest"]),  # noqa: E731
                       ("previous_record", target["capsule_id"])]
    keep = {k: target[k] for k in ("root", "copy", "installed", "pin", "published", "checker_sha256")}
    _, capsule_id, record, _ = sealed_change(args, ws, now, "rollback", pack_id, target["digest"], target["authorship"], refs, None,
                                          {**keep, "rolled_back_from": now["digest"]})
    return out({"pack_id": pack_id, "rolled_back": True, "in_force": True, "definition_digest": target["digest"],
                "rolled_back_from": now["digest"], "capsule_id": capsule_id, "record": str(record)})


def cmd_switch_off(args):
    """Clear the pin and record that the pack is off. The record stays in the owner's book; Results made before keep
    citing the pack that judged them."""
    ws, pack_id, _, now = log_state(args)
    step = clear_step(args.profile)
    if not args.yes:
        return out({"pack_id": pack_id, "definition_digest": now["digest"], "switched_off": False,
                    "plan": shlex.join(step), "next": "run again with --yes"})
    run_steps([step])
    refs = lambda at: [("pack_digest", now["digest"]), ("switched_off", digest_of({"digest": now["digest"], "at": at}))]  # noqa: E731
    _, capsule_id, record, _ = sealed_change(args, ws, now, "switch-off", pack_id, now["digest"], now["authorship"], refs, None, {})
    return out({"pack_id": pack_id, "switched_off": True, "in_force": False, "definition_digest": now["digest"],
                "capsule_id": capsule_id, "record": str(record)})


def pack_folder(args):
    """(workspace, SRC, the pack's folder): history lives at packs/<pack_id> wherever SRC sits, as `run` writes it."""
    ws = workspace_of(args, create=False)
    path = pathlib.Path(args.src).resolve()
    try:
        pack_id = pack_compile.load_source(path.read_text())["pack_id"]
    except (OSError, yaml.YAMLError, KeyError, TypeError) as e:
        # a source broken by an edit can still be restored when it sits in its own pack folder
        if path.parent.parent == ws / "packs":
            pack_id = path.parent.name
        else:
            raise TermsError(f"cannot read a pack_id from {args.src}: {e}")
    if not isinstance(pack_id, str) or not re.fullmatch(r"[a-z][a-z0-9_-]*", pack_id):
        raise TermsError(f"{args.src} has no usable pack_id")
    return ws, path, inside(ws, ws / "packs" / pack_id)


def cmd_studio(args):
    inside(workspace_of(args, create=False), pathlib.Path(args.src))  # before any read: a link out of the workspace is refused
    ws, path, folder = pack_folder(args)
    try:
        current = deal_pack.compiled(load_pack(path))["definition_digest"]
    except TermsError as e:
        raise TermsError(f"{args.src} does not lint, so the page cannot say what was tried: {e}")
    view = studio_view.build(ws, folder, current)
    viewer = args.viewer or os.environ.get("CAPSULE_VIEWER")
    page = studio_view.render(view, viewer)
    # written whole or not at all (Ctrl-C mid-write leaves the earlier page), links refused
    wsm._write(ws / "studio-view.json", json.dumps(view, indent=2) + "\n")
    wsm._write(ws / "studio.html", page)
    declared = studio_view.snapshot(page)[0]
    return out({"page": str(ws / "studio.html"), "input": str(ws / "studio-view.json"), "active": view["active"],
                "packs": [p["pack_id"] for p in view["packs"]], "snapshot_sha256": declared,
                "note": "a snapshot of workspace files, not sealed evidence; `terms verify` on the page checks the snapshot only"})


def cmd_history(args):
    ws, path, folder = pack_folder(args)
    st = wsm.state(folder)
    table = readiness.read_json(folder / "readiness.json", None)
    return out({"pack": str(path), "workspace": str(ws), "dataset": st.get("dataset"), "last_run": st.get("last_run"),
                "readiness": table["counts"] if isinstance(table, dict) and "counts" in table else None,
                "history": wsm.history(folder)})


def cmd_checkout(args):
    if pathlib.Path(args.src).is_symlink():
        raise TermsError(f"{args.src} is a link; refusing to write through it")
    ws, path, folder = pack_folder(args)
    inside(ws, path)  # the one file checkout overwrites
    try:
        current = deal_pack.compiled(load_pack(args.src))["definition_digest"]
    except TermsError:
        if not args.force:
            raise TermsError(f"{args.src} does not lint, so its changes cannot be told from a recorded digest; pass --force to discard them")
        current = None
    entry = wsm.checkout(folder, path, args.digest, current, args.force)
    refresh_or_say(args.src, None, ws)
    out_ = {"restored": entry["digest"], "version": entry["version"], "pack": str(path), "replaced": current}
    ran = current and any(e["digest"] == current and e.get("run") for e in wsm.history(folder))
    where = f" --workspace {shlex.quote(str(ws))}"
    out_["next"] = f"terms run {shlex.quote(args.src)}{where}" + (
        f", then terms compare {current[:12]} {entry['digest'][:12]}{where}" if ran else "")
    return out(out_)


def cmd_keep_transcript(args):
    ws, path, folder = pack_folder(args)
    folder.mkdir(parents=True, exist_ok=True)
    return out({"kept": str(wsm.keep_transcript(folder, args.file, wsm.now_utc())), "private": True})


def main(argv):
    ap = argparse.ArgumentParser(prog="terms", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("lint", "test", "publish"):
        p = sub.add_parser(name)
        p.add_argument("src")
        if name == "lint":
            p.add_argument("--deploy", action="store_true", help="also refuse what `publish --deploy` would: a judged row with no model capture")
            p.add_argument("--workspace")
        if name == "publish":
            p.add_argument("--workspace")
            p.add_argument("--deploy", action="store_true", help="go on the record: install the checker, put it in force and seal a signed record of the pack, its judge, its instruments and who wrote it")
            p.add_argument("--authorship", choices=AUTHORSHIPS, help="with --deploy: who wrote the terms")
            p.add_argument("--model", help="with --authorship model or both: the model that wrote them, as its provider names it")
            p.add_argument("--yes", action="store_true", help="with --deploy: the user's yes to install and pin (without it only the plan is printed)")
            p.add_argument("--profile", default="deal", help="the capsulectl profile whose checker pin and key are used (default: deal)")
        if name == "test":
            p.add_argument("--engine", help="a capsule-engine binary, to decide admission cases (default: $CAPSULE_ENGINE)")
            p.add_argument("--live-engine", help="the Python CLI capsule-engine-py, to decide live cases (default: $CAPSULE_LIVE_ENGINE)")
            p.add_argument("--judge", choices=["live"], help="run a judged pack's cases through its pinned judge: one paid model call per case "
                           "(a report or conduct row has two, a deal row one per labelled sale; default: not run)")
            p.add_argument("--engine-commit", help=f"refuse an engine not built from this commit (at least {MIN_COMMIT_PREFIX} characters of it)")
    p = sub.add_parser("run")
    p.add_argument("src")
    g = p.add_mutually_exclusive_group()
    g.add_argument("--deals", help="JSON file of sales: a list, or {\"trades\": [...]}; omit all three to reuse the dataset the workspace remembers")
    g.add_argument("--exports", help="directory of `capsulectl deal export` files, one per deal, named <deal id>.json")
    g.add_argument("--store", help="a seller's store home (XDG_HOME): reads its closed x-deal-v0 and agreed x-deal-v1 deals through capsulectl")
    p.add_argument("--dry-run", action="store_true", help="rehearsal: stamp the page, switch nothing on")
    p.add_argument("--judge", choices=["live"], help="send the sampled sales to the pack's pinned judge for its judged rows: "
                   "one paid model call per sale and row. Without it no sale is sent to a model")
    p.add_argument("--all-sales", action="store_true", help="with --judge live, send every sale, not the pack's sample")
    p.add_argument("--workspace")
    p.add_argument("--generated-at")
    p = sub.add_parser("init")
    g = p.add_mutually_exclusive_group(required=True)
    g.add_argument("--deals", help="JSON file of sales: a list, or {\"trades\": [...]}")
    g.add_argument("--exports", help="directory of `capsulectl deal export` files, one per deal")
    g.add_argument("--store", help="a seller's store home (XDG_HOME): reads its closed x-deal-v0 and agreed x-deal-v1 deals through capsulectl")
    p.add_argument("--pack-id", default="sale-terms")
    p.add_argument("--title")
    p.add_argument("--workspace")
    p = sub.add_parser("readiness")
    p.add_argument("src")
    p = sub.add_parser("studio")
    p.add_argument("src", help="the pack the page shows (its readiness and history); every pack with a run is in the switch")
    p.add_argument("--viewer", help="a capsule-viewer build, 0.38.0 or later (its ts/ directory, holding dist/index.js and package.json; default: $CAPSULE_VIEWER)")
    p.add_argument("--workspace")
    p = sub.add_parser("verify")
    p.add_argument("page")
    p = sub.add_parser("compare")
    p.add_argument("a", help="the earlier run's result.json or run directory, or a pack digest (6+ characters) from `terms history`")
    p.add_argument("b", help="the later run's result.json or run directory, or a pack digest")
    p.add_argument("--workspace")
    p = sub.add_parser("history")
    p.add_argument("src")
    p.add_argument("--workspace")
    p = sub.add_parser("checkout")
    p.add_argument("src")
    p.add_argument("digest", help="a pack digest (6+ characters) from `terms history`")
    p.add_argument("--force", action="store_true", help="discard changes no run or publish has recorded")
    p.add_argument("--workspace")
    for name in ("rollback", "switch-off"):
        p = sub.add_parser(name)
        p.add_argument("src")
        p.add_argument("--yes", action="store_true", help="the user's yes: without it only the plan is printed")
        p.add_argument("--profile", default="deal")
        p.add_argument("--workspace")
    p = sub.add_parser("keep-transcript")
    p.add_argument("src")
    p.add_argument("file", help="an authoring transcript to keep, privately, beside the pack (nothing keeps one otherwise)")
    p.add_argument("--workspace")
    args = ap.parse_args(argv)
    try:
        code = {"lint": cmd_lint, "test": cmd_test, "run": cmd_run, "verify": cmd_verify, "init": cmd_init,
                "readiness": cmd_readiness, "studio": cmd_studio, "compare": cmd_compare, "publish": cmd_publish, "history": cmd_history,
                "checkout": cmd_checkout, "keep-transcript": cmd_keep_transcript, "rollback": cmd_rollback,
                "switch-off": cmd_switch_off}[args.cmd](args)
        if args.cmd in ("lint", "test"):
            refresh_or_say(args.src)
        return code
    except (TermsError, result_v0.RollupError, ValueError) as e:  # WorkspaceError and StudioError are ValueErrors
        return out({"error": str(e)}, 1)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
