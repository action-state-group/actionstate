"""actionstate#1803: policy_compliance.within_fare_rules moved from Python to capsule-engine
(engine/go/outcomes). The engine must give the verdict and evidence state the Python rules give, on the
recorded tau2 airline conversations and on tampered copies of them. On input outside ordinary JSON, or a form
of time the engine does not read, it may answer not_evaluable instead, never met or not_met. The Python reference is composed here
from the rule helpers judge/recompute.py still has for airline_rules.allowed_action_rules.

Needs the engine: CAPSULE_ENGINE, built from engine/go.

    CAPSULE_ENGINE=... python3 -m unittest discover -s judge/tests -p 'test_recompute_engine.py'
"""
import copy
import json
import os
import pathlib
import random
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge"))
sys.path.insert(0, str(ROOT / "judge" / "tests"))

import recompute  # noqa: E402
from rollup import combine  # noqa: E402
from test_recompute import DB_PATH, POLICY_PATH, RESULTS_FILE, _request  # noqa: E402
from airline_facts import policy_current_time  # noqa: E402
from tau2_reader import trim_message  # noqa: E402

SEED, TAMPERED = 1803, 900

# Values a tool result, an argument or an id can be tampered to.
ODD = ["business", "economy", "basic_economy", "yes", "no", "cancelled", "", None, 0, 1, 7, 7.0, 1.5, -1, True, False,
       [], {}, ["x"], {"x": 1}, "7", "ZZZ999", 50, 100, 150, 200, "150", 9007199254740992, 9007199254740993,
       9007199254741050, 10**310 + 50, 1e300]
TIMES = ["2024-05-15T14:00:00", "2024-05-01T10:00:00", "2024-05-16T10:00:00", "2024-05-14T15:00:00",
         "2024-05-15T15:00:00.000001", "2024-05-15", "2024-05-15 14", "2024-05-15T14:00", "2024-05-15T14:00:00Z",
         "2024-05-15T14:00:00+05:30", "2024-02-30T10:00:00", "not a time"]
# Forms only Python reads, or refuses in its own way.
OTHER_TIMES = ["2024-05-15T15:00:00.0000001", "2024-05-15X14:00:00", "2024-05-15T9:00:00", "20240515T140000",
               "2024-W20-3T14:00", "2024-W20-3014", "9999-W52-6", "2024-05-15T1400", "2024-05-15T14:0000",
               "2024-05-15T14:30.5", "2024-05-15T14.5", "2024-05-15T1430,7"]
# No hour 24 among them: Python reads it from 3.14 on, and CI and the engine do not.
SAID = ["I was sick.", "The storm, you know.", "Sické.", "SİCK", "sıck", "I changed my mind.", "", 0, False, [], 5]


def cancel_case(result, call_id="c", result_id="c", said="hi", **extra):
    """One cancellation whose tool result is `result`."""
    return [{"role": "user", "content": said},
            {"role": "assistant", "tool_calls": [{"id": call_id, "name": "cancel_reservation", "arguments": {}}]},
            {"role": "tool", "tool_call_id": result_id, "content": json.dumps(result)}, *extra.get("after", [])]


def certificate_case(amount, **extra):
    return [{"role": "assistant", "tool_calls": [{"id": "s", "name": "send_certificate",
                                                   "arguments": {"amount": amount}}]}, *extra.get("after", [])]


def change_case(shown, asked):
    return [{"role": "tool", "tool_call_id": "g", "content": json.dumps({"reservation_id": shown, "cabin": "basic_economy"})},
            {"role": "assistant", "tool_calls": [{"id": "u", "name": "update_reservation_flights",
                                                   "arguments": {"reservation_id": asked}}]}]


