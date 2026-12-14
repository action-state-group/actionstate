"""One blind human rating, in the shape of AAC's human-rating/v1.

spec/judge-record-family-v1.md section 5: the record cites the one case rated
(citation_purpose `rated_case`) and carries the label. The citation's digest is
the audited clause-report capsule id, so the rating is pinned to the very
report it rates: without that pin every criterion claim matches and every rating
reads not_recomputable. The rater is an opaque principal reference
(`rater_ref`), never a name; `rater` carries that rater's role and
qualification as stated, never verified, and who stated them (`rater` or
`designator`), with no identifier. The period and the sample manifest are not members
of this record; the sample manifest lists the report ids it drew and the report
is the case. The record id names the report too, so two sampled reports of one
case (two clauses, or two judge pins) are two ratings, never one overwritten.
"""

import json

URN = "urn:evidencebook-skills:human-rating"
COUNTED = ("met", "not_met")
STATEMENT = ("role", "qualification", "stated_by")
STATED_BY = ("rater", "designator")


def checked_statement(rater, what):
    """`rater` as human-rating/v1 takes it, or ValueError. Section 5 forbids a name, email,
    licence or registration number: only an email can be told apart from ordinary words here (a
    number may be a standard's, as in ISO 27001), so that is refused and the rest is on whoever states it."""
    if not isinstance(rater, dict) or set(rater) != set(STATEMENT):
        raise ValueError(f"{what} must have exactly {', '.join(STATEMENT)} (no id or other member)")
    for key in ("role", "qualification"):
        value = rater[key]
        if not isinstance(value, str) or not value or value != value.strip():
            raise ValueError(f"{what}: {key} must be a non-empty string with no surrounding spaces")
        if "@" in value:
            raise ValueError(f"{what}: {key} looks like an email; state a role or qualification that does not "
                             f"identify the rater")
    if rater["stated_by"] not in STATED_BY:
        raise ValueError(f"{what}: stated_by must be one of {', '.join(STATED_BY)}")
    return dict(rater)


def statements(rating_bodies):
    """What the sealed `rating_bodies` say about their raters, one entry per distinct (rater_ref,
    statement) with the number of ratings that carry it. `rater` None means those ratings sealed no
    statement. A report states its grader from the ratings it cites, never from another source."""
    counts = {}
    for body in rating_bodies:
        key = json.dumps([body.get("rater_ref"), body.get("rater")], sort_keys=True)
        counts[key] = counts.get(key, 0) + 1
    return [{"rater_ref": ref, "rater": rater, "ratings": n}
            for key, n in sorted(counts.items()) for ref, rater in [json.loads(key)]]


def human_rating_record(case_id, week_key, report_capsule_id, label, rater_ref, rated_at, rater):
    return {
        "record_version": "human-rating/v1",
        "record_id": f"{URN}:{case_id}:{week_key}:{report_capsule_id}",
        "epistemic_type": "human_report",
        "rated_at": rated_at,
        "blind": True,
        "rater_ref": rater_ref,
        "rater": checked_statement(rater, "rater"),
        "case": {"type": "clause-report/v1", "digest_alg": "SHA-256", "digest": report_capsule_id,
                 "citation_purpose": "rated_case"},
        "label": label,
    }


def counted_cases(selected, rated):
    """The sampled report ids that count toward a judge's agreement: the human's
    rating and the judge's verdict are both `met` or `not_met`. `not_evaluable`
    and `out_of_scope`, on either side, are neither agreement nor disagreement,
    so they are in neither k nor n (AAC#488's reader counts the same pairs).
    `selected` is the drawn (report capsule id, clause-report body) list;
    `rated` the {"report_id", "rating"} list. Pairs are by report, not case: one
    case can have more than one sampled report (#841)."""
    verdict_of = {rid: body["verdict"] for rid, body in selected}
    return {r["report_id"] for r in rated if r["rating"] in COUNTED and verdict_of.get(r["report_id"]) in COUNTED}
