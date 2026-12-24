#!/usr/bin/env python3
"""packs/catalog.json: the one list of every Terms Pack, checked against the packs themselves (#709).

    check_catalog.py            check; exit 0 when the catalog is exactly what the packs say
    check_catalog.py --write    rewrite the catalog from the packs, keeping each pack's label
                                (a new pack starts as `example`; a person changes it to `supported`)

Each entry: path, id, version, scope, definition_digest, label (`supported` or `example`,
evidencebook-skills#192), source, compiled. Everything but the label is derived, so the check
recomputes it and fails on any difference:

  - a pack with a `pack-source.yaml`: the source is compiled into a temporary directory (the
    compiled files cite their repo path, so it is passed as the logical `packs/<name>/compiled`),
    an after_the_fact, conduct or deal source by the Go compiler, `capsule-engine pack compile` ($CAPSULE_ENGINE,
    else capsule-engine on PATH; actionstate#2877), the other scopes by compiler/pack_compile.py,
    the committed `compiled/` must be byte-identical and hold no other file, and
    definition_digest is the digest the compiler reports for that kind of pack: `definition_digest`
    (admission, deal), the `definition_digest` inside pack-definition.json (live), else
    `pack_source_digest` (judged and evaluator packs);
  - a pack with no source (the hand-authored tau2 contracts): sha256 of its compiled.json;
  - goose-record-keeping: the canonical-JSON digest a requester names it by
    (examples/terms-pack-report/evaluator.py canonical_digest);
  - a report spec listed in compiler/packs.py SPEC_PACKS: sha256 of the spec file.

scope is the pack's `scope.kind`, one of live_pack.SCOPE_KINDS (#708): a pack-source.yaml states it;
the packs with no source (tau2-airline-policy, goose-record-keeping) have it in
SOURCELESS_SCOPE below. A directory under packs/ with no entry, or an entry whose path is missing,
fails too.
"""
import argparse
import importlib.util
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
import admission_pack  # noqa: E402
import live_pack  # noqa: E402
import pack_compile  # noqa: E402
import packs as packs_module  # noqa: E402

CATALOG = ROOT / "packs" / "catalog.json"
FORMAT = "terms-pack-catalog/v1"
LABELS = ("supported", "example")
# Packs with no pack-source.yaml: the compiled contract (or pack document) is the artifact.
COMPILED_ONLY = ("tau2-airline-policy",)
# The scope.kind of the packs with no pack-source.yaml to state it (the compiled contracts and the
# record-keeping pack.json, whose canonical digest a requester names it by, carry no scope field).
SOURCELESS_SCOPE = {"tau2-airline-policy": "after_the_fact",
                    "goose-record-keeping": "after_the_fact"}
# Packs whose judged rows run after the fact only, so a live flow never claims a judgment it did not make
# (Steven's condition for Everyday Rules as a supported pack, actionstate#1842).
AFTER_THE_FACT_ONLY = ("packs/everyday-rules",)
PACK_DOCUMENT = {"goose-record-keeping": "pack.json"}


