#!/usr/bin/env python3
"""A stand-in capsulectl for a profile with a case shelf and a clock, for the cron skills' unit tests
(judge/tests/test_cron_day_rule.py). State is one JSON file (FAKE_SHELF); the clock is FAKE_NOW (RFC 3339 UTC).

It keeps what the cron skills depend on, as capsulectl and capsulectl-book on main do:
- every record carries the time it was committed (FAKE_NOW), and a Close covers the records its book
  committed in its period (evidencebook report/go/internal/book/book.go ownWindow);
- `book close` refuses a period that has not ended by the clock, a repeat returns the Close with no
  window, and either writes the --capsule-out/--bundle-out files it is given (book.go closeOutputs);
- `book case set seal` selects cases by the first source row (`--from/--to`, report.CaseSourceStart),
  adds an index record to a book that changed since its last case_bundle and reuses an unchanged one;
- `book case publish` and `publish` are idempotent by content;
- `calibration summarize` pairs by case_id and refuses a repeated one (capsule-cli cli/judge.go);
- `book window list` refuses, as on a store with one book and no window, unless FAKE_WINDOW names a period.
Signatures, digests and bundles are not real: nothing here verifies anything. Its seed is
judge/tests/test_cron_day_rule.py's `ticket` (books of root, import and conversation records)."""
import datetime
import fcntl
import hashlib
import json
import os
import pathlib
import sys

STATE = pathlib.Path(os.environ["FAKE_SHELF"])
NOW = os.environ["FAKE_NOW"]


def h(value):
    return hashlib.sha256(value.encode()).hexdigest()


def day_of(stamp):
    return stamp[:10]


