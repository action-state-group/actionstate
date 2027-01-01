# SPDX-License-Identifier: Apache-2.0
"""x-deal-v1 differential check: Go and Rust on the same random inputs.

The shared vectors (testdata/deal-v1, dealprofile/x-deal-v1/fixtures) pin the
profile by hand; this check pins that the implementations agree with each
other on inputs nobody wrote by hand, valid and not: each record mutated from
a fixture is accepted by both or refused by both at the same stage (with the
same text at the record and agreement stages), alone or with a seal context, and each
status value and report built from mutated books is the same JCS text, or both
refuse.

    python3 deal/go/test/interop/deal-v1/diff.py GO_BIN RUST_BIN [--python CMD] [--n N] [--seed S]

With --python, the Python side (python_side.py, run by CMD, a Python
interpreter with the package installed) is compared with Go too, on the
kinds it answers; it answers "skip" for the others.

A verify_report_bundle request holds a sealed report pair of testdata/deal-v1/report-bundle and the
bundle extension as text, mutated in the extension.

Every run also reads each pair of testdata/x-deal-v1-mldsa (signed with
Ed25519, ML-DSA-65 and ML-DSA-87) on every side, and fails unless each side
gives the vector's expected result.

A shared case whose "readers" leaves a side out (test/interop/readers.py) is
asked as written and never mutated, since a change can take away what the side
cannot read. That side must refuse the case or a record it holds.
"""

import argparse
import copy
import json
import random
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[5]
# parallel.py is shared with the other interop programs, which stay under the root's test/interop.
sys.path.insert(0, str(ROOT / "test" / "interop"))
import parallel
import readers

FIXTURES = ROOT / "deal" / "go" / "dealprofile" / "x-deal-v1" / "fixtures"
VECTORS = ROOT / "testdata" / "deal-v1"

STRINGS = ["", "x", "buyer", "seller", "met", "not_met", "cannot_tell", "agreement", "decline", "dispute",
           "withdrawal", "auto:twin", "rail:card", "deal-0123456789abcdef", "2026-11-05T10:00:00Z",
           "2026-02-30T10:00:00Z", "a" * 64, "jcs"]
TIMES = ["2026-11-01T09:00:00Z", "2026-11-04T23:59:59Z", "2026-11-10T12:00:00Z", "2026-11-21T00:00:00Z",
         "2026-11-30T23:59:59Z"]
TYPES = ["propose", "agree", "perform", "settle", "statement", "dispute", "ruling", "ask", "answer", "admit",
         "intent", "check", "verdict", "approval"]


def paths(v, at=()):
    """Every member path of v, objects and arrays."""
    out = [at]
    if isinstance(v, dict):
        for k, e in v.items():
            out += paths(e, at + (k,))
    elif isinstance(v, list):
        for i, e in enumerate(v):
            out += paths(e, at + (i,))
    return out


def get(v, p):
    for k in p:
        v = v[k]
    return v


def mutate(r, v):
    """One random change to a JSON value, in place where it can be."""
    ps = [p for p in paths(v) if p]
    if not ps:
        return v
    p = r.choice(ps)
    parent, key = get(v, p[:-1]), p[-1]
    old = parent[key]
    op = r.random()
    if op < 0.2 and isinstance(parent, dict):
        del parent[key]
    elif op < 0.2 and isinstance(parent, list):
        parent.pop(key)
    elif op < 0.35:
        parent[key] = None
    elif isinstance(old, str):
        parent[key] = r.choice(STRINGS + TIMES + TYPES)
    elif isinstance(old, bool):
        parent[key] = not old
    elif isinstance(old, int):
        parent[key] = r.choice([0, 1, 2, -1, old + 1, old - 1])
    elif isinstance(old, list) and old:
        parent[key] = old + [copy.deepcopy(r.choice(old))]
    else:
        parent[key] = r.choice(STRINGS)
    return v


def every_side_has(case):
    return not readers.lacking(case, readers.NAMES)


def fixtures():
    out = []
    for f in sorted(FIXTURES.rglob("*.json")):
        d = json.loads(f.read_text())
        if isinstance(d, dict) and "record" in d and every_side_has(d):
            out.append(d["record"])
    return out


