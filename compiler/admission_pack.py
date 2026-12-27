#!/usr/bin/env python3
"""A `scope.kind: admission` pack source: validation, and what it compiles to,
the Evidence Contract and pack-definition.json, the pinned artifact (admission
pack profile v0, docs/skills/admission-pack-profile-v0.md).

An admission pack is the relying party's policy over what it has received about
a counterparty, run before the act (#51; Steven's 2026-10-30 ruling: admission
uses the Terms Pack build approach and the SDK does the math). It states
thresholds only. The band, the tier, freshness, counts and denominators are the
evaluator's (Go `engine/go/admission`, Rust), which reads only the compiled
pack-definition.json. What a pack may say is that loader's to refuse: this module
asks it (`capsule-engine admission validate`, evidencebook#1790) and keeps only
the checks the source alone allows (the YAML text rules, a member the compiler
would drop, a shape it cannot compile). Nothing here evaluates a pack.

YAML note: PyYAML reads YAML 1.1, where a plain `NO` is the boolean false. An
outcome is written quoted ("NO"); an unquoted one reaches this module as a
boolean and is refused with that reason.
"""
import json
import os
import pathlib
import re
import subprocess
import tempfile

import rfc8785

from live_pack import EngineMissing, blank_issues
import yaml

SCOPE_KIND = "admission"

# The keys the compiler reads. It writes only these into the pinned bytes, so a
# key outside them would be dropped unseen: refused here, since the loader
# cannot see it.
ADMISSION_KEYS = {"pack_id", "pack_version", "scope", "source", "outcomes", "missing", "accept", "tiers",
                  "budget", "trust_roots", "rows"}
TRUST_ROOT_KEYS = ("controllers", "witnesses", "judges", "adjudicators")
# trust_roots.rails pins each rail by its adapter declaration, {id, digest}
# (AAC#406), rather than naming it.
RAIL_KEYS = {"id", "digest"}
ROW_KEYS = {"id", "statement", "source", "check", "params", "from", "on_fail", "on_unread", "ask", "lift"}
LIFT_KEYS = {"tier", "unless_fail"}
AMOUNT_LIFT_KEYS = {"tier", "max_decade"}

# The plain scalar rule. The evaluator reads the compiled pack-definition.json,
# never the YAML, which the compilers read (the Go command writes the files),
# and YAML readers disagree on which plain scalars are strings: PyYAML (YAML
# 1.1) reads NO, 1:30 and 010 as a boolean and integers where an author, or a
# YAML 1.2 reader, sees strings. So a value it would misread is refused before
# it is frozen into the pinned bytes: a plain (unquoted) scalar may only be a
# plain decimal integer, a dotted version (1.0.0), or text that starts with
# none of the characters numbers, timestamps, nulls and merges start with and
# is not a boolean or null word. Anything else is quoted.
_DECIMAL_INT = re.compile(r"^(0|-?[1-9][0-9]*)$")
_DOTTED_VERSION = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
_SPECIAL_LEADERS = "0123456789+-.~<"
_PLAIN_WORDS = {"y", "Y", "yes", "Yes", "YES", "n", "N", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF",
                "true", "True", "TRUE", "false", "False", "FALSE", "null", "Null", "NULL"}


def _plain_ok(v):
    return (v == "" or bool(_DECIMAL_INT.match(v)) or bool(_DOTTED_VERSION.match(v))
            or (v[0] not in _SPECIAL_LEADERS and v not in _PLAIN_WORDS))


def text_issues(text):
    """What the lint refuses in the YAML text itself, which the parsed mapping
    no longer shows: a plain scalar outside the plain scalar
    rule above, anchors and aliases, and explicit tags (the non-specific `!`
    aside, which yaml.v3 ignores)."""
    issues = []
    try:
        events = list(yaml.parse(text, Loader=yaml.SafeLoader))
    except yaml.YAMLError as e:
        return [f"the source is not YAML this compiler reads: {e}"]
    for ev in events:
        line = ev.start_mark.line + 1
        if isinstance(ev, yaml.AliasEvent) or getattr(ev, "anchor", None):
            issues.append(f"line {line}: anchors and aliases are not read")
        elif getattr(ev, "tag", None) not in (None, "!"):
            issues.append(f"line {line}: tags are not read")
        elif isinstance(ev, yaml.ScalarEvent) and not ev.style and not _plain_ok(ev.value):
            issues.append(f"line {line}: quote {ev.value!r}: YAML readers do not all read it as the same string")
    return issues


