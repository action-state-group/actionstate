#!/usr/bin/env python3
"""A `scope.kind: live` pack source: validation, the Evidence Contract it
compiles to, and the projection to capsule-engine's pack definition.

SEAMS ruling 1: one pack format. A pack source declares `scope.kind`, `live`
(rules a guard enforces on an agent's action before it runs, capsule-engine's
`pack.yaml` packs) or `after_the_fact` (outcome and obligation rows judged over a
finished session, the rest of compiler/pack_compile.py). Every source states its
kind: one with no `scope.kind` is refused (#708).

A live source states what capsule-engine's `pack.yaml` states, under the same
key names, and the engine's loader (`packs/loader.py` `load_pack_dir`) reads the
same file:

  pack_id, pack_version        pack_version is the contract's version; it is
                               not in the engine definition (pack_id carries it)
  obligations[]                id, statement, check, selector, default_disposition
                               (DO | ASK | NEVER, optional), re_derivability_grade,
                               measurability, evidence_instrument, mode, and for
                               `mode: judged` a judge_pin in place of a check;
                               and, for the contract only, requirement_tier
  action_semantics[]           action_type, action_class, required_fields,
                               optional_fields, field_aliases
  constraints[]                either a cited wicket: wicket_ref, digest, scope,
                               plus `check`, the check the cited wicket
                               implements, which the engine reads from the
                               wicket definition and a source has no catalog to
                               read it from; or an inline wicket definition:
                               wicket_id, check, config, semantics, scope
  folds[]                      either a cited fold (fold_ref, digest) or `file`,
                               a fold definition file relative to the source's
                               directory
  outcomes[]                   capsule-engine's Evidence Contract entries
                               (statement, evidence_rule, the verdict pair, ...)
  profiles[], proposers[],     as in pack.yaml
  scope_census, holds_integration, taxonomy
  fixtures, bootstrap          as in pack.yaml; not in the contract or the digest

A pack that declares outcomes may leave the forward triple (obligations,
action_semantics, constraints) and folds empty or absent, as the engine allows;
one that declares none needs all four.

Two outputs, because Evidence Contract v0 is a closed schema that names no check,
disposition, wicket, fold, profile or proposer:

  - `from_live` -> the contract (id = pack_id, version = pack_version). One
    requirement per obligation: its statement, and an evidence_rule stating how
    it is measured (the check, selector and disposition, or the pinned judge) in
    words. Then one per outcome, in the engine's own Evidence Contract shape
    (`EvidenceContract.canonical_dict()`) with its profile and tier stated even
    at their defaults (`outcome`, `informational`), since a contract reader
    takes an absent tier as must_have. `contract validate` accepts it.
  - `project` -> the engine's canonical pack definition and its
    `definition_digest`, computed from the source exactly as capsule-engine's
    `PackDefinition.canonical_dict()` / `definition_digest()` and
    go/pack/pack.go do (SHA-256 over the JCS bytes). An inline wicket or a fold
    file is digested as the engine digests it (`WicketDefinition` /
    `FoldDefinition.canonical_dict()`), from the same source the engine reads,
    so there is no second copy of its digest to drift. A cited wicket or fold
    digest is taken as cited; the engine loader refuses a pack whose cited
    definition has changed, so a wrong one fails there, not here.

What a pack may say is that loader's to refuse (evidencebook#1790): validation
asks it (`capsule-engine-py packs validate`). This module keeps what only the source
shows: a member the loader would ignore, a value it takes that the digest or the
contract should not carry, the contract's own members, and a fold file outside
the source's directory.
"""
import hashlib
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile

import rfc8785
import yaml

# `admission` (an admission pack, #51) is validated by compiler/admission_pack.py,
# `deal` (a seller's deal terms, #117) by compiler/deal_pack.py, `disclosure` (what
# a holder answers, #949) by compiler/disclosure_pack.py. `conduct` (a
# private pack, judged only for its owner and never sent to a counterparty;
# PRD v5 section 5) has the judgment form of `after_the_fact` under its own kind.
SCOPE_KINDS = ("live", "after_the_fact", "admission", "deal", "conduct", "disclosure", "negotiation")
DEFAULT_SCOPE_KIND = "after_the_fact"

