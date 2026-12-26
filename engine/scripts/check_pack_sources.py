# SPDX-License-Identifier: Apache-2.0
"""Check every live pack source in this repository against the pack compiler.

One pack format (capsule-engine#252, evidencebook-skills SEAMS ruling 1): a
live pack is authored as ``pack-source.yaml`` with ``scope: {kind: live}``,
and this repository's ``compiler/pack_compile.py`` compiles it to an
Evidence Contract (``contract.json``) and to the engine's pack definition
(``pack-definition.json``). For each ``pack-source.yaml`` of the engine's packs
(``packs/<name>/``),
``go/packs`` and ``python/tests/fixtures/packs`` this compiles it with the
in-tree compiler and fails unless

* the compiler accepts it;
* ``contract.json`` passes this engine's ``contract validate``
  (``capsule_engine/schemas/evidence-contract-v0.json``);
* ``pack-definition.json``'s ``definition_digest`` is the digest this engine
  computes for the same directory, so the compiled form pins the pack the
  live path runs.

Usage (run from engine/, CI job pack-sources; the compiler is the one in this
repository, so a change to either side is checked against the other)::

    python scripts/check_pack_sources.py
"""
from __future__ import annotations

import argparse
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import jsonschema  # noqa: E402
from generate_go_packs import AUTHORED, CATALOG, PACK_HOME, SERVED, pack_digest  # noqa: E402

from capsule_engine.packs.contract_validate import validate_evidence_contract  # noqa: E402
from capsule_engine.packs.loader import PACK_SOURCE_FILE, load_pack_dir  # noqa: E402

REPO = ROOT.parent
COMPILER = REPO / "compiler"

SOURCE_ROOTS = (
    ROOT / "go" / "packs",
    ROOT / "python" / "tests" / "fixtures" / "packs",
)


def sources() -> list[Path]:
    found = [p for root in SOURCE_ROOTS for p in root.glob(f"*/{PACK_SOURCE_FILE}")]
    return sorted(found + [PACK_HOME / name / PACK_SOURCE_FILE for name in AUTHORED])


def check_compiled(name: str) -> list[str]:
    """The committed compiled/ of an engine pack pins the pack each embedded copy holds."""
    compiled = json.loads((PACK_HOME / name / "compiled" / "pack-definition.json").read_text())["definition_digest"]
    copies = [CATALOG / name]
    if name in SERVED:
        version = load_pack_dir(PACK_HOME / name).pack_id.rsplit("/", 1)[1]
        copies.append(ROOT / "go" / "packs" / f"{name}-{version}")
    return [
        f"packs/{name}/compiled: definition_digest {compiled} is not the engine's {pack_digest(copy)} "
        f"for {copy.relative_to(REPO)}"
        for copy in copies
        if pack_digest(copy) != compiled
    ]


def check(source: Path, compiler: Path, out: Path) -> list[str]:
    name = source.parent.relative_to(REPO)
    result = subprocess.run(
        [sys.executable, str(compiler / "pack_compile.py"), "compile", str(source), "--out", str(out)],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0:
        return [f"{name}: pack_compile.py refused it: {result.stderr.strip() or result.stdout.strip()}"]  # stderr has the traceback; a refusal says only stdout
    problems = []
    try:
        validate_evidence_contract(json.loads((out / "contract.json").read_text()))
    except jsonschema.ValidationError as exc:
        problems.append(f"{name}: contract.json fails contract validate: {exc}")
    compiled = json.loads((out / "pack-definition.json").read_text())["definition_digest"]
    engine = pack_digest(source.parent)
    if compiled != engine:
        problems.append(f"{name}: the compiled definition_digest {compiled} is not the engine's {engine}")
    return problems


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.parse_args(argv)
    compiler = COMPILER
    found = sources()
    if not found:
        print(f"no {PACK_SOURCE_FILE} found", file=sys.stderr)
        return 1
    problems = []
    # pack_compile.py writes only inside its own repository.
    work = Path(tempfile.mkdtemp(prefix=".pack-sources-", dir=REPO))
    try:
        for i, source in enumerate(found):
            problems += check(source, compiler, work / str(i))
        for name in AUTHORED:
            problems += check_compiled(name)
    finally:
        shutil.rmtree(work)
    for p in problems:
        print(p, file=sys.stderr)
    print(f"{len(found)} pack sources, {len(problems)} problems")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
