# SPDX-License-Identifier: Apache-2.0
"""The airline's sample report on one case, at two disclosure levels, each verified.

    uv run python report.py CASE_DIR

1. Stamps the deal store at once (``deal tick --now``): a report rests on a checkpoint at
   the book's current size, so it asks for one instead of waiting for the cadence's next tick.
2. Seals the airline's own report (``deal report --out``).
3. Writes two Evidence Bundles of it: ``keep`` (the airline's own view, nothing
   withheld) and ``adjudicator`` (the copy for the judge: rows withheld, the
   share put on record before the file is written).
4. Runs ``capsulectl deal verify --bundle`` on each (core's checks plus the x-deal-v1
   report rule) and keeps the result, with core ``capsulectl verify --bundle``'s beside it.
5. Writes ``report.html``, one page showing both levels side by side with the
   evaluator's signed verdict and the OTel join, from those same files.

The airline's own column links capsulectl's report page for the deal (``deal report
--html``, ``report/receipt-keep.html``). The side-by-side page is the demo's: it shows
what the files say and checks nothing itself (``capsulectl deal verify`` is the check).
"""
from __future__ import annotations

import argparse
import hashlib
import html
import importlib.util
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

import records
import telemetry

HERE = Path(__file__).resolve().parent


# capsule-viewer's History script, which holds the status wording: the folder ARD_VIEWER_SET names (CI and scripts/skills-check.sh
# put the release set's there, examples/ard/release_set.sh viewer); unset, a value stays raw.
VIEWER = [p for p in [Path(os.environ["ARD_VIEWER_SET"]) / "history-view.iife.js"] if p.is_file()] \
    if os.environ.get("ARD_VIEWER_SET") else []


