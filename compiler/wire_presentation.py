#!/usr/bin/env python3
"""Wire a compiled pack's presentation.json into a disclosed Evidence Bundle.

    wire_presentation.py check --presentation presentation.json [--wording FILE --wording-digest SHA256]
    wire_presentation.py --bundle bundle.json --presentation presentation.json --out wired.json
    wire_presentation.py opt-in --bundle bundle.json --out wired.json
    wire_presentation.py label --bundle bundle.json

compiler/pack_compile.py writes, beside every judged pack's compiled.json:

  - presentation.json: the empty "contract-report/v1": {} opt-in (evidencebook
    spec/contract-report-v1.md section 1) and, for a pack that declares chart
    views, "chart-views/v1" (the charts only). Both are copied onto `extensions` as-is.
  - wording.en.json and wording.en.sha256: the pack's words, an
    aac.wording-pack/v0 under the keys capsule-viewer
    spec/contract-report-module-v1.md section 3 defines, plus the chart wording of the pack's views
    (calendar.*, lane.<id>.title: capsule-viewer docs/design/report-views.md, evidencebook#1845). The page gets them
    through `capsulectl book report build --wording --wording-digest`, never
    from the bundle.

Nothing here is signed by a record: the opt-in is covered by the bundle digest
and the wording bytes by the digest the build is given. So no Result pins a
presentation digest any more, and no page is labelled "producer-signed" for
words a signature does not cover.

`check` says, before anything is judged, whether the presentation file and the
wording pack can build a page, and which `--card` it is: the wording pack's
`layout.grouping` selects it (lines -> outcome, groups -> obligation;
generic keeps the card of the pack's own wording).

`label` is only for reports already sealed with an earlier display block
(outcome-report/v1, eu-ai-act-obligations-report/v2), whose Result pins the
block's digest as `x-presentation-digest` (issue #29): the block's digest
equals the sealed one -> "producer-signed"; it differs or none was sealed ->
"unsigned producer text"; no such block -> no label. Nothing writes those
blocks now.

Fails closed, never guesses:
  - a presentation.json with an earlier display block (compiled before this
    format) is refused: recompile the pack;
  - any other unknown key, or an opt-in that is not exactly {}, is refused;
  - a wording pack that is missing, does not hash to its pinned digest, or
    names no layout this report knows is refused;
  - a bundle that already carries the extension is refused rather than
    overwritten.
"""
from __future__ import annotations

import argparse
import copy
import hashlib
import json
import pathlib
import sys

import wording_pack

# evidencebook spec/contract-report-v1.md section 1: a producer's opt-in to the
# contract-report view, a closed empty object. It carries no words; like every
# extension it is covered by the bundle digest.
CONTRACT_REPORT_KEY = "contract-report/v1"

# The pack's calendar, timeline and co-failure view declarations and their wording
# (compiler/chart_views.py, evidencebook-skills#94). Copied onto the bundle as-is:
# capsule-viewer reads `charts` as its builder setting; the views' words are entries of the
# pack's wording pack (#1233). Presentation, never evidence.
CHART_VIEWS_KEY = "chart-views/v1"

# The wording pack's `layout.grouping` -> the capsulectl book report build --card.
# `generic` is a layout of the viewer's with no card of its own (page_card).
CARD_FOR_GROUPING = {"lines": "outcome", "groups": "obligation", "generic": None}

# The files pack_compile.py writes beside presentation.json.
WORDING_FILE = "wording.en.json"
WORDING_DIGEST_FILE = "wording.en.sha256"

# The earlier display blocks, read by `label` for reports already sealed.
EARLIER_BLOCKS = ("outcome-report/v1", "eu-ai-act-obligations-report/v2", "eu-ai-act-compliance/v1")

# The Result v0 extension member (spec section 8a) those reports pin a block's digest in.
DIGEST_MEMBER = "x-presentation-digest"
DIGEST_ALG = "SHA-256"

# What `label` says about an earlier block.
LABEL_SIGNED = "producer-signed"
LABEL_UNSIGNED = "unsigned producer text"