# Records read against another (CheckAgreement, CheckDispute, CheckRuling):
# the fixture paths of each pair, and the acceptor agreement an offerer's
# agreement names.
AGAINST = [
    ("agreement", "appendix-a/buyer-book/01-agreement.json", "appendix-a/buyer-journal/05-offer.json",
     "appendix-a/seller-book/01-agreement.json"),
    ("agreement", "appendix-a/seller-book/01-agreement.json", "appendix-a/buyer-journal/05-offer.json", None),
    ("dispute", "appendix-a/buyer-book/05-dispute.json", "appendix-a/buyer-book/01-agreement.json", None),
    ("ruling", "appendix-a/case-book/01-ruling.json", "appendix-a/buyer-book/01-agreement.json", None),
    ("ruling", "appendix-a/case-book/02-ruling-final.json", "appendix-a/seller-book/01-agreement.json", None),
]


def against(r, pairs):
    check, path, with_path, held_path = r.choice(pairs)
    rec = json.loads((FIXTURES / path).read_text())["record"]
    other = json.loads((FIXTURES / with_path).read_text())["record"]
    held = json.loads((FIXTURES / held_path).read_text()).get("record_id", "") if held_path else ""
    for _ in range(r.randint(0, 2)):
        rec = mutate(r, rec)
    if r.random() < 0.3:
        other = mutate(r, other)
    if r.random() < 0.1:
        held = r.choice(STRINGS)
    return {"kind": "against", "check": check, "record": json.dumps(rec), "with": json.dumps(other), "held": held}


def members(r, n):
    """The vectors of the referee members (actionstate#668), each as it is,
    then mutated. Rust does not have these members
    (testdata/deal-v1/referee is a set its tests do not read), so only Go and
    Python are compared on them."""
    all_ = cases("referee/vectors.json")
    picks = [(c, False) for c in all_] + [(r.choice(all_), True) for _ in range(n)]
    for c, change in picks:
        rec = copy.deepcopy(c["record"])
        if change:
            rec = mutate(r, rec)
        if "with" in c:
            check = "ruling" if c["record"]["x-deal-v1"]["record_type"] == "ruling" else "agreement"
            yield {"kind": "against", "check": check, "record": json.dumps(rec), "with": json.dumps(c["with"]),
                   "held": ""}
        else:
            yield {"kind": "check", "record": json.dumps(rec)}


def all_cases(name):
    return json.loads((VECTORS / name).read_text())["cases"]


def cases(name):
    """The cases every side has: the ones a request is drawn from."""
    return [c for c in all_cases(name) if every_side_has(c)]


def mutate_books(r, books):
    """A change to status books: a book cut short, a record's time changed,
    a proof flag flipped, or one change inside a record."""
    op = r.random()
    lists = [k for k in ("own", "counterpart", "case_book") if books.get(k)]
    if op < 0.25 and lists:
        k = r.choice(lists)
        books[k] = books[k][: r.randint(0 if k != "own" else 1, len(books[k]))]
    elif op < 0.5 and lists:
        k = r.choice(lists)
        rec = r.choice(books[k])
        rec["time"] = r.choice([None, {"stamp": r.randint(1, 4)}] + TIMES)
    elif op < 0.6:
        books["proof_held"] = not books.get("proof_held")
    elif lists:
        # A change inside a record that keeps it a valid record: a status
        # value and a report read records already checked, so a record the
        # schema refuses is no input to them (each implementation's reading
        # of one is its own).
        k = r.choice(lists)
        rec = r.choice(books[k])["record"]
        items = [it for it in rec["body"].get("statements") or [] if isinstance(it, dict)]
        op = r.random()
        if items and op < 0.6:
            r.choice(items)["value"] = r.choice(["met", "not_met", "cannot_tell"])
        elif "role" in rec["body"] and op < 0.75:
            # A role neither side has: each reads the books Go's role map gives.
            rec["body"]["role"] = r.choice(["buyer", "seller", "lender"])
        else:
            rec["x-deal-v1"]["at"] = r.choice(TIMES)
    return books


