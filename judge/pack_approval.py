#!/usr/bin/env python3
"""A person's yes to an outcome pack's compiled judge spec, sealed, and what a run reads of it (#3944).

    pack_approval.py approve --profile BOOK --spec packs/NAME/compiled/compiled.json \\
        [--judge-cmd '<the run's judge command>'] --at RFC3339        # shows the criteria; seals nothing
    ... --yes SHOWN                                                   # seals the yes to what was shown
    pack_approval.py skip --profile BOOK --spec ... --at RFC3339      # seals that nobody was asked

The yes covers two digests: of compiled.json (every criterion's question and "met means" text), and of what
the judge command adds when it runs (its instruction_template_digest: template, verdict meanings, system
prompt). No approver name is recorded. A run is never refused: its Result states on each claim what was
approved (`x-spec-approval`).
"""

import argparse
import hashlib
import json
import pathlib
import shlex
import sys

_ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(_ROOT / "judge"))
from capsulectl_calls import (EvidenceUnavailable, list_capsules, payload, publish, run,  # noqa: E402
                              seal_request)
from clause_report import is_clause_report  # noqa: E402
from judge_pin import describe_judge  # noqa: E402

RECORD_TYPE = "judge-spec-approval/v1"
MEMBER = "x-spec-approval"
APPROVED, CRITERIA_ONLY, NOT_APPROVED, SKIPPED = "approved", "criteria_only", "not_approved", "skipped"


def template_digest_of(described):
    """The judge's instruction_template_digest, from describe_judge's answer (a bare digest or an object)."""
    return described if isinstance(described, str) else described["instruction_template_digest"]


def spec_digest_of(raw):
    """The digest of a compiled spec, over the file's bytes as the run or the preview read them."""
    return hashlib.sha256(raw).hexdigest()


def is_persons_yes(ctl, profile, record_id):
    """Whether the sealed record carries the Disposition only a person's yes is sealed with."""
    capsule = run(ctl, "get", "--profile", profile, "--capsule-id", record_id).get("capsule") or {}
    said = capsule.get("disposition") or {}
    return (said.get("decision"), said.get("approver"), said.get("human_disposed")) == ("accept", "human", True)


def status(ctl, profile, spec_digest, template_digest):
    """{status, record?} for a run of the compiled spec `spec_digest` whose judge adds `template_digest` (None:
    no judge). Only records the profile sealed itself count, an approval only with a person's Disposition, and
    the newest one for this spec wins."""
    found = None
    for entry in list_capsules(ctl, profile):
        if entry.get("record_type") != "own_capsule":
            continue
        record_id = entry["capsule_id"]
        body = payload(ctl, profile, record_id)
        if not (isinstance(body, dict) and body.get("record_type") == RECORD_TYPE
                and body.get("spec_digest") == spec_digest):
            continue
        if body.get("decision") == SKIPPED or (body.get("decision") == APPROVED
                                                and is_persons_yes(ctl, profile, record_id)):
            found = (record_id, body)
    if found is None:
        return {"status": NOT_APPROVED}
    record_id, body = found
    if body["decision"] == SKIPPED:
        said = SKIPPED
    elif template_digest is not None and body.get("instruction_template_digest") != template_digest:
        said = CRITERIA_ONLY
    else:
        said = APPROVED
    return {"status": said, "record": record_id}


def shown_criteria(spec):
    """Each criterion as the run takes it: the claim and tier its switches select (judge/run_daily.py)."""
    from run_daily import effective_claim, effective_tier  # noqa: PLC0415 (heavy, and only the preview needs it)

    switches = spec.get("switches") or {}
    return [{"id": c["id"], "claim": effective_claim(c, switches), "tier": effective_tier(c, switches)}
            for c in spec["clauses"]]


def preview_digest(spec_digest, template_digest):
    """What `--yes` names: the two digests the person was shown, as one value."""
    return hashlib.sha256(f"{spec_digest}:{template_digest}".encode()).hexdigest()


def stated_for_other_wording(stated):
    """What a claim states when its judge was asked wording the yes was not to: a skip stays a skip."""
    return stated if stated["status"] == SKIPPED else {"status": NOT_APPROVED}