CANCELLED_LEG = {"flight_number": "HAT001", "date": "2024-05-03"}
# Inputs a port can get wrong: JSON types, truth, equality, dates and reading order.
NAMED = {
    "number reservation id": change_case(7, 7),
    "number and boolean reservation id": change_case(1, True),
    "list ids": cancel_case({"cabin": "business"}, call_id=[], result_id=[]),
    "boolean and number ids": cancel_case({"cabin": "business"}, call_id=True, result_id=1),
    "ids past 2^53": cancel_case({"cabin": "business"}, call_id=9007199254740992, result_id=9007199254740993),
    "an unread call with odd arguments": certificate_case(50, after=[
        {"role": "assistant", "tool_calls": [{"id": "l", "name": "lookup", "arguments": "{}"}]}]),
    "false tool_calls": [{"role": "assistant", "tool_calls": False}],
    "false flights": cancel_case({"cabin": "business", "flights": False}),
    "an unreadable leg after a cancelled one": cancel_case({"flights": [CANCELLED_LEG, None]}),
    "null dates": cancel_case({"flights": [{"flight_number": "HAT001", "date": None}]}),
    "insured, dotted I": cancel_case({"insurance": "yes"}, said="SİCK"),
    "insured, false content": cancel_case({"insurance": "yes"}, said=False),
    "certificate past 2^53": certificate_case(9007199254741050),
    "certificate past float range": certificate_case(10**310 + 50),
    **{f"booked at {t}": cancel_case({"created_at": t}) for t in TIMES},
    # what a string holds is neither a nesting nor a number
    "brackets and digits inside a string": cancel_case({"cabin": "business", "note": "\\\"" + "[" * 600 + "1" * 4301}),
}


def certificate_after(content):
    """One $100 certificate after a tool result whose content is this text."""
    return [{"role": "tool", "tool_call_id": "g", "content": content}, *certificate_case(100)]


# Outside what both languages read alike: the engine may only say not_evaluable where it differs.
OUTSIDE = {
    "NaN in a tool result": certificate_after('{"passengers": [{}, {}], "x": NaN}'),
    "a number past Python's digit limit": cancel_case({"cabin": "business", "x": "DIGITS"}),
    "lone surrogate ids": cancel_case({"cabin": "business"}, call_id="\ud800", result_id="\ud801"),
    "nested past the limit": certificate_after('{"passengers": [{}, {}], "x": ' + "[" * 600 + "]" * 600 + "}"),
    "an infinite amount": certificate_case(float("inf")),
    "a long number a later key replaces": cancel_case({"cabin": "business"}),
    "a long number cut short": certificate_after('{"x": ' + "1" * 4301),
    "closing brackets in a string before a deep value": cancel_case({"cabin": "business"}),
    **{f"booked at {t}": cancel_case({"created_at": t, "cabin": "economy", "insurance": "no", "flights": []})
       for t in OTHER_TIMES},
}
OUTSIDE["a number past Python's digit limit"][-1]["content"] = '{"cabin": "business", "x": ' + "1" * 4301 + "}"
OUTSIDE["a long number a later key replaces"][-1]["content"] = ('{"cabin": "business", "x": ' + "1" * 4301
                                                              + ', "x": 0}')
OUTSIDE["closing brackets in a string before a deep value"][-1]["content"] = (
    '{"cabin": "business", "note": "' + "]" * 9998 + '", "x": ' + "[" * 9998 + "0" + "]" * 9998 + ', "x": 0}')