class WireError(ValueError):
    pass


def check_presentation(presentation):
    """Pure: raise WireError unless `presentation` is a presentation.json this
    module wires: the empty opt-in, and optionally the chart views."""
    if not isinstance(presentation, dict) or not presentation:
        raise WireError("presentation.json is empty or not a JSON object")
    earlier = sorted(set(presentation) & set(EARLIER_BLOCKS))
    if earlier:
        raise WireError(f"presentation.json carries the earlier display block {earlier[0]}, which reports no "
                        "longer write; recompile the pack (compiler/pack_compile.py compile)")
    unknown = sorted(set(presentation) - {CONTRACT_REPORT_KEY, CHART_VIEWS_KEY})
    if unknown:
        raise WireError(f"presentation.json carries block(s) this report does not know: {unknown!r}")
    if presentation.get(CONTRACT_REPORT_KEY) != {}:
        raise WireError(f"presentation.json needs {CONTRACT_REPORT_KEY} to be exactly {{}} (a closed, empty "
                        "opt-in: no words, data or flags)")
    if CHART_VIEWS_KEY in presentation:
        views = presentation[CHART_VIEWS_KEY]
        if not (isinstance(views, dict) and set(views) == {"charts"}
                and isinstance(views["charts"], list) and views["charts"]):
            raise WireError(f"{CHART_VIEWS_KEY} must be exactly {{charts: [..]}} with at least one view; its "
                            "words are entries of the pack's wording pack, so recompile an older pack")


def default_wording(presentation_path):
    """(path, pinned digest) of the wording pack compiled beside presentation.json."""
    folder = pathlib.Path(presentation_path).parent
    pack = folder / WORDING_FILE
    try:
        digest = (folder / WORDING_DIGEST_FILE).read_text().split()
    except OSError as e:
        raise WireError(f"cannot read the pack's wording digest ({e}); recompile the pack") from None
    if not pack.is_file() or not digest:
        raise WireError(f"{pack} or its digest is missing; recompile the pack")
    return pack, digest[0]


def card_of(pack_path, digest, capsulectl=None):
    """The card the wording pack at `pack_path` selects, once capsulectl's check-wording accepts its bytes
    under `digest` (`capsulectl`: the binary, else $CAPSULECTL, else PATH; see wording_pack.py);
    None for the generic layout."""
    try:
        pack = wording_pack.check(pack_path, digest, capsulectl)
    except wording_pack.PackError as e:
        raise WireError(str(e)) from None
    grouping = pack["entries"].get("layout.grouping")
    if grouping not in CARD_FOR_GROUPING:
        raise WireError(f"{pack_path} needs layout.grouping to be one of {sorted(CARD_FOR_GROUPING)}: it replaces "
                        "the pack's own wording whole, and without a layout the page would show none of it")
    return CARD_FOR_GROUPING[grouping]


def page_card(presentation_path, pack_path, digest, capsulectl=None):
    """The card of the page built from the pack at `pack_path`; for a layout with no
    card, the one the wording compiled beside presentation.json selects."""
    return card_of(pack_path, digest, capsulectl) or card_of(*default_wording(presentation_path), capsulectl)


def wire(bundle, presentation):
    """Pure: a new bundle with presentation.json's blocks on its extensions.
    A bundle that already carries one is refused, never overwritten. Neither
    argument is modified."""
    check_presentation(presentation)
    if not isinstance(bundle, dict):
        raise WireError("bundle is not a JSON object")
    extensions = bundle.get("extensions")
    if extensions is not None and not isinstance(extensions, dict):
        raise WireError("bundle.extensions is not a JSON object")
    for key in presentation:
        if extensions and key in extensions:
            raise WireError(f"bundle already carries a {key} extension; refusing to overwrite it")
    wired = copy.deepcopy(bundle)
    wired.setdefault("extensions", {}).update(copy.deepcopy(presentation))
    return wired


