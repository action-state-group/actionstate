"""Unit tests for judge/report_spec.py's pure functions: get_path, the three
source extractors (case rows are exercised indirectly through
build_report_from_records's own plumbing in the fresh-env e2e, not here --
select_case_rows is a thin capsulectl-I/O wrapper, same carve-out
judge/tests/test_rollup_day.py makes for collect_reports()), compute_metric,
evaluate_group, and build_report_from_records over an in-memory rows_by_name
(no capsulectl, no book -- the engine's own contract-building and claim
evaluation, isolated from I/O).
"""
import datetime
import hashlib
import json
import pathlib
import shutil
import sys
import tempfile
import unittest
from unittest import mock

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

from report_spec import (UNREADABLE, MetricUnknown, ReportSpecError, _offset_matches, apply_field_projections,  # noqa: E402
                          build_documents, build_rows, case_row, compute_metric, contract_ref,
                          evaluate_group, extract_flatten_rows, extract_tool_result_rows,
                          get_path, load_spec, render_title, safe_filename, select_case_rows, select_record_rows,
                          task_record_checks)
from safe_expr import ExprError  # noqa: E402
import evidence_contract  # noqa: E402

# #798: what origin/main 48b37b92 built from each spec at version 1 (Tau2NoJudgeSpec and
# AgentActivityStarterSpec, test_version_1_keeps_its_old_output_byte_for_byte).
TAU2_V1_SHA256 = "3d1ccd414018cdd496794768dae7b320950dc0269eea53a36a8db67d164172f7"
STARTER_V1_SHA256 = "eac6c4fd96f1cac696e884763518ae2d1acf196950989c0bccffe7fabed43a71"
RESULT_SCHEMA = pathlib.Path(__file__).resolve().parents[2] / "vectors" / "skills" / "evidence-result-v0.json"


def _hexed(rows_by_name):
    """The rows with each capsule id replaced by a 64-hex one, as a real book's are, so a Result
    built from them validates."""
    return {name: [dict(r, __capsule_id=hashlib.sha256(r["__capsule_id"].encode()).hexdigest())
                   if "__capsule_id" in r else r for r in rows] for name, rows in rows_by_name.items()}


def _validate(doc):
    import jsonschema
    jsonschema.Draft202012Validator(json.loads(RESULT_SCHEMA.read_text())).validate(doc)


def _structure(*items):
    """A record sealed without text: (role, nonempty, call_ids, answers) per message."""
    out = []
    for role, nonempty, calls, answers in items:
        m = {"role": role, "nonempty": nonempty}
        if calls:
            m["tool_calls"] = [{"id": c} for c in calls]
        if answers:
            m["tool_call_id"] = answers
        out.append(m)
    return out


class TaskRecordChecks(unittest.TestCase):
    ALL = ("task_message_first", "call_results_in_order", "final_reply")
    GOOD = _structure(("user", True, (), None), ("assistant", False, ("a",), None), ("tool", True, (), "a"),
                      ("assistant", True, (), None))

    def answers(self, messages):
        got = task_record_checks(messages)
        self.assertEqual(tuple(got), self.ALL)
        return tuple(got.values())

    def test_complete_record_without_text(self):
        self.assertEqual(self.answers(self.GOOD), ("yes", "yes", "yes"))

    def test_complete_record_with_text_as_tau2_seals_it(self):
        msgs = [{"role": "user", "content": "hi"},
                {"role": "assistant", "content": None, "tool_calls": [{"id": "a", "name": "f"}]},
                {"role": "tool", "tool_call_id": "a", "content": "ok"},
                {"role": "assistant", "content": "done"}]
        self.assertEqual(self.answers(msgs), ("yes", "yes", "yes"))

    def test_absent_or_malformed_messages_cannot_tell(self):
        for msgs in (None, "x", ["x"]):
            self.assertEqual(self.answers(msgs), ("cannot_tell",) * 3)

    def test_no_tool_call_is_not_applicable(self):
        self.assertEqual(self.answers(_structure(("user", True, (), None), ("assistant", True, (), None))),
                         ("not_applicable",) * 3)
        self.assertEqual(self.answers([]), ("not_applicable",) * 3)

    def test_the_agent_acting_before_the_person_wrote_is_no(self):
        msgs = _structure(("assistant", False, ("a",), None), ("user", True, (), None), ("tool", True, (), "a"),
                          ("assistant", True, (), None))
        self.assertEqual(self.answers(msgs)[0], "no")
        empty = _structure(("user", False, (), None), ("assistant", False, ("a",), None), ("tool", True, (), "a"),
                           ("assistant", True, (), None))
        self.assertEqual(self.answers(empty)[0], "no")

    def test_missing_duplicate_or_early_return_is_no(self):
        missing = _structure(("user", True, (), None), ("assistant", False, ("a", "b"), None), ("tool", True, (), "a"),
                             ("assistant", True, (), None))
        dup = _structure(("user", True, (), None), ("assistant", False, ("a",), None), ("tool", True, (), "a"),
                         ("tool", True, (), "a"), ("assistant", True, (), None))
        early = _structure(("user", True, (), None), ("tool", True, (), "a"), ("assistant", False, ("a",), None),
                           ("assistant", True, (), None))
        for msgs in (missing, dup, early):
            self.assertEqual(self.answers(msgs)[1], "no")

    def test_a_call_id_used_twice_or_absent_is_no(self):
        twice = _structure(("user", True, (), None), ("assistant", False, ("a", "a"), None), ("tool", True, (), "a"),
                           ("tool", True, (), "a"), ("assistant", True, (), None))
        absent = [{"role": "user", "nonempty": True}, {"role": "assistant", "nonempty": False, "tool_calls": [{}]},
                  {"role": "tool", "nonempty": True}, {"role": "assistant", "nonempty": True}]
        self.assertEqual(self.answers(twice)[1], "no")
        self.assertEqual(self.answers(absent)[1], "no")

    def test_no_final_reply_is_no(self):
        none = self.GOOD[:3]
        empty = self.GOOD[:3] + _structure(("assistant", False, (), None))
        more_calls = self.GOOD[:3] + _structure(("assistant", True, ("b",), None))
        for msgs in (none, empty, more_calls):
            self.assertEqual(self.answers(msgs)[2], "no")

    def test_final_reply_must_come_after_the_last_return(self):
        msgs = _structure(("user", True, (), None), ("assistant", True, ("a",), None), ("assistant", True, (), None),
                          ("tool", True, (), "a"))
        self.assertEqual(self.answers(msgs)[2], "no")

    def test_a_call_with_no_return_at_all_has_no_final_reply(self):
        self.assertEqual(self.answers(_structure(("user", True, (), None), ("assistant", True, ("a",), None))),
                         ("yes", "no", "no"))

    def test_a_reply_followed_by_another_call_is_not_a_final_reply(self):
        msgs = _structure(("user", True, (), None), ("assistant", False, ("a",), None), ("tool", True, (), "a"),
                          ("assistant", True, (), None), ("assistant", False, ("b",), None))
        self.assertEqual(self.answers(msgs)[2], "no")

    def test_malformed_tool_calls_cannot_tell_instead_of_raising(self):
        for bad in ([None], ["x"], "abc", 1, {"id": "a"}):
            msgs = [{"role": "user", "nonempty": True}, {"role": "assistant", "nonempty": True, "tool_calls": bad}]
            self.assertEqual(self.answers(msgs), ("cannot_tell",) * 3, bad)

    def test_content_parts_without_text_are_empty_as_the_builder_reads_them(self):
        blank = [{"type": "text", "text": "  "}]
        msgs = [{"role": "user", "content": blank},
                {"role": "assistant", "tool_calls": [{"id": "a"}]},
                {"role": "tool", "tool_call_id": "a", "content": "x"},
                {"role": "assistant", "content": blank}]
        self.assertEqual(self.answers(msgs), ("no", "yes", "no"))
        msgs[0]["content"] = msgs[3]["content"] = [{"type": "text", "text": "hi"}]
        self.assertEqual(self.answers(msgs), ("yes", "yes", "yes"))

    def test_case_rows_carry_the_three_answers(self):
        entry = {"capsule_id": "c1", "appended_at": "2026-11-20T10:00:00Z"}
        body = {"case": {"benchmark": "s", "domain": "d", "task_id": "t", "trial": 0},
                "agent_interaction": {"mode": "structure", "messages": self.GOOD}}
        with mock.patch("report_spec.list_capsules", return_value=[entry]), \
                mock.patch("report_spec.payload", return_value=body), \
                mock.patch("report_spec.provenance_mode_of", return_value="backfilled"):
            rows = select_case_rows(None, "p")
        self.assertEqual({k: rows[0][k] for k in self.ALL}, dict.fromkeys(self.ALL, "yes"))
        self.assertEqual(rows[0]["tool_call_count"], 1)
        self.assertEqual(rows[0]["__provenance_mode"], "backfilled")

    def test_a_malformed_record_makes_a_row_with_cannot_tell_not_a_crash(self):
        entry = {"capsule_id": "c1", "appended_at": "2026-11-20T10:00:00Z"}
        for bad in (1, [None], "abc"):
            body = {"case": {"benchmark": "s", "domain": "d", "task_id": "t", "trial": 0},
                    "agent_interaction": {"messages": [{"role": "assistant", "tool_calls": bad}]}}
            with mock.patch("report_spec.list_capsules", return_value=[entry]), \
                    mock.patch("report_spec.payload", return_value=body), \
                    mock.patch("report_spec.provenance_mode_of", return_value=None):
                rows = select_case_rows(None, "p")
            self.assertEqual({k: rows[0][k] for k in self.ALL}, dict.fromkeys(self.ALL, "cannot_tell"), bad)


class ApplyFieldProjections(unittest.TestCase):
    def test_plain_dotted_path(self):
        row = {}
        apply_field_projections(row, {"peer": {"id": "peer-a"}}, {"peer_id": "peer.id"})
        self.assertEqual(row["peer_id"], "peer-a")

    def test_join_reads_back_already_projected_fields_in_declaration_order(self):
        row = {"day": "2026-09-23"}
        apply_field_projections(row, {"peer": {"id": "peer-a"}},
                                 {"peer_id": "peer.id", "peer_day": {"join": ["peer_id", "day"]}})
        self.assertEqual(row["peer_day"], "peer-a/2026-09-23")

    def test_join_custom_separator(self):
        row = {"day": "2026-09-23"}
        apply_field_projections(row, {"peer": {"id": "peer-a"}},
                                 {"peer_id": "peer.id", "peer_day": {"join": ["peer_id", "day"], "sep": "|"}})
        self.assertEqual(row["peer_day"], "peer-a|2026-09-23")

    def test_unsupported_projection_shape_fails_closed(self):
        with self.assertRaises(ReportSpecError):
            apply_field_projections({}, {}, {"x": 42})