def annotate(claims, stated, spec, bodies, report_of=None):
    """`stated` (status()'s answer for `spec`) on each of a Result's claims. A claim resting on a report that was
    asked other wording than the spec's (a verdict reused from another compile) reads not_approved: the yes was
    not to what its judge was asked. `bodies` is (record id, body) of the reports. A claim's report is the one its
    evidence cites, or `report_of[claim id]` where the claim cites something else (a case-set claim cites the case
    bundle and the set)."""
    from run_daily import effective_claim  # noqa: PLC0415 (run_daily is heavy)

    switches = spec.get("switches") or {}
    wording = {c["id"]: effective_claim(c, switches) for c in spec["clauses"]}
    reports = {record_id: body for record_id, body in bodies if isinstance(body, dict) and is_clause_report(body)}
    for claim in claims:
        ids = [e.get("digest") for e in claim.get("evidence") or []]
        if report_of is not None:
            ids = [report_of.get(claim["id"])]
        cited = [reports[i] for i in ids if i in reports]
        other = any(r.get("clause_claim") != wording.get(r.get("clause_id")) for r in cited)
        claim[MEMBER] = dict(stated_for_other_wording(stated) if other else stated)


def approval_request(decision, contract, spec_digest, template_digest, operator, at):
    """The seal request of one approval or skip. Only a person's yes carries a Disposition: it is the one
    `terms publish --deploy` seals (compiler/studio/terms.py decision), so a skip can never read as a yes."""
    body = {"record_type": RECORD_TYPE, "contract": contract, "spec_digest": spec_digest, "decision": decision}
    if template_digest is not None:
        body["instruction_template_digest"] = template_digest
    action_id = f"urn:evidencebook-skills:judge-spec-approval:{contract}:{spec_digest[:16]}:{at}"
    request = seal_request(action_id, operator, "outcome-pack-author", at, body)
    if decision == APPROVED:
        sys.path.insert(0, str(_ROOT / "compiler" / "studio"))
        sys.path.insert(0, str(_ROOT / "compiler"))
        import terms  # noqa: PLC0415 (a skip needs none of its imports)

        refs = [("pack_digest", spec_digest)]
        if template_digest is not None:
            refs.append(("instruction_template", template_digest))
        sealed = terms.decision("approve", contract, spec_digest, "outcome-pack-author", refs, at)
        request["capsule"].update({k: sealed[k] for k in ("ActionType", "Provenance", "Disposition", "References")})
    return request


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", choices=("approve", "skip"))
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True, type=pathlib.Path, help="the pack's compiled/compiled.json")
    ap.add_argument("--judge-cmd", default=shlex.join(["python3", str(_ROOT / "judge" / "judges" / "jev_judge.py")]),
                    help="the judge command the runs use (default: the runs' own default)")
    ap.add_argument("--yes", metavar="SHOWN",
                    help="the person said yes (approve only): the `shown` value of the preview they read")
    ap.add_argument("--at", required=True, help="RFC3339 UTC; the same --at re-run seals the same record")
    ap.add_argument("--work", type=pathlib.Path, default=pathlib.Path(".skill-actions"))
    ap.add_argument("--capsulectl", default="capsulectl")
    args = ap.parse_args(argv)
    try:
        if not args.judge_cmd.strip():
            ap.error("--judge-cmd names no command")
        raw = args.spec.read_bytes()
        spec = json.loads(raw)
        contract = spec["contract"]
        spec_digest = spec_digest_of(raw)
        template = template_digest_of(describe_judge(args.judge_cmd))
        decision = APPROVED if args.action == "approve" else SKIPPED
        answer = {"contract": contract, "spec_digest": spec_digest, "instruction_template_digest": template}
        shown = preview_digest(spec_digest, template)
        if decision == APPROVED and not args.yes:
            print(json.dumps(dict(answer, sealed=False, shown=shown, criteria=shown_criteria(spec),
                                  next=f"show the person these criteria; only on their yes run again with --yes {shown}"),
                             indent=1))
            return 0
        if decision == APPROVED and args.yes != shown:
            raise ValueError("the pack or the judge's instructions are not what was shown: run again without --yes "
                             "and ask the person about what it shows now")
        operator = run(args.capsulectl, "profile", "show", args.profile)["Operator"]
        args.work.mkdir(parents=True, exist_ok=True)
        request = approval_request(decision, contract, spec_digest, template, operator, args.at)
        record = publish(args.capsulectl, args.profile, request, args.work,
                         f"spec-approval-{spec_digest[:16]}-{decision}")
    except (EvidenceUnavailable, OSError, ValueError, KeyError) as e:
        print(f"evidence unavailable: {e}", file=sys.stderr)
        return 2
    print(json.dumps(dict(answer, sealed=True, decision=decision, record=record), indent=1))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