def opt_in(bundle):
    """Pure: a new bundle whose extensions carry the closed empty contract-report/v1
    opt-in and nothing else. For a report with no presentation.json (the evaluator
    path, judge/report.sh --wording): the opt-in alone selects the contract-report
    module, which reads the page's words from a wording pack. A bundle that already
    carries it is refused, never overwritten."""
    if not isinstance(bundle, dict):
        raise WireError("bundle is not a JSON object")
    extensions = bundle.get("extensions")
    if extensions is not None and not isinstance(extensions, dict):
        raise WireError("bundle.extensions is not a JSON object")
    if extensions and CONTRACT_REPORT_KEY in extensions:
        raise WireError(f"bundle already carries a {CONTRACT_REPORT_KEY} extension; refusing to overwrite it")
    wired = copy.deepcopy(bundle)
    wired.setdefault("extensions", {})[CONTRACT_REPORT_KEY] = {}
    return wired


def jcs(value):
    """RFC 8785 JCS bytes for the JSON values a presentation block holds:
    objects, arrays, strings, integers, booleans and null. Keys sort by their
    UTF-16 code units, as RFC 8785 says. A non-integral number is refused
    rather than risk a serialisation that differs from another implementation's."""
    if value is None or isinstance(value, bool):
        return json.dumps(value).encode()
    if isinstance(value, int):
        if abs(value) > 2 ** 53 - 1:
            raise WireError(f"integer {value} is outside the range JCS serialises exactly")
        return str(value).encode()
    if isinstance(value, float):
        if value.is_integer() and abs(value) <= 2 ** 53 - 1:
            return str(int(value)).encode()
        raise WireError(f"non-integral number {value!r} in the presentation block; refusing to digest it")
    if isinstance(value, str):
        try:
            return json.dumps(value, ensure_ascii=False).encode("utf-8")
        except UnicodeEncodeError:
            # A lone surrogate (JSON admits an escaped one) has no UTF-8 form to digest.
            raise WireError("a presentation block string carries a lone surrogate; refusing to digest it") from None
    if isinstance(value, list):
        return b"[" + b",".join(jcs(v) for v in value) + b"]"
    if isinstance(value, dict):
        if not all(isinstance(k, str) for k in value):
            raise WireError("a presentation block key is not a string")
        keys = sorted(value, key=lambda k: k.encode("utf-16-be"))
        return b"{" + b",".join(jcs(k) + b":" + jcs(value[k]) for k in keys) + b"}"
    raise WireError(f"{type(value).__name__} is not a JSON value")


def block_digest(block):
    """Lowercase hex SHA-256 over the block's JCS form."""
    return hashlib.sha256(jcs(block)).hexdigest()


def digest_member(template, block):
    """The x-presentation-digest member value for this wired block."""
    return {"template": template, "digest_alg": DIGEST_ALG, "digest": block_digest(block)}


def sealed_result_of(bundle):
    """The Result v0 document at the bundle's root, read the way the report
    viewer reads it (agent-action-capsule ts/docs/result-root.md): the root's
    disclosed agent_output, then agent_input; the document itself (payload
    form) or an evidence_result header's `statement` (book form). None when
    the root discloses no Result."""
    if not isinstance(bundle, dict):
        return None
    disclosed = (bundle.get("disclosures") or {}).get(bundle.get("root"))
    if not isinstance(disclosed, dict):
        return None
    for member in ("agent_output", "agent_input"):
        value = disclosed.get(member)
        if not isinstance(value, dict):
            continue
        if value.get("result_version") == "evidence-result-v0":
            return value
        statement = value.get("statement")
        if value.get("record_type") == "evidence_result" and isinstance(statement, dict) \
                and statement.get("result_version") == "evidence-result-v0":
            return statement
    return None