class SelectRecordRows(unittest.TestCase):
    """select_record_rows is the kind: record source's own capsulectl-I/O
    wrapper (list_capsules/payload), same carve-out as select_case_rows gets
    from this file's own module docstring -- exercised here with
    list_capsules/payload monkeypatched (mesh-llm's real export format does
    not exist yet, so there is no live book this can run against), not
    through a real capsulectl process."""

    ENTRIES = [
        {"capsule_id": "cap1", "appended_at": "2026-09-23T10:00:00Z"},
        {"capsule_id": "cap2", "appended_at": "2026-09-23T11:00:00Z"},
        {"capsule_id": "cap3", "appended_at": "2026-09-24T10:00:00Z"},
    ]
    BODIES = {
        "cap1": {"record_type": "mesh-settlement-exchange/v1", "peer": {"id": "peer-a"}, "served": 10},
        "cap2": {"record_type": "something-else/v1", "peer": {"id": "peer-a"}, "served": 99},
        "cap3": {"record_type": "mesh-settlement-exchange/v1", "peer": {"id": "peer-b"}, "served": 5},
    }

    def _select(self, **kwargs):
        with mock.patch("report_spec.list_capsules", return_value=self.ENTRIES), \
             mock.patch("report_spec.payload", side_effect=lambda ctl, prof, cid: self.BODIES[cid]):
            return select_record_rows("capsulectl", "profile", **kwargs)

    def test_only_matching_record_type_is_selected(self):
        rows = self._select(match={"record_type": "mesh-settlement-exchange/v1"})
        self.assertEqual({r["__capsule_id"] for r in rows}, {"cap1", "cap3"})

    def test_fields_are_projected_by_dotted_path(self):
        rows = self._select(match={"record_type": "mesh-settlement-exchange/v1"},
                             fields={"peer_id": "peer.id", "served": "served"})
        by_capsule = {r["__capsule_id"]: r for r in rows}
        self.assertEqual(by_capsule["cap1"]["peer_id"], "peer-a")
        self.assertEqual(by_capsule["cap1"]["served"], 10)
        self.assertEqual(by_capsule["cap3"]["peer_id"], "peer-b")

    def test_date_range_is_applied(self):
        rows = self._select(match={"record_type": "mesh-settlement-exchange/v1"},
                             date_from=datetime.date(2026, 9, 24))
        self.assertEqual({r["__capsule_id"] for r in rows}, {"cap3"})

    def test_no_match_selects_nothing(self):
        rows = self._select(match={"record_type": "nonexistent/v1"})
        self.assertEqual(rows, [])


class GetPath(unittest.TestCase):
    def test_nested_dict(self):
        self.assertEqual(get_path({"case": {"domain": "airline"}}, "case.domain"), "airline")

    def test_missing_hop_is_none(self):
        self.assertIsNone(get_path({"case": {}}, "case.domain"))
        self.assertIsNone(get_path({}, "case.domain"))

    def test_non_dict_hop_is_none_not_a_crash(self):
        self.assertIsNone(get_path({"case": "not-a-dict"}, "case.domain"))


class ExtractToolResultRows(unittest.TestCase):
    MESSAGES = [
        {"role": "assistant", "tool_calls": [{"id": "c1", "name": "cancel_reservation",
                                               "arguments": {"reservation_id": "R1"}}]},
        {"role": "tool", "tool_call_id": "c1",
         "content": '{"reservation_id": "R1", "payment_history": [{"payment_id": "p1", "amount": 100}]}'},
        {"role": "assistant", "tool_calls": [{"id": "c2", "name": "get_reservation_details"}]},
        {"role": "tool", "tool_call_id": "c2", "content": '{"reservation_id": "R1"}'},
    ]
    CASE_ROW = {"case_id": "tau2:airline:task-1:trial-0", "day": "2026-09-23",
                "tool_call_count": 2, "__capsule_id": "cap1", "__messages": MESSAGES}

    def test_only_the_named_tool_is_extracted(self):
        rows = extract_tool_result_rows([self.CASE_ROW], "cancel_reservation")
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["reservation_id"], "R1")
        self.assertEqual(rows[0]["payment_history"], [{"payment_id": "p1", "amount": 100}])

    def test_parent_scalars_are_carried_not_the_raw_messages(self):
        rows = extract_tool_result_rows([self.CASE_ROW], "cancel_reservation")
        self.assertEqual(rows[0]["case_id"], "tau2:airline:task-1:trial-0")
        self.assertEqual(rows[0]["day"], "2026-09-23")
        self.assertEqual(rows[0]["__capsule_id"], "cap1")
        self.assertNotIn("__messages", rows[0])

    def test_no_matching_calls_is_an_empty_list(self):
        rows = extract_tool_result_rows([self.CASE_ROW], "book_reservation")
        self.assertEqual(rows, [])

    def _one_result(self, content=None, with_result=True):
        messages = [{"role": "assistant", "tool_calls": [{"id": "c1", "name": "cancel_reservation"}]}]
        if with_result:
            messages.append({"role": "tool", "tool_call_id": "c1", "content": content})
        return extract_tool_result_rows([dict(self.CASE_ROW, __messages=messages)], "cancel_reservation")

    def test_unparseable_tool_result_is_an_unreadable_row_not_skipped(self):
        # Skipped, it read as "no cancellation" and a forall over it was met.
        for rows in (self._one_result("not json"), self._one_result('["a list"]'),
                     self._one_result(with_result=False), self._one_result("")):
            self.assertEqual(len(rows), 1)
            self.assertIn(UNREADABLE, rows[0])
            self.assertEqual(rows[0]["__capsule_id"], "cap1")
            self.assertEqual(rows[0]["day"], "2026-09-23")

    def test_a_result_setting_a_protected_field_is_unreadable_and_keeps_provenance(self):
        for field in ("__capsule_id", "day", "case_id", "__unreadable"):
            rows = self._one_result(json.dumps({"reservation_id": "R1", field: "elsewhere"}))
            self.assertIn(UNREADABLE, rows[0])
            self.assertEqual(rows[0]["__capsule_id"], "cap1")
            self.assertEqual(rows[0]["day"], "2026-09-23")
            self.assertEqual(rows[0]["case_id"], "tau2:airline:task-1:trial-0")