# capsule-engine's closed sets (packs/schema.py, compiler/vocabulary.py,
# compiler/effect_model.py, folds/definition.py), copied so a source outside
# them is refused here rather than projected to a pack the engine will not load.
DISPOSITIONS = ("DO", "ASK", "NEVER")
REQUIREMENT_TIERS = ("must_have", "informational")
# effect_claim -> the (forward, backward, refusal_reason_code) it must compile to,
# or None where it constrains nothing (compile_effect_claim).
EFFECT_CLAIMS = {
    "agent.caused_resolution": ("REFUSED", "REFUSED", "agent_caused_resolution_undecomposable"),
    "recommendation.acted_on": None,
    "resolution.followed_action": None,
}

LIVE_KEYS = {"scope", "pack_id", "pack_version", "source", "obligations", "action_semantics",
             "constraints", "folds", "outcomes", "profiles", "proposers", "scope_census",
             "holds_integration", "taxonomy", "fixtures", "bootstrap"}
OBLIGATION_KEYS = {"id", "statement", "check", "selector", "default_disposition", "re_derivability_grade",
                   "measurability", "evidence_instrument", "mode", "judge_pin", "requirement_tier",
                   "missing_fact", "record_when_missing"}
JUDGE_PIN_KEYS = {"model_id", "prompt_template_hash", "schema_hash", "input_refs", "model_hosting", "model_digest"}
OUTCOME_KEYS = {"id", "statement", "evidence_rule", "forward_verdict", "backward_verdict", "window",
                "effect_claim", "refusal_reason_code", "re_derivability_grade", "declared_by",
                "evidence_mapping_by", "required_assurance_grade", "exposure_denominator_ref",
                "retention_check", "measurability", "evidence_instrument", "tier", "mode", "clause_ref",
                "clause", "profile", "epistemic_type"}
# Optional outcome strings, emitted when set (EvidenceContract.canonical_dict).
OUTCOME_TEXT_KEYS = ("effect_claim", "refusal_reason_code", "re_derivability_grade", "declared_by",
                     "evidence_mapping_by", "required_assurance_grade", "exposure_denominator_ref",
                     "retention_check")
CLAUSE_KEYS = {"instrument", "article", "as_amended_by", "paragraph", "jurisdiction", "text_snapshot_digest",
               "effective_from", "source_url", "contested"}
FOLD_KEYS = {"fold_id", "reads", "filter", "key", "window", "reduce", "emit", "derivation_class", "reversal"}

# capsule-engine's packs/schema.py PACK_ID_RE: a source
# outside it is a pack the engine refuses to load, so it gets no digest here.
PACK_ID_RE = re.compile(r"^[a-z][a-z0-9_]*/[a-z][a-z0-9_]*(-[a-z0-9_]+)*/\d+\.\d+\.\d+$")



def scope_kind(source):
    """The source's scope kind, for a caller that reads a source before it is
    validated: `after_the_fact` when it declares none, which validate_scope refuses,
    so no source without one is ever accepted. A value outside SCOPE_KINDS is
    returned as is, for validate_scope to refuse."""
    scope = source.get("scope") if isinstance(source, dict) else None
    if isinstance(scope, dict) and "kind" in scope:
        return scope["kind"]
    return DEFAULT_SCOPE_KIND


def is_live(source):
    return scope_kind(source) == "live"


def validate_scope(source):
    """Issues with the `scope` block, for any pack source: every source states
    exactly one scope.kind from SCOPE_KINDS (#708), so an absent block is refused."""
    if not isinstance(source, dict):
        return []
    if "scope" not in source:
        return [f"scope is required: state scope.kind, one of {list(SCOPE_KINDS)}"]
    scope = source["scope"]
    if not isinstance(scope, dict):
        return ["scope must be a mapping with a kind"]
    issues = [f"scope.{k} is not a known scope field (only kind)" for k in scope if k != "kind"]
    kind = scope.get("kind")
    if "kind" not in scope:
        issues.append(f"scope.kind is required: one of {list(SCOPE_KINDS)}")
    elif kind not in SCOPE_KINDS:
        issues.append(f"scope.kind {kind!r} must be one of {list(SCOPE_KINDS)}")
    return issues


def _nonempty(v):
    return isinstance(v, str) and bool(v.strip())


def _str_list(v):
    return isinstance(v, list) and all(_nonempty(x) for x in v)


def _named(prefix, i, row, key):
    return f"{prefix}[{i}]" + (f" ({row[key]!r})" if isinstance(row, dict) and _nonempty(row.get(key)) else "")


def _unknown_keys(where, row, known, what, issues):
    for k in sorted(set(row) - known, key=str):
        issues.append(f"{where}.{k} is not {what}")