def requests(r, n):
    recs, status, report = fixtures(), cases("status/vectors.json"), cases("report/vectors.json")
    verify, bundles = verify_reports(), bundle_cases()
    pairs = [a for a in AGAINST if all(every_side_has(json.loads((FIXTURES / p).read_text())) for p in a[1:] if p)]
    out = []
    for _ in range(n):
        kind = r.random()
        if kind < 0.1:
            if pairs:
                out.append(against(r, pairs))
        elif kind < 0.5:
            if not recs:
                continue
            rec = copy.deepcopy(r.choice(recs))
            for _ in range(r.randint(0, 3)):
                rec = mutate(r, rec)
            if r.random() < 0.3:
                ctx = {"offer_exists": r.random() < 0.5, "admission": r.random() < 0.5}
                out.append({"kind": "sealed", "record": json.dumps(rec), "context": ctx})
            else:
                out.append({"kind": "check", "record": json.dumps(rec)})
        elif kind < 0.6:
            if not verify:
                continue
            payload, first = copy.deepcopy(r.choice(verify))
            for _ in range(r.randint(0, 3)):
                payload = mutate_report(r, payload)
            out.append({"kind": "verify_report", "payload": payload, "first": first})
        elif kind < 0.7:
            if bundles:
                out.append(bundle(r, bundles))
        elif kind < 0.85:
            if not status:
                continue
            books = copy.deepcopy(r.choice(status)["books"])
            for _ in range(r.randint(0, 2)):
                mutate_books(r, books)
            out.append({"kind": "status", "books": books})
        else:
            if not report:
                continue
            c = copy.deepcopy(r.choice(report))
            books = c["books"]
            for _ in range(r.randint(0, 2)):
                mutate_books(r, books["Books"])
            cp = c["copy"]
            if r.random() < 0.3:
                cp["as_of"] = r.choice(TIMES)
            if r.random() < 0.1:
                cp["audience"] = r.choice(["keep", "counterparty", "adjudicator", "audit", "other"])
                cp["referee"] = "Lamp Court" if cp["audience"] == "adjudicator" else ""
            out.append({"kind": "report", "books": books, "copy": cp})
    return out


def verify_reports():
    """The valid reports of testdata/deal-v1/report-verify, each its payload
    and the first record it is read against."""
    return [verify_input(c) for c in cases("report-verify/vectors.json") if "key_id" in c["want"]]


def verify_input(c):
    return json.loads(bytes.fromhex(c["report"]))["agent_input"], c["first"]


def signed_pairs():
    """The pairs of testdata/x-deal-v1-mldsa every side has, each its request
    and the answer every side must give."""
    return [(c["name"], pair_request(c), '"ok"' if c.get("valid") else '"refused"')
            for c in mldsa_cases() if every_side_has(c)]


def mldsa_cases():
    return json.loads((ROOT / "testdata" / "x-deal-v1-mldsa" / "vectors.json").read_text())["cases"]


def pair_request(c):
    q = {"kind": "verify_pair", "reader": c["kind"], "record": json.dumps(c["pair"], separators=(",", ":"))}
    if "first" in c:
        q["first"] = json.dumps(c["first"], separators=(",", ":"))
    return q


# A placeholder bundle() writes as a number that overflows a float64.
BIG = "@@overflow@@"


def bundle_cases():
    """The reports of testdata/deal-v1/report-bundle that verify with their
    extension, each its hex pair and its extension."""
    return [(c["report"], c["extension"]) for c in cases("report-bundle/vectors.json") if "key_id" in c["want"]]