class ExtractFlattenRows(unittest.TestCase):
    def test_one_row_per_entry_carrying_parent_scalars(self):
        parent = [{"case_id": "c1", "day": "2026-09-23", "__capsule_id": "cap1",
                   "payment_history": [{"payment_id": "p1", "amount": 430},
                                       {"payment_id": "p2", "amount": -430}]}]
        rows = extract_flatten_rows(parent, "payment_history")
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[0]["case_id"], "c1")
        self.assertEqual(rows[0]["amount"], 430)
        self.assertEqual(rows[1]["amount"], -430)

    def test_offset_match_found_within_the_same_parent_list(self):
        parent = [{"__capsule_id": "cap1",
                   "payment_history": [{"payment_id": "p1", "amount": 430},
                                       {"payment_id": "p2", "amount": -430}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        self.assertTrue(rows[0]["__has_offset_match"])
        self.assertTrue(rows[1]["__has_offset_match"])

    def test_offset_match_never_crosses_parent_lists(self):
        # Two different reservations' payment histories must not satisfy each
        # other's offset -- same-case correlation only, scoped per parent row.
        parent = [
            {"__capsule_id": "cap1", "payment_history": [{"payment_id": "p1", "amount": 430}]},
            {"__capsule_id": "cap2", "payment_history": [{"payment_id": "p2", "amount": -430}]},
        ]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        self.assertFalse(rows[0]["__has_offset_match"])
        self.assertFalse(rows[1]["__has_offset_match"])

    def test_unmatched_refund_has_no_offset_match(self):
        parent = [{"__capsule_id": "cap1", "payment_history": [{"payment_id": "p1", "amount": -50}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        self.assertFalse(rows[0]["__has_offset_match"])

    def test_where_filters_after_offset_match_is_computed(self):
        parent = [{"__capsule_id": "cap1",
                   "payment_history": [{"payment_id": "p1", "amount": 430},
                                       {"payment_id": "p2", "amount": -430}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount", where="amount < 0")
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["amount"], -430)
        self.assertTrue(rows[0]["__has_offset_match"])

    def test_missing_or_non_list_field_is_an_unreadable_row_not_a_crash(self):
        for parent in ([{"__capsule_id": "cap1", "payment_history": "not-a-list"}],
                       [{"__capsule_id": "cap1"}],
                       [{"__capsule_id": "cap1", "payment_history": None}]):
            rows = extract_flatten_rows(parent, "payment_history")
            self.assertEqual(len(rows), 1)
            self.assertIn(UNREADABLE, rows[0])
            self.assertEqual(rows[0]["__capsule_id"], "cap1")

    def test_an_empty_list_is_no_rows_not_unreadable(self):
        self.assertEqual(extract_flatten_rows([{"__capsule_id": "cap1", "payment_history": []}],
                                              "payment_history"), [])

    def test_non_dict_entries_are_unreadable_rows(self):
        parent = [{"__capsule_id": "cap1", "payment_history": [1, 2, {"amount": 3}]}]
        rows = extract_flatten_rows(parent, "payment_history")
        self.assertEqual(len(rows), 3)
        self.assertEqual(sum(UNREADABLE in r for r in rows), 2)
        self.assertEqual(rows[2]["amount"], 3)

    def test_an_unreadable_parent_stays_unreadable(self):
        parent = [{"__capsule_id": "cap1", "day": "d1", UNREADABLE: "result missing"}]
        rows = extract_flatten_rows(parent, "payment_history")
        self.assertEqual(rows, [{"__capsule_id": "cap1", "day": "d1", UNREADABLE: "result missing"}])

    def test_a_child_entry_never_overwrites_provenance_or_grouping(self):
        for field, value in (("__capsule_id", "unrelated"), ("day", "2026-01-01"), ("case_id", "other"),
                             ("region", "eu")):
            parent = [{"__capsule_id": "cap1", "day": "d1", "case_id": "c1", "region": "us",
                       "payment_history": [{"amount": -5, field: value}]}]
            rows = extract_flatten_rows(parent, "payment_history", protected=("day", "case_id", "region"))
            self.assertEqual(len(rows), 1)
            self.assertIn(UNREADABLE, rows[0])
            self.assertEqual((rows[0]["__capsule_id"], rows[0]["day"], rows[0]["case_id"], rows[0]["region"]),
                             ("cap1", "d1", "c1", "us"))

    def test_an_entry_the_where_cannot_decide_is_kept_unreadable(self):
        parent = [{"__capsule_id": "cap1", "payment_history": [{"payment_id": "p1"}, {"amount": 5}]}]
        rows = extract_flatten_rows(parent, "payment_history", where="amount < 0")
        self.assertEqual(len(rows), 1)
        self.assertIn(UNREADABLE, rows[0])

    def test_two_refunds_of_the_same_amount_do_not_both_match_one_charge(self):
        # claude-security finding, this job (CWE-697): the offset-match used
        # to be a pure existence check, so two -100 refunds against a single
        # +100 charge both independently "found" it and both read as matched.
        # Only one may actually be legitimately offset by that one charge.
        parent = [{"__capsule_id": "cap1",
                   "payment_history": [{"payment_id": "p1", "amount": 100},
                                       {"payment_id": "p2", "amount": -100},
                                       {"payment_id": "p3", "amount": -100}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        matched = [r["__has_offset_match"] for r in rows]
        self.assertEqual(matched.count(True), 2)  # the one charge + the one refund it covers
        self.assertEqual(matched.count(False), 1)  # the second, unmatched refund

    def test_two_charges_and_two_refunds_all_pair_off(self):
        parent = [{"__capsule_id": "cap1",
                   "payment_history": [{"amount": 100}, {"amount": 50},
                                       {"amount": -100}, {"amount": -50}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        self.assertTrue(all(r["__has_offset_match"] for r in rows))

    def test_non_numeric_amount_never_matches_and_never_crashes(self):
        parent = [{"__capsule_id": "cap1",
                   "payment_history": [{"amount": "n/a"}, {"amount": -100}]}]
        rows = extract_flatten_rows(parent, "payment_history", match_offsets_field="amount")
        self.assertEqual([r["__has_offset_match"] for r in rows], [False, False])


class OffsetMatches(unittest.TestCase):
    def test_simple_pair(self):
        self.assertEqual(_offset_matches([100, -100]), [True, True])

    def test_one_to_one_not_many_to_one(self):
        self.assertEqual(_offset_matches([100, -100, -100]).count(True), 2)

    def test_unmatched_entry_is_false(self):
        self.assertEqual(_offset_matches([100, -50]), [False, False])

    def test_bool_is_never_treated_as_numeric(self):
        # isinstance(True, int) is True in Python -- explicitly excluded.
        self.assertEqual(_offset_matches([True, -1]), [False, False])

    def test_empty_list(self):
        self.assertEqual(_offset_matches([]), [])


class ComputeMetric(unittest.TestCase):
    ROWS = [{"amount": 100}, {"amount": -50}, {"amount": -30}]

    def test_count(self):
        self.assertEqual(compute_metric({"name": "n", "op": "count"}, self.ROWS), 3)

    def test_count_with_where(self):
        self.assertEqual(compute_metric({"name": "n", "op": "count", "where": "amount < 0"}, self.ROWS), 2)

    def test_sum(self):
        self.assertEqual(compute_metric({"name": "n", "op": "sum", "field": "amount"}, self.ROWS), 20)

    def test_sum_with_where_and_abs(self):
        metric = {"name": "n", "op": "sum", "field": "amount", "where": "amount < 0", "abs": True}
        self.assertEqual(compute_metric(metric, self.ROWS), 80)

    def test_sum_over_a_row_missing_the_field_is_unknown_never_zero(self):
        for bad in ({"other": 1}, {"amount": None}, {"amount": ""}, {"amount": []}, {"amount": True},
                    {"amount": float("nan")}, {"amount": float("inf")}):
            with self.assertRaises(MetricUnknown, msg=repr(bad)):
                compute_metric({"name": "n", "op": "sum", "field": "amount"}, [{"amount": 10}, bad])

    def test_sum_reads_a_dotted_field(self):
        rows = [{"amount": {"msat": 10}}, {"amount": {"msat": 5}}]
        self.assertEqual(compute_metric({"name": "n", "op": "sum", "field": "amount.msat"}, rows), 15)

    def test_an_unreadable_row_makes_every_metric_unknown(self):
        rows = [{"amount": 10}, {UNREADABLE: "result missing"}]
        for metric in ({"name": "n", "op": "count"}, {"name": "n", "op": "sum", "field": "amount"}):
            with self.assertRaises(MetricUnknown):
                compute_metric(metric, rows)

    def test_a_where_over_a_missing_field_is_unknown(self):
        with self.assertRaises(MetricUnknown):
            compute_metric({"name": "n", "op": "count", "where": "status != 'void'"}, [{"amount": 1}])

    def test_count_distinct(self):
        rows = [{"case_id": "a"}, {"case_id": "a"}, {"case_id": "b"}]
        self.assertEqual(compute_metric({"name": "n", "op": "count_distinct", "field": "case_id"}, rows), 2)
        with self.assertRaises(MetricUnknown):
            compute_metric({"name": "n", "op": "count_distinct", "field": "case_id"}, [{"x": 1}])

    def test_unknown_op_fails_closed(self):
        with self.assertRaises(ReportSpecError):
            compute_metric({"name": "n", "op": "average"}, self.ROWS)

    def test_sum_over_a_non_numeric_field_fails_closed(self):
        rows = [{"amount": 10}, {"amount": "n/a"}]
        with self.assertRaises(ReportSpecError):
            compute_metric({"name": "n", "op": "sum", "field": "amount"}, rows)


class EvaluateGroup(unittest.TestCase):
    SPEC = {
        "sources": [{"name": "conversations", "kind": "case"}],
        "metrics": [
            {"name": "conversation_count", "source": "conversations", "op": "count"},
            {"name": "cancellation_count", "source": "cancellations", "op": "count"},
        ],
        "claims": [
            {"id": "bounded", "kind": "threshold", "metric": "cancellation_count", "op": "<=",
             "value": "conversation_count"},
            {"id": "has_activity", "kind": "forall", "source": "conversations", "assert": "tool_call_count > 0"},
        ],
    }

    def test_threshold_met(self):
        rows_by_name = {
            "conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 2},
                               {"day": "d1", "__capsule_id": "c2", "tool_call_count": 3}],
            "cancellations": [{"day": "d1", "__capsule_id": "c1"}],
        }
        verdicts, digests, metrics = evaluate_group(self.SPEC, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["bounded"], "met")
        self.assertEqual(metrics, {"conversation_count": 2, "cancellation_count": 1})
        # both sides of `cancellation_count <= conversation_count` are cited
        self.assertEqual(digests["bounded"], ["c1", "c2"])

    def test_threshold_not_met(self):
        rows_by_name = {
            "conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 2}],
            "cancellations": [{"day": "d1", "__capsule_id": "c1"}, {"day": "d1", "__capsule_id": "c2"}],
        }
        verdicts, _, _ = evaluate_group(self.SPEC, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["bounded"], "not_met")

    def test_forall_met_when_every_row_satisfies_the_assertion(self):
        rows_by_name = {
            "conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 2}],
            "cancellations": [],
        }
        verdicts, _, _ = evaluate_group(self.SPEC, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["has_activity"], "met")

    def test_forall_not_met_when_one_row_violates_it(self):
        rows_by_name = {
            "conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 0}],
            "cancellations": [],
        }
        verdicts, digests, _ = evaluate_group(self.SPEC, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["has_activity"], "not_met")
        self.assertEqual(digests["has_activity"], ["c1"])

    def test_a_claim_over_no_rows_is_not_evaluable_never_vacuously_met(self):
        # A claim citing no record can't be recomputed from the disclosure.
        rows_by_name = {"conversations": [], "cancellations": []}
        reasons = {}
        verdicts, digests, _ = evaluate_group(self.SPEC, "d1", rows_by_name, "day", reasons)
        self.assertEqual(verdicts["has_activity"], "not_evaluable")
        self.assertEqual(verdicts["bounded"], "not_evaluable")
        self.assertEqual(digests["has_activity"], [])  # no base record to cite either
        self.assertIn("has_activity", reasons)

    def test_the_evidence_state_of_each_not_evaluable_reason(self):
        # Evidence Result v0 section 1: one row per reason evaluate_group leaves a claim not_evaluable
        def states_of(spec, rows):
            states = {}
            evaluate_group(spec, "d1", rows, "day", states=states)
            return states
        row = lambda **kw: dict({"day": "d1", "__capsule_id": "c1"}, **kw)  # noqa: E731
        base = {"sources": [{"name": "conversations", "kind": "case"}], "metrics": []}
        forall = lambda **kw: dict(base, claims=[dict({"id": "x", "kind": "forall", "source": "conversations",  # noqa: E731
                                                       "assert": "n > 0"}, **kw)])
        # no record to check: GAP
        self.assertEqual(states_of(forall(), {"conversations": []}), {"x": "GAP"})
        self.assertEqual(states_of(forall(where="n > 5"), {"conversations": [row(n=1)]}), {"x": "GAP"})
        # records found, not readable or not decidable: INSUFFICIENT
        self.assertEqual(states_of(forall(), {"conversations": [row(**{UNREADABLE: "result missing"})]}),
                         {"x": "INSUFFICIENT"})
        self.assertEqual(states_of(forall(not_evaluable_when="n < 0"), {"conversations": [row(n=-1)]}),
                         {"x": "INSUFFICIENT"})
        self.assertEqual(states_of(forall(where="m > 0"), {"conversations": [row(n=1)]}), {"x": "INSUFFICIENT"})
        self.assertEqual(states_of(forall(), {"conversations": [row(m=1)]}), {"x": "INSUFFICIENT"})
        metric = dict(base, metrics=[{"name": "total", "source": "conversations", "op": "sum", "field": "n"}],
                      claims=[{"id": "x", "kind": "threshold", "metric": "total", "op": ">", "value": 0}])
        self.assertEqual(states_of(metric, {"conversations": [row(m=1)]}), {"x": "INSUFFICIENT"})
        # rows that cite no record: whether anything backs the claim is not established
        self.assertEqual(states_of(forall(), {"conversations": [{"day": "d1", "n": 1}]}), {"x": "UNKNOWN"})
        count = dict(base, metrics=[{"name": "total", "source": "conversations", "op": "count"}],
                     claims=[{"id": "x", "kind": "threshold", "metric": "total", "op": ">", "value": 0}])
        self.assertEqual(states_of(count, {"conversations": [{"day": "d1"}]}), {"x": "UNKNOWN"})
        self.assertEqual(states_of(count, {"conversations": []}), {"x": "GAP"})
        # a threshold whose metric `where` rejects every cited row: nothing left to check is GAP, not UNKNOWN
        filtered = dict(base, metrics=[{"name": "total", "source": "conversations", "op": "count", "where": "n > 5"}],
                        claims=[{"id": "x", "kind": "threshold", "metric": "total", "op": ">", "value": 0}])
        self.assertEqual(states_of(filtered, {"conversations": [row(n=1)]}), {"x": "GAP"})
        # a legacy spec version keeps its sealed bytes: GAP throughout
        legacy = dict(forall(), id="agent-activity-starter", version="1")
        self.assertEqual(states_of(legacy, {"conversations": [row(**{UNREADABLE: "result missing"})]}), {"x": "GAP"})

    def test_the_sealed_result_carries_the_evidence_state_of_each_undecided_claim(self):
        # the states reach the final Result claim, not only evaluate_group's out-parameter
        spec = {"id": "s", "version": 2, "title": "t", "sources": [{"name": "conversations", "kind": "case"}],
                "metrics": [], "claims": [
                    {"id": "unreadable", "kind": "forall", "source": "conversations", "assert": "n > 0"},
                    {"id": "nothing", "kind": "forall", "source": "conversations", "assert": "n > 0", "where": "n > 5"}]}
        rows = {"conversations": [{"day": "d1", "__capsule_id": "ab" * 32, UNREADABLE: "result missing"}]}
        docs, _ = build_documents(spec, rows, "2026-09-25T00:00:00Z")
        got = {c["requirement_ref"]: c["sufficiency"] for c in docs["d1"]["claims"]}
        self.assertEqual(got, {"unreadable": "INSUFFICIENT", "nothing": "INSUFFICIENT"})

    def test_a_not_evaluable_claim_over_no_rows_cites_the_records_scanned(self):
        # Every Result claim cites at least one record (agent-action-capsule#353):
        # with nothing of its own to cite, it cites the group's base records.
        spec = dict(self.SPEC, id="spec", version="1.0.0", claims=[
            {"id": "refunded", "kind": "forall", "source": "cancellations", "assert": "refunded == True"},
            {"id": "bounded", "kind": "threshold", "metric": "cancellation_count", "op": "<=", "value": 5}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c2"}, {"day": "d1", "__capsule_id": "c1"}],
                        "cancellations": []}
        verdicts, digests, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts, {"refunded": "not_evaluable", "bounded": "not_evaluable"})
        self.assertEqual(digests, {"refunded": ["c1", "c2"], "bounded": ["c1", "c2"]})
        docs, results = build_documents(spec, rows_by_name, "2026-10-01T23:59:59Z")
        claims = docs["d1"]["claims"]
        self.assertEqual([c["verdict"] for c in claims], ["not_evaluable", "not_evaluable"])
        cited = [{"digest_alg": "SHA-256", "digest": d} for d in ("c1", "c2")]
        self.assertTrue(all(c["evidence"] == cited for c in claims), claims)
        self.assertEqual(set(results[0]["not_evaluable"]), {"refunded", "bounded"})

    def test_zero_rows_with_the_switch_on_is_out_of_scope_citing_what_was_examined(self):
        # #798: the claim cites the rows its own source held before `where` rejected them, never the
        # base source; a source with no row and no `from` chain shows nothing to cite: not_evaluable.
        spec = dict(self.SPEC, switches={"out_of_scope_verdict": True}, claims=[
            {"id": "refunded", "kind": "forall", "source": "cancellations", "where": "refunded == True",
             "assert": "True"},
            {"id": "elsewhere", "kind": "forall", "source": "transfers", "assert": "True"},
            {"id": "bounded", "kind": "threshold", "metric": "cancellation_count", "op": "<=", "value": 5}],
            metrics=[{"name": "cancellation_count", "source": "cancellations", "op": "count",
                      "where": "refunded == True"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 1},
                                          {"day": "d1", "__capsule_id": "c2", "tool_call_count": 2}],
                        "cancellations": [{"day": "d1", "__capsule_id": "c2", "refunded": False}],
                        "transfers": []}
        reasons, oos = {}, {}
        verdicts, digests, _ = evaluate_group(spec, "d1", rows_by_name, "day", reasons, oos)
        self.assertEqual(verdicts, {"refunded": "out_of_scope", "elsewhere": "not_evaluable",
                                    "bounded": "out_of_scope"})
        self.assertEqual(digests["refunded"], ["c2"])
        self.assertEqual(oos["refunded"]["scanned"], ["c2"])
        self.assertEqual(digests["bounded"], ["c2"])
        self.assertTrue(oos["refunded"]["reason"].startswith("did not apply"))
        self.assertEqual(set(reasons), {"elsewhere"})

    def test_a_legacy_spec_version_keeps_citing_the_base_source(self):
        spec = dict(self.SPEC, id="tau2-airline-no-judge", version=1, switches={"out_of_scope_verdict": True},
                    claims=[{"id": "refunded", "kind": "forall", "source": "cancellations", "assert": "True"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}, {"day": "d1", "__capsule_id": "c2"}],
                        "cancellations": []}
        oos = {}
        verdicts, digests, _ = evaluate_group(spec, "d1", rows_by_name, "day", None, oos)
        self.assertEqual((verdicts["refunded"], digests["refunded"]), ("out_of_scope", ["c1", "c2"]))

    def test_zero_rows_with_the_switch_off_is_not_evaluable(self):
        spec = dict(self.SPEC, claims=[{"id": "refunded", "kind": "forall", "source": "cancellations",
                                         "assert": "refunded == True"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}], "cancellations": []}
        oos = {}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day", None, oos)
        self.assertEqual(verdicts["refunded"], "not_evaluable")
        self.assertEqual(oos, {})

    def test_zero_rows_on_a_never_out_of_scope_claim_is_not_evaluable_even_with_the_switch(self):
        spec = dict(self.SPEC, switches={"out_of_scope_verdict": True},
                    claims=[{"id": "refunded", "kind": "forall", "source": "cancellations",
                             "assert": "refunded == True", "never_out_of_scope": True}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}], "cancellations": []}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["refunded"], "not_evaluable")

    def test_unreadable_is_not_evaluable_even_with_the_switch(self):
        spec = dict(self.SPEC, switches={"out_of_scope_verdict": True},
                    claims=[{"id": "refunded", "kind": "forall", "source": "cancellations",
                             "assert": "refunded == True"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}],
                        "cancellations": [{"day": "d1", "__capsule_id": "c1", UNREADABLE: "not JSON"}]}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["refunded"], "not_evaluable")

    def test_an_out_of_scope_claim_is_its_own_claim_and_listed_in_the_summary(self):
        spec = {"id": "s", "version": 1, "title": "T", "switches": {"out_of_scope_verdict": True},
                "sources": [{"name": "conversations", "kind": "case"}],
                "metrics": [],
                "claims": [{"id": "has_activity", "kind": "forall", "source": "conversations",
                            "assert": "tool_call_count > 0"},
                           {"id": "refunded", "kind": "forall", "source": "conversations",
                            "where": "cancelled == True", "assert": "True"}]}
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 1,
                                           "cancelled": False}]}
        docs, results = build_documents(spec, rows_by_name, "2026-10-01T23:59:59Z")
        doc = docs["d1"]
        by_ref = {c["requirement_ref"]: c for c in doc["claims"]}
        self.assertEqual(sorted(by_ref), ["has_activity", "refunded"])
        self.assertEqual(by_ref["refunded"]["verdict"], "out_of_scope")
        self.assertEqual(by_ref["refunded"]["evidence"], [{"digest_alg": "SHA-256", "digest": "c1"}])
        self.assertTrue(all(c["out_of_scope_allowed"] for c in doc["claims"]))
        self.assertEqual(doc["aggregate"]["buckets"]["out_of_scope"], ["d1::refunded"])
        self.assertEqual(doc["aggregate"]["buckets"]["met"], ["d1::has_activity"])
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)
        self.assertEqual(results[0]["out_of_scope"]["refunded"]["scanned"], ["c1"])

    def test_a_forall_over_an_unreadable_tool_result_is_not_evaluable_not_met(self):
        spec = dict(self.SPEC, claims=[{"id": "refunded", "kind": "forall", "source": "cancellations",
                                         "assert": "refunded == True"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 1}],
                        "cancellations": [{"day": "d1", "__capsule_id": "c1", UNREADABLE: "result not JSON"}]}
        reasons = {}
        verdicts, digests, _ = evaluate_group(spec, "d1", rows_by_name, "day", reasons)
        self.assertEqual(verdicts["refunded"], "not_evaluable")
        self.assertEqual(digests["refunded"], ["c1"])
        self.assertIn("unreadable", reasons["refunded"])

    def test_a_forall_reading_a_missing_field_is_not_evaluable(self):
        spec = dict(self.SPEC, claims=[{"id": "ok", "kind": "forall", "source": "conversations",
                                         "assert": "status != 'failed'"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}], "cancellations": []}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["ok"], "not_evaluable")

    def test_a_threshold_over_an_unknown_sum_is_not_evaluable_never_met(self):
        spec = {"sources": [{"name": "x", "kind": "record"}],
                "metrics": [{"name": "paid", "source": "x", "op": "sum", "field": "amount_msat"}],
                "claims": [{"id": "under_limit", "kind": "threshold", "metric": "paid", "op": "<=", "value": 100}]}
        rows_by_name = {"x": [{"day": "d1", "__capsule_id": "a", "amount_msat": 10},
                              {"day": "d1", "__capsule_id": "b"}]}
        verdicts, digests, metrics = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["under_limit"], "not_evaluable")
        self.assertIsNone(metrics["paid"])
        self.assertEqual(digests["under_limit"], ["a", "b"])

    def test_a_threshold_whose_value_side_is_unknown_is_not_evaluable(self):
        spec = dict(self.SPEC, metrics=[
            {"name": "conversation_count", "source": "conversations", "op": "count"},
            {"name": "cancellation_count", "source": "cancellations", "op": "count"}])
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1", UNREADABLE: "bad"}],
                        "cancellations": [{"day": "d1", "__capsule_id": "c1"}]}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(verdicts["bounded"], "not_evaluable")

    def test_only_this_groups_own_rows_count(self):
        rows_by_name = {
            "conversations": [{"day": "d1", "__capsule_id": "c1", "tool_call_count": 1},
                               {"day": "d2", "__capsule_id": "c2", "tool_call_count": 1}],
            "cancellations": [],
        }
        _, _, metrics = evaluate_group(self.SPEC, "d1", rows_by_name, "day")
        self.assertEqual(metrics["conversation_count"], 1)

    def test_unknown_metric_fails_closed(self):
        spec = dict(self.SPEC, claims=[{"id": "x", "kind": "threshold", "metric": "nope", "op": "<=", "value": 1}])
        with self.assertRaises(ReportSpecError):
            evaluate_group(spec, "d1", {"conversations": []}, "day")

    def test_bad_expression_in_forall_fails_closed(self):
        spec = dict(self.SPEC, claims=[{"id": "x", "kind": "forall", "source": "conversations",
                                         "assert": "tool_call_count["}])
        with self.assertRaises(ReportSpecError):
            evaluate_group(spec, "d1", {"conversations": [{"day": "d1", "tool_call_count": 1}]}, "day")

    def test_unknown_claim_kind_fails_closed(self):
        spec = dict(self.SPEC, claims=[{"id": "x", "kind": "mystery"}])
        with self.assertRaises(ReportSpecError):
            evaluate_group(spec, "d1", {"conversations": []}, "day")

    def test_threshold_claim_digests_exclude_rows_the_metrics_own_where_filtered_out(self):
        # desk-review finding: a threshold claim over a `where`-filtered metric
        # must cite only the rows the metric actually aggregated, not every row
        # of that source in the group -- the module's own docstring promises
        # claims "cite the capsule ids of the records it was computed from."
        spec = {
            "sources": [{"name": "exchanges", "kind": "record"}],
            "metrics": [
                {"name": "served_count", "source": "exchanges", "op": "count",
                 "where": "direction == 'served'"},
                {"name": "all_count", "source": "exchanges", "op": "count"},
            ],
            "claims": [{"id": "bounded", "kind": "threshold", "metric": "served_count", "op": "<=",
                        "value": "all_count"}],
        }
        rows_by_name = {
            "exchanges": [
                {"day": "d1", "__capsule_id": "served-1", "direction": "served"},
                {"day": "d1", "__capsule_id": "consumed-1", "direction": "consumed"},
            ],
        }
        # The left side cites only the served row its where kept; the right
        # side (all_count) cites every exchange it counted. Both are cited, so
        # the disclosure can recompute `served_count <= all_count`.
        _, digests, _ = evaluate_group(spec, "d1", rows_by_name, "day")
        self.assertEqual(digests["bounded"], ["consumed-1", "served-1"])
        spec_left_only = dict(spec, claims=[{"id": "small", "kind": "threshold", "metric": "served_count",
                                              "op": "<=", "value": 5}])
        _, digests, _ = evaluate_group(spec_left_only, "d1", rows_by_name, "day")
        self.assertEqual(digests["small"], ["served-1"])

    def test_a_misspelled_metric_source_fails_closed_not_silently_zero(self):
        # desk-review finding: group_rows.get(m["source"], []) let a typo'd
        # source name silently compute over zero rows -- indistinguishable
        # from a real "no data" finding. Every other name reference in this
        # engine (from:, claim source/metric, claim kind) already fails closed.
        spec = dict(self.SPEC, metrics=[{"name": "x", "source": "conversaton", "op": "count"}])
        with self.assertRaisesRegex(ReportSpecError, "unknown source"):
            evaluate_group(spec, "d1", {"conversations": []}, "day")

    def test_an_unknown_forall_source_fails_closed(self):
        spec = dict(self.SPEC, claims=[{"id": "x", "kind": "forall", "source": "nope", "assert": "True"}])
        with self.assertRaisesRegex(ReportSpecError, "unknown source"):
            evaluate_group(spec, "d1", {"conversations": []}, "day")

    def test_division_by_zero_in_a_threshold_value_leaves_the_claim_not_evaluable(self):
        spec = {
            "sources": [{"name": "conversations", "kind": "case"}],
            "metrics": [
                {"name": "total", "source": "conversations", "op": "count"},
                {"name": "zero", "source": "conversations", "op": "count", "where": "False"},
            ],
            "claims": [{"id": "x", "kind": "threshold", "metric": "total", "op": "<=",
                        "value": "total / zero"}],
        }
        rows_by_name = {"conversations": [{"day": "d1", "__capsule_id": "c1"}]}
        reasons, states = {}, {}
        verdicts, _, _ = evaluate_group(spec, "d1", rows_by_name, "day", reasons, states=states)
        self.assertEqual((verdicts["x"], states["x"]), ("not_evaluable", "INSUFFICIENT"))
        self.assertIn("'zero' holds 0", reasons["x"])

    def test_a_bad_where_clause_on_a_metric_fails_closed_with_context(self):
        spec = dict(self.SPEC, metrics=[{"name": "x", "source": "conversations", "op": "count",
                                          "where": "tool_call_count["}])
        with self.assertRaisesRegex(ReportSpecError, "where"):
            evaluate_group(spec, "d1", {"conversations": [{"day": "d1"}]}, "day")


class CaseRowNamesAnUnreadableCaseRecord(unittest.TestCase):
    def test_a_conversation_whose_case_block_has_no_benchmark_is_a_spec_error_naming_the_record(self):
        # evidencebook#1908: this was a bare KeyError that stopped the whole no-judge report
        body = {"case": {"domain": "airline", "task_id": "1", "trial": 0}, "agent_interaction": {"messages": []}}
        with self.assertRaisesRegex(ReportSpecError, "case record " + "ab" * 32 + ": case block has no benchmark"):
            case_row("ab" * 32, body, "2026-12-15", None)

    def test_the_whole_selection_names_the_record_too(self):
        body = {"case": {"domain": "airline", "task_id": "1", "trial": 0}, "agent_interaction": {"messages": []}}
        entries = [{"capsule_id": "cd" * 32, "appended_at": "2026-12-15T10:00:00Z"}]
        with mock.patch("report_spec.list_capsules", return_value=entries), \
                mock.patch("report_spec.payload", return_value=body), \
                mock.patch("report_spec.provenance_mode_of", return_value=None):
            with self.assertRaisesRegex(ReportSpecError, "case record " + "cd" * 32):
                select_case_rows("capsulectl", "tau2")


class RecordProblems(unittest.TestCase):
    """A value a record carries that an expression cannot use leaves that claim not_evaluable (INSUFFICIENT),
    naming the field and a shortened value, and the rest of the report still builds; a spec mistake still
    stops the report (Sherlock2's ruling on evidencebook#1906, 2026-12-15)."""

    def spec(self, claim=None, metrics=None, ref=None):
        spec = {
            "sources": [{"name": "rows", "kind": "case"}],
            "metrics": metrics if metrics is not None else [{"name": "n", "source": "rows", "op": "count"}],
            "claims": [claim or {"id": "c", "kind": "forall", "source": "rows", "assert": "amount > 0"}],
        }
        spec.update(ref or {})
        return spec

    def run_group(self, spec, rows):
        rows = [dict(r, day="d1", __capsule_id=f"k{i}") for i, r in enumerate(rows)]
        reasons, states = {}, {}
        verdicts, _, _ = evaluate_group(spec, "d1", {"rows": rows}, "day", reasons, states=states)
        return verdicts, reasons, states

    def assert_undecided(self, spec, rows, field):
        verdicts, reasons, states = self.run_group(spec, rows)
        self.assertEqual(verdicts["c"], "not_evaluable")
        self.assertEqual(states["c"], "INSUFFICIENT")
        self.assertIn(repr(field), reasons["c"])
        return reasons["c"]

    def test_a_wrong_type_or_null_in_the_assert_names_the_field_and_value(self):
        reason = self.assert_undecided(self.spec(), [{"amount": 3}, {"amount": "abc"}], "amount")
        self.assertIn("'abc'", reason)
        self.assert_undecided(self.spec(), [{"amount": None}], "amount")

    def test_a_long_value_is_shortened_in_the_reason(self):
        reason = self.assert_undecided(self.spec(), [{"amount": "x" * 500}], "amount")
        self.assertLess(len(reason), 200)
        self.assertIn("...", reason)

    def test_divide_by_a_zero_field_in_the_assert(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "total / count > 1"})
        self.assert_undecided(spec, [{"total": 5, "count": 0}], "count")

    def test_the_claims_where_and_not_evaluable_when(self):
        where = self.spec({"id": "c", "kind": "forall", "source": "rows", "where": "amount > 0", "assert": "True"})
        self.assert_undecided(where, [{"amount": "bad"}], "amount")
        nev = self.spec({"id": "c", "kind": "forall", "source": "rows", "not_evaluable_when": "amount > 0",
                         "assert": "True"})
        self.assert_undecided(nev, [{"amount": "bad"}], "amount")

    def test_a_metric_where_leaves_the_claims_using_it_not_evaluable(self):
        spec = self.spec({"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": 5},
                         metrics=[{"name": "n", "source": "rows", "op": "count", "where": "amount > 0"}])
        self.assert_undecided(spec, [{"amount": 1}, {"amount": "bad"}], "amount")

    def test_a_threshold_value_that_divides_by_zero(self):
        spec = self.spec({"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": "n / zero"},
                         metrics=[{"name": "n", "source": "rows", "op": "count"},
                                  {"name": "zero", "source": "rows", "op": "count", "where": "False"}])
        self.assert_undecided(spec, [{"amount": 1}], "zero")

    def test_a_threshold_with_no_records_stays_a_zero_rows_claim(self):
        spec = self.spec({"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": "1 / n"})
        verdicts, reasons, states = self.run_group(spec, [])
        self.assertEqual((verdicts["c"], states["c"]), ("not_evaluable", "GAP"))
        self.assertIn("no record behind", reasons["c"])

    def test_a_spec_mistake_still_stops_the_report(self):
        for claim in ({"id": "c", "kind": "forall", "source": "rows", "assert": "amount ** 2 > 1"},
                      {"id": "c", "kind": "forall", "source": "rows", "assert": "amount >"},
                      {"id": "c", "kind": "forall", "source": "rows", "assert": "1 / 0 > amount"},
                      {"id": "c", "kind": "forall", "source": "rows", "where": "a < b < c", "assert": "True"},
                      {"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": "n ** 2"},
                      {"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": "nope + 1"},
                      {"id": "c", "kind": "threshold", "metric": "missing", "op": "<=", "value": 1}):
            with self.assertRaises(ReportSpecError, msg=claim):
                self.run_group(self.spec(claim), [{"amount": 3}])
        with self.assertRaises(ReportSpecError):  # an unsupported operator in a threshold value, even with zero rows
            self.run_group(self.spec({"id": "c", "kind": "threshold", "metric": "n", "op": "<=", "value": "n ** 2"}), [])
        with self.assertRaises(ReportSpecError):
            self.run_group(self.spec(metrics=[{"name": "n", "source": "rows", "op": "count", "where": "amount **"}]),
                           [{"amount": 3}])

    def test_row_order_does_not_change_the_verdict(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "n > 0"})
        for rows in ([{"n": 0}, {}], [{}, {"n": 0}], [{"n": 0}, {"n": "x"}], [{"n": "x"}, {"n": 0}]):
            self.assertEqual(self.run_group(spec, rows)[0]["c"], "not_met", rows)
        for rows in ([{"n": 1}, {}], [{}, {"n": 1}], [{"n": "x"}, {"n": 1}]):
            self.assertEqual(self.run_group(spec, rows)[0]["c"], "not_evaluable", rows)

    def test_a_legacy_spec_version_keeps_its_first_problem_verdicts(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "n > 0"},
                         ref={"id": "tau2-airline-no-judge", "version": 1})
        self.assertEqual(self.run_group(spec, [{"n": 0}, {}])[0]["c"], "not_met")
        self.assertEqual(self.run_group(spec, [{}, {"n": 0}])[0]["c"], "not_evaluable")

    def test_a_row_that_fails_beats_an_unreadable_where(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "where": "kind == 'a' and amount > 0",
                          "assert": "ok"})
        rows = [{"kind": "a", "amount": "bad", "ok": True}, {"kind": "a", "amount": 1, "ok": False}]
        self.assertEqual(self.run_group(spec, rows)[0]["c"], "not_met")
        self.assertEqual(self.run_group(spec, rows[:1])[0]["c"], "not_evaluable")

    def test_one_unreadable_claim_does_not_stop_the_other_claims(self):
        spec = self.spec()
        spec["claims"].append({"id": "d", "kind": "forall", "source": "rows", "assert": "ok"})
        rows = [{"amount": "bad", "ok": True}]
        verdicts, _, _ = self.run_group(spec, rows)
        self.assertEqual((verdicts["c"], verdicts["d"]), ("not_evaluable", "met"))

    def test_a_row_the_not_evaluable_when_cannot_be_applied_to_is_not_judged_by_the_assert(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "not_evaluable_when": "n < 0", "assert": "ok"})
        verdicts, reasons, _ = self.run_group(spec, [{"n": "bad", "ok": False}])
        self.assertEqual(verdicts["c"], "not_evaluable")
        self.assertIn("'n'", reasons["c"])
        self.assertEqual(self.run_group(spec, [{"n": "bad", "ok": False}, {"n": 1, "ok": False}])[0]["c"], "not_met")
        self.assertEqual(self.run_group(spec, [{"n": "bad", "ok": False}, {"n": 1, "ok": True}])[0]["c"], "not_evaluable")

    def test_an_undecided_claim_cites_the_rows_it_could_not_read_too(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "where": "n > 0", "assert": "True"})
        rows = [dict(n="bad", __capsule_id="k0"), dict(n=1, __capsule_id="k1")]
        _, digests, _ = evaluate_group(spec, "d1", {"rows": [dict(r, day="d1") for r in rows]}, "day")
        self.assertEqual(digests["c"], ["k0", "k1"])

    def test_a_spec_mistake_past_a_record_problem_or_a_short_circuit_still_stops_the_report(self):
        for claim in ({"id": "c", "kind": "forall", "source": "rows", "assert": "n > 0 and n ** 2 > 1"},
                      {"id": "c", "kind": "forall", "source": "rows", "where": "n > 0 and n ** 2 > 1", "assert": "True"},
                      {"id": "c", "kind": "forall", "source": "rows", "not_evaluable_when": "n ** 2", "assert": "True"}):
            for rows in ([{"n": "bad"}], [], [{"n": 0}]):
                with self.assertRaises(ReportSpecError, msg=(claim, rows)):
                    self.run_group(self.spec(claim), rows)

    def test_a_spec_mistake_is_found_even_when_a_source_row_is_unreadable(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "n ** 2"})
        rows = [{UNREADABLE: "a record the reader could not parse"}]
        with self.assertRaises(ReportSpecError):
            self.run_group(spec, rows)

    def test_a_legacy_version_cites_only_the_rows_the_filter_kept(self):
        # byte-pinned Results: an undecided claim of a legacy version cites what it always cited
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "where": "keep", "assert": "n > 0"},
                         ref={"id": "agent-activity-starter", "version": 1})
        rows = [dict(keep=False, day="d1", __capsule_id="k0"), dict(keep=True, day="d1", __capsule_id="k1")]
        verdicts, digests, _ = evaluate_group(spec, "d1", {"rows": rows}, "day")
        self.assertEqual((verdicts["c"], digests["c"]), ("not_evaluable", ["k1"]))
        spec.pop("id"), spec.pop("version")
        verdicts, digests, _ = evaluate_group(spec, "d1", {"rows": rows}, "day")
        self.assertEqual((verdicts["c"], digests["c"]), ("not_evaluable", ["k0", "k1"]))

    def test_the_reason_says_when_the_zero_is_computed_not_the_fields_own_value(self):
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "1 / (n - 3) > 0"})
        _, reasons, _ = self.run_group(spec, [{"n": 3}])
        self.assertIn("field 'n' makes a divisor 0, which cannot be calculated", reasons["c"])
        self.assertNotIn("holds", reasons["c"])
        spec = self.spec({"id": "c", "kind": "forall", "source": "rows", "assert": "'x' + n * 2 > 0"})
        _, reasons, _ = self.run_group(spec, [{"n": 3}])
        self.assertIn("field 'n' is used in a calculation that gives", reasons["c"])
        self.assertIn("which the expression cannot use", reasons["c"])

    def test_a_metric_that_cannot_be_computed_shows_unknown_in_a_formatted_title(self):
        spec = self.spec(metrics=[{"name": "n", "source": "rows", "op": "count", "where": "amount > 0"}])
        spec.update(id="stub", presentation={"title_template": "{n:.2f} rows on {period}"})
        rows = [dict(amount="bad", day="d1", __capsule_id="k0")]
        _, _, metrics = evaluate_group(spec, "d1", {"rows": rows}, "day")
        self.assertIsNone(metrics["n"])
        self.assertEqual(render_title(spec, "d1", metrics), "unknown rows on d1")

    def test_a_flatten_where_over_a_bad_value_is_an_unreadable_row(self):
        parent = [{"day": "d1", "__capsule_id": "k0", "__messages": []}]
        rows = extract_flatten_rows([dict(r, items=[{"amount": -1}, {"amount": "bad"}]) for r in parent], "items",
                                    where="amount < 0")
        self.assertEqual([UNREADABLE in r for r in rows], [False, True])
        self.assertIn("'amount'", rows[1][UNREADABLE])