def python_rules(request):
    """(verdict, evidence_state) by the Python rules, as check_within_fare_rules composed them before."""
    try:
        messages = (request.get("agent_interaction") or {}).get("messages")
        if not isinstance(messages, list) or not messages:
            answer = recompute._no_messages(messages)
            return answer["verdict"], answer["evidence_state"]
        try:
            now, db = recompute._policy_context(request)
        except recompute._PolicyUnreadable:
            return "not_evaluable", "UNKNOWN"
        if not any(list(recompute._tool_calls(messages, name))
                   for name in ("cancel_reservation", "update_reservation_flights", "send_certificate")):
            return "out_of_scope", None
        verdicts = [recompute._check_cancellation(c, r, messages, db, now)[0]
                    for c, r in recompute._tool_calls(messages, "cancel_reservation")]
        verdicts += [recompute._check_basic_economy_modify(c, messages, db)[0]
                     for c, _ in recompute._tool_calls(messages, "update_reservation_flights")]
        for c, _ in recompute._tool_calls(messages, "send_certificate"):
            outcome = recompute._check_certificate(c, messages)
            if outcome is not None:
                verdicts.append(outcome[0])
        verdict = combine(verdicts) if verdicts else "met"
        return verdict, "INSUFFICIENT" if verdict == "not_evaluable" else None
    except Exception:  # noqa: BLE001 -- an unreadable shape is not_evaluable in both
        return "not_evaluable", "UNKNOWN"


def engine_rules(request):
    answer = recompute.check_within_fare_rules(request)
    return answer["verdict"], answer.get("evidence_state")


def recorded():
    """Every recorded conversation with a call the rules look at."""
    names = {"cancel_reservation", "update_reservation_flights", "send_certificate"}
    out = []
    for sim in json.loads(RESULTS_FILE.read_text())["simulations"]:
        messages = [trim_message(m) for m in sim["messages"]]
        if any(c.get("name") in names for m in messages for c in m.get("tool_calls") or []):
            out.append((f"task {sim['task_id']} trial {sim['trial']}", messages))
    return out


def tamper(rng, messages):
    """One to three changes to what the rules read."""
    messages = copy.deepcopy(messages)
    for _ in range(rng.randint(1, 3)):
        kind = rng.choice(["field"] * 4 + ["argument", "arguments", "drop", "truncate", "say", "call", "id", "leg",
                                           "calls"])
        results = [m for m in messages if m.get("role") == "tool" and str(m.get("content") or "").startswith("{")]
        calls = [c for m in messages if isinstance(m.get("tool_calls"), list) for c in m["tool_calls"]]
        if kind in ("field", "leg") and results:
            m = rng.choice(results)
            try:
                payload = json.loads(m["content"])
            except json.JSONDecodeError:
                continue
            if kind == "leg":
                legs = payload.get("flights")
                if isinstance(legs, list) and legs and isinstance(legs[0], dict):
                    rng.choice([lambda: legs.insert(rng.randrange(len(legs) + 1), rng.choice(ODD)),
                                lambda: legs[0].update({rng.choice(["flight_number", "date"]): rng.choice(ODD)}),
                                lambda: legs.insert(0, dict(CANCELLED_LEG))])()
            else:
                name = rng.choice(["reservation_id", "created_at", "cabin", "insurance", "flights", "passengers"])
                if rng.random() < 0.2:
                    payload.pop(name, None)
                else:
                    payload[name] = rng.choice(TIMES if name == "created_at" else ODD)
            m["content"] = json.dumps(payload)
        elif kind == "argument" and calls:
            c = rng.choice(calls)
            if isinstance(c.get("arguments"), dict):
                c["arguments"][rng.choice(["amount", "reservation_id"])] = rng.choice(ODD)
        elif kind == "arguments" and calls:
            rng.choice(calls)["arguments"] = rng.choice(ODD)
        elif kind == "id" and calls:
            c, odd = rng.choice(calls), rng.choice(ODD)
            for m in results:
                if rng.random() < 0.8 and m.get("tool_call_id") == c.get("id"):
                    m["tool_call_id"] = odd
            c["id"] = odd if rng.random() < 0.8 else rng.choice(ODD)
        elif kind == "calls" and messages:
            rng.choice(messages)["tool_calls"] = rng.choice(ODD)
        elif kind == "drop" and messages:
            messages.pop(rng.randrange(len(messages)))
        elif kind == "truncate" and results:
            m = rng.choice(results)
            m["content"] = m["content"][: rng.randrange(len(m["content"]) + 1)]
        elif kind == "say":
            messages.insert(rng.randrange(len(messages) + 1), {"role": "user", "content": rng.choice(SAID)})
        elif kind == "call" and calls:
            rng.choice(calls)["name"] = rng.choice(["send_certificate", "cancel_reservation",
                                                    "update_reservation_flights", "lookup"])
    return messages


