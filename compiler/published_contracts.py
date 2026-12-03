"""The published Evidence Contracts under contracts/, read without the compilers.

scripts/evidence_contract.py writes `contracts/<id>/<version>.json` (`publish`); this module
holds where that file is and reads what a Result producer copies from it. It imports only the
standard library, so scripts/result_v0.py, which every Result producer calls and which
evidence_contract.py itself imports, can read a contract too.
"""
import json
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parents[1]
CONTRACTS_DIR = ROOT / "contracts"

# Path segments of a published contract's file: no empty, dot or dot-dot
# segment can escape contracts/.
_SEGMENT = re.compile(r"\A(?!\.{1,2}\Z)[^/\\\s@]+\Z")
# The contract_ref shape of the Evidence Result v0 schema (claims[].contract_ref).
_REF = re.compile(r"\A[^@\s]+@[^@\s]+\Z")


class PublishedContractError(ValueError):
    """A contract_ref that cannot name a published file, or one whose dates cannot be read."""


def published_path(id_, version, root=None):
    """contracts/<id>/<version>.json under `root` (default CONTRACTS_DIR); an id may hold `/`."""
    segments = id_.split("/") + [version]
    for seg in segments:
        if not _SEGMENT.match(seg):
            raise PublishedContractError(f"{id_ + '@' + version!r} cannot name a published file: segment {seg!r}")
    return (CONTRACTS_DIR if root is None else root).joinpath(*segments[:-1], segments[-1] + ".json")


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
            "Result must copy: publish it first (scripts/evidence_contract.py publish)")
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
