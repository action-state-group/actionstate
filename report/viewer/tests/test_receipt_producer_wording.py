# SPDX-License-Identifier: Apache-2.0
"""A receipt page names the tool that wrote its text only when the records
name it (capsule-viewer#328). A Goose-sealed deal_report carries no producer;
the page used to say capsulectl wrote it."""
from __future__ import annotations

import copy

from receipt_helpers import load, render, visible_text
from receipt_oracle import _strip_producers, name_every_producer


def _text(name: str, bundle: dict | None) -> str:
    return visible_text(render(name, "L2", bundle=bundle))


def test_no_recorded_producer_says_the_producer():
    bundle, _ = load("keep")
    stripped = copy.deepcopy(bundle)
    _strip_producers(stripped)
    text = _text("keep", stripped)
    assert "written by the producer and sealed with the receipt" in text
    assert "read from the email by the producer" in text or "No email is attached" in text
    assert "written by capsulectl" not in text
    assert "an earlier capsulectl" not in text
    assert "read from the email by capsulectl" not in text


def test_one_recorded_producer_is_named_from_the_record():
    bundle, _ = load("keep")
    named = copy.deepcopy(bundle)
    name_every_producer(named, {"name": "goose", "version": "1.2.3", "commit": "abc1234"})
    text = _text("keep", named)
    assert "written by goose and sealed with the receipt" in text
    # The version and commit stay in the provenance line.
    assert "Produced by goose 1.2.3 (abc1234)" in text
    assert "written by the producer" not in text


def test_a_report_outside_the_log_never_borrows_the_steps_producer():
    # main-standalone-keep: every step names one producer, but the report's
    # text is carried outside the log, so no record says who wrote it.
    text = _text("main-standalone-keep", None)
    assert "written by the producer and sealed with the receipt" in text
    assert "written by capsulectl" not in text


def test_mixed_or_unrecorded_producers_say_the_producer():
    # keep: one step names a producer, another records none.
    text = _text("keep", None)
    assert "written by the producer and sealed with the receipt" in text
    assert "then a producer that did not record its version" in text


def test_a_producer_with_a_version_but_no_name_is_not_called_capsulectl():
    bundle, _ = load("keep")
    unnamed = copy.deepcopy(bundle)
    name_every_producer(unnamed, {"version": "1.2.3"})
    text = _text("keep", unnamed)
    assert "Produced by an unnamed producer 1.2.3 (unknown)" in text
    assert "written by the producer and sealed with the receipt" in text
