"""The week's calibration summaries, in the shape of AAC's calibration-summary/v1.

One record per judge pin (spec/judge-record-family-v1.md section 8): the pin is
cited by its digest with citation_purpose `calibrates`, and each clause carries
agreement and drift as k of n, never a rate. A reader who wants a rate divides.

Agreement is whatever `capsulectl calibration summarize` scores (capsule-cli
judge/judge.go summarizeCalibration owns the pair rule: a pair counts only when
the rating and the judge's verdict are both `met` or `not_met`; `not_evaluable`,
`out_of_scope` and unrecognized labels are in neither k nor n and are reported as
separate counts). This module keeps no copy of that rule: it hands the verb the
raw reports and ratings of one (pin, clause) group, because the verb answers per
pin and the record carries k of n per clause, and takes k as `agreement_count` and
n as `scored_count`. Drift is measured
by re-judging adjudicated cases (an earlier internal harness's drift check), which this
weekly run does not do, so every clause reports drift 0 of 0: unmeasured, not
zero drift. The drawn sample size, the shortfall and the period are not
members of this record; they are in the sample manifest, the human-rating
records (each cites the report it rates) and the run's log.
"""

URN = "urn:evidencebook-skills:calibration-summary"
EXCLUDED = ("not_evaluable_count", "out_of_scope_count", "unrecognized_label_count")


def clause_groups(selected, rated):
    """The raw files of each (judge pin, clause) group of `selected` (a list of (report capsule id,
    clause-report body)) and `rated` (a list of {"report_id", "rating"}), in group order:
    {(pin, clause): (reports, ratings)}, each a list in the shape `capsulectl calibration summarize` reads.
    Nothing is filtered by label: the verb decides which pairs count. `case_id` is the report capsule id on
    both sides, so two sampled reports of one case are two pairs, never a repeated case_id. A rating whose
    report was not drawn is not sent."""
    rating_of = {r["report_id"]: r["rating"] for r in rated}
    groups = {}
    for rid, body in selected:
        reports, ratings = groups.setdefault((body["judge_pin_digest"], body["clause_id"]), ([], []))
        reports.append({"case_id": rid, "judge_pin_digest": body["judge_pin_digest"], "verdict": body["verdict"]})
        if rid in rating_of:
            ratings.append({"case_id": rid, "rating": rating_of[rid]})
    return dict(sorted(groups.items()))


def checked_tally(answer, pin, clause, reports, ratings):
    """`capsulectl calibration summarize`'s answer for one group as ((k, n), excluded counts), or
    ValueError (the caller makes it EvidenceUnavailable). `reports` and `ratings` are the group's two
    files as sent. The answer must list exactly the group's pin once, with every count an integer (the verb
    always emits them), `evaluated_count` and `rated_count` equal to what was sent, rated_count the sum of
    scored_count and the three excluded counts, and 0 <= agreement_count <= scored_count. A capsulectl older
    than capsule-cli#702 has no `scored_count` and is refused, never read through `rated_count`, which
    counts the excluded pairs too."""
    where = f"calibration summarize for clause {clause!r} of pin {pin[:16]}"
    pins = answer.get("pins") if isinstance(answer, dict) else None
    if not isinstance(pins, list) or [p.get("judge_pin_digest") for p in pins if isinstance(p, dict)] != [pin]:
        raise ValueError(f"{where}: expected exactly that pin in its answer, got {answer!r}")
    (entry,) = pins
    counts = {key: entry.get(key) for key in ("evaluated_count", "rated_count", "scored_count", "agreement_count", *EXCLUDED)}
    for key, value in counts.items():
        if type(value) is not int or value < 0:
            raise ValueError(f"{where}: no non-negative integer {key} in its answer (a capsulectl without "
                             f"capsule-cli#702's counts cannot calibrate): {entry!r}")
    if counts["evaluated_count"] != len(reports) or counts["rated_count"] != len(ratings):
        raise ValueError(f"{where}: it counts {counts['evaluated_count']} reports and {counts['rated_count']} ratings, "
                         f"{len(reports)} and {len(ratings)} were sent")
    if counts["rated_count"] != counts["scored_count"] + sum(counts[key] for key in EXCLUDED):
        raise ValueError(f"{where}: rated_count {counts['rated_count']} is not scored_count plus the excluded counts: {entry!r}")
    if counts["agreement_count"] > counts["scored_count"]:
        raise ValueError(f"{where}: agreement_count {counts['agreement_count']} is more than scored_count "
                         f"{counts['scored_count']}")
    return (counts["agreement_count"], counts["scored_count"]), {key: counts[key] for key in EXCLUDED}


def calibration_summaries(selected, tallies, contract, week_key, computed_at):
    """One calibration-summary/v1 body per judge pin in `selected` (a list of
    (report capsule id, clause-report body)), in pin order. `tallies` is {(pin, clause): (k, n)} as
    the verb scored each group; a clause drawn but not scored reports agreement 0 of 0."""
    pins = {}
    for _, body in selected:
        pins.setdefault(body["judge_pin_digest"], {})[body["clause_id"]] = tallies.get(
            (body["judge_pin_digest"], body["clause_id"]), (0, 0))
    return [{
        "record_version": "calibration-summary/v1",
        "record_id": f"{URN}:{contract}:{week_key}:{pin[:16]}",
        "epistemic_type": "derived_metric",
        "computed_at": computed_at,
        "judge_pin": {"type": "judge_pin", "digest_alg": "SHA-256", "digest": pin, "citation_purpose": "calibrates"},
        "clauses": [{"clause_ref": clause, "agreement": {"k": k, "n": n}, "drift": {"k": 0, "n": 0}}
                    for clause, (k, n) in sorted(clauses.items())],
    } for pin, clauses in sorted(pins.items())]
