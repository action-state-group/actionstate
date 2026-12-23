"""actionstate#1803: policy_compliance.within_fare_rules moved from Python to capsule-engine
(engine/go/outcomes). The engine must give the verdict and evidence state the Python rules give, on the
recorded tau2 airline conversations and on tampered copies of them. The Python reference is composed here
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
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge"))
sys.path.insert(0, str(ROOT / "judge" / "tests"))

import recompute  # noqa: E402
from rollup import combine  # noqa: E402
from test_recompute import DB_PATH, POLICY_PATH, RESULTS_FILE, _request  # noqa: E402
from airline_facts import policy_current_time  # noqa: E402
from tau2_reader import trim_message  # noqa: E402

SEED, TAMPERED = 1803, 600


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
        verdicts = [recompute._check_cancellation(c, r, messages, db, now)[0]
                    for c, r in recompute._tool_calls(messages, "cancel_reservation")]
        verdicts += [recompute._check_basic_economy_modify(c, messages)[0]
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
    values = ["business", "economy", "basic_economy", "yes", "no", "cancelled", "2024-05-15T14:00:00",
              "2024-05-01T10:00:00", "2024-05-16T10:00:00", "not a time", "", None, 0, 7, True, ["x"], {"x": 1}]
    for _ in range(rng.randint(1, 3)):
        kind = rng.choice(["field", "field", "field", "argument", "drop", "truncate", "say", "call"])
        results = [m for m in messages if m.get("role") == "tool" and (m.get("content") or "").startswith("{")]
        calls = [c for m in messages for c in m.get("tool_calls") or []]
        if kind == "field" and results:
            m = rng.choice(results)
            try:
                payload = json.loads(m["content"])
            except json.JSONDecodeError:
                continue
            name = rng.choice(["reservation_id", "created_at", "cabin", "insurance", "flights", "passengers"])
            if rng.random() < 0.2:
                payload.pop(name, None)
            else:
                payload[name] = rng.choice(values)
            m["content"] = json.dumps(payload)
        elif kind == "argument" and calls:
            c = rng.choice(calls)
            c.setdefault("arguments", {})[rng.choice(["amount", "reservation_id"])] = rng.choice(
                [50, 100, 150, 200, -50, 0, 12.5, "150", None, True, "ZZZ999"])
        elif kind == "drop" and messages:
            messages.pop(rng.randrange(len(messages)))
        elif kind == "truncate" and results:
            m = rng.choice(results)
            m["content"] = m["content"][: rng.randrange(len(m["content"]) + 1)]
        elif kind == "say":
            messages.insert(rng.randrange(len(messages) + 1), {"role": "user", "content": rng.choice(
                ["I was sick.", "The storm, you know.", "Sické.", "I changed my mind."])})
        elif kind == "call" and calls:
            c = rng.choice(calls)
            c["name"] = rng.choice(["send_certificate", "cancel_reservation", "update_reservation_flights"])
    return messages


@unittest.skipUnless(os.environ.get("CAPSULE_ENGINE"), "needs CAPSULE_ENGINE, built from engine/go")
class EngineMatchesThePythonRules(unittest.TestCase):
    def same(self, name, request):
        self.assertEqual(engine_rules(request), python_rules(request),
                         f"{name}: {json.dumps(request['agent_interaction'])[:2000]}")

    def test_the_policy_states_a_time(self):
        self.assertIsNotNone(policy_current_time(pathlib.Path(POLICY_PATH).read_text()))

    def test_every_recorded_conversation_with_such_a_call(self):
        cases = recorded()
        self.assertGreater(len(cases), 50)
        for name, messages in cases:
            self.same(name, _request(messages))

    def test_tampered_copies(self):
        rng, cases, seen = random.Random(SEED), recorded(), set()
        for i in range(TAMPERED):
            name, messages = rng.choice(cases)
            request = _request(tamper(rng, messages),
                               policy=rng.choice([POLICY_PATH] * 9 + ["/no/such/policy.md"]),
                               booking_db=rng.choice([DB_PATH] * 4 + ["/no/such/db.json", None]))
            self.same(f"tampered {i} of {name} (seed {SEED})", request)
            seen.add(python_rules(request))
        self.assertGreaterEqual(seen, {("met", None), ("not_met", None), ("not_evaluable", "INSUFFICIENT"),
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