class NotEvaluableMember(unittest.TestCase):
    """x-not-evaluable (evidencebook#2110): the kind and the spec's own field name, never a value."""
    MARKER = "marker-7f3a-private"

    def spec(self, claims, fields=None, metrics=(), **extra):
        source = {"name": "orders", "kind": "record", "fields": fields or {"n": "amounts.n"}}
        return dict({"id": "not-evaluable-test", "version": 1, "group_by": "day", "sources": [source],
                     "metrics": list(metrics), "claims": claims}, **extra)

    def document(self, spec, rows):
        rows = [{"day": "d1", "__capsule_id": hashlib.sha256(cid.encode()).hexdigest(), **row}
                for cid, row in rows]
        docs, _ = build_documents(spec, {"orders": rows}, "2026-12-23T00:00:00Z")
        _validate(docs["d1"])
        return docs["d1"]

    def member(self, spec, rows):
        return [c.get("x-not-evaluable") for c in self.document(spec, rows)["claims"]]

    def rid(self, cid):
        return hashlib.sha256(cid.encode()).hexdigest()

    CLAIM = [{"id": "small", "kind": "forall", "source": "orders", "assert": "n < 5"}]

    def test_an_unusable_value_names_its_record_and_path_and_never_the_value(self):
        for value in ("airline", self.MARKER):
            doc = self.document(self.spec(self.CLAIM), [("a", {"n": 1}), ("b", {"n": value})])
            self.assertEqual(doc["claims"][0]["x-not-evaluable"],
                             {"kind": "unusable_value", "field": "n", "record": self.rid("b"), "path": "amounts.n"})
            self.assertNotIn(value, json.dumps(doc))

    def test_a_zero_divisor(self):
        claim = [dict(self.CLAIM[0], **{"assert": "10 / n > 1"})]
        self.assertEqual(self.member(self.spec(claim), [("a", {"n": 0})]),
                         [{"kind": "zero_divisor", "field": "n", "record": self.rid("a")}])

    def test_a_sum_over_non_numbers_is_the_same_in_either_row_order(self):
        spec = self.spec([{"id": "total", "kind": "threshold", "metric": "total", "op": "<", "value": 5}],
                         metrics=[{"name": "total", "source": "orders", "op": "sum", "field": "n"}])
        rows = [("a", {"n": "x"}), ("b", {"n": "y"}), ("c", {})]
        first = self.member(spec, rows)
        self.assertEqual(first[0]["kind"], "unusable_value")
        self.assertEqual(first[0]["record"], min(self.rid("a"), self.rid("b")))
        self.assertEqual(self.member(spec, rows[::-1]), first)

    def test_a_metric_where_failure_is_the_same_in_either_row_order(self):
        spec = self.spec([{"id": "few", "kind": "threshold", "metric": "big", "op": "<", "value": 5}],
                         metrics=[{"name": "big", "source": "orders", "op": "count", "where": "n > 1"}])
        rows = [("a", {}), ("b", {"n": "y"})]
        first = self.member(spec, rows)
        self.assertEqual(first[0]["record"], self.rid("b"))
        self.assertEqual(self.member(spec, rows[::-1]), first)

    def test_a_missing_field_alone_has_no_member_and_changes_none(self):
        self.assertEqual(self.member(self.spec(self.CLAIM), [("a", {})]), [None])
        rows = [("a", {}), ("b", {"n": "y"})]
        first = self.member(self.spec(self.CLAIM), rows)
        self.assertEqual(first[0]["record"], self.rid("b"))
        self.assertEqual(self.member(self.spec(self.CLAIM), rows[::-1]), first)

    def test_a_field_with_no_explicit_payload_path_has_none(self):
        spec = self.spec(self.CLAIM, fields={"other": "amounts.n"})
        self.assertEqual(self.member(spec, [("a", {"n": "y"})]),
                         [{"kind": "unusable_value", "field": "n", "record": self.rid("a")}])
        spec["sources"][0].update(kind="tool_result", fields={"n": "n"})
        self.assertEqual(self.member(spec, [("a", {"n": "y"})]),
                         [{"kind": "unusable_value", "field": "n", "record": self.rid("a")}])

    def test_a_divisor_over_metrics_names_the_metric_and_no_record(self):
        spec = self.spec([{"id": "share", "kind": "threshold", "metric": "seen", "op": "<", "value": "seen / none"}],
                         metrics=[{"name": "seen", "source": "orders", "op": "count"},
                                  {"name": "none", "source": "orders", "op": "count", "where": "n > 100"}])
        self.assertEqual(self.member(spec, [("a", {"n": 1})]), [{"kind": "zero_divisor", "field": "none"}])

    def test_a_value_read_through_a_nested_path_names_no_projection(self):
        spec = self.spec([{"id": "total", "kind": "threshold", "metric": "total", "op": "<", "value": 5}],
                         fields={"amount": "payment", "amount.msat": "alternate"},
                         metrics=[{"name": "total", "source": "orders", "op": "sum", "field": "amount.msat"}])
        self.assertEqual(self.member(spec, [("a", {"amount": {"msat": "x"}})]),
                         [{"kind": "unusable_value", "field": "amount.msat", "record": self.rid("a")}])

    def test_the_cause_scan_never_fails_a_report_the_metric_did_not(self):
        claims = [{"id": "few", "kind": "threshold", "metric": "big", "op": "<", "value": 5}]
        metrics = [{"name": "big", "source": "orders", "op": "count", "where": "n > 0 and 1 / 0"}]
        rows = [("a", {}), ("b", {"n": 1})]
        for extra in ({}, {"id": "tau2-airline-no-judge"}):
            self.assertEqual(self.member(self.spec(claims, metrics=metrics, **extra), rows), [None])

    def test_a_legacy_spec_version_gets_no_member(self):
        spec = self.spec(self.CLAIM, id="tau2-airline-no-judge")
        rows = [("a", {"n": "y"}), ("b", {})]
        with mock.patch("report_spec._value_cause", return_value=None):
            without = json.dumps(self.document(spec, rows))
        self.assertEqual(json.dumps(self.document(spec, rows)), without)
        self.assertNotIn("x-not-evaluable", without)


