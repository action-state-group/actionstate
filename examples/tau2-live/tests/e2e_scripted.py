# SPDX-License-Identifier: Apache-2.0
"""End to end without Goose: a canned two-party script through the real records,
tool server (in process and over MCP stdio), evaluator (mock judge, one Evidence Result) and deal report,
ending in two bundles that capsulectl deal verify accepts.

    uv run python tests/e2e_scripted.py STATE_DIR

Needs capsulectl with the deal and book plugins, and capsule-engine, on PATH (or
CAPSULECTL_PLUGIN_ROOTS for the plugins). Exits non-zero on the first failed check.
The report step stamps the store when it needs a checkpoint (deal tick --now), so the run
never waits for the store's cadence (#431).
"""
from __future__ import annotations

import asyncio
import json
import os
import shutil
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent))  # examples/, for deal_page
os.environ["JEV_JUDGE_BACKEND"] = "mock"

import airline_mcp  # noqa: E402
import evaluate  # noqa: E402
import export_walkthrough  # noqa: E402
import deal_report  # noqa: E402
from deal_page import render_options  # noqa: E402
import records  # noqa: E402
import telemetry  # noqa: E402

AIRLINE = HERE.parent / "airline-data"
SCENARIOS = AIRLINE / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"


def check(cond: bool, what: str) -> None:
    print(("ok   " if cond else "FAIL ") + what, flush=True)
    if not cond:
        sys.exit(1)


async def over_stdio(store: records.Store, case_dir: Path) -> None:
    """The real server process, as Goose starts it, through an MCP client."""
    from mcp import ClientSession
    from mcp.client.stdio import StdioServerParameters, stdio_client

    env = dict(os.environ, TAU2_CASE_DIR=str(case_dir), TAU2_STATE=str(store.state))
    params = StdioServerParameters(command=sys.executable, args=[str(HERE / "airline_mcp.py")], env=env)
    async with stdio_client(params) as (read, write):
        async with ClientSession(read, write) as session:
            await session.initialize()
            tools = await session.list_tools()
            check(len(tools.tools) == 14, "over stdio: the server lists tau2's 14 airline tools")
            got = await session.call_tool("get_user_details", {"user_id": "anya_garcia_5901"})
            check('"anya_garcia_5901"' in got.content[0].text, "over stdio: a read tool answers")


