"""Every time the evidence report prints is readable and names its zone (actionstate#3993)."""
from __future__ import annotations

import pytest

from capsule_viewer.evidence_report import _record_fields, _time


@pytest.mark.parametrize("given, said", [
    ("2026-10-01T23:04:00.000Z", "Oct 1, 2026, 23:04 UTC"),
    ("2026-10-01T23:04:00Z", "Oct 1, 2026, 23:04 UTC"),
    ("2026-10-01T23:04:00+00:00", "Oct 1, 2026, 23:04 UTC"),
    ("2026-10-01T23:04:07Z", "Oct 1, 2026, 23:04:07 UTC"),
    ("2026-10-01T23:04:00.250Z", "Oct 1, 2026, 23:04:00.25 UTC"),
    ("2026-10-01T23:04:00+05:30", "Oct 1, 2026, 23:04 UTC+05:30"),
    ("2026-10-01t23:04:00z", "Oct 1, 2026, 23:04 UTC"),
    ("2026-10-01T23:04:00-00:00", "Oct 1, 2026, 23:04 UTC (local offset not stated)"),
    ("2026-10-01T23:04:00+05:99", "2026-10-01T23:04:00+05:99"),
    ("2026-10-01T23:04:00", "Oct 1, 2026, 23:04 (time zone not stated)"),
    ("2026-13-01T23:04:00Z", "2026-13-01T23:04:00Z"),
    ("2026-02-30T23:04:00Z", "2026-02-30T23:04:00Z"),
    ("yesterday", "yesterday"),
    ("2026-10-01T23:04:00Z<b>", "2026-10-01T23:04:00Z<b>"),
    (None, "None"),
])
def test_a_time_is_readable_and_names_its_zone(given, said):
    assert _time(given) == said


@pytest.mark.parametrize("record, said", [({}, ""), ({"timestamp": None}, "null"), ({"timestamp": 0}, "0"), ({"timestamp": False}, "false")])
def test_a_record_time_that_is_there_is_shown_as_it_stands(record, said):
    assert _record_fields(record)[0] == said