def mutate_extension(r, ext):
    """One change to a bundle extension: mutate's, a relied_on record
    dropped, copied under another key or moved to another member, a member
    renamed to another case, or an unknown member."""
    if not isinstance(ext, dict):
        return ext
    op = r.random()
    book = ext.get("book")
    relied = book.get("relied_on") if isinstance(book, dict) else None
    if op < 0.1 and isinstance(relied, dict) and relied:
        del relied[r.choice(list(relied))]
    elif op < 0.2 and isinstance(relied, dict) and relied:
        k = r.choice(list(relied))
        relied[r.choice(STRINGS + [k[::-1]])] = copy.deepcopy(relied[k])
    elif op < 0.3 and isinstance(relied, dict) and isinstance(book.get("agreement"), dict):
        relied[r.choice(STRINGS)] = copy.deepcopy(book["agreement"])
    elif op < 0.4:
        objs = [p for p in paths(ext) if isinstance(get(ext, p), dict) and get(ext, p)]
        o = get(ext, r.choice(objs))
        k = r.choice(list(o))
        o[k[:1].upper() + k[1:]] = o.pop(k)
    elif op < 0.45:
        ext[r.choice(STRINGS)] = r.choice(STRINGS)
    elif op < 0.55 and isinstance(book, dict):
        # A list where Go reads a struct, which a reader taking fields by
        # position would accept.
        if r.random() < 0.5:
            return list(ext.values())
        ext["book"] = list(book.values())
    elif op < 0.65:
        # A number no float64 holds, in a member Go does and does not read.
        objs = [p for p in paths(ext) if isinstance(get(ext, p), dict) and get(ext, p)]
        o = get(ext, r.choice(objs))
        o[r.choice(list(o))] = BIG
    else:
        mutate(r, ext)
    return ext


def bundle(r, cases_):
    """A verify_report_bundle request: a valid report with its extension
    changed, or with the extension of another."""
    report, ext = copy.deepcopy(r.choice(cases_))
    if r.random() < 0.15:
        ext = copy.deepcopy(r.choice(cases_)[1])
    for _ in range(r.randint(0, 2)):
        ext = mutate_extension(r, ext)
    text = json.dumps(ext).replace(json.dumps(BIG), r.choice(["1e400", "-1e999", "1e308", "1E+9999"]))
    return {"kind": "verify_report_bundle", "report": report, "extension": text}


def mutate_report(r, payload):
    """One change to a report payload: mutate's, or a member renamed to
    another case, which Go reads and then refuses on the round trip."""
    if r.random() < 0.15:
        objs = [p for p in paths(payload) if isinstance(get(payload, p), dict) and get(payload, p)]
        if objs:
            o = get(payload, r.choice(objs))
            k = r.choice(list(o))
            o[k[:1].upper() + k[1:]] = o.pop(k)
        return payload
    return mutate(r, payload)


def held_records(v):
    """A check request for every x-deal-v1 record held anywhere in v: a status
    value and a report take records already checked."""
    if isinstance(v, dict) and "x-deal-v1" in v and "body" in v:
        return [{"kind": "check", "record": json.dumps(v)}]
    held = v.values() if isinstance(v, dict) else v if isinstance(v, list) else []
    return [q for e in held for q in held_records(e)]


def fixture_request(d):
    text = d["record_text"] if "record_text" in d else json.dumps(d["record"])
    if d.get("check", "record") != "record":
        other = json.loads((FIXTURES / d["with"]).read_text())["record"]
        return {"kind": "against", "check": d["check"], "record": text, "with": json.dumps(other),
                "held": d.get("held_acceptor_agreement", "")}
    if "seal_context" in d:
        return {"kind": "sealed", "record": text, "context": d["seal_context"]}
    return {"kind": "check", "record": text}