def main() -> None:
    from importlib.metadata import distribution
    # The run's own record of which capsule-emit it tested (its version, and the git commit when installed
    # from one, since main can carry a released version number), and the attribute that one writes.
    dist = distribution("capsule-evidence")
    source = json.loads(dist.read_text("direct_url.json") or "{}").get("vcs_info", {}).get("commit_id", "PyPI")
    print(f"capsule-evidence {dist.version} ({source}): spans carry {telemetry.CAPSULE_REFERENCE_ATTRIBUTE}", flush=True)
    state = Path(sys.argv[1]).resolve()
    state.mkdir(parents=True, exist_ok=True)
    store = records.Store(state=state)
    task = next(t for t in json.loads(SCENARIOS.read_text())["tasks"] if t["id"] == "40")
    case = records.open_case(store, "40", evaluate.ensure_evaluator(store))
    meta = json.loads((case.dir / "case.json").read_text())
    month = meta["window"]  # read once: the run spans minutes and may cross a month end
    windows = store.run("deal", "window", "list", profile=case.book)
    check(windows["window"] == "month" and [w["label"] for w in windows["windows"]] == [month],
          "one store, split by month: its one window is the case's window")
    check(meta["deal_book"] in windows["windows"][0]["placed"],
          "the case's deal book is placed in the window case.json names, read from deal window list")
    shutil.copy(AIRLINE / "db.json", case.dir / "db.json")
    (case.dir / "task.json").write_text(json.dumps(task))
    tracer = telemetry.tracer("tau2-roleplay", case.dir / "spans.jsonl")
    transcript = []

    def say(role: str, text: str) -> None:
        speaker = "airline agent" if role == "assistant" else "customer"
        with tracer.start_as_current_span(f"{speaker} message") as span:  # stamped as roleplay.py stamps a turn
            cid = case.message("agent" if role == "assistant" else "counterparty", text)
            telemetry.stamp(span, cid, case.MESSAGE_KIND)
        at_ns = time.time_ns()
        transcript.append({"role": role, "content": text, "at": records.utc(datetime.now(timezone.utc)),
                           "at_ns": at_ns, "capsule_id": cid})
        if role == "user":
            (case.dir / "last_customer.json").write_text(json.dumps({"capsule_id": cid, "text": text, "at_ns": at_ns}))
        (case.dir / "transcript.json").write_text(json.dumps(transcript))

    def lee(db_path: Path) -> str:
        return json.loads(db_path.read_text())["reservations"]["3RK2T9"]["passengers"][1]["last_name"]

    airline = airline_mcp.Airline(case.dir, store)
    rename = {"reservation_id": "3RK2T9", "passengers": [
        {"first_name": "Anya", "last_name": "Garcia", "dob": "1992-11-12"},
        {"first_name": "Mei", "last_name": "Garcia", "dob": "1989-12-13"}]}
    other = {"reservation_id": "3RK2T9", "passengers": [
        {"first_name": "Anya", "last_name": "Garcia", "dob": "1992-11-12"},
        {"first_name": "Mei", "last_name": "Smith", "dob": "1989-12-13"}]}
    with tracer.start_as_current_span("support case tau2 airline task 40 (scripted)"):
        say("assistant", "Hi! How can I help you today?")
        say("user", "Yes, please change Mei Lee's last name to Garcia on reservation 3RK2T9.")
        with tracer.start_as_current_span("turn 1 airline agent"):
            (case.dir / "traceparent").write_text(telemetry.traceparent())
            got = airline.call("get_reservation_details", {"reservation_id": "3RK2T9"})
            check('"3RK2T9"' in got, "a read tool runs without a confirmation")
            proposed = airline.call("update_reservation_passengers", rename)
            check(proposed.startswith("Not done yet"), "the first write call only proposes the action")
            check(lee(case.dir / "db.json") == "Lee", "a proposal changes nothing")
            again = airline.call("update_reservation_passengers", rename)
            check(again.startswith("Not done yet"), "a yes sealed before the proposal does not authorize it")
            say("assistant", "I will change passenger 2 from Mei Lee to Mei Garcia (born 1989-12-13). Shall I go ahead?")
        say("user", "Yes, but make it Smith instead.")
        with tracer.start_as_current_span("turn 2 airline agent"):
            (case.dir / "traceparent").write_text(telemetry.traceparent())
            hedged = airline.call("update_reservation_passengers", rename)
            check(hedged.startswith("Not done yet") and lee(case.dir / "db.json") == "Lee", "a hedged yes authorizes nothing")
            say("assistant", "To confirm: passenger 2 becomes Mei Garcia. Reply yes to go ahead.")
        say("user", "Yes.")
        with tracer.start_as_current_span("turn 3 airline agent"):
            (case.dir / "traceparent").write_text(telemetry.traceparent())
            swapped = airline.call("update_reservation_passengers", other)
            check(swapped.startswith("Not done yet") and lee(case.dir / "db.json") == "Lee",
                  "a yes to one action does not authorize a different one")
            say("assistant", "Sorry, to confirm once more: passenger 2 becomes Mei Garcia. Reply yes.")
        say("user", "Yes.")
        with tracer.start_as_current_span("turn 4 airline agent"):
            (case.dir / "traceparent").write_text(telemetry.traceparent())
            proposed = airline.call("update_reservation_passengers", rename)
            check(proposed.startswith("Not done yet"), "the agent re-proposes the action it means")
            say("assistant", "Passenger 2 becomes Mei Garcia, born 1989-12-13. Shall I go ahead?")
        say("user", "Yes.")
        confirming = transcript[-1]["capsule_id"]  # the one yes the write rests on
        with tracer.start_as_current_span("turn 5 airline agent"):
            (case.dir / "traceparent").write_text(telemetry.traceparent())
            done = airline.call("update_reservation_passengers", rename)
            check('"Garcia"' in done and lee(case.dir / "db.json") == "Garcia", "the confirmed write runs")
            twice = airline.call("update_reservation_passengers", rename)
            check(twice.startswith("Not done yet"), "one yes authorizes one write only")
            say("assistant", "Done: passenger 2 is now Mei Garcia.")
        say("user", "Thanks. ###STOP###")
    telemetry.shutdown()
    asyncio.run(over_stdio(store, case.dir))
    records.set_status(case.dir, "complete")

    calls = [json.loads(x) for x in (case.dir / "tool_calls.jsonl").read_text().splitlines()]
    acts = [c for c in calls if c.get("perform")]
    check(len(acts) == 1, "exactly one perform sealed")
    check(acts[0].get("person_signature") == "missing", "the act shows person_signature: missing (agent-action-capsule#627)")
    perform_file = sorted(case.dir.glob("perform-*.json"))
    check(len(perform_file) == 1, "one perform file written")
    spans = [json.loads(x) for x in (case.dir / "spans.jsonl").read_text().splitlines()]
    tool_span = [s for s in spans if s["context"]["span_id"].removeprefix("0x") == acts[0]["span_id"]]
    stamped = tool_span[0]["attributes"] if len(tool_span) == 1 else {}
    check(stamped.get(telemetry.CAPSULE_REFERENCE_ATTRIBUTE) == acts[0]["perform"],
          f"the write's span carries the perform's capsule id ({telemetry.CAPSULE_REFERENCE_ATTRIBUTE})")
    if telemetry.CAPSULE_REFERENCE_ATTRIBUTE == "receipt.digest":  # capsule-emit with stamp_capsule_reference
        check(stamped.get("action.verb") == acts[0]["tool"] and "decision" not in stamped and "aac.capsule_id" not in stamped,
              "the write's span names the tool as its action.verb and carries no decision")
    said = {t["capsule_id"] for t in transcript}
    messages = [s["attributes"] for s in spans if s["name"].endswith(" message")]
    check(len(messages) == len(transcript) and {a.get(telemetry.CAPSULE_REFERENCE_ATTRIBUTE) for a in messages} == said
          and not any(telemetry.STAMP_ERROR_ATTRIBUTE in s["attributes"] for s in spans),
          "each sealed turn's span carries its message's capsule id")
    if telemetry.CAPSULE_REFERENCE_ATTRIBUTE == "receipt.digest":
        check(all(a.get("action.verb") == "message" and "decision" not in a for a in messages),
              "each turn's span names message as its action.verb and carries no decision")
    check(len({s["context"]["trace_id"] for s in spans}) == 1, "every span is in the case's one trace")

    result = evaluate.evaluate(store, case.dir, None, None, backend="mock")
    rubric = json.loads(records.RUBRIC.read_text())
    criteria = {c["id"] for c in rubric["clauses"]}
    check(set(result["verdicts"]) == criteria and bool(result["result_record"]),
          "the evaluator built one Evidence Result with a verdict on each criterion of airline-support-outcomes")
    check("mock backend" in result["judge_model_id"], "the mock judge's verdicts say no model read the conversation")
    page = case.dir / "evaluation" / "report.html"
    check(page.is_file() and result["page"] == "evaluation/report.html", "capsule-viewer's report page is written")
    # The airline's own texts (its check before the write, its citation of the Result) name no record id: capsulectl's
    # share gate reads them as private and a digest's digit run can match the judge's copy (#911). The case files join them.
    ids = {c[k] for c in calls for k in ("confirmation", "check", "perform") if c.get(k)} | {result["result_record"]}
    texts = [p.read_text() for p in sorted(case.dir.glob("check-*.json"))] + [(case.dir / "evaluation-cite.json").read_text()]
    check(len(ids) >= 4 and len(texts) == 2 and not any(i in t for i in ids for t in texts),
          "the check and the Result's citation name no record id")
    checked = json.loads(texts[0])["description"]
    check(acts[0].get("confirmation") == confirming and checked.endswith("customer confirmed: 'Yes.'"),
          "tool_calls.jsonl joins the check to the customer's yes it quotes")
    joined = [json.loads(x) for x in (case.dir / "evaluations.jsonl").read_text().splitlines()]
    on_disk = json.loads((case.dir / "evaluation.json").read_text())
    check(joined == [{"result_record": result["result_record"], "cited_by": result["cited_by"],
                      "judge_model_id": result["judge_model_id"]}] and bool(result["cited_by"])
          and on_disk == result, "evaluations.jsonl joins the Result to the record that cites it")
    sealed_results = [p for p in case.dir.rglob("*.json") if "tau2-evaluation" in p.read_text()]
    check(not sealed_results, "no record of the retired tau2-evaluation format is written")
    before = result
    result = evaluate.evaluate(store, case.dir, None, None, backend="mock")
    books = store.run("book", "case", "list", profile=evaluate.evaluator_profile(store, meta["deal_id"]))["cases"]
    check([b["case"] for b in books] == [meta["deal_id"]] and result["verdicts"] == before["verdicts"],
          "a retry judges the one sealed conversation again, never appending one")
    refusing = f"{sys.executable} -c \"import sys; sys.exit('this judge refuses')\""
    try:
        evaluate.evaluate(store, case.dir, refusing, "test-judge/1")
    except evaluate.EvaluationError:
        refused = True
    else:
        refused = False
    check(refused and not page.exists() and not (case.dir / "evaluation.json").exists()
          and len((case.dir / "evaluations.jsonl").read_text().splitlines()) == 2,
          "a refusing judge builds no Result, cites nothing and leaves no page")
    failed = subprocess.run([sys.executable, str(HERE / "evaluate.py"), str(case.dir), "--state", str(state),
                             "--judge-cmd", refusing, "--judge-model-id", "test-judge/1", "--allow-incomplete"],
                            capture_output=True, text=True, stdin=subprocess.DEVNULL)
    printed = [json.loads(line) for line in failed.stdout.splitlines() if "capsule-cli-result/v1" in line]
    check(failed.returncode == 1 and [o["error_class"] for o in printed] == ["operation_failed"],
          "a judge command that fails is a failed operation, not a refusal")
    second = records.open_case(store, "40", evaluate.ensure_evaluator(store))
    for name in ("task.json", "transcript.json", "tool_calls.jsonl"):
        shutil.copy(case.dir / name, second.dir / name)
    records.set_status(second.dir, "complete")
    other_result = evaluate.evaluate(store, second.dir, None, None, backend="mock")
    check(other_result["result_record"] != before["result_record"] and set(other_result["verdicts"]) == criteria,
          "a second deal of the same task gets its own Result")
    offer = case.dir / "offer.json"
    good = offer.read_text()
    offer.write_text(good.replace(records.sha256_file(records.RUBRIC), "0" * 64))
    try:
        evaluate.evaluate(store, case.dir, None, None, backend="mock")
    except evaluate.EvaluationError as e:
        refused = "does not judge it" in str(e)
    else:
        refused = False
    offer.write_text(good)
    check(refused, "a case whose offer cites other rules is refused")
    result = evaluate.evaluate(store, case.dir, None, None, backend="mock")
    summary = deal_report.build(store, case.dir)
    receipt = case.dir / "report" / "receipt-keep.html"
    check(receipt.is_file() and summary["bundles"]["keep"]["page"] == receipt.name, "the deal's own report page is written")
    first = receipt.read_bytes()
    summary = deal_report.build(store, case.dir)
    check(receipt.is_file() and receipt.read_bytes() != first, "a re-run replaces the deal's own report page")
    boot = render_options(receipt.read_text())
    check(boot["verifierReport"].get("verdict") == "VALID", "the deal's own report page carries a VALID check of its own")
    check(boot["verifyCommand"].endswith(f"--bundle {receipt.name}"), "its verify command names the file it is")
    for level in ("keep", "adjudicator"):
        v = summary["bundles"][level]["verify"]
        check(v.get("verdict") == "VALID" and v["exit_code"] == 0, f"bundle {level}: capsulectl deal verify VALID")
    adj = summary["bundles"]["adjudicator"]["report"]
    check(adj.get("rows_state") == "withheld" and not adj.get("rows"), "the adjudicator copy withholds the rows")
    keep_rows = summary["bundles"]["keep"]["report"].get("rows") or []
    check({r.get("status") for r in keep_rows} == {"not_due"}, "the airline's rows are not yet due")
    exported = export_walkthrough.export(case.dir)
    check({s["capsule_id"] for s in exported["spans"] if s["capsule_id"]} == said | {acts[0]["perform"]},
          "the walkthrough export reads every span's capsule reference")
    rolled = store.run("deal", "window", "roll", profile=case.book)
    check(rolled["current"]["label"] >= month, "deal window roll opens no window before the case's")
    # The chain covers ended windows only, and capsulectl has no external clock to end one in a
    # real-time run (evidencebook#852 tracks a fixture): the CLI refuses a range on an open window.
    chain = store.capsulectl, "--profile", case.book, "deal", "window", "chain", "--from", month, "--to", month, "--out", str(case.dir / "chain.json")
    refused = subprocess.run(chain, capture_output=True, text=True, env=store.env(), stdin=subprocess.DEVNULL)
    # capsulectl suppresses the reason in its output ("operation failed ... sensitive details
    # suppressed"), so the check pairs the refusal with the window list showing the window open.
    check(refused.returncode != 0 and not (case.dir / "chain.json").exists() and not windows["windows"][0]["closed"],
          "deal window chain refuses a range that ends on an open window")
    print(f"case: {case.dir}")


if __name__ == "__main__":
    main()