def _read_fold_file(where, rel, base_dir, issues):
    """The fold definition a `folds[].file` names, read relative to the source's
    directory, or None with the issue recorded. A file outside that directory is
    refused, although capsule-engine's loader would read it: a pack directory
    carries every file its digest depends on."""
    if base_dir is None:
        issues.append(f"{where}.file is read relative to the pack source's directory, and none was given")
        return None
    base = pathlib.Path(base_dir).resolve()
    path = (base / rel).resolve()
    if pathlib.PurePath(rel).is_absolute() or base not in path.parents:
        issues.append(f"{where}.file {rel!r} must be a path inside the pack source's directory")
        return None
    try:
        d = yaml.safe_load(path.read_text())
    except OSError:
        issues.append(f"{where}.file {rel!r} does not exist under {base}")
    except (UnicodeDecodeError, yaml.YAMLError) as e:
        issues.append(f"{where}.file {rel!r} is not valid YAML: {e}")
    else:
        if isinstance(d, dict):
            return d
        issues.append(f"{where}.file {rel!r} must hold a fold definition mapping")
    return None


def _rows(v):
    """The mapping rows of a list member, with each row's index; anything else is the loader's to refuse."""
    return [(i, r) for i, r in enumerate(v) if isinstance(r, dict)] if isinstance(v, list) else []


# Members whose text is free, so a blank one is the author's to write.
FREE_TEXT = {"config", "value", "default", "paragraph", "jurisdiction", "source_url", "cure", "grace"}


def blank_issues(where, v, issues, free=frozenset(), above=()):
    """A blank string, as a value or a key, anywhere under `v`: the loaders take
    some, and none of them names or says anything. A YAML alias that leads back
    into itself (`above`: the containers holding `v`) is refused too."""
    if id(v) in above:
        issues.append(f"{where} refers back to itself (a YAML alias inside its own anchor)")
    elif isinstance(v, str):
        if not v.strip():
            issues.append(f"{where} must be a non-empty string")
    elif isinstance(v, dict):
        for k, x in v.items():
            if isinstance(k, str) and not k.strip():
                issues.append(f"{where} has a blank key; it must be a non-empty string")
            elif k not in free:
                blank_issues(f"{where}.{k}", x, issues, free, (*above, id(v)))
    elif isinstance(v, list):
        for i, x in enumerate(v):
            blank_issues(f"{where}[{i}]", x, issues, free, (*above, id(v)))


def _values_the_loader_takes(where, row, issues, absent=()):
    """Values the loader reads as fine or as absent, so only the source can
    refuse them: a member of `absent` (name, test, what it must be) that is
    written with something else."""
    for k, ok, what in absent:
        if k in row and not ok(row[k]):
            issues.append(f"{where}.{k}{f' {row[k]!r}' if k in ('default_disposition', 'requirement_tier') else ''} must be {what}")