def sha256_file(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _canonical_digest(pack):
    path = ROOT / "examples" / "terms-pack-report" / "evaluator.py"
    spec = importlib.util.spec_from_file_location("terms_pack_evaluator", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.canonical_digest(pack)


def _rel(path, root=ROOT):
    return path.relative_to(root).as_posix()


def _capsule_engine():
    """The Go command's path, absolute because it is run from another directory; None when there is none."""
    found = shutil.which(os.environ.get("CAPSULE_ENGINE") or "capsule-engine")
    return os.path.abspath(found) if found else None


def _go_compile(source_path, work, out_rel):
    """(summary, refusal) of `capsule-engine pack compile`, run in `work` so that the files it writes into
    work/out_rel cite out_rel."""
    engine = _capsule_engine()
    if engine is None:
        return None, ("needs the Go compiler: set CAPSULE_ENGINE, or put capsule-engine on PATH "
                      "(cd engine/go && go build ./cmd/capsule-engine)")
    env = dict(os.environ)
    if os.sep in env.get("CAPSULECTL", ""):
        env["CAPSULECTL"] = os.path.abspath(env["CAPSULECTL"])  # the command asks it from `work`
    try:
        run = subprocess.run([engine, "pack", "compile", str(source_path.resolve()), "--out", out_rel], cwd=work,
                             env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=300)
    except (OSError, UnicodeError, subprocess.TimeoutExpired) as e:
        return None, f"does not compile: cannot run {engine}: {e}"
    if run.returncode != 0:
        said = run.stderr if run.returncode == 2 else run.stdout or run.stderr  # exit 2's stdout is the failure object
        return None, f"does not compile: {said.strip()}"
    try:
        summary = json.loads(run.stdout)
        if (summary["valid"] is True and re.fullmatch("[0-9a-f]{64}", summary.get("definition_digest") or summary["pack_source_digest"])
                and (pathlib.Path(work) / out_rel).is_dir()):
            return summary, None
    except (ValueError, KeyError, TypeError):
        pass
    return None, f"does not compile: {engine} wrote no compiled pack and summary: {run.stdout.strip()[:200]!r}"


def _derive_from_source(root, directory, problems):
    """(facts, problems) for a pack directory holding a pack-source.yaml."""
    source_path = directory / "pack-source.yaml"
    text = source_path.read_text()
    source = pack_compile.load_source(text)
    in_go = live_pack.scope_kind(source) in ("after_the_fact", "conduct", "deal")  # what the Go compiler writes
    if not in_go:
        issues = pack_compile.validate_source(source, directory)
        if admission_pack.is_admission(source):
            issues = admission_pack.text_issues(text) + issues  # what `pack_compile.py compile` also refuses
        if issues:
            problems.append(f"{_rel(source_path, root)} does not validate: {issues}")
            return None
    out_rel = f"{_rel(directory, root)}/compiled"
    committed = directory / "compiled"
    with tempfile.TemporaryDirectory() as tmp:
        if in_go:
            out, command = pathlib.Path(tmp) / out_rel, "capsule-engine pack"
            summary, refusal = _go_compile(source_path, tmp, out_rel)
            if refusal:
                problems.append(f"{_rel(source_path, root)} {refusal}")
                return None
        else:
            out, command = pathlib.Path(tmp) / "compiled", "compiler/pack_compile.py"
            summary = pack_compile.write_compiled(source, directory, out, out_rel)
        fresh = {p.name: p.read_bytes() for p in out.iterdir()}
        have = {p.name: p.read_bytes() for p in committed.iterdir()} if committed.is_dir() else {}
        if fresh.keys() != have.keys():
            problems.append(f"{out_rel} holds {sorted(have)}, the compiler writes {sorted(fresh)}")
        for name in sorted(fresh.keys() & have.keys()):
            if fresh[name] != have[name]:
                problems.append(f"{out_rel}/{name} is not what `{command} compile "
                                f"{_rel(source_path, root)} --out {out_rel}` writes")
        if "pack-definition.json" in fresh and source.get("scope", {}).get("kind") == "live":
            digest = json.loads(fresh["pack-definition.json"])["definition_digest"]
        else:
            digest = summary.get("definition_digest") or summary.get("pack_source_digest")
    return {
        "path": _rel(directory, root), "id": source["pack_id"], "version": str(source["pack_version"]),
        "scope": source["scope"]["kind"], "definition_digest": digest,
        "source": _rel(source_path, root), "compiled": out_rel,
    }


def derive(root=ROOT, names=None):
    """Every pack's derived facts, and the problems found while deriving them. `names` limits it to
    those pack directories (a test points `root` at a copy of one pack)."""
    problems, facts = [], []
    for directory in sorted(p for p in (root / "packs").iterdir() if p.is_dir()):
        name = directory.name
        if names is not None and name not in names:
            continue
        if (directory / "pack-source.yaml").is_file():
            entry = _derive_from_source(root, directory, problems)
        elif name in COMPILED_ONLY:
            compiled = directory / "compiled" / "compiled.json"
            spec = json.loads(compiled.read_text())
            entry = {"path": _rel(directory, root), "id": spec["contract"], "version": str(spec.get("contract_version") or "1"),
                     "scope": SOURCELESS_SCOPE[name], "definition_digest": sha256_file(compiled),
                     "source": None, "compiled": _rel(directory / "compiled", root)}
        elif name in PACK_DOCUMENT:
            document = directory / PACK_DOCUMENT[name]
            pack = json.loads(document.read_text())
            scope, digest = SOURCELESS_SCOPE[name], _canonical_digest(pack)
            entry = {"path": _rel(directory, root), "id": pack["pack_id"], "version": str(pack["pack_version"]),
                     "scope": scope, "definition_digest": digest,
                     "source": None, "compiled": _rel(document, root)}
        else:
            problems.append(f"packs/{name} is a pack directory this check does not know how to read: it has "
                            "no pack-source.yaml and is not listed in COMPILED_ONLY or PACK_DOCUMENT")
            continue
        if entry:
            facts.append(entry)
    for name in (packs_module.SPEC_PACKS if names is None else ()):
        path = root / "compiler" / "specs" / f"{name}.yaml"
        spec = yaml.safe_load(path.read_text())
        facts.append({"path": _rel(path, root), "id": spec["id"], "version": str(spec["version"]), "scope": "report-spec",
                      "definition_digest": sha256_file(path), "source": _rel(path, root), "compiled": None})
    return facts, problems


def check(catalog, facts, problems):
    """Append to problems every way the catalog differs from the derived facts."""
    if catalog.get("catalog") != FORMAT:
        problems.append(f"catalog is {catalog.get('catalog')!r}, not {FORMAT!r}")
    entries = catalog.get("packs")
    if not isinstance(entries, list):
        problems.append("catalog has no `packs` list")
        return problems
    seen = {}
    for entry in entries:
        key = entry.get("path")
        if key in seen:
            problems.append(f"{key} is listed twice")
        seen[key] = entry
        if entry.get("label") not in LABELS:
            problems.append(f"{key}: label {entry.get('label')!r} is not one of {LABELS}")
        if set(entry) != {"path", "id", "version", "scope", "definition_digest", "label", "source", "compiled"}:
            problems.append(f"{key}: fields are {sorted(entry)}")
    derived = {f["path"]: f for f in facts}
    for key in AFTER_THE_FACT_ONLY:
        scope = derived.get(key, {}).get("scope", "after_the_fact")
        if scope != "after_the_fact":
            problems.append(f"{key}: scope is {scope!r}, but its judged rows run after the fact only (actionstate#1842)")
    for key in sorted(derived.keys() - seen.keys()):
        problems.append(f"{key} is a pack with no catalog entry")
    for key in sorted(seen.keys() - derived.keys()):
        problems.append(f"{key} is in the catalog but no such pack exists")
    for key in sorted(derived.keys() & seen.keys()):
        for field, value in derived[key].items():
            if seen[key].get(field) != value:
                problems.append(f"{key}: {field} is {seen[key].get(field)!r} in the catalog, the pack says {value!r}")
    return problems


def build(facts, previous):
    labels = {e["path"]: e["label"] for e in previous.get("packs", [])}
    entries = [{**f, "label": labels.get(f["path"], "example")} for f in facts]
    entries.sort(key=lambda e: e["path"])
    return {"catalog": FORMAT, "packs": entries}


def _failure(problems, stale):
    """The R1 failure object (python/evidencebook/failure.py, loaded by its path as pack_compile.py loads it)."""
    path = pathlib.Path(__file__).resolve().parents[1] / "python" / "evidencebook" / "failure.py"
    spec = importlib.util.spec_from_file_location("catalog_evidencebook_failure", path)
    helper = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(helper)
    actions = ["python3 compiler/check_catalog.py --write"] if stale else []
    return helper.failure("other", retryable=False, actions=actions, valid=False, issues=problems)


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--write", action="store_true", help="rewrite packs/catalog.json from the packs")
    args = ap.parse_args(argv)
    facts, problems = derive()
    previous = json.loads(CATALOG.read_text()) if CATALOG.is_file() else {}
    # --write refuses a pack that does not derive and keeps what build() copies over (the labels)
    stale = not problems and build(facts, previous) != previous
    if args.write:
        if problems:
            print("\n".join(problems), file=sys.stderr)
            print(json.dumps(_failure(problems, False), indent=2))
            return 1
        CATALOG.write_text(json.dumps(build(facts, previous), indent=2) + "\n")
        return 0
    if not previous:
        problems.append("packs/catalog.json is missing")
    else:
        check(previous, facts, problems)
    if problems:
        print("packs/catalog.json does not match the packs:\n  " + "\n  ".join(problems)
              + ("\nregenerate with `python3 compiler/check_catalog.py --write`" if stale else ""), file=sys.stderr)
        print(json.dumps(_failure(problems, stale), indent=2))
        return 1
    print(f"packs/catalog.json: {len(previous['packs'])} packs match")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
