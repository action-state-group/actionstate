# SPDX-License-Identifier: Apache-2.0
"""The demo's admission pack: compile it for the evaluator.

The pack is evidencebook-skills' ``packs/ard-demo-buyer`` (a demo pack derived from its ``admission-baseline``),
in this repository, as the buyer skill names it (#169).
Compiling is ``capsule-engine pack compile`` (the work goes under ``<checkout>/demo-ard/``); deciding is ``capsule-engine admission
evaluate`` (:func:`party.decide`). Neither is reimplemented here."""
from __future__ import annotations

import atexit
import json
import os
import re
import shutil
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

HERE = Path(__file__).resolve().parent
PACK = Path("packs") / "ard-demo-buyer" / "pack-source.yaml"  # in this repository


@dataclass(frozen=True)
class Pack:
    pack_id: str
    version: str
    digest: str
    path: Path  # the compiled pack-definition.json
    max_adverse_permille: int
    source: str = ""  # the pack source text it was compiled from

    def tiers(self) -> list[dict]:
        return json.loads(self.path.read_text())["tiers"]

    def ceiling_msat(self, tier: str) -> int:
        """The most a deal may be in ``tier``, in the run's minor unit: tier ceilings are sat-band decades (10^(decade+1) sat,
        in msat) on the Lightning run, and USD-band decades (10^(decade+1) dollars, in cents) on the dollar run."""
        import party

        for t in self.tiers():
            if t["id"] == tier:
                if party.CURRENCY == "BTC":
                    return int(10 ** (t["max_decade"]["sat"] + 1 + 3))
                return int(10 ** (t["max_decade"]["USD"] + 1 + 2))
        raise KeyError(tier)


class PackError(RuntimeError):
    pass


def skills_checkout() -> Path:
    """This repository: the demo pack and the folder its compiled copies go in."""
    import _paths
    return _paths.ROOT


def engine() -> str:
    exe = os.environ.get("CAPSULE_ENGINE") or shutil.which("capsule-engine")
    if not exe or not os.access(exe, os.X_OK):
        raise PackError("set CAPSULE_ENGINE to a capsule-engine binary, or put capsule-engine on PATH")
    return exe


def threshold(source: str) -> int:
    m = re.search(r"max_adverse_permille:\s*(\d+)", source)
    if not m:
        raise PackError("the pack source has no max_adverse_permille")
    return int(m.group(1))


#: The folders this process compiled into, removed when it ends (:func:`compile_source`), with the process that made
#: them: a forked child ends with its parent's list and must not remove the parent's folders. The other direction holds
#: too: a Pack is read by the process that compiled it, so a child that outlives its parent must compile its own.
_OWN: list[tuple[int, Path]] = []


def _remove_own() -> None:
    for pid, folder in _OWN:
        if pid == os.getpid():
            shutil.rmtree(folder, ignore_errors=True)
    _OWN.clear()


atexit.register(_remove_own)


def compile_source(text: str, version: str, work: Path | None = None) -> Pack:
    """Compile ``text`` (a pack source) with ``capsule-engine pack compile``. Returns the pack as the
    compiler printed it (id and ``definition_digest``).

    Every call compiles into a folder of its own: a :class:`Pack` names its compiled file and the decision reads it each
    time, so a folder shared by version let another process of the checkout (a hand run on the hosted witness, say)
    rewrite it with its own witness as the trust root under a run that trusts another, and the run's next assessment
    read ``card-witnessed`` as failed on a card whose receipt verified (evidencebook-skills#531). The folder goes when
    this process ends; one a killed process left stays under the gitignored ``demo-ard/``, as does the shared
    ``v<version>`` folder older checkouts made, which nothing reads any more."""
    root = skills_checkout()
    compiler = os.path.abspath(engine())  # before a folder is made, so no engine leaves none
    # ARD_PACK_WORK names a subfolder of demo-ard/ to keep one process's folders apart from another's (the test workers).
    parent = work or root / "demo-ard" / os.environ.get("ARD_PACK_WORK", "")
    parent.mkdir(parents=True, exist_ok=True)
    out_dir = Path(tempfile.mkdtemp(prefix=f"v{version}-", dir=parent))
    _OWN.append((os.getpid(), out_dir))
    src = out_dir / "pack-source.yaml"
    src.write_text(text)
    run = subprocess.run([compiler, "pack", "compile", str(src), "--out", str(out_dir / "compiled")],
                         cwd=out_dir.parent, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
    if run.returncode != 0:
        shutil.rmtree(out_dir, ignore_errors=True)
        raise PackError(f"capsule-engine refused the pack: {(run.stdout + run.stderr).strip()}")
    printed = json.loads(run.stdout)
    return Pack(printed["pack_id"], printed["pack_version"], printed["definition_digest"],
                out_dir / "compiled" / "pack-definition.json", threshold(text), text)


def source_path() -> Path:
    """The demo pack's source in the evidencebook-skills checkout."""
    path = skills_checkout() / PACK
    if not path.is_file():
        raise PackError(f"this checkout has no {PACK}")
    return path


def version_of(source: str) -> str:
    m = re.search(r"(?m)^pack_version:\s*(\S+)$", source)
    if not m:
        raise PackError("the pack source has no pack_version")
    return m.group(1)


#: The pack source's one witness trust root, as ``pack-source.yaml`` writes it.
WITNESS_ROOT = re.compile(r'^(  witnesses: \[")[0-9a-f]{64}("\])', re.M)


def starting() -> Pack:
    """The demo pack as this checkout holds it, trusting the run's witness: its source's one witness trust root
    (``pack-source.yaml`` ``trust_roots``) is the hosted witness's key, replaced by the run's own when the run names one
    (``ARD_WITNESS=local``), or no card would read as witnessed."""
    import party as pt

    text = source_path().read_text()
    if "WITNESS_KEY" in vars(pt):
        text, found = WITNESS_ROOT.subn(lambda m: m[1] + pt.WITNESS_KEY + m[2], text)
        if found != 1:
            raise PackError("the pack source must name one witness key in trust_roots")
    return compile_source(text, version_of(text))