def _source_issues(source, base_dir):
    """What only the source shows, so capsule-engine's loader cannot: a member it
    would ignore, a member only the contract carries, and a fold file outside
    the source's directory, which it would read."""
    issues = []
    _unknown = lambda where, row, known, what: _unknown_keys(where, row, known, what, issues)
    for k in sorted(set(source) - LIVE_KEYS, key=str):
        issues.append(f"{k} is not a live pack field")
    for k in ("pack_id", "pack_version"):
        v = source.get(k)
        if not _nonempty(v):
            issues.append(f"{k} must be a non-empty string")
        elif "@" in v or re.search(r"\s", v):
            issues.append(f"{k} must not contain '@' or whitespace (used verbatim in contract_ref: <pack_id>@<pack_version>)")
    pack_id, pack_version = source.get("pack_id"), source.get("pack_version")
    if _nonempty(pack_id) and PACK_ID_RE.match(pack_id) and _nonempty(pack_version) \
            and pack_version != pack_id.rsplit("/", 1)[1]:
        issues.append(f"pack_version {pack_version!r} must equal the version in pack_id {pack_id!r}: "
                      "the digest is the engine's for that pack_id, and the contract cites pack_version")

    for i, o in _rows(source.get("obligations")):
        where = _named("obligations", i, o, "id")
        _unknown(where, o, OBLIGATION_KEYS, "a live obligation field")
        if isinstance(o.get("judge_pin"), dict):
            _unknown(f"{where}.judge_pin", o["judge_pin"], JUDGE_PIN_KEYS, "a judge_pin field")
        _values_the_loader_takes(where, o, issues, absent=(
            ("default_disposition", lambda v: v in DISPOSITIONS, f"one of {list(DISPOSITIONS)}"),
            # the contract's own member: the engine's definition has no tier
            ("requirement_tier", lambda v: v in REQUIREMENT_TIERS, f"one of {list(REQUIREMENT_TIERS)}"),
            ("missing_fact", lambda v: v in ("ask", "record"), "one of ['ask', 'record']"),
            ("record_when_missing", lambda v: isinstance(v, list) and len(v) > 0, "a list of field names")))
        _instrument_keys(where, o, issues)
    for i, a in _rows(source.get("action_semantics")):
        _unknown(_named("action_semantics", i, a, "action_type"), a,
                 {"action_type", "action_class", "required_fields", "optional_fields", "field_aliases"},
                 "an action_semantics field")
        _values_the_loader_takes(_named("action_semantics", i, a, "action_type"), a, issues, absent=(
            ("optional_fields", _str_list, "a list of strings"),
            ("field_aliases", lambda v: v is None or isinstance(v, dict), "a mapping of string to string")))
    for i, c in _rows(source.get("constraints")):
        if "wicket_ref" in c:
            _unknown(_named("constraints", i, c, "wicket_ref"), c, {"wicket_ref", "check", "digest", "scope"},
                     "a cited constraint field")
        else:
            _unknown(_named("constraints", i, c, "wicket_id"), c,
                     {"wicket_id", "check", "config", "semantics", "scope"}, "an inline constraint field")
    for i, f in _rows(source.get("folds")):
        if "file" not in f:
            _unknown(_named("folds", i, f, "fold_ref"), f, {"fold_ref", "digest"}, "a fold field")
            continue
        _unknown(f"folds[{i}]", f, {"file"}, "a fold file field")
        if not _nonempty(f["file"]):
            issues.append(f"folds[{i}].file must be a non-empty string")
            continue
        d = _read_fold_file(f"folds[{i}]", f["file"], base_dir, issues)
        if d is not None:
            where = f"folds[{i}] ({f['file']})"
            _unknown(where, d, FOLD_KEYS, "a fold definition field")
            for j, r in _rows(d.get("reads")):
                _unknown(f"{where}.reads[{j}]", r, {"path", "erasure_class", "default"}, "a fold read field")
            for j, r in _rows(d.get("filter")):
                if set(r) != {"field", "op", "value"}:  # the loader takes a missing value; the digest needs it
                    issues.append(f"{where}.filter[{j}] must be a mapping of field, op and value")
            if isinstance(d.get("reversal"), dict):
                _unknown(f"{where}.reversal", d["reversal"],
                         {"class_field", "classes", "parent_field", "relation_field", "relation"}, "a reversal field")
            blank_issues(where, d, issues, FREE_TEXT)
    for i, o in _rows(source.get("outcomes")):
        where = _named("outcomes", i, o, "id")
        _unknown(where, o, OUTCOME_KEYS, "an outcome field")
        _values_the_loader_takes(where, o, issues, absent=tuple(
            (k, _nonempty, "a non-empty string") for k in OUTCOME_TEXT_KEYS + ("clause_ref",))
            + (("epistemic_type", lambda v: v is not None, "left out or an epistemic type"),))
        _instrument_keys(where, o, issues)
        if isinstance(o.get("window"), dict):
            _unknown(f"{where}.window", o["window"], {"duration", "cure", "grace"}, "a window field")
        if isinstance(o.get("clause"), dict):
            _unknown(f"{where}.clause", o["clause"], CLAUSE_KEYS, "a clause field")
            _values_the_loader_takes(f"{where}.clause", o["clause"], issues, absent=tuple(
                (k, lambda v: isinstance(v, str), "a string") for k in ("paragraph", "jurisdiction", "source_url")))
    # one requirement of the contract per id; the engine's definition keeps the two lists apart
    taken = [o["id"] for _, o in _rows(source.get("obligations")) if _nonempty(o.get("id"))]
    for _, o in _rows(source.get("outcomes")):
        if _nonempty(o.get("id")) and o["id"] in taken:
            issues.append(f"outcome id {o['id']!r} is also an obligation id; each is one requirement of the contract")
    for i, p in _rows(source.get("profiles")):
        _unknown(_named("profiles", i, p, "profile_id"), p, {"profile_id", "counterparty_binding", "overrides"},
                 "a profile field")
        if isinstance(p.get("counterparty_binding"), dict):
            _unknown(f"{_named('profiles', i, p, 'profile_id')}.counterparty_binding", p["counterparty_binding"],
                     {"direct", "ultimate"}, "a counterparty_binding field")
        for j, ov in _rows(p.get("overrides")):
            _unknown(f"{_named('profiles', i, p, 'profile_id')}.overrides[{j}]", ov, {"outcome_id", "applies", "tier"},
                     "an override field")
    for i, p in _rows(source.get("proposers")):
        _unknown(_named("proposers", i, p, "id"), p, {"id", "fold_id", "strategy", "status"}, "a proposer field")
    for k, known, what in (("scope_census", {"document_digest", "n", "m", "review_by"}, "a scope_census field"),
                           ("taxonomy", {"taxonomy_version", "digest"}, "a taxonomy field")):
        if isinstance(source.get(k), dict):
            _unknown(k, source[k], known, what)
    # the loader reads any empty value as an absent member; null stands for absent only where a pack may leave it out
    for k in ("obligations", "action_semantics", "constraints", "folds", "outcomes"):
        if source.get(k) is not None and not isinstance(source[k], list):
            issues.append(f"{k} must be a list")
    for k in ("profiles", "proposers"):
        if k in source and not isinstance(source[k], list):
            issues.append(f"{k} must be a list")
    if not issues:  # what no rule above names, the backstop: a blank the loader takes
        for k in ("obligations", "action_semantics", "constraints", "folds", "outcomes", "profiles", "proposers",
                  "scope_census", "taxonomy"):
            blank_issues(k, source.get(k), issues, FREE_TEXT)
        for i, c in _rows(source.get("constraints")):
            selectors = c["config"].get("selectors") if isinstance(c.get("config"), dict) else None
            if isinstance(selectors, (dict, list)):
                blank_issues(f"constraints[{i}].config.selectors", list(selectors), issues)
    return issues


