# SPDX-License-Identifier: Apache-2.0
"""OpenTelemetry for the demo: one trace per case, spans written as JSON lines.

The orchestrator and each airline tool server process append their ended spans
to the case's ``spans.jsonl`` (the SDK's own span JSON, one per line). A tool
server joins the case's trace through the W3C ``traceparent`` the orchestrator
writes to the case directory for the current turn.

The only capsule link a span carries is a reference to the sealed record, set while
the span is still open; the record itself stays in the airline's book. With a
capsule-emit that has ``stamp_capsule_reference`` (after 0.18.0) the reference is
the AAC telemetry-binding profile's ``receipt.digest`` with ``action.verb``; with
capsule-emit 0.18.0 it is ``aac.capsule_id``, set by ``stamp_reverse_join``.
``CAPSULE_REFERENCE_ATTRIBUTE`` names the one this process writes. No stamp sets
the profile's ``decision``: the demo's policy check says ``pass``, which is no
profile verdict, so the span carries a partial reference (skills/otel-capsules).
Spans also carry plain attributes such as the tool name. Nothing reads OTel back into books.
"""
from __future__ import annotations

import json
import os
from pathlib import Path

from capsule_evidence.otel import processor as _processor
from opentelemetry import trace
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import ConsoleSpanExporter, SimpleSpanProcessor
from opentelemetry.trace.propagation.tracecontext import TraceContextTextMapPropagator

_providers: list[TracerProvider] = []
_files: list = []

#: capsule-emit after 0.18.0 stamps the profile's reference; 0.18.0 has only the reverse join.
_STAMP_REFERENCE = getattr(_processor, "stamp_capsule_reference", None)
CAPSULE_REFERENCE_ATTRIBUTE: str = (_processor.RECEIPT_DIGEST_ATTRIBUTE if _STAMP_REFERENCE is not None
                                    else _processor.REVERSE_JOIN_ATTRIBUTE)

#: Every attribute a span of this demo may carry its reference in, newest first: traces written with
#: capsule-emit 0.18.0, the recorded sample's among them, carry ``aac.capsule_id``.
CAPSULE_REFERENCE_ATTRIBUTES = ("receipt.digest", "aac.capsule_id")

#: Set on a span whose stamp capsule-emit refused; the record it names is sealed all the same.
STAMP_ERROR_ATTRIBUTE = "tau2.stamp_error"

__all__ = ["CAPSULE_REFERENCE_ATTRIBUTE", "CAPSULE_REFERENCE_ATTRIBUTES", "STAMP_ERROR_ATTRIBUTE", "tracer", "stamp",
           "capsule_reference", "read_spans", "reference_attribute", "traceparent", "parent_context", "shutdown"]


def tracer(service: str, spans_file: Path) -> trace.Tracer:
    """A tracer whose ended spans are appended to ``spans_file``, one JSON object per line."""
    out = spans_file.open("a")
    _files.append(out)
    provider = TracerProvider(resource=Resource.create({"service.name": service}))
    provider.add_span_processor(SimpleSpanProcessor(
        ConsoleSpanExporter(out=out, formatter=lambda span: span.to_json(indent=None) + "\n")))
    _providers.append(provider)
    return provider.get_tracer("tau2-live")


def stamp(span: trace.Span, capsule_id: str, action_verb: str) -> bool:
    """Put a reference to the sealed record on a live span (before ``span.end()``).

    ``action_verb`` is the act the record seals: the tool name for a tool's act,
    ``message`` for a sealed turn; capsule-emit 0.18.0 has no place for it. The record
    is sealed before this runs, so a stamp capsule-emit refuses (``ValueError``: not a
    capsule id, or a span that already carries another reference) never undoes it: the
    span says why in ``tau2.stamp_error`` and the call returns False."""
    try:
        if _STAMP_REFERENCE is not None:
            _STAMP_REFERENCE(span, capsule_id, action_verb=action_verb)
        else:
            _processor.stamp_reverse_join(span, capsule_id)
    except ValueError as err:
        span.set_attribute(STAMP_ERROR_ATTRIBUTE, str(err))
        return False
    return True


def capsule_reference(attributes: dict) -> str | None:
    """The capsule id a span's attributes refer to, under whichever name it was written."""
    return next((attributes[k] for k in CAPSULE_REFERENCE_ATTRIBUTES if attributes.get(k)), None)


def read_spans(spans_file: Path) -> list[dict]:
    """The spans a case's file holds; a line that is not a whole span (a run stopped mid-write) is skipped."""
    spans = []
    for line in spans_file.read_text().splitlines() if spans_file.exists() else []:
        try:
            span = json.loads(line)
        except ValueError:
            continue
        if isinstance(span, dict):
            spans.append(span)
    return spans


def reference_attribute(spans: list[dict]) -> str:
    """The attribute a case's spans carry their references in; this process's own when none does."""
    for span in spans:
        attributes = span.get("attributes") or {}
        for name in CAPSULE_REFERENCE_ATTRIBUTES:
            if attributes.get(name):
                return name
    return CAPSULE_REFERENCE_ATTRIBUTE


def traceparent() -> str:
    """The current span's W3C ``traceparent``, for a child process's environment."""
    carrier: dict[str, str] = {}
    TraceContextTextMapPropagator().inject(carrier)
    return carrier.get("traceparent", "")


def parent_context(path: Path | None = None):
    """The trace context to parent a span under: the ``traceparent`` file the
    orchestrator writes for the current turn when given, else ``TRACEPARENT``."""
    value = path.read_text().strip() if path is not None and path.exists() else os.environ.get("TRACEPARENT", "")
    return TraceContextTextMapPropagator().extract({"traceparent": value}) if value else None


def shutdown() -> None:
    for provider in _providers:
        provider.shutdown()
    for out in _files:
        out.close()