def is_admission(source):
    scope = source.get("scope") if isinstance(source, dict) else None
    return isinstance(scope, dict) and scope.get("kind") == SCOPE_KIND


def shape_issues(source):
    """What only the source shows: a member the compiler would drop, and a
    shape it cannot compile. What the pack says (values, references between
    rows, which rows may decide what) is the loader's to refuse
    (:func:`loader_issues`)."""
    issues = []

    def unknown(where, d, known, what):
        for k in sorted(set(d) - set(known), key=str):
            issues.append(f"{where}{k} is not {what} (known: {sorted(known)})")

    def mapping(where, v, keys, what, required=()):
        if not isinstance(v, dict):
            issues.append(f"{where} must be {what}")
            return False
        if set(v) - set(keys) or set(required) - set(v):
            issues.append(f"{where} must be exactly {what}")
            return False
        return True

    def listed(where, v):
        if isinstance(v, list):
            return v
        issues.append(f"{where} must be a list")
        return []

    unknown("", source, ADMISSION_KEYS, "an admission pack field")
    for k in ("pack_id", "pack_version", "missing"):
        if isinstance(source.get(k), bool) or k not in source:
            _boolean_or_missing(k, source, issues)
    if "source" in source and not isinstance(source["source"], str):
        issues.append("source must be provenance text (a string)")
    for i, o in enumerate(listed("outcomes", source.get("outcomes"))):
        if isinstance(o, bool):
            _boolean_outcome(f"outcomes[{i}]", o, issues)
    accept = source.get("accept")
    if not isinstance(accept, dict):
        issues.append("accept must map at least one currency to its band unit")
    else:
        for cur, unit in accept.items():
            if not isinstance(cur, str):
                issues.append(f"accept: the currency {cur!r} must be written as a string (quote it)")
            mapping(f"accept.{cur}", unit, ("band", "scale"), "{band: <unit>, scale: <integer>}", ("band", "scale"))
    for i, t in enumerate(listed("tiers", source.get("tiers"))):
        if mapping(f"tiers[{i}]", t, ("id", "max_decade"), "{id, max_decade}", ("id", "max_decade")):
            if not isinstance(t["max_decade"], dict):
                issues.append(f"tiers[{i}].max_decade must map band units to integer decades")
            else:
                for band in t["max_decade"]:
                    if not isinstance(band, str):
                        issues.append(f"tier {t['id']}: the band unit {band!r} must be written as a string (quote it)")
    mapping("budget", source.get("budget"), ("max_asks", "deadline_s"), "{max_asks, deadline_s}",
            ("max_asks", "deadline_s"))
    roots = source.get("trust_roots", {})
    if not isinstance(roots, dict) or set(roots) - set(TRUST_ROOT_KEYS) - {"rails"} \
            or not all(isinstance(v, list) for v in roots.values()):
        issues.append(f"trust_roots must map some of {list(TRUST_ROOT_KEYS)} to lists of names, and may pin rails")
    else:
        for i, pin in enumerate(roots.get("rails", [])):
            mapping(f"trust_roots.rails[{i}]", pin, RAIL_KEYS, "{id: <declaration id>, digest: <64 lowercase hex>}",
                    RAIL_KEYS)
    for i, r in enumerate(listed("rows", source.get("rows"))):
        where = f"rows[{i}]" + (f" ({r['id']!r})" if isinstance(r, dict) and isinstance(r.get("id"), str) else "")
        if not isinstance(r, dict):
            issues.append(f"{where} must be a mapping")
            continue
        unknown(f"{where}.", r, ROW_KEYS, "a row field")
        for k in ("id", "statement", "source", "check", "from", "on_fail"):
            if k not in r:
                issues.append(f"{where}.{k} is required")
        if isinstance(r.get("on_fail"), bool):
            _boolean_outcome(f"{where}.on_fail", r["on_fail"], issues)
        if not isinstance(r.get("params", {}), dict):
            issues.append(f"{where}.params must map names to integers")
        if r.get("ask") is not None:
            mapping(f"{where}.ask", r["ask"], ("derivation",), "{derivation: <name>}", ("derivation",))
        if isinstance(r.get("lift"), dict) and "max_decade" in r["lift"]:
            name = f"rows[{r.get('id')!r}].lift"
            if mapping(name, r["lift"], AMOUNT_LIFT_KEYS, "{tier: <tier>, max_decade: {<band>: <decade>}}",
                       AMOUNT_LIFT_KEYS) and not isinstance(r["lift"]["max_decade"], dict):
                issues.append(f"{name}.max_decade must map band units to integers")
        elif "lift" in r and mapping(f"rows[{r.get('id')!r}].lift", r["lift"], LIFT_KEYS,
                                     "{tier: <tier>, unless_fail: [<row id>]}", LIFT_KEYS):
            listed(f"rows[{r.get('id')!r}].lift.unless_fail", r["lift"]["unless_fail"])
    if not issues:  # the loader takes some blank names
        for k in ("accept", "tiers", "trust_roots", "rows"):
            blank_issues(k, source.get(k), issues)
    return issues