def presentation_label(bundle):
    """What the sealed Result says about an earlier report's display block, as
    (state, template): state is LABEL_SIGNED when the block on the bundle's
    extensions hashes to the digest the root Result seals for that template,
    LABEL_UNSIGNED when it differs or no digest was sealed, and None (with
    template None) when the bundle carries no earlier block, as every bundle
    wired now. The Result's signature is the verifier's check,
    not this one: this only compares the block against what the signed Result
    pins. Nothing here touches a verdict or a count."""
    extensions = bundle.get("extensions") if isinstance(bundle, dict) else None
    if not isinstance(extensions, dict):
        return None, None
    present = [t for t in EARLIER_BLOCKS if t in extensions]
    if not present:
        return None, None
    template = present[0]
    result = sealed_result_of(bundle)
    sealed = result.get(DIGEST_MEMBER) if isinstance(result, dict) else None
    block = extensions[template]
    try:
        matches = (isinstance(sealed, dict) and sealed.get("template") == template
                   and sealed.get("digest_alg") == DIGEST_ALG and isinstance(block, dict)
                   and sealed.get("digest") == block_digest(block))
    except WireError:
        matches = False
    return (LABEL_SIGNED if matches else LABEL_UNSIGNED), template


def _read(path):
    return json.loads(pathlib.Path(path).read_text())


def main(argv):
    if argv[:1] == ["check"]:
        ap = argparse.ArgumentParser(prog="wire_presentation.py check",
                                     description="check the pack's presentation and wording before anything is judged")
        ap.add_argument("--presentation", required=True, type=pathlib.Path)
        ap.add_argument("--wording", type=pathlib.Path, help="a wording pack in place of the pack's own")
        ap.add_argument("--wording-digest")
        ap.add_argument("--capsulectl", help="the capsulectl whose check-wording checks the pack (default: $CAPSULECTL, "
                        "else capsulectl on PATH)")
        args = ap.parse_args(argv[1:])
        try:
            check_presentation(_read(args.presentation))
            if (args.wording is None) != (args.wording_digest is None):
                raise WireError("--wording and --wording-digest come together")
            pack, digest = (args.wording, args.wording_digest) if args.wording else default_wording(args.presentation)
            card = page_card(args.presentation, pack, digest, args.capsulectl)
        except (OSError, json.JSONDecodeError, WireError) as e:
            print(f"wire_presentation.py check: {e}", file=sys.stderr)
            return 1
        print(json.dumps({"card": card, "wording": str(pack), "wording_digest": digest}))
        return 0
    if argv[:1] == ["opt-in"]:
        ap = argparse.ArgumentParser(prog="wire_presentation.py opt-in",
                                     description="add the empty contract-report/v1 opt-in to a disclosed bundle")
        ap.add_argument("--bundle", required=True, type=pathlib.Path)
        ap.add_argument("--out", required=True, type=pathlib.Path)
        args = ap.parse_args(argv[1:])
        try:
            wired = opt_in(_read(args.bundle))
        except (OSError, json.JSONDecodeError, WireError) as e:
            print(f"wire_presentation.py opt-in: {e}", file=sys.stderr)
            return 1
        args.out.write_text(json.dumps(wired))
        print(json.dumps({"extension": CONTRACT_REPORT_KEY}))
        return 0
    if argv[:1] == ["label"]:
        ap = argparse.ArgumentParser(prog="wire_presentation.py label",
                                     description="say whether the bundle's block matches the sealed digest")
        ap.add_argument("--bundle", required=True, type=pathlib.Path)
        args = ap.parse_args(argv[1:])
        try:
            state, template = presentation_label(_read(args.bundle))
        except (OSError, json.JSONDecodeError) as e:
            print(f"wire_presentation.py label: {e}", file=sys.stderr)
            return 1
        print(json.dumps({"template": template, "label": state}))
        return 0
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bundle", required=True, type=pathlib.Path, help="the disclosed Evidence Bundle")
    ap.add_argument("--presentation", required=True, type=pathlib.Path,
                    help="the pack's compiled presentation.json")
    ap.add_argument("--out", required=True, type=pathlib.Path, help="where to write the wired bundle")
    args = ap.parse_args(argv)
    try:
        wired = wire(_read(args.bundle), _read(args.presentation))
    except (OSError, json.JSONDecodeError, WireError) as e:
        print(f"wire_presentation.py: {e}", file=sys.stderr)
        return 1
    args.out.write_text(json.dumps(wired))
    print(json.dumps({"extensions": sorted(_read(args.presentation))}))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