def main(argv):
    # One process at a time, as the real store's one writer is: the scripts read a case's records together (#1080).
    lock = open(str(STATE) + ".lock", "w")
    fcntl.flock(lock, fcntl.LOCK_EX)
    st = json.loads(STATE.read_text())
    opts = {a: argv[i + 1] for i, a in enumerate(argv[:-1]) if a.startswith("--")}

    def out(value, code=0):
        STATE.write_text(json.dumps(st, indent=1))
        print(json.dumps(value))
        return code

    def refuse(message):
        STATE.write_text(json.dumps(st, indent=1))
        print(message, file=sys.stderr)
        return 2

    def first_source(book):
        starts = [r["source_earliest"] for r in book if r["kind"] == "import"]
        return min(starts) if starts else None

    if argv[:2] == ["profile", "show"]:
        return out({"Operator": "op"})
    if argv[:2] == ["judge", "pin"]:
        return out({"judge_pin_digest": h(pathlib.Path(argv[2]).read_text())})
    fail = os.environ.get("FAKE_FAIL", "")
    if argv[:3] == ["book", "case", "list"] and fail == "case-list":
        return refuse("store cannot be opened")
    if argv[:1] == ["get"] and fail == f"get:{opts.get('--capsule-id')}":
        return refuse("get failed")
    if argv[:3] == ["book", "case", "list"]:
        return out({"cases": [{"case": c, "records": len(b)} for c, b in sorted(st["books"].items())]})
    if argv[:4] == ["book", "case", "set", "seal"] and fail == "closing-seal-case-size" and st["seals"] >= 1:
        return refuse("invalid input or profile configuration: case urn:x: its bundle is 9.1 MiB, and one "
                      "case_bundle record holds at most 8.0 MiB. Nothing was sealed: the case has too many records or "
                      "too much text; carry headers only with --payloads none")
    if argv[:4] == ["book", "case", "set", "seal"] and fail == "seal-size":
        return refuse("invalid input or profile configuration: too many cases: 2 cases take 90 MiB (about 45 MiB "
                      "each), and a reader verifies at most 64 MiB; at that size about 1 cases fit (the case bundles "
                      "alone, inside the Result's bundle). Nothing was sealed: seal one person's cases with "
                      "--cases person=<id>")
    if (argv[:4] == ["book", "case", "set", "seal"] and "--from" in opts
            and not any((s := first_source(b)) and opts["--from"] <= day_of(s) <= opts["--to"] for b in st["books"].values())):
        # evidencebook report/go/internal/book/caseset.go: a period that holds no case seals nothing.
        return refuse(f"no case book's first source row is on {opts['--from']} to {opts['--to']} (UTC): nothing was sealed")
    if argv[:4] == ["book", "case", "set", "seal"]:
        cases = []
        for case, book in sorted(st["books"].items()):
            start = first_source(book)
            if "--from" in opts and not (start and opts["--from"] <= day_of(start) <= opts["--to"]):
                continue
            content = [r["capsule_id"] for r in book if r["kind"] != "index"]
            rid = h(f"{case}|{json.dumps(content)}")
            reused = rid in st["bundles"]
            if not reused:
                st["bundles"][rid] = {"bundle_kind": "evidence-bundle/v2", "records": [], "disclosures": {}}
                for r in book:
                    entry = {"capsule_id": r["capsule_id"], "action_id": r["action_id"]}
                    if r["kind"] in ("root", "import", "close", "index"):
                        entry["timestamp"] = r["committed_at"]
                        st["bundles"][rid]["disclosures"][r["capsule_id"]] = {"agent_input": {
                            "record_type": {"root": "subject_root", "import": "backfill_import", "close": "close",
                                            "index": "index_root"}[r["kind"]],
                            "statement": ({"source_time_span": {"earliest": r["source_earliest"]}}
                                          if r["kind"] == "import" else {})}}
                    else:
                        entry["timestamp"] = r.get("timestamp")
                        entry["evidence_record_header"] = {"committed_at": r["committed_at"]}
                    st["bundles"][rid]["records"].append(entry)
                book.append({"capsule_id": h(rid + "|index"), "action_id": f"p/case/{case}#{len(book) + 1}",
                             "kind": "index", "committed_at": NOW})
            cases.append({"case": case, "record": rid, "reused": reused})
        st["seals"] += 1
        return out({"set": h(json.dumps(cases)), "cases": cases})
    if argv[:1] == ["get"]:
        cid = opts["--capsule-id"]
        if "--raw" in argv:
            pathlib.Path(opts["--output"]).write_text(json.dumps({"capsule_id": cid}))
            return out({"ok": True})
        if cid in st["bundles"]:
            return out({"artifacts": [{"name": "payload-1", "content": st["bundles"][cid]}]})
        for book in [*st["books"].values(), st["profile_book"]]:
            for r in book:
                if r["capsule_id"] == cid and "body" in r:
                    return out({"artifacts": [{"name": "payload", "content": r["body"]}],
                                "capsule": {"action_id": r["action_id"], "provenance_mode": {"mode": "backfilled"},
                                            "references": r.get("references", [])}})
                if r["capsule_id"] == cid and r["kind"] == "capsule":  # a Capsule that carries no payload
                    return out({"artifacts": [], "capsule": {"action_id": r["action_id"]}})
        return refuse(f"no capsule {cid}")
    if argv[:1] == ["verify"]:
        return out({"verdict": "VALID"})
    if argv[:3] == ["book", "case", "publish"] or argv[:1] == ["publish"]:
        request = json.loads(pathlib.Path(opts["--request"]).read_text())
        cid = h(json.dumps(request, sort_keys=True))
        book = st["books"][opts["--case"]] if argv[0] == "book" else st["profile_book"]
        cited = [{"type": c["Type"], "digest_alg": c["DigestAlg"], "digest": c["Digest"],
                  "citation_purpose": c["CitationPurpose"]} for c in request["capsule"].get("References") or []]
        if not any(r["capsule_id"] == cid for r in book):
            book.append({"capsule_id": cid, "action_id": request["capsule"]["ActionID"], "kind": "capsule",
                         "references": cited,
                         "timestamp": request["capsule"]["Timestamp"], "committed_at": NOW, "body": request["payload"]})
        return out({"capsule_id": cid})
    if argv[:2] == ["cll", "list"]:
        after = int(opts.get("--after", 0))
        page = st["profile_book"][after:after + 1000]
        return out({"entries": [{"capsule_id": r["capsule_id"], "appended_at": r["committed_at"],
                                 "record_type": "own_capsule" if r["kind"] == "capsule" else r["kind"]} for r in page],
                    "next_after": after + len(page)})
    if argv[:3] == ["book", "window", "list"] and fail == "window-list":
        return refuse("unknown command \"window\" for \"capsulectl book\"")
    if argv[:3] == ["book", "window", "list"]:
        # A store made by `book window init --period none` has no windows to list; FAKE_WINDOW=month is one
        # `store init` alone split by month.
        if os.environ.get("FAKE_WINDOW"):
            return out({"period": os.environ["FAKE_WINDOW"], "windows": []})
        return refuse("invalid input or profile configuration: this profile's book store is not split by window")
    if argv[:2] == ["calibration", "summarize"]:
        # capsule-cli cli/judge.go: pairs reports and ratings by case_id, refuses a repeated case_id on
        # either side, and returns per-pin counts: scored (met/not_met pairs) with agreement, and the excluded kinds apart.
        reports, ratings = (json.loads(pathlib.Path(f).read_text()) for f in argv[2:4])
        for kind, rows in (("report", reports), ("human-rating", ratings)):
            ids = [r["case_id"] for r in rows]
            if len(ids) != len(set(ids)):
                return refuse(f"invalid input: duplicate case_id in {kind} set")
        rating_of = {r["case_id"]: r["rating"] for r in ratings}
        pins = {}
        for r in reports:  # a pin with drawn reports is listed even when no pair is scored, as the verb does
            row = pins.setdefault(r["judge_pin_digest"], dict.fromkeys(
                ("evaluated_count", "rated_count", "scored_count", "agreement_count", "not_evaluable_count",
                 "out_of_scope_count", "unrecognized_label_count"), 0))
            row["evaluated_count"] += 1
            if r["case_id"] not in rating_of:
                continue
            row["rated_count"] += 1
            labels = (r["verdict"], rating_of[r["case_id"]])
            # capsule-cli judge/judge.go classifyPair: not_evaluable wins, then out_of_scope, then unrecognized.
            if "not_evaluable" in labels:
                row["not_evaluable_count"] += 1
            elif "out_of_scope" in labels:
                row["out_of_scope_count"] += 1
            elif set(labels) - {"met", "not_met"}:
                row["unrecognized_label_count"] += 1
            else:
                row["scored_count"] += 1
                row["agreement_count"] += labels[0] == labels[1]
        if fail == "calibration-before-702":  # a capsulectl older than capsule-cli#702: no scored_count
            for row in pins.values():
                del row["scored_count"]
        st["summarize_calls"] = st.get("summarize_calls", 0) + 1
        if fail == "calibration-second-group-miscounts" and st["summarize_calls"] == 2:
            for row in pins.values():  # an answer that cannot be true of the files it was given
                row["scored_count"] += 1
                row["agreement_count"] += 1
        return out({"pins": [{"judge_pin_digest": pin, **row} for pin, row in sorted(pins.items())]})
    if argv[:2] == ["book", "close"]:
        day = opts["--date"]
        if datetime.date.fromisoformat(day) >= datetime.date.fromisoformat(day_of(NOW)):
            return refuse("invalid input or profile configuration: the period has not ended yet")
        case = opts.get("--case")
        book = st["books"][case] if case else st["profile_book"]
        key = f"{case}|{opts['--period']}|{day}"
        def stated(covered):  # a Close's statement of its window and its header's placed_records, as capsulectl prints them
            kinds = {}
            for r in covered:
                kinds[r["kind"]] = kinds.get(r["kind"], 0) + 1
            placed = sum(1 for r in covered if r.get("placed"))
            # as capsulectl's output: the field is left out when no record of the window is placed
            return {"close": {"counts_by_kind": kinds}, **({"placed_records": placed} if placed else {})}

        def outputs(record_id):  # written on a repeat too, as closeOutputs does after either path
            for flag in ("--capsule-out", "--bundle-out"):
                if flag in opts:
                    # A Close bundle's root is the Close's record id, as capsulectl's is.
                    pathlib.Path(opts[flag]).write_text(json.dumps({"close": record_id, "root": record_id}))

        if key in st["closes"]:
            outputs(st["closes"][key]["record_id"])
            return out({"record_id": st["closes"][key]["record_id"], "already_closed": True,
                        **stated(st["closes"][key]["records"])})
        window = [i + 1 for i, r in enumerate(book) if day_of(r["committed_at"]) == day]
        seqs = (window[0], window[-1]) if window else (len(book) + 1, len(book))
        record_id = h(key)
        st["closes"][key] = {"record_id": record_id, "covers": [book[s - 1]["capsule_id"] for s in window],
                             "records": [book[s - 1] for s in window]}
        book.append({"capsule_id": record_id, "action_id": f"p/case/{case}#{len(book) + 1}", "kind": "close",
                     "committed_at": NOW})
        outputs(record_id)
        return out({"record_id": record_id, "already_closed": False, **stated(st["closes"][key]["records"]),
                    "reconciliation": {"from_seq": seqs[0], "to_seq": seqs[1]}})
    return refuse(f"fake case shelf: unsupported verb {argv!r}")


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