def marked_cases():
    """The shared cases some side does not have, each its name, its case, the
    requests that ask it as written and, where the vector states it, the answer."""
    out = []

    def add(name, case, request, *want):
        if not every_side_has(case):
            out.append((name, case, [request(case), *held_records(case.get("books"))], *want))

    for f in sorted(FIXTURES.rglob("*.json")):
        d = json.loads(f.read_text())
        if isinstance(d, dict) and ("record" in d or "record_text" in d):
            add(f.relative_to(FIXTURES).as_posix(), d, fixture_request)
    for c in all_cases("status/vectors.json"):
        add("status " + c["name"], c, lambda c: {"kind": "status", "books": c["books"]})
    for c in all_cases("report/vectors.json"):
        add("report " + c["name"], c, lambda c: {"kind": "report", "books": c["books"], "copy": c["copy"]})
    for c in all_cases("report-verify/vectors.json"):
        # The sealed report as written, not one sealed again from its payload.
        add("report-verify " + c["name"], c, lambda c: {
            "kind": "verify_pair", "reader": "report", "record": bytes.fromhex(c["report"]).decode(),
            "first": bytes.fromhex(c["first"]).decode()}, '"ok"' if "key_id" in c["want"] else '"refused"')
    for c in all_cases("report-bundle/vectors.json"):
        add("report-bundle " + c["name"], c, lambda c: {
            "kind": "verify_report_bundle", "report": c["report"], "extension": json.dumps(c["extension"])})
    for c in mldsa_cases():
        add("mldsa " + c["name"], c, pair_request, '"ok"' if c.get("valid") else '"refused"')
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("go")
    ap.add_argument("rust")
    ap.add_argument("--python", help="a Python interpreter with the package installed")
    ap.add_argument("--n", type=int, default=2000)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--jobs", type=int, default=1,
                    help="worker processes shared by the sides (each side's inputs are cut into this many chunks)")
    a = ap.parse_args()
    signed = signed_pairs()
    reqs = [q for _, q, _ in signed] + requests(random.Random(a.seed), a.n)
    start = len(reqs)
    reqs += list(members(random.Random(a.seed), a.n // 10))
    rust_lacks = set(range(start, len(reqs)))
    marked = []
    for name, case, asked, *want in marked_cases():
        marked.append((name, case, range(len(reqs), len(reqs) + len(asked)), *want))
        reqs += asked
    as_written = {i for _, _, indices, *_ in marked for i in indices}
    lines = [json.dumps(q) for q in reqs]
    sides = {"go": a.go, "rust": a.rust}
    if a.python:
        sides["python"] = [a.python, str(Path(__file__).with_name("python_side.py"))]
    answers = parallel.run_all(sides, lines, a.jobs, context=f"seed {a.seed}, ")
    go, rs = answers["go"], answers["rust"]
    if len(go) != len(lines) or len(rs) != len(lines):
        sys.exit(f"answer counts differ: {len(lines)} asked, Go {len(go)}, Rust {len(rs)}")
    bad = [(i, reqs[i]["kind"], g, s) for i, (g, s) in enumerate(zip(go, rs)) if g != s and i not in as_written | rust_lacks]
    kinds = {}
    for q, g in zip(reqs, go):
        k = (q["kind"], g.startswith(('{"error"', '{"stage"')) or g.startswith('"') and g != '"ok"')
        kinds[k] = kinds.get(k, 0) + 1
    print(f"seed {a.seed}: {len(lines)} inputs, {len(bad)} disagreements; by kind and refused: {kinds}")
    for i, kind, g, s in bad[:5]:
        print(f"  input {i} ({kind}):\n    request {lines[i][:600]}\n    go   {g[:300]}\n    rust {s[:300]}")
    py_bad = []
    if a.python:
        py = answers["python"]
        if len(py) != len(lines):
            sys.exit(f"answer counts differ: {len(lines)} asked, Python {len(py)}")
        answered = [i for i, p in enumerate(py) if p != '"skip"' and i not in as_written]
        py_bad = [(i, reqs[i]["kind"], go[i], py[i]) for i in answered if go[i] != py[i]]
        print(f"seed {a.seed}: Python answered {len(answered)} inputs, {len(py_bad)} disagreements with Go")
        for i, kind, g, p in py_bad[:5]:
            print(f"  input {i} ({kind}):\n    request {lines[i][:600]}\n    go     {g[:300]}\n    python {p[:300]}")
    wrong = [(side, name, want, got[i]) for side, got in answers.items()
             for i, (name, _, want) in enumerate(signed) if got[i] != want]
    print(f"seed {a.seed}: {len(signed)} signed pairs on {', '.join(sorted(answers))}, {len(wrong)} unexpected results")
    for side, name, want, got in wrong:
        print(f"  {side} {name}: want {want}, got {got[:200]}")
    unread = readers.report(f"seed {a.seed}", marked, answers)
    sys.exit(1 if bad or py_bad or wrong or unread else 0)


if __name__ == "__main__":
    main()
