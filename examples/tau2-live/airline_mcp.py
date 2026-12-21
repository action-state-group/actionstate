# SPDX-License-Identifier: Apache-2.0
"""The fictional airline's tool server: tau2-bench's 14 airline tools over MCP (stdio).

The tools are tau2-bench's own ``AirlineTools`` (MIT, Sierra Research; pinned in
pyproject.toml) over this case's copy of the booking database, so a write changes
only the case's copy. Two things are added around each call:

- **The policy gate.** tau2's airline policy says the agent must list the action and
  obtain the customer's explicit "yes" before any booking-database change. A write
  call first records the exact action (tool and arguments) as pending and changes
  nothing: the agent reads it to the customer. The write runs only when it is called
  again with exactly those arguments and the customer's latest sealed message, sealed
  after the action was proposed, is an explicit yes not yet used for another write.
  The airline's ``deal check`` reads that yes, then the write runs, then ``deal
  perform`` seals the act. A yes binds to one proposed action and authorizes it once.
- **The OTel span.** Each call is a span in the case's trace, a child of the
  current turn's span (roleplay.py writes its ``traceparent`` to the case directory). A sealed act's capsule id is stamped on the span before it ends
  (telemetry.stamp), with the tool name as its verb where capsule-emit has
  ``stamp_capsule_reference`` (not 0.18.0): the span carries a reference to the
  record, never the record (AAC telemetry-binding profile).

Environment: ``TAU2_CASE_DIR`` (the case directory roleplay.py prepared),
``TAU2_STATE`` (the demo's state directory).
"""
from __future__ import annotations

import asyncio
import json
import os
import re
import time
from datetime import datetime, timezone
from pathlib import Path

import mcp.server.stdio
import mcp.types as types
from mcp.server.lowlevel import NotificationOptions, Server
from mcp.server.models import InitializationOptions
from opentelemetry.trace import StatusCode

import records
import telemetry
from evidencebook.failure import failure, from_cli

CONFIRM = re.compile(r"\b(yes|yeah|yep|confirm(ed)?|go ahead|please (do|proceed))\b", re.IGNORECASE)


def fail(cause: str, said: str, printed: object = None, **kwargs) -> str:
    """A failed tool call as the R1 object (evidencebook#2430): ``error`` keeps the sentence the agent is told to
    read, the R1 fields say what kind of failure it is. A confirmation proposal ("Not done yet") is not a failure
    and stays plain text."""
    cli = from_cli(printed)  # a capsulectl command's own classification of the same failure wins over ours
    if cli is not None:
        return json.dumps({**cli, "error": said}, sort_keys=True)
    return json.dumps(failure(cause, error=said, **kwargs), sort_keys=True)


def cause_of(err: Exception) -> str:
    """tau2 raises ValueError for a call the agent got wrong (an unknown id, a bad argument); anything else is the
    environment's own fault, not the agent's input."""
    return "input" if isinstance(err, ValueError) else "other"


def as_text(result: object) -> str:
    """A tool's result as the agent reads it: tau2 tools return pydantic models,
    lists of them, or plain strings."""
    if hasattr(result, "model_dump_json"):
        return result.model_dump_json()
    if isinstance(result, list):
        return json.dumps([json.loads(as_text(r)) if hasattr(r, "model_dump_json") else r for r in result])
    return result if isinstance(result, str) else json.dumps(result)


HEDGE = re.compile(r"\b(no|not|don't|do not|wait|stop|later|instead|but|rather|unless)\b", re.IGNORECASE)


def confirmed(text: str) -> bool:
    """Is a customer message an explicit, unconditional confirmation? A yes with any
    negation, condition or change in it ("yes, but...", "not yet") is not one."""
    return bool(CONFIRM.search(text)) and not HEDGE.search(text)


def canonical(arguments: dict) -> str:
    return json.dumps(arguments, sort_keys=True, separators=(",", ":"))