def _instrument_keys(where, row, issues):
    inst = row.get("evidence_instrument")
    if isinstance(inst, dict):
        known = {"kind", "name" if inst.get("kind") == "tool_call_name" else "field"}
        _unknown_keys(f"{where}.evidence_instrument", inst, known, "an evidence_instrument field", issues)



class EngineMissing(str):
    """The issue a loader that could not run leaves: the pack was not checked,
    which is not the same as refused (`terms test` reports it as not run)."""


def loader_issues(source, base_dir=None, engine=None):
    """The refusal of the guard's own loader, `capsule-engine-py packs validate`
    (the Python command), over the source and its fold files; [] when it loads
    them. The engine is `engine`, else $CAPSULE_LIVE_ENGINE, else the
    capsule_engine of this interpreter; one that cannot run is an issue, never a
    pass."""
    named = engine or os.environ.get("CAPSULE_LIVE_ENGINE")
    command = [named] if named else [sys.executable, "-I", "-c", "from capsule_engine.cli import main; raise SystemExit(main())"]
    shown = named or "capsule-engine-py"
    with tempfile.TemporaryDirectory(prefix="live-pack-") as tmp:
        pack = pathlib.Path(tmp)
        try:
            for _, f in _rows(source.get("folds")):
                if "file" in f:
                    copy = pack / f["file"]
                    copy.parent.mkdir(parents=True, exist_ok=True)
                    copy.write_bytes((pathlib.Path(base_dir) / f["file"]).read_bytes())
            # The loader also asks that the bootstrap document exist. It is no part of the definition or its digest,
            # and a frozen source (engine/go/packs) carries none, so an empty one stands in.
            boot = source.get("bootstrap")
            if _nonempty(boot) and not pathlib.PurePath(boot).is_absolute() and ".." not in pathlib.PurePath(boot).parts:
                (pack / boot).parent.mkdir(parents=True, exist_ok=True)
                (pack / boot).touch(exist_ok=True)
            (pack / "pack-source.yaml").write_text(yaml.safe_dump(source, sort_keys=False, allow_unicode=True))
        except (OSError, ValueError, yaml.YAMLError) as e:  # ValueError: a NUL in a named path
            return [f"cannot lay the pack out for the loader: {e}"]
        try:
            proc = subprocess.run([*command, "packs", "validate", "--pack", str(pack)], stdin=subprocess.DEVNULL,
                                  capture_output=True, text=True, timeout=60)
        except (OSError, subprocess.TimeoutExpired) as e:
            proc, why = None, str(e)
    if proc is not None and proc.returncode == 0:
        try:
            result = json.loads(proc.stdout)
            if result["kind"] == "live":
                return _stale_engine(source, base_dir, result.get("definition_digest"), shown)
        except (ValueError, KeyError, TypeError):
            pass
        return [EngineMissing(f"{shown} packs validate printed no check result: set CAPSULE_LIVE_ENGINE to "
                              "capsule-engine-py command")]
    # Found by line, not at the start: invoked by its old name, capsule-engine, the program says first that the
    # name will go (actionstate#3886). The prefix it prints is the same under either name.
    lines = proc.stderr.splitlines() if proc is not None and proc.returncode == 2 else []
    for i, line in enumerate(lines):
        if line.startswith("capsule-engine packs validate:"):
            return ["\n".join(lines[i:]).strip()]
    why = why if proc is None else (proc.stderr.strip().splitlines() or [f"exit {proc.returncode}"])[-1]
    return [EngineMissing(f"cannot run {shown} packs validate ({why}): install capsule-engine's "
                          "Python package (engine/python) or set CAPSULE_LIVE_ENGINE")]