def _boolean_outcome(where, v, issues):
    """The YAML 1.1 boolean an unquoted NO reads as."""
    issues.append(f"{where} is the boolean {v}: write the outcome quoted (\"NO\"), "
                  "since YAML 1.1 reads a plain NO as false")


def _boolean_or_missing(k, source, issues):
    if k in source:
        _boolean_outcome(k, source[k], issues)
    else:
        issues.append(f"{k} is required")


def loader_issues(source, engine=None):
    """The refusal of the evaluator's own loader, `capsule-engine admission
    validate` (the Go command), over the bytes the source compiles to; [] when it
    accepts them. The engine is `engine`, else $CAPSULE_ENGINE, else
    capsule-engine on PATH; one that cannot run is an issue, never a pass."""
    binary = engine or os.environ.get("CAPSULE_ENGINE") or "capsule-engine"
    verb = ("admission", "validate")
    with tempfile.TemporaryDirectory(prefix="admission-pack-") as tmp:
        path = pathlib.Path(tmp) / "pack-definition.json"
        path.write_bytes(compiled_bytes(source))
        try:
            proc = subprocess.run([binary, *verb, "--pack", str(path)], stdin=subprocess.DEVNULL,
                                  capture_output=True, text=True, timeout=60)
        except (OSError, subprocess.TimeoutExpired) as e:
            return [EngineMissing(f"cannot run {binary} {' '.join(verb)} ({e}): put capsule-engine's Go command "
                                  "on PATH or set CAPSULE_ENGINE")]
    if proc.returncode == 0:
        try:
            if json.loads(proc.stdout)["kind"] == "admission":
                return []
        except (ValueError, KeyError, TypeError):
            pass
        return [EngineMissing(f"{binary} {' '.join(verb)} printed no check result: "
                              "set CAPSULE_ENGINE to capsule-engine's Go command")]
    if proc.stderr.startswith("capsule-engine: "):  # the loader's refusal
        return [proc.stderr.strip()]
    why = (proc.stderr.strip().splitlines() or [f"exit {proc.returncode}"])[-1]
    return [EngineMissing(f"cannot run {binary} {' '.join(verb)} ({why}): set CAPSULE_ENGINE to capsule-engine's Go command")]


def validate_admission(source, engine=None):
    issues = shape_issues(source)
    return issues or compile_issues(source) or loader_issues(source, engine)


COMPILED_FORMAT = "admission-pack/v0"