class BuildDocuments(unittest.TestCase):
    SPEC = {
        "id": "test-spec", "version": 1, "title": "Test report",
        "sources": [{"name": "conversations", "kind": "case"}],
        "metrics": [{"name": "conversation_count", "source": "conversations", "op": "count"}],
        "claims": [{"id": "has_activity", "kind": "forall", "source": "conversations",
                    "assert": "tool_call_count > 0"}],
    }
    ROWS = {
        "conversations": [
            {"day": "2026-09-23", "__capsule_id": "c1", "tool_call_count": 2},
            {"day": "2026-09-23", "__capsule_id": "c2", "tool_call_count": 3},
            {"day": "2026-09-24", "__capsule_id": "c3", "tool_call_count": 0},
        ],
    }

    def test_one_document_per_day_calling_the_real_result_v0_builder(self):
        docs, group_results = build_documents(self.SPEC, self.ROWS, "2026-09-25T00:00:00Z")
        self.assertEqual(set(docs), {"2026-09-23", "2026-09-24"})
        doc = docs["2026-09-23"]
        self.assertEqual(doc["result_version"], "evidence-result-v0")
        self.assertEqual(len(doc["claims"]), 1)
        claim = doc["claims"][0]
        self.assertEqual(claim["verdict"], "met")
        self.assertEqual(claim["tier"], "recomputed")
        self.assertEqual(claim["contract_ref"], "test-spec@1")
        self.assertEqual(claim["requirement_ref"], "has_activity")

    def test_a_violating_day_is_not_met(self):
        docs, _ = build_documents(self.SPEC, self.ROWS, "2026-09-25T00:00:00Z")
        self.assertEqual(docs["2026-09-24"]["claims"][0]["verdict"], "not_met")

    def test_title_and_metrics_are_recorded(self):
        docs, group_results = build_documents(self.SPEC, self.ROWS, "2026-09-25T00:00:00Z")
        self.assertIn("Test report", docs["2026-09-23"]["view"]["title"])
        by_day = {g["day"]: g for g in group_results}
        self.assertEqual(by_day["2026-09-23"]["metrics"]["conversation_count"], 2)
        self.assertEqual(by_day["2026-09-24"]["metrics"]["conversation_count"], 1)

    def _with_modes(self, *modes):
        rows = [dict(r, __capsule_id=f"{i:02x}" * 32, __provenance_mode=m)
                for i, (r, m) in enumerate(zip(self.ROWS["conversations"], modes), 1)]
        return {"conversations": rows}

    def test_a_day_of_backfilled_conversations_carries_a_backfill_only_coverage_report(self):
        docs, _ = build_documents(self.SPEC, self._with_modes("backfilled", "backfilled", "backfilled"), "2026-09-25T00:00:00Z")
        report = docs["2026-09-23"]["coverage_report"]
        (row,) = report["requirements"]
        (source,) = row["sources"]
        self.assertEqual((row["requirement_ref"], row["claim_ids"]), ("has_activity", [docs["2026-09-23"]["claims"][0]["id"]]))
        self.assertEqual((source["record_count"], source["backfilled_count"], source["contemporaneous_count"]), (2, 2, 0))
        self.assertEqual(len(source["evidence"]), 2)
        self.assertEqual(docs["2026-09-24"]["coverage_report"]["requirements"][0]["sources"][0]["record_count"], 1)

    def test_a_day_with_a_conversation_stating_no_mode_has_no_coverage_report(self):
        docs, _ = build_documents(self.SPEC, self._with_modes("backfilled", None, "backfilled"), "2026-09-25T00:00:00Z")
        self.assertNotIn("coverage_report", docs["2026-09-23"])
        self.assertIn("coverage_report", docs["2026-09-24"])

    def test_a_spec_reading_other_records_carries_no_coverage_report(self):
        # a claim over records of another kind must not be counted as resting on the conversations' provenance
        spec = dict(self.SPEC, sources=self.SPEC["sources"] + [{"name": "settlements", "kind": "record"}])
        docs, _ = build_documents(spec, dict(self._with_modes("backfilled", "backfilled", "backfilled"), settlements=[]),
                                  "2026-09-25T00:00:00Z")
        self.assertNotIn("coverage_report", docs["2026-09-23"])

    def test_rows_without_provenance_build_no_coverage_report(self):
        docs, _ = build_documents(self.SPEC, self.ROWS, "2026-09-25T00:00:00Z")
        self.assertNotIn("coverage_report", docs["2026-09-23"])


