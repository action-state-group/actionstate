#!/usr/bin/env python3
"""The fixture pack's judge for capsule-viewer#1044: no model, each verdict read from a table by the
conversation's tau2 task id and the clause, so the three cases are exactly what the test needs.

    task 0 (case A): both must-have rules met, the informational rule not met -> resolved
    task 1 (case B): a must-have rule not met, the informational rule met     -> missed
    task 2 (case C): both must-have rules out of scope, the informational rule met
                     -> only an informational rule applied (step B's none-counted)

It answers a batch request (scripts/run_daily.py judge_batch) and the describe request the judge pin reads.
"""
import hashlib
import json
import sys

TEMPLATE = "fixture judge: verdicts from a table by task id and clause; no instructions, no model"
TABLE = {
    "0": {"task_resolution.right_reservation": "met", "task_resolution.done_in_full": "met",
          "courtesy.courteous_tone": "not_met"},
    "1": {"task_resolution.right_reservation": "not_met", "task_resolution.done_in_full": "met",
          "courtesy.courteous_tone": "met"},
    "2": {"task_resolution.right_reservation": "out_of_scope", "task_resolution.done_in_full": "out_of_scope",
          "courtesy.courteous_tone": "met"},
}

request = json.load(sys.stdin)
if request.get("describe") is True:
    json.dump({"instruction_template_digest": hashlib.sha256(TEMPLATE.encode()).hexdigest()}, sys.stdout)
    sys.exit(0)
row = TABLE[str(request["case"]["task_id"])]
answer = lambda clause: {"verdict": row[clause["id"]], "rationale": "fixture judge: verdict from its table"}
if "clauses" in request:
    json.dump({"answers": {c["id"]: answer(c) for c in request["clauses"]}}, sys.stdout)
else:
    json.dump(answer(request["clause"]), sys.stdout)
