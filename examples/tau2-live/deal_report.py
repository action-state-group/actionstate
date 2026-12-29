# SPDX-License-Identifier: Apache-2.0
"""The airline's sealed deal report on one case, at two disclosure levels, each verified.

    uv run python deal_report.py CASE_DIR

1. Stamps the deal store at once (``deal tick --now``): a report rests on a checkpoint at
   the book's current size, so it asks for one instead of waiting for the cadence's next tick.
2. Seals the airline's own report (``deal report --out``), and writes capsulectl's own
   report page for the deal (``deal report --html``, ``report/receipt-keep.html``).
3. Writes two Evidence Bundles of it: ``keep`` (the airline's own view, nothing
   withheld) and ``adjudicator`` (the copy for the judge: rows withheld, the
   share put on record before the file is written).
4. Runs ``capsulectl deal verify --bundle`` on each (core's checks plus the x-deal-v1
   report rule) and keeps the result, with core ``capsulectl verify --bundle``'s beside it.

The evaluator's verdict is not here: it is the Evidence Result and page evaluate.py builds.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
import tempfile
from pathlib import Path

import records
import r1_exit

HERE = Path(__file__).resolve().parent


def checkpoint_now(store: records.Store, book: str) -> dict:
    """Stamp the deal store at once (``deal tick --now``, evidencebook#933), whatever its cadence.

    A stamp checkpoints every book at its current size, which ``deal report`` needs. The store is
    made with ``--no-witness``, so the stamp is a local checkpoint only and no outside party sees it."""
    try:
        return store.run("deal", "tick", "--now", profile=book)
    except KeyboardInterrupt:  # the wait can be minutes long; stopping it is the person's choice, not a failure
        print("stopped while waiting for the checkpoint; no report was sealed. Run it again.", file=sys.stderr)
        raise SystemExit(130) from None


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
    return summary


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
    print(f"the deal's own report page: {a.case_dir.resolve() / 'report' / 'receipt-keep.html'}")


if __name__ == "__main__":
    r1_exit.run(main)