def demo_goose_judge():
    """This demo's goose_judge.py, loaded by its path: a bare ``import goose_judge`` finds
    judge/judges/goose_judge.py instead once that folder leads sys.path (evaluate.py's mock judge puts it there)."""
    spec = importlib.util.spec_from_file_location("tau2_live_goose_judge", HERE / "goose_judge.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# The judge ids the demo's default, unpinned Goose judge has recorded: today's (goose_judge.MODEL_ID, what
# evaluate.py records) and the one it recorded before #879, which the committed sample holds. A pinned Goose judge
# records goose:<provider>:<model> (judge/judges/goose_judge.py, pinned_model) and gets no note; neither do the
# jev-1.13.0 and mock ids.
UNPINNED_GOOSE_IDS = frozenset({demo_goose_judge().MODEL_ID, "goose provider model (not the pinned jev-1.13.0 judge)"})
# Wording: Sherlock2, ops a1b8043a (R3, u684: an unpinned run is labelled an experiment). On this page "judge"
# alone names the adjudicator's copy, so the evaluator's model is never called the judge.
UNPINNED_NOTE = ("This model id marks an unpinned run of the demo's evaluator on Goose, with the operator's own Goose "
                 "provider and model, and names neither. So this verdict is an experiment, not one by the rubric's "
                 "pinned judge model. A pinned Goose run is recorded as <code>{}</code>.")
# Why the adjudicator's copy has no rows (evidencebook docs/skills/design/461-deal-profile.md, rows_state; producer
# dealprofile/xdealv1/report.go): a judge works each row out from the records it is handed, not from a party's
# statement of the result. It is the rule for that copy, not an account of how this case's evaluator judged.
WITHHELD_NOTE = ("a judge's copy leaves the row statuses out, since a judge works each row out from the records "
                 "it is handed, not from one party's statement of the result.")


def labels(case_dir: Path) -> tuple[dict[str, str], dict[str, str]]:
    """Readable names for the report's row and status values, read where they live, never retyped here.

    Each row's check question comes from the rubric pack the deal cites, and only from a copy whose digest is
    the offer's ``pack_digest`` (the case's ``rubric.json``, else ``records.RUBRIC``); each status's wording
    from the pinned capsule-viewer's ``card.status.*`` strings. A value with no name found stays raw."""
    rows: dict[str, str] = {}
    offer = case_dir / "offer.json"
    cited = json.loads(offer.read_text())["agent_input"]["body"].get("pack_digest") if offer.exists() else None
    for rubric in (case_dir / "rubric.json", records.RUBRIC):
        data = rubric.read_bytes() if cited and rubric.exists() else b""
        if data and hashlib.sha256(data).hexdigest() == cited:  # check and parse the same bytes
            rows = {c["check_id"]: c["check_question"] for c in json.loads(data).get("clauses", [])
                    if c.get("check_question")}
            break
    statuses = dict(re.findall(r'"card\.status\.([a-z_]+)": "([^"]*)"', VIEWER[-1].read_text())) if VIEWER else {}
    return rows, statuses


def checkpoint_now(store: records.Store, book: str) -> dict:
    """Stamp the deal store at once (``deal tick --now``, evidencebook#933), whatever its cadence.

    A stamp checkpoints every book at its current size, which ``deal report`` needs. The store is
    made with ``--no-witness``, so the stamp is a local checkpoint only and no outside party sees it."""
    return store.run("deal", "tick", "--now", profile=book)


def verify(store: records.Store, bundle: Path, deal: bool = True) -> dict:
    """``capsulectl deal verify --bundle``: core's checks plus the x-deal-v1 report rule
    (xdealv1.VerifyReportBundle). Core ``capsulectl verify --bundle`` alone does not run
    that rule and says so (at the pinned capsulectl it answers VALID with a "Not checked here" note naming x-deal-v1)."""
    cmd = [store.capsulectl] + (["deal", "verify"] if deal else ["verify"]) + ["--bundle", str(bundle)]
    proc = subprocess.run(cmd, capture_output=True, text=True, env=store.env(), stdin=subprocess.DEVNULL)
    lines = proc.stdout.strip().splitlines()
    result = json.loads(lines[-1]) if lines else {}
    result["exit_code"] = proc.returncode
    result["command"] = " ".join(cmd[1:3] if deal else cmd[1:2]) + " --bundle"
    return result


def build(store: records.Store, case_dir: Path, judge_label: str = "tau2 evaluator") -> dict:
    case = records.load_case(store, case_dir)
    out = case_dir / "report"
    out.mkdir(exist_ok=True)
    tick = checkpoint_now(store, case.book)
    # The deal's own page is built first and moved into place last, so if capsulectl refuses it, the last run's files
    # stay as they were. It is written under its final name: capsulectl puts that name in the page's verify command.
    receipt = out / "receipt-keep.html"
    staging = tempfile.TemporaryDirectory(dir=out, prefix=".receipt-")  # this run's own; capsulectl needs a new file
    fresh = Path(staging.name) / receipt.name
    store.run("deal", "report", "--deal", case.deal_id, "--html", str(fresh), profile=case.book)
    sealed_path = out / "report-sealed.json"
    if sealed_path.exists():
        sealed_path.unlink()  # a re-run seals a new report as of its own checkpoint
    sealed = store.run("deal", "report", "--deal", case.deal_id, "--out", str(sealed_path), profile=case.book)
    bundles = {}
    for level, extra in (("keep", []), ("adjudicator", ["--share", "adjudicator", "--to", judge_label])):
        path = out / f"bundle-{level}.json"
        if path.exists():
            path.unlink()  # a bundle is a snapshot; a re-run writes a fresh one
        result = store.run("deal", "report", "--deal", case.deal_id, *extra, "--bundle", str(path), profile=case.book)
        bundles[level] = {"file": path.name, "report": result.get("report"), "verify": verify(store, path),
                          "core_verify": verify(store, path, deal=False)}
        (out / f"verify-{level}.json").write_text(json.dumps(bundles[level]["verify"], indent=1))
        (out / f"core-verify-{level}.json").write_text(json.dumps(bundles[level]["core_verify"], indent=1))
    bundles["keep"]["page"] = receipt.name
    summary = {"book": case.book, "window": case.window, "deal_id": case.deal_id, "tick": tick, "sealed": sealed_path.name, "bundles": bundles}
    (out / "summary.json").write_text(json.dumps(summary, indent=1, default=str))
    fresh.replace(receipt)
    staging.cleanup()
    (out / "report.html").write_text(page(case_dir, summary))
    return summary


def page(case_dir: Path, summary: dict) -> str:
    """One self-contained page: the two levels side by side, from the files on disk."""
    e = lambda v: html.escape(str(v))  # noqa: E731
    task = json.loads((case_dir / "task.json").read_text())
    evaluation = json.loads((case_dir / "evaluation.json").read_text()) if (case_dir / "evaluation.json").exists() else None
    calls = [json.loads(line) for line in (case_dir / "tool_calls.jsonl").read_text().splitlines()] \
        if (case_dir / "tool_calls.jsonl").exists() else []
    acts = [c for c in calls if c.get("perform")]
    row_names, status_names = labels(case_dir)

    def named(names: dict[str, str], raw: object) -> str:
        """The readable name beside the raw value, which stays so the page matches the files and verify."""
        return f"{e(names[raw])} <code>{e(raw)}</code>" if raw in names else f"<code>{e(raw)}</code>"

    def status_cell(r: dict) -> str:
        if not r.get("status"):
            return e(r.get("value") or json.dumps(r)[:80])
        # The viewer words a status by its value too (card.status.uncontested.not_met), so a row that has
        # a value keeps the raw status and value rather than a label that could say the opposite.
        if r.get("value") is not None:
            return f"<code>{e(r['status'])}</code> <code>{e(r['value'])}</code>"
        return named(status_names, r["status"])

    def column(level: str) -> str:
        b = summary["bundles"][level]
        rep = b.get("report") or {}
        rows = rep.get("rows") or []
        v = b["verify"]
        head = f"""<section class="level"><h2>{'The airline’s own view (keep)' if level == 'keep' else 'The judge’s copy (adjudicator)'}</h2>
<p class="verdict {'ok' if v.get('verdict') == 'VALID' else 'bad'}">capsulectl deal verify: <b>{e(v.get('verdict', 'no verdict'))}</b> (exit {e(v.get('exit_code'))})</p>
<p>audience <code>{e(rep.get('audience'))}</code>, as of <code>{e(rep.get('as_of'))}</code></p>"""
        foot = f"""<p class="file">bundle: <code>{e(b['file'])}</code>, digest <code>{e(v.get('bundle_digest', ''))[:16]}…</code></p></section>"""
        if b.get("page"):
            return f"""{head}
<p><a href="{e(b['page'])}">capsulectl’s own report page for this deal, with its row statuses</a></p>
<p class="note">That page is a separate snapshot with its own verifier built in. The verdict above is of <code>{e(b['file'])}</code>, not of that page.</p>
{foot}"""
        state = rep.get('rows_state', 'none')
        why = f": {e(WITHHELD_NOTE)}" if state == "withheld" else ""
        rows_html = "".join(f"<tr><td>{named(row_names, r.get('row') or r.get('id'))}</td>"
                            f"<td>{status_cell(r)}</td></tr>"
                            for r in rows) or f"<tr><td colspan=2><em>rows {e(state)}</em>{why}</td></tr>"
        return f"""{head}
<table><tr><th>row</th><th>status</th></tr>{rows_html}</table>
{foot}"""

    spans = telemetry.read_spans(case_dir / "spans.jsonl")
    referenced = {s.get("context", {}).get("span_id", "").removeprefix("0x"): telemetry.capsule_reference(s.get("attributes") or {})
                  for s in spans}

    def unstamped(a: dict) -> str:
        """Said of an act whose span (its tool_calls.jsonl span_id) carries no reference to its perform record."""
        return "" if referenced.get(a.get("span_id")) == a["perform"] else ", <b>its span carries no reference to this record</b>"

    # The note names the attribute this case's spans were written with (capsule-emit 0.18.0 wrote aac.capsule_id),
    # and speaks of every act only when every act's span carries its reference.
    each = "Each act's span" if not any(unstamped(a) for a in acts) else "Each act's span, except those marked above,"
    span_note = (f"{each} carries only the record's capsule id (<code>aac.capsule_id</code>); the record stays in the book."
                 if telemetry.reference_attribute(spans) == "aac.capsule_id" else
                 f"{each} links to its record only by a reference: its capsule id (<code>receipt.digest</code>) "
                 "and the act (<code>action.verb</code>); the record stays in the book.")

    acts_html = "".join(f"<li><code>{e(a['tool'])}</code> perform <code>{e(a['perform'][:12])}</code> on span <code>{e(a.get('span_id'))}</code> (trace <code>{e(str(a.get('trace_id'))[:12])}…</code>), confirmed by message <code>{e(a['confirmation'][:12])}</code>{unstamped(a)}</li>" for a in acts) or "<li>no database change in this case</li>"
    eval_html = "<p>not evaluated yet</p>" if evaluation is None else (
        "<p class=\"note\">Two different sources: the row statuses are capsulectl's, read from the sealed records; the verdicts below are the evaluator's.</p>"
        f"<p>signed by the evaluator's own key, record <code>{e(evaluation['evaluation_capsule_id'])}</code>; evaluator's model <code>{e(evaluation['judge_model_id'])}</code></p>"
        + (f"<p class=\"note\">{UNPINNED_NOTE.format(e('goose:<provider>:<model>'))}</p>"
           if isinstance(evaluation['judge_model_id'], str) and evaluation['judge_model_id'] in UNPINNED_GOOSE_IDS else "")
        + "<table><tr><th>check</th><th>verdict</th></tr>" + "".join(f"<tr><td>{named(row_names, k)}</td><td>{e(v)}</td></tr>" for k, v in evaluation["checks"].items()) + "</table>"
        + "<p>The evaluator's criteria, each with its verdict and rationale, are in this case's evaluation.json under <code>criteria</code>.</p>")
    keep = summary["bundles"]["keep"]["report"] or {}
    example = f"""<p class="note"><b>Example.</b> A run recorded on {e(str(keep.get('as_of'))[:10])}.</p>
""" if case_dir.resolve().parent == HERE / "sample" else ""
    keep_statuses = {r.get("status") for r in keep.get("rows") or []}
    not_due = f"""The rows read {named(status_names, 'not_due')} because each falls due a week after the case opens.
""" if keep_statuses == {"not_due"} else ""
    return f"""<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Support case report: tau2 airline task {e(task['id'])}</title>
<style>body{{font:15px/1.5 system-ui,sans-serif;max-width:1100px;margin:2rem auto;padding:0 1rem;color:#1d2433}}
.levels{{display:grid;grid-template-columns:1fr 1fr;gap:1.5rem}}.level{{border:1px solid #d6dbe4;border-radius:8px;padding:1rem;min-width:0}}
@media (max-width:720px){{.levels{{grid-template-columns:1fr}}}}
table{{border-collapse:collapse;width:100%}}td,th{{border-bottom:1px solid #e6e9ef;text-align:left;padding:.3rem}}
.ok{{color:#11663a}}.bad{{color:#a11}}code{{font-size:.85em}}td,code{{overflow-wrap:anywhere}}.note{{color:#556;font-size:.9em}}</style></head><body>
<h1>Support case report: a fictional airline, tau2 airline task {e(task['id'])}</h1>
{example}<p>Deal store <code>{e(summary['book'])}</code>, window <code>{e(summary.get('window'))}</code>, deal <code>{e(summary['deal_id'])}</code>. A live role-play between two agents, sealed as it happened: not a replay of a benchmark transcript.</p>
<div class="levels">{column('keep')}{column('adjudicator')}</div>
<h2>The evaluator's verdict (side by side, not merged)</h2>{eval_html}
<h2>Acts and their OTel spans</h2><ul>{acts_html}</ul>
<p class="note">{span_note}
Every act shows <code>person_signature: missing</code>: no person's own signature format exists yet (agent-action-capsule#627).
The deal store is split into windows; this case is in window <code>{e(summary.get('window'))}</code>. A report over a range of windows, with its coverage check, is not on this page; <code>range_report.py</code> builds one.
The customer keeps no signed records of its own, so there is no counterparty copy here.</p>
<p class="note"><b>What VALID covers.</b> Each bundle carries the sealed report and the deal-book records it cites (the agreement and the acts).
The conversation, the customer's "yes", the policy check and the evaluator's verdict sit in the books, outside these bundles.
VALID does not say the airline handled the case well; that is the evaluator's verdict, which is cited, not applied to the rows.
{not_due}No witness co-signs the checkpoint: it and the report's <code>as_of</code> are the airline's own word.
The demo operator runs the evaluator and both agents, so the verdict is not independent.</p>
</body></html>
"""


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("case_dir", type=Path)
    p.add_argument("--state", type=Path, default=HERE / "state")
    p.add_argument("--allow-incomplete", action="store_true", help="report on a case whose role-play did not complete")
    a = p.parse_args()
    records.require_complete(a.case_dir.resolve(), a.allow_incomplete)
    summary = build(records.Store(state=a.state.resolve()), a.case_dir.resolve())
    for level, b in summary["bundles"].items():
        print(f"{level}: {b['file']} verify {b['verify'].get('verdict')} (exit {b['verify']['exit_code']})")
    print(f"page: {a.case_dir.resolve() / 'report' / 'report.html'}")


if __name__ == "__main__":
    main()