class Airline:
    """The tools of one case, with the gate and the spans."""

    def __init__(self, case_dir: Path, store: records.Store):
        from tau2.domains.airline.data_model import FlightDB
        from tau2.domains.airline.tools import AirlineTools

        self.case_dir = case_dir
        self.db_path = case_dir / "db.json"
        self.db = FlightDB.load(str(self.db_path))
        self.tools = AirlineTools(self.db)
        self.case = records.load_case(store, case_dir)
        self.tracer = telemetry.tracer("airline-tools", case_dir / "spans.jsonl")

    def schemas(self) -> list[types.Tool]:
        out = []
        for name, tool in sorted(self.tools.get_tools().items()):
            fn = tool.openai_schema["function"]
            out.append(types.Tool(name=name, description=fn.get("description", ""), inputSchema=fn["parameters"]))
        return out

    def reload(self) -> None:
        from tau2.domains.airline.data_model import FlightDB
        from tau2.domains.airline.tools import AirlineTools

        self.db = FlightDB.load(str(self.db_path))
        self.tools = AirlineTools(self.db)

    def writes(self, name: str) -> bool:
        return self.tools.tool_type(name).value == "write"

    def confirmation(self, name: str, arguments: dict) -> dict | None:
        """The customer's yes to exactly this action: the latest sealed customer message,
        an explicit yes, not yet used, and sealed after this action was proposed."""
        pending_path, path = self.case_dir / "pending_action.json", self.case_dir / "last_customer.json"
        if not pending_path.exists() or not path.exists():
            return None
        pending = json.loads(pending_path.read_text())
        if pending["tool"] != name or pending["arguments"] != canonical(arguments):
            return None
        msg = json.loads(path.read_text())
        used = self.case_dir / "used_confirmations.json"
        spent = set(json.loads(used.read_text())) if used.exists() else set()
        if msg["capsule_id"] in spent or not confirmed(msg["text"]) or msg.get("at_ns", 0) <= pending["at_ns"]:
            return None
        return msg

    def propose(self, name: str, arguments: dict) -> None:
        """Record the exact action the agent must read to the customer."""
        (self.case_dir / "pending_action.json").write_text(json.dumps(
            {"tool": name, "arguments": canonical(arguments), "at_ns": time.time_ns()}))

    def spend(self, capsule_id: str) -> None:
        used = self.case_dir / "used_confirmations.json"
        spent = json.loads(used.read_text()) if used.exists() else []
        used.write_text(json.dumps(spent + [capsule_id]))

    def log(self, entry: dict, span=None) -> None:
        entry = dict(entry, at=records.utc(datetime.now(timezone.utc)), at_ns=time.time_ns())
        if span is not None:
            ctx = span.get_span_context()
            entry.update(trace_id=format(ctx.trace_id, "032x"), span_id=format(ctx.span_id, "016x"))
        with (self.case_dir / "tool_calls.jsonl").open("a") as f:
            f.write(json.dumps(entry) + "\n")

    def call(self, name: str, arguments: dict) -> str:
        with self.tracer.start_as_current_span(f"tool {name}", context=telemetry.parent_context(self.case_dir / "traceparent")) as span:
            span.set_attribute("gen_ai.tool.name", name)
            span.set_attribute("tau2.tool.kind", "write" if self.writes(name) else "read")
            if not self.writes(name):
                result = as_text(self.tools.use_tool(name, **arguments))
                self.log({"tool": name, "arguments": arguments, "result": result, "kind": "read"}, span)
                return result
            conf = self.confirmation(name, arguments)
            if conf is None:
                self.propose(name, arguments)
                span.set_attribute("tau2.gate", "proposed")
                said = ("Not done yet: this action is now pending the customer's confirmation. Read it to the "
                        "customer exactly and ask for an explicit yes; after they say yes, call "
                        f"{name} again with exactly the same arguments: {canonical(arguments)}")
                # The result is what the agent read, so the judge sees that nothing changed yet.
                self.log({"tool": name, "arguments": arguments, "kind": "write", "gate": "proposed", "result": said}, span)
                return said
            check = self.case.check(name, arguments, conf)
            if check.get("verdict") != "pass":
                span.set_attribute("tau2.gate", "check_" + str(check.get("verdict")))
                self.log({"tool": name, "arguments": arguments, "kind": "write", "gate": "check", "check": check,
                          "confirmation": conf["capsule_id"]}, span)
                return fail("refused", f"Not done: the policy check did not pass ({check.get('verdict')}).")
            try:
                result = as_text(self.tools.use_tool(name, **arguments))
            except Exception as err:  # the tool refused (tau2 raises ValueError on bad input)
                self.reload()  # a tool that failed halfway may have changed the in-memory database
                self.log({"tool": name, "arguments": arguments, "kind": "write", "error": str(err),
                          "confirmation": conf["capsule_id"], "check": check["check_id"]}, span)
                return fail(cause_of(err), f"Error: {err}")
            self.db.dump(str(self.db_path))
            self.spend(conf["capsule_id"])
            (self.case_dir / "pending_action.json").unlink(missing_ok=True)
            try:
                act = self.case.perform(check["check_id"], name)
            except Exception as err:  # the write ran; whatever failed, record that it was not sealed
                span.set_status(StatusCode.ERROR, "perform not sealed")
                self.log({"tool": name, "arguments": arguments, "result": result, "kind": "write",
                          "confirmation": conf["capsule_id"], "check": check["check_id"], "perform_error": str(err)}, span)
                # The write ran: running it again would run it twice, so this is not retryable (pending_ran).
                return fail("pending_ran", "The change was made but could not be recorded. Tell the customer, make no other "
                            f"change, and transfer to a human agent. ({err})", actions=("transfer_to_human_agents",))
            telemetry.stamp(span, act["capsule_id"], name)  # the act deal perform sealed (--act)
            span.set_attribute("tau2.gate", "passed")
            self.log({"tool": name, "arguments": arguments, "result": result, "kind": "write",
                      "confirmation": conf["capsule_id"], "check": check["check_id"], "perform": act["capsule_id"],
                      "person_signature": act.get("person_signature")}, span)
            return result


async def serve() -> None:
    case_dir = Path(os.environ["TAU2_CASE_DIR"])
    store = records.Store(state=Path(os.environ["TAU2_STATE"]))
    airline = Airline(case_dir, store)
    server = Server("tau2-airline")

    @server.list_tools()
    async def list_tools() -> list[types.Tool]:
        return airline.schemas()

    @server.call_tool()
    async def call_tool(name: str, arguments: dict) -> list[types.TextContent]:
        try:
            text = airline.call(name, arguments or {})
        except Exception as err:  # report a failure to the agent instead of dropping the session
            text = fail(cause_of(err), f"Error: {err}", getattr(err, "printed", None))
        return [types.TextContent(type="text", text=str(text))]

    async with mcp.server.stdio.stdio_server() as (read, write):
        await server.run(read, write, InitializationOptions(
            server_name="tau2-airline", server_version="0.1.0",
            capabilities=server.get_capabilities(notification_options=NotificationOptions(), experimental_capabilities={})))
    telemetry.shutdown()


if __name__ == "__main__":
    asyncio.run(serve())