def _stale_engine(source, base_dir, digest, shown):
    """An engine older than the missing-fact members ignores them, so it loads
    what a current loader may refuse: its digest then differs from the one
    computed here."""
    if not any("missing_fact" in o or "record_when_missing" in o for _, o in _rows(source.get("obligations"))):
        return []
    if digest == project(source, base_dir)["definition_digest"]:
        return []
    return [EngineMissing(f"{shown} does not read missing_fact and record_when_missing: install the "
                          "capsule-engine-py of this checkout (engine/python) or set CAPSULE_LIVE_ENGINE")]


def validate_live(source, base_dir=None, engine=None):
    """Every issue found in a live pack source (the scope block's own issues come
    from validate_scope): what only the source shows, then what the engine's
    loader refuses. base_dir is the source's directory, which a fold `file` is
    read relative to."""
    return _source_issues(source, base_dir) or loader_issues(source, base_dir, engine)


def _refusal_reason(o):
    """An outcome's refusal_reason_code, or the one its effect_claim compiles to."""
    if o.get("refusal_reason_code") is not None:
        return o["refusal_reason_code"]
    claim = o.get("effect_claim")
    compiled = EFFECT_CLAIMS.get(claim) if isinstance(claim, str) else None
    return compiled[2] if compiled else None


def _selector_text(o):
    return f" (selector {o['selector']})" if o.get("selector") else ""


def _disposition_text(o):
    if "default_disposition" in o:
        return f"Default disposition when it fails: {o['default_disposition']}."
    return "It declares no default disposition."


def _evidence_rule(o):
    if o.get("mode") == "judged":
        pin = o["judge_pin"]
        return (f"Judged: the {pin['model_hosting']} model {pin['model_id']!r} answers this from the action's "
                f"{', '.join(pin['input_refs'])}, with its prompt template and answer schema pinned by hash. "
                + _disposition_text(o))
    if o.get("measurability") == "declared_not_measured":
        inst = o["evidence_instrument"]
        what = inst["field"] if inst["kind"] == "structured_field" else inst["name"]
        return (f"Declared, not measured: no check evaluates this yet. The input it needs is {inst['kind']} {what!r}, "
                "not recorded on an action today.")
    return (f"Deterministic: the guard's {o['check']} check{_selector_text(o)} evaluates this over the action's "
            f"normalized fields. " + _disposition_text(o))


def _obligation_requirement(o):
    declared = o.get("measurability") == "declared_not_measured"
    judged = o.get("mode") == "judged"
    req = {
        "id": o["id"],
        "profile": "outcome",
        "statement": o["statement"],
        "tier": o.get("requirement_tier", "must_have"),
        "evidence_rule": _evidence_rule(o),
        "forward_verdict": ("UNAVAILABLE-STATE-REQUIRED" if declared
                            else "UNAVAILABLE-MODEL-REQUIRED" if judged else "DETERMINISTIC"),
        "backward_verdict": "MODEL-ASSISTED" if judged else "DETERMINISTIC",
    }
    if o.get("re_derivability_grade"):
        req["re_derivability_grade"] = o["re_derivability_grade"]
    if declared:
        req["measurability"] = "declared_not_measured"
        req["evidence_instrument"] = dict(o["evidence_instrument"])
    if o.get("mode", "structural") != "structural":
        req["mode"] = o["mode"]
    return req


def _outcome_requirement(o):
    req = _canonical_outcome(o)
    req["profile"] = o.get("profile", "outcome")
    req["tier"] = o.get("tier", "informational")
    return req