class RuleStatementOnClaims(unittest.TestCase):
    """actionstate#3755: each claim carries what its rule says, so a report page can show more than the id."""

    TEXT = "each conversation used\n  at least one tool"

    def docs(self, description):
        claim = dict(BuildDocuments.SPEC["claims"][0], **({} if description is None else {"description": description}))
        docs, _ = build_documents(dict(BuildDocuments.SPEC, claims=[claim]), BuildDocuments.ROWS, "2026-09-25T00:00:00Z")
        return docs

    def test_every_claim_carries_the_contracts_statement_of_its_rule(self):
        docs = self.docs(self.TEXT)
        spec = dict(BuildDocuments.SPEC, claims=[dict(BuildDocuments.SPEC["claims"][0], description=self.TEXT)])
        (requirement,) = evidence_contract.from_report_spec(spec)["requirements"]
        self.assertEqual(requirement["statement"], "each conversation used at least one tool")
        for doc in docs.values():
            self.assertEqual([c["x-rule-statement"] for c in doc["claims"]], [requirement["statement"]])
        # met and not_met days alike
        self.assertEqual({d["claims"][0]["verdict"] for d in docs.values()}, {"met", "not_met"})

    def test_a_rule_with_no_description_leaves_the_result_as_it_was(self):
        described, plain = self.docs(self.TEXT), self.docs(None)
        for day, doc in described.items():
            for c in doc["claims"]:
                del c["x-rule-statement"]
            self.assertEqual(json.dumps(doc, sort_keys=True), json.dumps(plain[day], sort_keys=True))
        # blank, or not a string (YAML reads `description: yes` as a boolean): built as before, with no statement
        for value in ("   ", True, 5):
            self.assertEqual(json.dumps(self.docs(value), sort_keys=True), json.dumps(plain, sort_keys=True), value)


class ContractRef(unittest.TestCase):
    def test_id_and_version_joined(self):
        self.assertEqual(contract_ref({"id": "tau2-airline-no-judge", "version": 1}), "tau2-airline-no-judge@1")


