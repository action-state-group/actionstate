"""The published Evidence Contracts under compiler/contracts/, read without the compilers.

compiler/evidence_contract.py writes `compiler/contracts/<id>/<version>.json` (`publish`); this module
holds where that file is and reads what a Result producer copies from it, and what an outcome
page build is handed (`handoff`, capsule-viewer#1044). It imports only the standard library and
judge/rollup.py (itself standard library only), so judge/result_v0.py, which every Result
producer calls and which evidence_contract.py itself imports, can read a contract too.

    python3 compiler/published_contracts.py handoff --spec COMPILED.json --capsulectl CTL --snapshot-dir DIR

prints the `book report build` flags for the judged pack's published contract as JSON (exit 0),
or refuses (exit 2) before anything is judged or sealed; judge/report.sh, judge/run_case_set.py
and the evidencebook-report skill's hand procedure run it first.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../judge',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import hashlib
import json
import os
import pathlib
import re
import stat
import subprocess
import sys
import tempfile

from rollup import informational_from_clauses

ROOT = pathlib.Path(__file__).resolve().parents[1]
CONTRACTS_DIR = ROOT / "compiler" / "contracts"

# Path segments of a published contract's file: no empty, dot or dot-dot
# segment can escape compiler/contracts/.
_SEGMENT = re.compile(r"\A(?!\.{1,2}\Z)[^/\\\s@]+\Z")
# The contract_ref shape of the Evidence Result v0 schema (claims[].contract_ref).
_REF = re.compile(r"\A[^@\s]+@[^@\s]+\Z")


# Evidence Contract v0 requirement tiers: whether a row decides the overall answer
# (compiler/evidence_contract.py writes one on every requirement; pack_compile.REQUIREMENT_TIERS).
REQUIREMENT_TIERS = ("must_have", "informational")


class PublishedContractError(ValueError):
    """A contract_ref that cannot name a published file, one whose dates cannot be read, or a published
    contract an outcome page cannot be built with (handoff)."""


def resolve_contract_ref(spec):
    """A compiled contract's contract_ref, or the "@1" placeholder fallback judge/result_v0.py's
    docstring documents for a contract compiled before that field existed
    (e.g. packs/tau2-airline-policy/compiled/compiled.json) -- never a bare, unversioned contract
    id, which the <contract_id>@<version> schema shape (read from the PR diff)
    does not accept. The ref every claim of the pack's Results cites, so the one its contract is
    looked up and its calendar rows are tagged by."""
    return spec.get("contract_ref") or f"{spec['contract']}@1"


def published_path(id_, version, root=None):
    """compiler/contracts/<id>/<version>.json under `root` (default CONTRACTS_DIR); an id may hold `/`."""
    segments = id_.split("/") + [version]
    for seg in segments:
        if not _SEGMENT.match(seg):
            raise PublishedContractError(f"{id_ + '@' + version!r} cannot name a published file: segment {seg!r}")
    return (CONTRACTS_DIR if root is None else root).joinpath(*segments[:-1], segments[-1] + ".json")


def _read_inside(base, id_, version, path):
    """The bytes of compiler/contracts/<id>/<version>.json read through one descriptor per folder from `base` down,
    none of them a link, and the file a regular one: the page carries the whole file, so it is read from
    inside the contracts folder only, and the bytes checked are the bytes read. None when no such file
    exists; any other failure, a link included, is a PublishedContractError."""
    fds = []
    try:
        fds.append(os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW))  # the contracts folder itself too
        for seg in id_.split("/"):
            fds.append(os.open(seg, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fds[-1]))
        fd = os.open(f"{version}.json", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fds[-1])
        fds.append(fd)
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            raise PublishedContractError(f"{path} is not a regular file inside {base}")
        with os.fdopen(os.dup(fd), "rb") as f:
            return f.read()
    except FileNotFoundError:
        return None
    except OSError as e:  # ELOOP or ENOTDIR for a link on the way, or a read that failed
        raise PublishedContractError(f"cannot read {path} as a regular file inside {base}: {e}") from e
    finally:
        for fd in fds:
            os.close(fd)


def _dates_of(path):
    contract = json.loads(path.read_text())
    return {r["id"]: r["clause"]["effective_from"] for r in contract["requirements"]
            if "effective_from" in (r.get("clause") or {})}, contract


def _dates(ref, root):
    if not isinstance(ref, str) or not _REF.match(ref):
        raise PublishedContractError(f"contract_ref {ref!r} is not <id>@<version>")
    id_, _, version = ref.partition("@")
    try:
        path = published_path(id_, version, root)
    except PublishedContractError:
        path = None  # names no file, so no contract is published under it
    if path is not None and path.exists():
        dates, contract = _dates_of(path)
        if (contract.get("id"), contract.get("version")) != (id_, version):
            raise PublishedContractError(f"{path} holds {contract.get('id')}@{contract.get('version')}, not {ref}")
        return dates
    try:
        folder = published_path(id_, "_", root).parent
    except PublishedContractError:
        return {}  # the id names no folder either
    dated = sorted(p.stem for p in folder.glob("*.json") if _dates_of(p)[0]) if folder.is_dir() else []
    if dated:
        raise PublishedContractError(
            f"{ref} is not published, and published versions of it ({', '.join(dated)}) carry effective dates a "
            "Result must copy: publish it first (compiler/evidence_contract.py publish)")
    return {}


def is_published(ref, root=None):
    """Whether a contract is published under `ref` (`<id>@<version>`): its file exists."""
    id_, sep, version = (ref or "").partition("@")
    try:
        return bool(sep and id_) and published_path(id_, version, root).exists()
    except PublishedContractError:
        return False


def requirement_dates(ref, root=None):
    """{requirement id: clause.effective_from} of the published contract `ref` (`<id>@<version>`),
    for every requirement whose clause is dated, whatever its profile: what a Result citing `ref`
    copies onto its claims as `applies_from` (Evidence Result v0 section 4.3). A ref no contract is
    published under has none to copy and gets {}, unless another published version of the same id
    is dated: an unpublished version of a dated contract is refused (PublishedContractError) rather
    than reported undated. No ref (None or empty) gets {}."""
    if not ref:
        return {}
    return _dates(ref, CONTRACTS_DIR if root is None else pathlib.Path(root))


def _clause_tiers(spec):
    """{clause id: tier} of a compiled pack: informational where rollup.informational_from_clauses says so
    (the set the rollup and the calendar set aside), else must_have, as compiler/evidence_contract.py
    compiles each requirement's `tier`. A clause id listed twice, or a tier that is not one of
    REQUIREMENT_TIERS, is refused: the page and the calendar could read it two ways."""
    ids = [c["id"] for c in spec["clauses"]]
    twice = sorted({i for i in ids if ids.count(i) > 1})
    if twice:
        raise PublishedContractError(f"the compiled pack lists {', '.join(twice)} more than once")
    odd = sorted(c["id"] for c in spec["clauses"] if c.get("requirement_tier", "must_have") not in REQUIREMENT_TIERS)
    if odd:
        raise PublishedContractError(f"the compiled pack gives {', '.join(odd)} a requirement_tier that is not one of "
                                     f"{', '.join(REQUIREMENT_TIERS)}")
    informational = informational_from_clauses(spec["clauses"])
    return {i: "informational" if i in informational else "must_have" for i in ids}


def _refuse_constant(name):
    raise ValueError(f"{name} is not a JSON value")


def _published_tiers(raw, path, ref):
    """{requirement id: tier} of the published contract `raw` (its bytes), checked as the page reads it:
    strict UTF-8 JSON (no NaN or Infinity, which the page's reader refuses), a string id and version that
    name `ref`, and every requirement with a unique id and one of REQUIREMENT_TIERS."""
    try:
        contract = json.loads(raw.decode("utf-8"), parse_constant=_refuse_constant)
    except ValueError as e:  # UnicodeDecodeError and JSONDecodeError are ValueErrors
        raise PublishedContractError(f"{path} is not strict UTF-8 JSON: {e}") from e
    if not isinstance(contract, dict) or not isinstance(contract.get("requirements"), list):
        raise PublishedContractError(f"{path} holds no requirements list")
    if not (isinstance(contract.get("id"), str) and isinstance(contract.get("version"), str)):
        raise PublishedContractError(f"{path} gives its id or version as other than a string, which the page refuses")
    if f"{contract['id']}@{contract['version']}" != ref:
        raise PublishedContractError(f"{path} holds {contract.get('id')}@{contract.get('version')}, not {ref}")
    tiers = {}
    for req in contract["requirements"]:
        rid = req.get("id") if isinstance(req, dict) else None
        if not isinstance(rid, str) or not rid:
            raise PublishedContractError(f"{path}: a requirement has no id")
        if rid in tiers:
            raise PublishedContractError(f"{path}: requirement {rid!r} is listed twice")
        if req.get("tier") not in REQUIREMENT_TIERS:
            raise PublishedContractError(f"{path}: requirement {rid!r} has tier {req.get('tier')!r}, "
                                         f"not one of {', '.join(REQUIREMENT_TIERS)}")
        tiers[rid] = req["tier"]
    return tiers


def published_contract(spec, root=None):
    """(contract_ref, path, bytes) of the contract published for a compiled judged pack's ref, read once and
    checked against the pack's clauses, or (contract_ref, None, None) when none is published under it. A
    published contract whose requirements or tiers differ from the compiled clauses is refused
    (PublishedContractError): the page would read a tier the rollup does not, or capsulectl would refuse a
    claim's requirement after the Result is sealed (evidencebook report/contract.go `against`). A pack
    that marks a rule informational with no contract published for its ref is refused too: its page
    would count that rule (capsule-viewer#1044)."""
    ref = resolve_contract_ref(spec)
    compiled = _clause_tiers(spec)
    informational = sorted(c for c, t in compiled.items() if t == "informational")
    id_, _, version = ref.partition("@")
    try:
        path = published_path(id_, version, root)
    except PublishedContractError:
        path = None  # names no file, so no contract is published under it
    raw = None if path is None else _read_inside(CONTRACTS_DIR if root is None else pathlib.Path(root), id_, version, path)
    if raw is None:
        if informational:
            raise PublishedContractError(
                f"the pack marks {', '.join(informational)} informational, and no contract is published for {ref}, "
                "so its page would count them: publish it first (compiler/evidence_contract.py publish)")
        return ref, None, None
    published = _published_tiers(raw, path, ref)
    if set(published) != set(compiled):
        raise PublishedContractError(
            f"{path} does not describe the compiled pack: requirements only in the contract "
            f"{sorted(set(published) - set(compiled))}, only in the pack {sorted(set(compiled) - set(published))}")
    differ = sorted(f"{rid} ({compiled[rid]} in the pack, {published[rid]} in the contract)"
                    for rid in compiled if compiled[rid] != published[rid])
    if differ:
        raise PublishedContractError(f"{path} and the compiled pack disagree on tiers: {'; '.join(differ)}; "
                                     "a changed tier is a new pack version, published under its own ref")
    return ref, path, raw


def builds_with_contract(capsulectl):
    """Whether this capsulectl's `book report build` takes --contract and --contract-digest (its --help lists
    both flags). A probe that cannot run, or exits non-zero, is refused (PublishedContractError), never read
    as an older capsulectl."""
    try:
        probe = subprocess.run([capsulectl, "book", "report", "build", "--help"], capture_output=True, text=True,
                               stdin=subprocess.DEVNULL)
    except OSError as e:
        raise PublishedContractError(f"cannot run {capsulectl} book report build --help: {e}") from e
    if probe.returncode != 0:
        raise PublishedContractError(f"{capsulectl} book report build --help exited {probe.returncode}: "
                                     f"{probe.stderr.strip()[:300]}")
    flags = set(re.findall(r"(?m)^\s*(--contract(?:-digest)?)\s", probe.stdout))
    return flags == {"--contract", "--contract-digest"}


def handoff(spec, capsulectl, snapshot_dir, root=None):
    """What an outcome page build of a compiled judged pack is handed: {"args": the `book report build` flags,
    "contract_ref", "sha256", "notice"}. The published contract (published_contract) is copied from the one
    read into a new file of this call's own in `snapshot_dir` (contract-*.json), and args are `--contract <that
    copy> --contract-digest <SHA-256 of its bytes>`, so every build of the run reads the bytes that were checked. With no contract published, or a
    capsulectl whose build has no --contract (builds_with_contract), args are empty and the page is built
    untiered as before; the second says so in `notice`, and is refused when the pack marks a rule
    informational. Every refusal is a PublishedContractError, raised before the caller judges or seals."""
    ref, path, raw = published_contract(spec, root)
    if raw is None:
        return {"args": [], "contract_ref": ref, "sha256": None, "notice": None}
    if not builds_with_contract(capsulectl):
        informational = sorted(c for c, t in _clause_tiers(spec).items() if t == "informational")
        if informational:
            raise PublishedContractError(
                f"{capsulectl}'s book report build has no --contract, so the page would count {', '.join(informational)}, "
                "which the pack marks informational: use a capsulectl whose book report build takes --contract")
        return {"args": [], "contract_ref": ref, "sha256": None,
                "notice": f"{capsulectl}'s book report build has no --contract; the page is built without {ref}'s tiers"}
    # A file of this call's own, created new (never an existing file or link), so two runs sharing a folder
    # never read each other's copy.
    try:
        pathlib.Path(snapshot_dir).mkdir(parents=True, exist_ok=True)
        fd, name = tempfile.mkstemp(prefix="contract-", suffix=".json", dir=snapshot_dir)
    except OSError as e:
        raise PublishedContractError(f"cannot write the contract's snapshot into {snapshot_dir}: {e}") from e
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(raw)
    except OSError as e:
        try:
            pathlib.Path(name).unlink(missing_ok=True)  # never leave a partial copy behind
        except OSError as gone:
            print(f"published_contracts: could not remove the partial copy {name}: {gone}", file=sys.stderr)
        raise PublishedContractError(f"cannot write the contract's snapshot into {snapshot_dir}: {e}") from e
    snapshot = pathlib.Path(name)
    digest = hashlib.sha256(raw).hexdigest()
    return {"args": ["--contract", str(snapshot.resolve()), "--contract-digest", digest],
            "contract_ref": ref, "sha256": digest, "notice": None}


def main(argv):
    ap = argparse.ArgumentParser(prog="published_contracts.py")
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("handoff", help="the book report build flags for a compiled judged pack's published contract")
    p.add_argument("--spec", required=True, type=pathlib.Path, help="the compiled pack (compiled.json)")
    p.add_argument("--capsulectl", default="capsulectl")
    p.add_argument("--snapshot-dir", required=True, type=pathlib.Path,
                   help="where the checked contract's bytes are written (the run directory)")
    args = ap.parse_args(argv)
    try:
        spec = json.loads(args.spec.read_text())
        print(json.dumps(handoff(spec, args.capsulectl, args.snapshot_dir)))
    except (OSError, ValueError, KeyError, TypeError) as e:
        print(f"published_contracts: {e}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