def from_live(source):
    """A validated live pack source -> the Evidence Contract v0 document."""
    requirements = [_obligation_requirement(o) for o in source.get("obligations") or ()]
    requirements += [_outcome_requirement(o) for o in source.get("outcomes") or ()]
    return {"id": source["pack_id"], "version": source["pack_version"], "requirements": requirements}


def _canonical_judge_pin(pin):
    out = {k: pin[k] for k in ("model_id", "prompt_template_hash", "schema_hash", "model_hosting")}
    out["input_refs"] = list(pin["input_refs"])
    if "model_digest" in pin:
        out["model_digest"] = pin["model_digest"]
    return out


def _canonical_obligation(o):
    """packs/schema.py PackDefinition.canonical_dict()'s entry for one obligation."""
    m = {"id": o["id"], "statement": o["statement"]}
    declared = o.get("measurability") == "declared_not_measured"
    judged = o.get("mode") == "judged"
    if not (declared or judged):
        m["check"] = o["check"]
        if o.get("selector"):
            m["selector"] = o["selector"]
    if o.get("re_derivability_grade"):
        m["re_derivability_grade"] = o["re_derivability_grade"]
    if o.get("default_disposition"):
        m["default_disposition"] = o["default_disposition"]
    if o.get("missing_fact"):
        m["missing_fact"] = o["missing_fact"]
    if o.get("record_when_missing"):
        m["record_when_missing"] = list(o["record_when_missing"])
    if declared:
        m["measurability"] = "declared_not_measured"
        m["evidence_instrument"] = dict(o["evidence_instrument"])
    if o.get("mode", "structural") != "structural":
        m["mode"] = o["mode"]
    if judged:
        m["judge_pin"] = _canonical_judge_pin(o["judge_pin"])
    return m


def _canonical_clause(c):
    """packs/schema.py ClauseSpec.to_dict()."""
    out = {"instrument": c["instrument"], "article": c["article"]}
    if c.get("as_amended_by"):
        out["as_amended_by"] = list(c["as_amended_by"])
    for k in ("paragraph", "jurisdiction", "text_snapshot_digest", "effective_from", "source_url"):
        if c.get(k) is not None:
            out[k] = c[k]
    if c.get("contested"):
        out["contested"] = True
    return out


def _canonical_outcome(o):
    """packs/schema.py EvidenceContract.canonical_dict(): each optional field
    omitted at its default."""
    out = {k: o[k] for k in ("id", "statement", "evidence_rule", "forward_verdict", "backward_verdict")}
    if o.get("window"):
        w = o["window"]
        out["window"] = {"duration": w["duration"], "cure": w.get("cure"), "grace": w.get("grace")}
    for k in OUTCOME_TEXT_KEYS:
        v = _refusal_reason(o) if k == "refusal_reason_code" else o.get(k)
        if v:
            out[k] = v
    for k, default in (("measurability", "measured"), ("tier", "informational"), ("mode", "structural")):
        if o.get(k, default) != default:
            out[k] = o[k]
    if o.get("evidence_instrument") is not None:
        out["evidence_instrument"] = dict(o["evidence_instrument"])
    if o.get("clause_ref"):
        out["clause_ref"] = o["clause_ref"]
    if o.get("clause") is not None:
        out["clause"] = _canonical_clause(o["clause"])
    if o.get("profile", "outcome") != "outcome":
        out["profile"] = o["profile"]
    if o.get("epistemic_type") is not None:
        out["epistemic_type"] = o["epistemic_type"]
    return out


def _canonical_profile(p):
    """packs/schema.py TopologyProfile.canonical_dict()."""
    b = p["counterparty_binding"]
    overrides = []
    for ov in sorted(p.get("overrides") or (), key=lambda ov: ov["outcome_id"]):
        m = {"outcome_id": ov["outcome_id"]}
        if not ov.get("applies", True):
            m["applies"] = False
        if ov.get("tier") is not None:
            m["tier"] = ov["tier"]
        overrides.append(m)
    return {"profile_id": p["profile_id"],
            "counterparty_binding": {"direct": b["direct"], "ultimate": b.get("ultimate", b["direct"])},
            "overrides": overrides}


def _digest(obj):
    return hashlib.sha256(rfc8785.dumps(obj)).hexdigest()


def _wicket_body(c):
    """guards/wickets/definition.py WicketDefinition.canonical_dict() for an
    inline constraint."""
    body = {"wicket_id": c["wicket_id"], "check": c["check"], "config": c.get("config") or {}}
    if c.get("semantics") is not None:
        body["semantics"] = c["semantics"]
    return body