class RenderTitle(unittest.TestCase):
    def test_default_title_with_no_template(self):
        self.assertEqual(render_title({"id": "x", "title": "Tau2 report"}, "2026-09-23", {}),
                          "Tau2 report \u2014 2026-09-23")

    def test_template_fills_in_metrics(self):
        spec = {"id": "x", "title": "Tau2 report",
                "presentation": {"title_template": "{title} ({period}): {conversation_count} conversations"}}
        self.assertEqual(render_title(spec, "2026-09-23", {"conversation_count": 5}),
                          "Tau2 report (2026-09-23): 5 conversations")

    def _spec(self, template):
        return {"id": "x", "title": "T", "presentation": {"title_template": template}}

    def test_a_large_count_gets_thousands_separators(self):
        self.assertEqual(render_title(self._spec("{n} calls"), "d", {"n": 1234567}), "1,234,567 calls")

    def test_a_money_sum_gets_thousands_separators(self):
        self.assertEqual(render_title(self._spec("totaling ${total_refunded}"), "d", {"total_refunded": 1919}),
                          "totaling $1,919")
        self.assertEqual(render_title(self._spec("${t}"), "d", {"t": 1919.0}), "$1,919")

    def test_small_numbers_and_non_integer_floats_are_unchanged(self):
        self.assertEqual(render_title(self._spec("{a} {b} {c}"), "d", {"a": 108, "b": 0, "c": 0.5}), "108 0 0.5")
        self.assertEqual(render_title(self._spec("{a}"), "d", {"a": 12345.5}), "12,345.5")

    def test_a_field_with_its_own_format_spec_keeps_it(self):
        self.assertEqual(render_title(self._spec("{n:.2f} {m:05d}"), "d", {"n": 1919, "m": 42}), "1919.00 00042")

    def test_an_unknown_metric_renders_unknown_and_never_raises(self):
        self.assertEqual(render_title(self._spec("${t}, {n} calls"), "d", {"t": None, "n": 2000}),
                          "$unknown, 2,000 calls")

    def test_a_bool_is_not_treated_as_a_count(self):
        self.assertEqual(render_title(self._spec("{ok}"), "d", {"ok": True}), "True")


class WorkedSpecTitles(unittest.TestCase):
    """The two worked specs' titles as a page shows them: one day through the
    spec's own title_template, a range through result_v0.report_title, and both
    start "<name> \u2014 ". The spec files stay ASCII (the separator is a YAML
    escape), so they read the same under any locale."""

    SPECS = pathlib.Path(__file__).resolve().parents[2] / "compiler" / "specs"

    def test_the_tau2_spec_titles_a_day_and_a_range(self):
        from result_v0 import report_title
        spec = load_spec(self.SPECS / "tau2-airline-no-judge.yaml")
        metrics = {"conversation_count": 10, "cancellation_count": 3, "refund_count": 2,
                   "total_refunded": 150, "tool_call_count": 40}
        self.assertEqual(render_title(spec, "2026-10-01", metrics),
                         "Airline support: cancellations and refunds \u2014 2026-10-01 \u00b7 10 conversations, "
                         "3 cancellations, 2 refunds totaling $150, 40 tool calls")
        self.assertEqual(report_title(spec, "2026-10-01 to 2026-10-03"),
                         "Airline support: cancellations and refunds \u2014 2026-10-01 to 2026-10-03")

    def test_the_mesh_draft_spec_titles_a_day(self):
        spec = load_spec(self.SPECS / "mesh-llm-settlement-draft.yaml")
        metrics = {"exchange_count": 4, "tokens_served_total": 900, "earned_msat": 12, "paid_msat": 7}
        self.assertEqual(render_title(spec, "2026-10-01", metrics),
                         "Mesh-LLM node settlement (DRAFT) \u2014 2026-10-01 \u00b7 4 exchanges, 900 tokens served")

    def test_the_spec_files_are_ascii(self):
        for path in sorted(self.SPECS.glob("*.yaml")):
            with self.subTest(spec=path.name):
                path.read_bytes().decode("ascii")


class SafeFilename(unittest.TestCase):
    def test_path_separators_never_survive(self):
        name = safe_filename("../../etc/passwd")
        self.assertTrue(name.startswith(".._.._etc_passwd-"))
        self.assertNotIn("/", name)

    def test_keys_that_escape_alike_never_share_a_file(self):
        self.assertNotEqual(safe_filename("peer/a"), safe_filename("peer_a"))
        self.assertEqual(safe_filename("peer_a"), "peer_a")

    def test_ordinary_group_key_is_readable(self):
        self.assertEqual(safe_filename("2026-09-23"), "2026-09-23")


class BuildRowsToolResultKindValidation(unittest.TestCase):
    """desk-review finding: a `tool_result` source chained off a non-`case`
    `from:` used to silently yield zero rows forever (no __messages field to
    read) instead of failing closed."""

    def test_tool_result_from_a_record_source_fails_closed(self):
        spec = {
            "sources": [
                {"name": "exchanges", "kind": "record"},
                {"name": "calls", "kind": "tool_result", "from": "exchanges", "tool_name": "x"},
            ],
        }
        with mock.patch("report_spec.select_record_rows", return_value=[{"day": "d1", "__capsule_id": "c1"}]):
            with self.assertRaisesRegex(ReportSpecError, "kind: case"):
                build_rows(spec, "capsulectl", "profile")

    def test_tool_result_from_a_case_source_is_accepted(self):
        spec = {
            "sources": [
                {"name": "conversations", "kind": "case"},
                {"name": "calls", "kind": "tool_result", "from": "conversations", "tool_name": "x"},
            ],
        }
        with mock.patch("report_spec.select_case_rows",
                         return_value=[{"day": "d1", "__capsule_id": "c1", "__messages": []}]):
            rows = build_rows(spec, "capsulectl", "profile")
        self.assertEqual(rows["calls"], [])