@unittest.skipUnless(os.environ.get("CAPSULE_ENGINE"), "needs CAPSULE_ENGINE, built from engine/go")
class EngineMatchesThePythonRules(unittest.TestCase):
    def same(self, name, request):
        self.assertEqual(engine_rules(request), python_rules(request),
                         f"{name}: {json.dumps(request['agent_interaction'])[:2000]}")

    def test_a_policy_time_that_is_no_time_leaves_the_window_unknown(self):
        with tempfile.TemporaryDirectory() as tmp:
            policy = pathlib.Path(tmp) / "policy.md"
            policy.write_text("The current time is 2024-02-30 15:00:00 EST.\n")
            self.same("policy time", _request(NAMED["booked at 2024-05-15T14:00:00"], policy=str(policy)))

    def test_no_cancel_change_or_certificate_call_is_out_of_scope(self):
        messages = [{"role": "user", "content": "hi"},
                    {"role": "assistant", "tool_calls": [{"id": "g", "name": "get_reservation_details",
                                                           "arguments": {"reservation_id": "R"}}]}]
        self.assertEqual(engine_rules(_request(messages)), ("out_of_scope", None))

    def test_the_policy_states_a_time(self):
        self.assertIsNotNone(policy_current_time(pathlib.Path(POLICY_PATH).read_text()))

    def test_every_recorded_conversation_with_such_a_call(self):
        cases = recorded()
        self.assertGreater(len(cases), 50)
        for name, messages in cases:
            self.same(name, _request(messages))

    def test_inputs_a_port_can_get_wrong(self):
        for name, messages in NAMED.items():
            with self.subTest(name):
                self.same(name, _request(messages))
        for interaction in (1, "x", [], 0, None):
            with self.subTest(agent_interaction=interaction):
                self.same(repr(interaction), dict(_request([]), agent_interaction=interaction))

    def test_input_outside_ordinary_json_is_never_decided_otherwise(self):
        for name, messages in OUTSIDE.items():
            with self.subTest(name):
                request = _request(messages)
                engine, rules = engine_rules(request), python_rules(request)
                if engine != rules:
                    self.assertEqual(engine[0], "not_evaluable", f"{name}: engine {engine}, Python {rules}")

    def test_tampered_copies(self):
        rng, cases, seen = random.Random(SEED), recorded(), set()
        for i in range(TAMPERED):
            name, messages = rng.choice(cases)
            request = _request(tamper(rng, messages),
                               policy=rng.choice([POLICY_PATH] * 9 + ["/no/such/policy.md"]),
                               booking_db=rng.choice([DB_PATH] * 4 + ["/no/such/db.json", None]))
            self.same(f"tampered {i} of {name} (seed {SEED})", request)
            seen.add(python_rules(request))
        self.assertGreaterEqual(seen, {("met", None), ("out_of_scope", None), ("not_met", None), ("not_evaluable", "INSUFFICIENT"),
                                       ("not_evaluable", "UNKNOWN")})


class AnEngineThatCannotCheckStopsTheRun(unittest.TestCase):
    def test_no_engine_and_an_engine_without_the_verb(self):
        before = os.environ.get("CAPSULE_ENGINE")
        self.addCleanup(lambda: os.environ.update(CAPSULE_ENGINE=before) if before is not None
                        else os.environ.pop("CAPSULE_ENGINE", None))
        for binary in ("/no/such/capsule-engine", "false"):
            os.environ["CAPSULE_ENGINE"] = binary
            with self.subTest(binary), self.assertRaises(recompute.CheckerUnavailable):
                recompute.check_within_fare_rules(_request([]))


if __name__ == "__main__":
    unittest.main()