def _canonical_fold_definition(d):
    """folds/definition.py FoldDefinition.canonical_dict(), which leaves out
    derivation_class."""
    out = {
        "fold_id": d["fold_id"],
        "reads": [{"path": r["path"], "erasure_class": r["erasure_class"],
                   **({"default": r["default"]} if "default" in r else {})} for r in d["reads"]],
        "reduce": {"reducer": d["reduce"]["reducer"],
                   **({"field": d["reduce"]["field"]} if d["reduce"].get("field") else {})},
        "emit": d["emit"],
    }
    if d.get("filter"):
        out["filter"] = [{"field": f["field"], "op": f["op"], "value": f["value"]} for f in d["filter"]]
    if d.get("key") is not None:
        out["key"] = d["key"]
    if d.get("window") is not None:
        w = d["window"]
        keys = ("duration",) if w["mode"] == "rolling" else ("start", "end")
        out["window"] = {"mode": w["mode"], **{k: w[k] for k in keys}}
    if d.get("reversal") is not None:
        r = d["reversal"]
        out["reversal"] = {"class_field": r["class_field"], "classes": list(r["classes"]),
                           "parent_field": r["parent_field"], "relation_field": r["relation_field"],
                           "relation": r["relation"]}
    return out


def _fold_body(f, base_dir):
    """The canonical definition a fold file holds."""
    return _canonical_fold_definition(yaml.safe_load((pathlib.Path(base_dir) / f["file"]).read_text()))


def _canonical_fold(f, base_dir):
    if "file" not in f:
        return {"fold_id": f["fold_ref"], "digest": f["digest"]}
    body = _fold_body(f, base_dir)
    return {"fold_id": body["fold_id"], "digest": _digest(body)}


def canonical_definition(source, base_dir=None):
    """capsule-engine's `PackDefinition.canonical_dict()` for this source (the
    keys it emits only when set, emitted only when set)."""
    semantics = []
    for a in source.get("action_semantics") or ():
        m = {"action_type": a["action_type"], "action_class": a["action_class"],
             "required_fields": list(a["required_fields"])}
        if a.get("optional_fields"):
            m["optional_fields"] = list(a["optional_fields"])
        if a.get("field_aliases"):
            m["field_aliases"] = dict(sorted(a["field_aliases"].items()))
        semantics.append(m)
    constraints = []
    for c in source.get("constraints") or ():
        if "wicket_ref" in c:
            m = {"wicket_id": c["wicket_ref"], "check": c["check"], "digest": c["digest"]}
        else:
            m = {"wicket_id": c["wicket_id"], "check": c["check"], "digest": _digest(_wicket_body(c))}
        if c.get("scope") is not None:
            m["scope"] = list(c["scope"])
        constraints.append(m)
    out = {
        "pack_id": source["pack_id"],
        "obligations": [_canonical_obligation(o) for o in source.get("obligations") or ()],
        "action_semantics": semantics,
        "constraints": constraints,
        "folds": [_canonical_fold(f, base_dir) for f in source.get("folds") or ()],
        "holds_integration": source.get("holds_integration", "none"),
    }
    if source.get("proposers"):
        out["proposers"] = [{"id": p["id"], "fold_id": p["fold_id"], "strategy": p["strategy"],
                             "status": p.get("status", "planned")} for p in source["proposers"]]
    if source.get("outcomes"):
        out["outcomes"] = [_canonical_outcome(o) for o in source["outcomes"]]
    if source.get("scope_census"):
        out["scope_census"] = {k: source["scope_census"][k] for k in ("document_digest", "n", "m", "review_by")}
    if source.get("profiles"):
        out["profiles"] = [_canonical_profile(p) for p in sorted(source["profiles"], key=lambda p: p["profile_id"])]
    if source.get("taxonomy"):
        out["taxonomy"] = dict(source["taxonomy"])
    return out


def project(source, base_dir=None):
    """A validated live pack source -> {"pack_id", "definition": canonical dict,
    "definition_digest"}: the digest capsule-engine computes for the same pack."""
    definition = canonical_definition(source, base_dir)
    return {"pack_id": source["pack_id"], "definition_digest": _digest(definition), "definition": definition}


def projection_bytes(source, base_dir=None):
    return (json.dumps(project(source, base_dir), indent=2, ensure_ascii=False) + "\n").encode()