def compile_pack(source):
    """A validated admission pack source -> pack-definition.json, the pinned
    artifact: its pack_id and the SHA-256 of these bytes are what a decision
    cites. The evaluator (capsule-engine#265, Go and Rust) reads only these
    bytes, never the YAML. The Go command writes them; these are the same bytes.
    Optional fields are written out (params {}, every trust_roots list of
    names), so the evaluator has no default to apply. trust_roots.rails and
    trust_roots.adjudicators are the exceptions: each is written only when the
    pack pins a rail or lists an adjudicator, so a
    pack that pins none compiles to the bytes, and the digest, it had before
    rails existed; the evaluator reads it absent as an empty list."""
    roots = source.get("trust_roots") or {}
    doc = {
        "format": COMPILED_FORMAT,
        "pack_id": source["pack_id"],
        "pack_version": source["pack_version"],
        "outcomes": list(source["outcomes"]),
        "missing": source["missing"],
        "accept": {cur: {"band": u["band"], "scale": u["scale"]} for cur, u in source["accept"].items()},
        "tiers": [{"id": t["id"], "max_decade": dict(t["max_decade"])} for t in source["tiers"]],
        "budget": {"max_asks": source["budget"]["max_asks"], "deadline_s": source["budget"]["deadline_s"]},
        "trust_roots": {k: list(roots.get(k, [])) for k in TRUST_ROOT_KEYS if k != "adjudicators"},
        "rows": [],
    }
    if roots.get("adjudicators"):
        doc["trust_roots"]["adjudicators"] = list(roots["adjudicators"])
    if roots.get("rails"):
        doc["trust_roots"]["rails"] = [{"id": p["id"], "digest": p["digest"]} for p in roots["rails"]]
    if "source" in source:
        doc["source"] = source["source"]
    for r in source["rows"]:
        row = {"id": r["id"], "statement": r["statement"], "source": r["source"], "check": r["check"],
               "params": dict(r.get("params") or {}), "from": r["from"],
               "on_fail": dict(r["on_fail"]) if isinstance(r["on_fail"], dict) else r["on_fail"]}
        if r.get("on_unread") is not None:
            # Written only when set, so a pack without one keeps its bytes.
            row["on_unread"] = r["on_unread"]
        if r.get("ask") is not None:
            row["ask"] = {"derivation": r["ask"]["derivation"]}
        if r.get("lift") is not None:
            # Written only on a lifting row, so a pack without one keeps its bytes.
            lift = r["lift"]
            row["lift"] = ({"tier": lift["tier"], "max_decade": dict(lift["max_decade"])} if "max_decade" in lift
                           else {"tier": lift["tier"], "unless_fail": list(lift["unless_fail"])})
        doc["rows"].append(row)
    return doc


def compiled_bytes(source):
    """pack-definition.json's bytes: RFC 8785 JCS, no trailing newline."""
    return rfc8785.dumps(compile_pack(source))


def compile_issues(source):
    """A last check that a validated source compiles to JCS bytes at all, so
    `validate` and `compile` never disagree: the rules above should leave
    nothing for it to find."""
    try:
        compiled_bytes(source)
    except Exception as e:  # rfc8785 raises its own error types
        return [f"the pack does not compile to JCS: {e}"]
    return []


def _evidence_rule(r):
    params = ", ".join(f"{k} {v}" for k, v in sorted((r.get("params") or {}).items()))
    rule = f"admission check {r['check']}" + (f" ({params})" if params else "")
    rule += f", from tier {r['from']}"
    on_fail = r["on_fail"]
    if isinstance(on_fail, dict):
        rule += f"; a failure caps the tier at {on_fail['cap']}"
    elif on_fail == "record":
        rule += "; recorded, deciding nothing"
    else:
        rule += f"; a failure gives {on_fail}"
    if r.get("on_unread") == "record":
        rule += "; when the card verified but carries no dispute tally, recorded, deciding nothing"
    if r.get("on_unread") == "no_card":
        rule += "; when no card was received, recorded, deciding nothing"
    lift = r.get("lift")
    if lift and "max_decade" in lift:
        bands = ", ".join(f"{b} decade {d}" for b, d in sorted(lift["max_decade"].items()))
        rule += f"; when it and every card row up to tier {lift['tier']} pass, that tier holds amounts up to {bands}"
    elif lift:
        rule += (f"; when it passes and none of {', '.join(lift['unless_fail'])} fails, a counterparty that served "
                 f"no card is not limited by its card rows for a deal up to tier {lift['tier']}")
    if r.get("ask"):
        rule += f"; asks for {r['ask']['derivation']}"
    return rule


def from_admission(source):
    """A validated admission pack source -> the Evidence Contract v0 document:
    one requirement per row, its statement and its rule in words."""
    # A row is read before the act, from what was received: a recomputed row
    # needs nothing more; a judged row needs a model (evidence_contract.py's
    # FORWARD_JUDGED with MODEL-ASSISTED).
    requirements = []
    for r in source["rows"]:
        judged = r["source"] == "judged"
        requirements.append({
            "id": r["id"],
            "profile": "outcome",
            "statement": r["statement"],
            "tier": "must_have",
            "evidence_rule": _evidence_rule(r),
            "forward_verdict": "UNAVAILABLE-MODEL-REQUIRED" if judged else "DETERMINISTIC",
            "backward_verdict": "MODEL-ASSISTED" if judged else "DETERMINISTIC",
        })
    return {"id": source["pack_id"], "version": source["pack_version"], "requirements": requirements}