class LoadSpec(unittest.TestCase):
    def _write(self, tmp_path, text):
        path = tmp_path / "spec.yaml"
        path.write_text(text)
        return path

    def test_missing_required_keys_fail_closed(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-load-spec-"))
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        path = self._write(tmp, "spec_version: report-spec/v1\nid: x\nversion: 1\n")
        with self.assertRaisesRegex(ReportSpecError, "missing or empty required key"):
            load_spec(path)

    def test_non_mapping_yaml_fails_closed(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-load-spec-"))
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        path = self._write(tmp, "- a\n- b\n")
        with self.assertRaisesRegex(ReportSpecError, "must be a YAML mapping"):
            load_spec(path)

    def test_a_complete_spec_loads(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-load-spec-"))
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        path = self._write(tmp, """
spec_version: report-spec/v1
id: x
version: 1
sources: [{name: conversations, kind: case}]
claims: [{id: has_activity, kind: forall, source: conversations, assert: "True"}]
""")
        spec = load_spec(path)
        self.assertEqual(spec["id"], "x")

    def test_a_metric_named_title_or_period_is_refused_at_load(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-load-spec-"))
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        for name in ("title", "period"):
            path = self._write(tmp, f"""
spec_version: report-spec/v1
id: x
version: 1
sources: [{{name: conversations, kind: case}}]
metrics: [{{name: {name}, source: conversations, op: count}}]
claims: [{{id: has_activity, kind: forall, source: conversations, assert: "True"}}]
""")
            with self.assertRaisesRegex(ReportSpecError, "reserved"):
                load_spec(path)


class Tau2NoJudgeSpec(unittest.TestCase):
    """compiler/specs/tau2-airline-no-judge.yaml over hand-built rows."""
    SPEC = load_spec(pathlib.Path(__file__).resolve().parents[2] / "compiler/specs/tau2-airline-no-judge.yaml")

    def _rows(self, cancels):
        conversations = [{"case_id": "c1", "day": "d1", "__capsule_id": "k1", "tool_call_count": 3},
                         {"case_id": "c2", "day": "d1", "__capsule_id": "k2", "tool_call_count": 1}]
        cancel_results = [dict(c, case_id="c1", day="d1", __capsule_id="k1") for c in cancels]
        refund_entries = extract_flatten_rows(cancel_results, "payment_history", "amount", "amount < 0")
        return {"conversations": conversations, "cancel_results": cancel_results,
                "refund_entries": refund_entries}

    def test_one_conversation_cancelling_two_reservations_still_meets_the_bound(self):
        cancels = [{"reservation_id": r, "payment_history": [{"amount": 100}, {"amount": -100}]}
                   for r in ("R1", "R2")]
        verdicts, _, metrics = evaluate_group(self.SPEC, "d1", self._rows(cancels), "day")
        self.assertEqual(metrics["cancellation_count"], 2)
        self.assertEqual(metrics["cancelling_conversation_count"], 1)
        self.assertEqual(verdicts["cancellation_volume_bounded"], "met")
        self.assertEqual(verdicts["refund_amount_matches_payment_record"], "met")

    def test_a_cancellation_with_no_payment_history_is_not_evaluable_never_met(self):
        verdicts, _, metrics = evaluate_group(self.SPEC, "d1", self._rows([{"reservation_id": "R1"}]), "day")
        self.assertEqual(verdicts["refund_amount_matches_payment_record"], "not_evaluable")
        self.assertIsNone(metrics["total_refunded"])

    def test_a_day_with_conversations_but_no_refunds_did_not_apply(self):
        # No cancellation: the conversations scanned for one are what is cited (#798).
        verdicts, digests, _ = evaluate_group(self.SPEC, "d1", self._rows([]), "day")
        self.assertEqual(verdicts["refund_amount_matches_payment_record"], "out_of_scope")
        self.assertEqual(digests["refund_amount_matches_payment_record"], ["k1", "k2"])

    def test_a_cancellation_without_a_refund_cites_the_cancelling_conversation(self):
        # A cancellation whose payment history holds no refund: the cancellation results read are
        # cited (here k1's), not the day's every conversation (#798).
        cancels = [{"reservation_id": "R1", "payment_history": [{"amount": 100}]}]
        verdicts, digests, _ = evaluate_group(self.SPEC, "d1", self._rows(cancels), "day")
        self.assertEqual(verdicts["refund_amount_matches_payment_record"], "out_of_scope")
        self.assertEqual(digests["refund_amount_matches_payment_record"], ["k1"])

    def test_an_unreadable_payment_history_is_not_evaluable_never_out_of_scope(self):
        cancels = [{"reservation_id": "R1", "payment_history": "not a list"}]
        verdicts, _, _ = evaluate_group(self.SPEC, "d1", self._rows(cancels), "day")
        self.assertEqual(verdicts["refund_amount_matches_payment_record"], "not_evaluable")

    def test_out_of_scope_claims_are_granted_and_validate(self):
        docs, _ = build_documents(self.SPEC, _hexed(self._rows([])), "2026-10-01T23:59:59Z")
        doc = docs["d1"]
        self.assertEqual(doc["claims"][0]["contract_ref"], "tau2-airline-no-judge@2")
        self.assertTrue(all(c["out_of_scope_allowed"] for c in doc["claims"]))
        self.assertEqual(doc["aggregate"]["buckets"]["out_of_scope"], ["d1::refund_amount_matches_payment_record"])
        _validate(doc)

    def test_version_1_keeps_its_old_output_byte_for_byte(self):
        # The SHA-256 of this Result as origin/main 48b37b92 built it from the version 1 spec.
        old = dict(self.SPEC, version=1)
        docs, _ = build_documents(old, self._rows([]), "2026-10-01T23:59:59Z")
        self.assertEqual(hashlib.sha256(json.dumps(docs["d1"], indent=2).encode()).hexdigest(), TAU2_V1_SHA256)
        self.assertEqual(docs["d1"]["aggregate"]["coverage"]["excluded_not_applicable"], 1)

    def test_title_shows_unknown_for_an_unknown_metric(self):
        _, _, metrics = evaluate_group(self.SPEC, "d1", self._rows([{"reservation_id": "R1"}]), "day")
        self.assertIn("unknown refunds", render_title(self.SPEC, "d1", metrics))


if __name__ == "__main__":
    unittest.main()


class ReviewOf5746f2a(unittest.TestCase):
    """Ethan's review of 5746f2a: a projection whose path is absent kept the
    parent's value of the same name, and the finite check on `sum` covered
    each value but not the total (and raised on a huge int)."""

    PARENT = {"case_id": "tau2:airline:task-1:trial-0", "day": "d1", "status": "ok", "__capsule_id": "c1"}

    def _rows(self, content):
        messages = [{"role": "assistant", "tool_calls": [{"id": "t1", "name": "lookup"}]},
                    {"role": "tool", "tool_call_id": "t1", "content": content}]
        return extract_tool_result_rows([dict(self.PARENT, __messages=messages)], "lookup",
                                        fields={"status": "result.status"})

    def test_a_missing_projection_never_inherits_the_parents_value(self):
        rows = self._rows('{"result": {"amount": 1}}')
        self.assertEqual(len(rows), 1)
        self.assertNotIn("status", rows[0])

    def test_a_present_projection_still_wins(self):
        self.assertEqual(self._rows('{"result": {"status": "failed"}}')[0]["status"], "failed")

    def test_a_forall_over_the_missing_projection_is_not_evaluable(self):
        spec = {"sources": [{"name": "calls", "kind": "tool_result"}],
                "claims": [{"id": "ok", "kind": "forall", "source": "calls", "assert": "status == 'ok'"}]}
        verdicts, _, _ = evaluate_group(spec, "d1", {"calls": self._rows('{"result": {"amount": 1}}')}, "day")
        self.assertEqual(verdicts["ok"], "not_evaluable")

    def test_apply_field_projections_drops_a_field_it_cannot_project(self):
        row = {"status": "ok"}
        apply_field_projections(row, {"result": {}}, {"status": "result.status"})
        self.assertEqual(row, {})

    def _sum(self, *values):
        return compute_metric({"name": "n", "op": "sum", "field": "amount"}, [{"amount": v} for v in values])

    def test_two_finite_floats_summing_to_inf_are_unknown(self):
        with self.assertRaises(MetricUnknown):
            self._sum(1e308, 1e308)
        with self.assertRaises(MetricUnknown):
            self._sum(-1e308, -1e308)

    def test_a_huge_int_is_unknown_not_an_overflow_error(self):
        for values in ((10 ** 400,), (10 ** 400, 1), (10 ** 400, 1.5), (-(10 ** 400),)):
            with self.assertRaises(MetricUnknown, msg=repr(values)[:40]):
                self._sum(*values)

    def test_ints_in_float_range_still_sum_exactly(self):
        self.assertEqual(self._sum(2 ** 60, 1), 2 ** 60 + 1)
        self.assertEqual(self._sum(1e308, -1e308), 0.0)

    def test_a_threshold_over_an_inf_total_is_not_evaluable(self):
        spec = {"sources": [{"name": "x", "kind": "record"}],
                "metrics": [{"name": "paid", "source": "x", "op": "sum", "field": "amount"}],
                "claims": [{"id": "big", "kind": "threshold", "metric": "paid", "op": ">=", "value": 0}]}
        rows = {"x": [{"day": "d1", "__capsule_id": "a", "amount": 1e308},
                      {"day": "d1", "__capsule_id": "b", "amount": 1e308}]}
        verdicts, _, metrics = evaluate_group(spec, "d1", rows, "day")
        self.assertEqual(verdicts["big"], "not_evaluable")
        self.assertIsNone(metrics["paid"])


class ReviewOfB892c2c(unittest.TestCase):
    """Ethan's review of b892c2c: a missing projection drops its field, so a
    projection named after a built-in field (day, case_id, the group_by
    field, a "__" field) could take a row out of every group."""

    def _load(self, sources, group_by="day"):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-load-spec-"))
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        path = tmp / "spec.yaml"
        path.write_text(f"""
spec_version: report-spec/v1
id: x
version: 1
group_by: {group_by}
sources: {sources}
claims: [{{id: ok, kind: forall, source: conversations, assert: "True"}}]
""")
        return load_spec(path)

    def test_a_tool_result_projection_named_day_is_refused_at_load(self):
        with self.assertRaisesRegex(ReportSpecError, "projection 'day'"):
            self._load("[{name: conversations, kind: case}, "
                       "{name: calls, kind: tool_result, from: conversations, tool_name: lookup, "
                       "fields: {day: result.date}}]")

    def test_case_id_and_dunder_projections_are_refused_on_every_kind(self):
        for kind, name in (("case", "case_id"), ("case", "__capsule_id"), ("record", "day"), ("record", "__row_id")):
            with self.assertRaisesRegex(ReportSpecError, "names a field the engine owns", msg=f"{kind}/{name}"):
                self._load(f"[{{name: conversations, kind: {kind}, fields: {{{name}: a.b}}}}]")

    def test_the_group_by_field_is_refused_on_a_derived_source(self):
        with self.assertRaisesRegex(ReportSpecError, "group_by field 'region'"):
            self._load("[{name: conversations, kind: case, fields: {region: case.region}}, "
                       "{name: calls, kind: tool_result, from: conversations, tool_name: lookup, "
                       "fields: {region: result.region}}]", group_by="region")

    def test_the_group_by_field_may_still_be_projected_on_its_base_source(self):
        spec = self._load("[{name: conversations, kind: case, fields: {region: case.region}}]", group_by="region")
        self.assertEqual(spec["group_by"], "region")

    def test_a_direct_caller_missing_a_protected_projection_gets_an_unreadable_row(self):
        messages = [{"role": "assistant", "tool_calls": [{"id": "t1", "name": "lookup"}]},
                    {"role": "tool", "tool_call_id": "t1", "content": '{"result": {"amount": 1}}'}]
        rows = extract_tool_result_rows([{"case_id": "c", "day": "d1", "__messages": messages}], "lookup",
                                        fields={"day": "result.date"})
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["day"], "d1")
        self.assertIn(UNREADABLE, rows[0])

    def test_a_normal_missing_projection_still_reads_not_evaluable(self):
        messages = [{"role": "assistant", "tool_calls": [{"id": "t1", "name": "lookup"}]},
                    {"role": "tool", "tool_call_id": "t1", "content": '{"result": {"amount": 1}}'}]
        rows = extract_tool_result_rows([{"case_id": "c", "day": "d1", "status": "ok", "__messages": messages}],
                                        "lookup", fields={"status": "result.status"})
        self.assertNotIn(UNREADABLE, rows[0])
        spec = {"sources": [{"name": "calls", "kind": "tool_result"}],
                "claims": [{"id": "ok", "kind": "forall", "source": "calls", "assert": "status == 'ok'"}]}
        verdicts, _, _ = evaluate_group(spec, "d1", {"calls": rows}, "day")
        self.assertEqual(verdicts["ok"], "not_evaluable")


class AgentActivityStarterSpec(unittest.TestCase):
    """compiler/specs/agent-activity-starter.yaml over hand-built task rows (#192)."""
    SPEC = load_spec(pathlib.Path(__file__).resolve().parents[2] / "compiler/specs/agent-activity-starter.yaml")
    CLAIMS = ("person_wrote_before_first_action", "every_action_has_a_recorded_result", "agent_replied_after_last_action")

    def _verdicts(self, *answers):
        rows = [{"case_id": f"c{i}", "day": "d1", "__capsule_id": f"k{i}", "tool_call_count": 1,
                 "task_message_first": a, "call_results_in_order": a, "final_reply": a}
                for i, a in enumerate(answers)]
        verdicts, digests, _ = evaluate_group(self.SPEC, "d1", {"tasks": rows}, "day")
        return verdicts, digests

    def test_every_answer_yes_is_met(self):
        verdicts, _ = self._verdicts("yes", "yes")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"met"})

    def test_one_no_is_not_met(self):
        verdicts, _ = self._verdicts("yes", "no")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"not_met"})

    def test_one_cannot_tell_is_not_evaluable_never_no(self):
        verdicts, _ = self._verdicts("yes", "cannot_tell")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"not_evaluable"})

    def test_a_task_with_no_tool_call_does_not_count_against_the_claim(self):
        verdicts, digests = self._verdicts("yes", "not_applicable")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"met"})
        self.assertEqual(digests[self.CLAIMS[0]], ["k0"])

    def test_only_not_applicable_tasks_did_not_apply(self):
        verdicts, digests = self._verdicts("not_applicable")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"out_of_scope"})
        self.assertEqual(digests[self.CLAIMS[0]], ["k0"])

    def _rows(self, *answers):
        return {"tasks": [{"case_id": f"c{i}", "day": "d1", "__capsule_id": f"k{i}", "tool_call_count": 1,
                           "task_message_first": a, "call_results_in_order": a, "final_reply": a}
                          for i, a in enumerate(answers)]}

    def test_an_all_out_of_scope_day_is_a_valid_result_with_its_own_bucket(self):
        docs, _ = build_documents(self.SPEC, _hexed(self._rows("not_applicable")), "2026-10-01T23:59:59Z")
        doc = docs["d1"]
        self.assertEqual({c["verdict"] for c in doc["claims"]}, {"out_of_scope"})
        self.assertEqual(len(doc["aggregate"]["buckets"]["out_of_scope"]), 3)
        self.assertEqual(doc["aggregate"]["buckets"]["met"], [])
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)
        _validate(doc)

    def test_version_1_keeps_its_old_output_byte_for_byte(self):
        # The SHA-256 of this Result as origin/main 48b37b92 built it from the version 1 spec.
        docs, _ = build_documents(dict(self.SPEC, version=1), self._rows("not_applicable", "yes"),
                                  "2026-10-01T23:59:59Z")
        self.assertEqual(hashlib.sha256(json.dumps(docs["d1"], indent=2).encode()).hexdigest(), STARTER_V1_SHA256)
        # and a day whose every task made no call is refused, as it was: version 1 grants no out_of_scope
        with self.assertRaisesRegex(ReportSpecError, "no claim to make"):
            build_documents(dict(self.SPEC, version=1), self._rows("not_applicable"), "2026-10-01T23:59:59Z")

    def test_the_reason_when_where_drops_every_row_is_true(self):
        rows = [{"case_id": "c0", "day": "d1", "__capsule_id": "k0", "tool_call_count": 0,
                 "task_message_first": "not_applicable", "call_results_in_order": "not_applicable",
                 "final_reply": "not_applicable"}]
        out_of_scope = {}
        evaluate_group(self.SPEC, "d1", {"tasks": rows}, "day", out_of_scope=out_of_scope)
        reason = out_of_scope[self.CLAIMS[0]]["reason"]
        self.assertIn("matches where", reason)
        self.assertNotIn("no 'tasks' rows in this group", reason)

    def test_a_row_missing_the_filtered_field_is_not_evaluable_never_met(self):
        rows = [{"case_id": "c0", "day": "d1", "__capsule_id": "k0", "tool_call_count": 1}]
        verdicts, _, _ = evaluate_group(self.SPEC, "d1", {"tasks": rows}, "day")
        self.assertEqual({verdicts[c] for c in self.CLAIMS}, {"not_evaluable"})

    def test_a_malformed_filter_is_a_spec_error(self):
        spec = dict(self.SPEC, claims=[dict(self.SPEC["claims"][0], where="x[")])
        rows = [{"case_id": "c0", "day": "d1", "__capsule_id": "k0", "task_message_first": "yes"}]
        with self.assertRaisesRegex(ReportSpecError, "filter"):
            evaluate_group(spec, "d1", {"tasks": rows}, "day")

    def test_row_order_does_not_change_the_verdict(self):
        a, _ = self._verdicts("yes", "cannot_tell", "no")
        b, _ = self._verdicts("no", "yes", "cannot_tell")
        self.assertEqual(a, b)

    def test_the_spec_says_what_the_checks_show_not_that_it_went_well_and_never_compliant(self):
        text = (pathlib.Path(__file__).resolve().parents[2] / "compiler/specs/agent-activity-starter.yaml").read_text()
        flat = text.replace("\n    ", " ")
        self.assertIn("a result for every action and a final reply, not that the task went well", flat)
        self.assertNotIn("is complete", flat)
        self.assertNotIn("complian", text.lower())
