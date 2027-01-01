# SPDX-License-Identifier: Apache-2.0
"""One readable page from an evidence file (``evidence-bundle/v2``).

The page half of capsule-emit's ``evidence_report``, moved here; the checking
stays in capsule-evidence. The page is rendered from the file and from the result
of capsule-evidence's own verifier,
:func:`capsule_evidence.evidence_file.check_evidence_file`. Nothing here checks a
record, a signature, a checkpoint, a proof or a witness receipt: every status
on the page is one the verifier reported, read unchanged.

One reading is the page's own: a file whose every check passes is shown as
checking in full only when the verifier also checked a witness receipt for its
checkpoint (its ``witnesses`` result is ``pass``). Without one the chain checks
only against its holder's own signatures, and the page says no witness has
vouched for it (evidencebook#209). The verdict and the exit code stay the
verifier's.

The one thing this module computes is the pairing of a result handed in from
outside with the bundle it is drawn over. :func:`render_report_html` refuses
(:class:`BundleMismatch`) when the result's ``bundle_digest`` is not the
digest of the bundle supplied, so a verdict for one file is not drawn over
another file's records. The digest is agent-action-capsule's own
``bundle_digest``, the one the verifier reports; it is not reimplemented.
:func:`check_and_render` runs the verifier on the very object it renders, so
it needs no such pairing.

Offline and self-contained: no script, no font or stylesheet fetch, no
network call.

Public API
----------
render_report_html(bundle, check, *, source="", witness_directory=None) -> str
check_and_render(bundle, *, require_signature=False, witness_directory=None, source="")
    -> tuple[EvidenceFileCheck, str]
main(argv=None) -> int   (``python -m capsule_viewer.evidence_report``)
"""
from __future__ import annotations

import argparse
import html as _html
import json
import re
import shlex
import sys
from datetime import datetime
from pathlib import Path
from typing import TYPE_CHECKING, Any

from .shell import NOT_WITNESSED, WITNESS_UNREPORTED

if TYPE_CHECKING:
    from capsule_evidence.evidence_file import EvidenceFileCheck

__all__ = ["BundleMismatch", "bind_result", "check_and_render", "main", "render_report_html"]

#: Where a reader re-runs the check without this package: the donated verifier.
RERUN_COMMAND = "capsule-evidence verify --bundle"
#: What reads a deal's part of a file; the browser page names the same command (trust-glyph.ts).
DEAL_COMMAND = "capsulectl deal verify --bundle"
DEAL_EXTENSIONS = frozenset({"x-deal-v0", "x-deal-v1"})

_MARK = {"pass": "✓", "withheld": "–", "fail": "✗", "none": "–"}
_WORD = {"pass": "Checks", "withheld": "Not shown", "fail": "Fails", "none": "Covers nothing"}

# What a finding code the verifier returns means, in words, with its likely
# cause and the reader's next step (capsule-viewer#505). The codes are
# agent-action-capsule's (``bundle.py``): ``completeness_certificate_invalid``
# fails both log-proof checks when the certificate cannot be read or does not
# match the signed checkpoint; ``completeness_verifier_unavailable`` fails them
# when the certificate is well formed but this installation cannot check it.
# A code not listed here is shown as the verifier gave it, with no sentence.
_FINDINGS: dict[str, tuple[str, str, str]] = {
    "completeness_certificate_invalid": (
        "the file's completeness certificate, which holds the proofs that place its records in the log, "
        "is malformed or does not match the signed checkpoint",
        "the file was changed after it was exported, or the tool that exported it wrote a bad certificate",
        "ask whoever gave you this file for a fresh export, and check it again",
    ),
    "completeness_verifier_unavailable": (
        "this check did not run here: the verifier that drew this page is installed without the library "
        "that checks log proofs",
        "the check did not run here, so this page cannot say whether the file's records are in the log",
        "check the file again with a verifier that has that library "
        "(<code>pip install 'agent-action-capsule[bundle]'</code>)",
    ),
}
# The next step when no failing code has a known cause.
_NEXT_DEFAULT = (
    "ask whoever gave you this file for a fresh copy, and check it again; until then, rely on nothing "
    "the failing items cover"
)

_CSS = """
:root{color-scheme:light dark;--bg:#fff;--fg:#1f2328;--muted:#59636e;--line:#d1d9e0;
--pass:#1a7f37;--withheld:#9a6700;--fail:#cf222e;--card:#f6f8fa}
@media (prefers-color-scheme:dark){:root{--bg:#0d1117;--fg:#e6edf3;--muted:#9198a1;
--line:#3d444d;--pass:#3fb950;--withheld:#d29922;--fail:#f85149;--card:#151b23}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);
font:15px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:860px;margin:0 auto;padding:24px 16px 48px}
h1{font-size:22px;margin:0 0 4px}h2{font-size:16px;margin:28px 0 8px}
.muted{color:var(--muted)}.verdict{border:1px solid var(--line);border-left-width:6px;
border-radius:6px;padding:12px 16px;margin:16px 0;background:var(--card)}
.verdict.pass{border-left-color:var(--pass)}.verdict.withheld{border-left-color:var(--withheld)}
.verdict.fail{border-left-color:var(--fail)}
ul.checks{list-style:none;padding:0;margin:0}ul.checks li{display:flex;gap:10px;padding:6px 0;
border-bottom:1px solid var(--line)}.mark{width:1.2em;font-weight:700;flex:none}
.pass .mark,.mark.pass{color:var(--pass)}.withheld .mark,.mark.withheld{color:var(--withheld)}
.fail .mark,.mark.fail{color:var(--fail)}.none .mark{color:var(--muted)}
.why{margin-top:2px}.meaning{margin:0 0 16px}.meaning p{margin:4px 0}
.find{font:12px ui-monospace,SFMono-Regular,Menlo,monospace;color:var(--muted);overflow-wrap:anywhere}
dl{display:grid;grid-template-columns:max-content 1fr;gap:4px 16px;margin:0}dt{color:var(--muted)}
dd{margin:0;overflow-wrap:anywhere}code{font:13px ui-monospace,SFMono-Regular,Menlo,monospace}
.scroll{overflow-x:auto}table{border-collapse:collapse;width:100%;font-size:13px}
th,td{text-align:left;padding:6px 8px;border-bottom:1px solid var(--line);vertical-align:top}
th{color:var(--muted);font-weight:600}
"""

# The verifier's verdicts and this CLI's exit codes, as capsule-evidence's.
_VERDICT_EXIT = {"VALID": 0, "INVALID": 1, "INCOMPLETE": 2}


class BundleMismatch(ValueError):
    """The verifier's result is not for the bundle supplied."""


def _e(value: Any) -> str:
    return _html.escape("" if value is None else str(value))


def _cap(text: str) -> str:
    return text[:1].upper() + text[1:]


def _short(hex_id: str | None, n: int = 12) -> str:
    return f"{hex_id[:n]}…" if hex_id and len(hex_id) > n else (hex_id or "")


def bind_result(bundle: Any, check: EvidenceFileCheck) -> None:
    """Refuse a result computed for any bundle but ``bundle``.

    The digest is the bundle digest the verifier reports (it leaves out
    ``countersignatures``, so a result's countersignature count is not bound).
    A result that says the file is not an evidence bundle is accepted only in
    the shape capsule-evidence gives one: no digest and no records, so nothing of
    another file's can be drawn under it."""
    if not check.kind_ok:
        if check.bundle_digest is not None or check.records:
            raise BundleMismatch("a not-an-evidence-bundle result that carries a digest or records")
        return
    from agent_action_capsule.bundle import bundle_digest

    if not isinstance(bundle, dict) or not check.bundle_digest:
        raise BundleMismatch("the verifier's result names no bundle digest to bind to this file")
    try:
        actual = bundle_digest(bundle)
    except (TypeError, ValueError) as err:
        raise BundleMismatch(f"this file has no bundle digest to bind the verifier's result to ({err})") from err
    if actual != check.bundle_digest:
        raise BundleMismatch(
            f"the verifier's result is for bundle {check.bundle_digest}, not this file ({actual})"
        )


def _overall(check: EvidenceFileCheck) -> tuple[str, str]:
    if not check.kind_ok:
        return "fail", "This is not an evidence file this report can read (no evidence-bundle/v2 kind)."
    if not check.ok:
        return "fail", _failing_headline(check)
    if check.proven:
        if check.witness is None:
            return "withheld", WITNESS_UNREPORTED
        if check.witness.status != "pass":
            return "withheld", NOT_WITNESSED
        return "pass", "Everything this file claims checks, offline, from the file alone."
    if not check.checkpoint_authenticated:
        return (
            "withheld",
            "Incomplete: this file carries no signed checkpoint, so nothing ties its records to a log "
            "anyone committed to. Anyone could rebuild a log over a chosen subset of records. Only "
            "what is marked as checking below is shown.",
        )
    return "withheld", "Incomplete: what this file carries checks, but some things it does not show; they are marked below."


def _record_fails(rc: Any) -> bool:
    """The Records table marks this record as failing (its id or its signature)."""
    return not rc.identity_ok or rc.signature not in ("authored", "unclaimed")


def _not_run_only(check: EvidenceFileCheck) -> bool:
    """Every failure on the page is a check this installation could not run
    (``completeness_verifier_unavailable``): the verifier's status stays a
    failure, but the words say the file could not be fully checked here."""
    failing = [c for c in check.checks if c.status == "fail"]
    return (
        bool(failing)
        and all(c.findings == ("completeness_verifier_unavailable",) for c in failing)
        and (check.witness is None or check.witness.status != "fail")
        and not any(_record_fails(rc) for rc in check.records)
    )


def _failing_headline(check: EvidenceFileCheck) -> str:
    """The banner of a file that does not check: where its failures are
    marked, and whether the Records table marks any record (capsule-viewer#505).
    A failing witness receipt fails the file though it is not one of
    ``check.checks``, so it is pointed at where it is shown."""
    if _not_run_only(check):
        return (
            "This file could not be fully checked here. The checks that did not run are marked under What was "
            "checked. No record in the Records table fails its own checks."
        )
    places = []
    if any(c.status == "fail" for c in check.checks):
        places.append("under What was checked")
    if check.witness is not None and check.witness.status == "fail":
        places.append("on the Witness receipts line")
    where = " and ".join(places) or "below"
    if any(_record_fails(rc) for rc in check.records):
        records = "The failing records are marked in the Records table."
    else:
        records = "No record in the Records table fails its own checks."
    return f"This file does not check. The failing items are marked {where}. {records}"


def _covers_nothing(c: Any, check: EvidenceFileCheck) -> bool:
    """The citation check at a stated depth of 0: it passes because there is
    nothing it has to find, so the page does not show it as checking."""
    return c.name == "graph_closure" and c.status == "pass" and check.closure_depth == 0


def _row_status(c: Any, check: EvidenceFileCheck) -> str:
    return "none" if _covers_nothing(c, check) else c.status


def _summary(check: EvidenceFileCheck) -> str:
    """The count of the rows under What was checked, by what each row says."""
    statuses = [_row_status(c, check) for c in check.checks]
    line = (
        f"{statuses.count('pass')} passed · {statuses.count('withheld')} not shown · "
        f"{statuses.count('fail')} failed"
    )
    nothing = statuses.count("none")
    if nothing:
        line += f" · {nothing} cover{'s' if nothing == 1 else ''} nothing"
    return f"<p>{line}</p>"


def _check_item(c: Any, check: EvidenceFileCheck) -> str:
    """One row of What was checked. A failing row adds, in words, what its
    finding codes mean; the codes follow as secondary text, saying when one
    code fails more than one check (one cause, not several)."""
    if _covers_nothing(c, check):
        status, plain = "none", (
            "Records can point to other records. This file does not promise to include them, so there is "
            "nothing to check here."
        )
    else:
        status, plain = c.status, c.plain
    why = ""
    if c.status == "fail":
        meanings = [_FINDINGS[f][0] for f in c.findings if f in _FINDINGS]
        if meanings:
            why = '<div class="why">Why: ' + _e(_cap("; ".join(meanings))) + ".</div>"
    finding = ""
    if c.findings:
        codes = []
        for f in c.findings:
            shared = sum(
                1 for o in check.checks if o is not c and o.status == "fail" and f in o.findings
            ) if c.status == "fail" else 0
            codes.append(
                _e(f)
                + (f". The same problem fails {shared} other check{'s' if shared != 1 else ''} on this list" if shared else "")
            )
        finding = f'<div class="find">Verifier code: {"; ".join(codes)}.</div>'
    return (
        f'<li class="{_e(status)}"><span class="mark">{_MARK.get(status, "?")}</span>'
        f"<div><strong>{_e(_WORD.get(status, status))}.</strong> {_e(plain)}{why}{finding}</div></li>"
    )


def _meaning(check: EvidenceFileCheck) -> str:
    """What a failing file means for relying on its records, and what to do
    next (capsule-viewer#505). Built from the verifier's own results: what
    still holds is each records or signatures check that did not fail, in the
    verifier's words; what does not hold is each failing check, the witness
    receipt included."""
    if not check.kind_ok or check.ok:
        return ""
    holds = [c.plain for c in check.checks if c.name in ("records", "signatures") and c.status != "fail"]
    fails = [c.plain for c in check.checks if c.status == "fail"]
    if check.witness is not None and check.witness.status == "fail":
        fails.append(check.witness.plain)
    codes = [f for c in check.checks if c.status == "fail" for f in c.findings]
    if check.witness is not None and check.witness.status == "fail":
        codes += list(check.witness.findings)
    known = list(dict.fromkeys(f for f in codes if f in _FINDINGS))
    parts = []
    if holds:
        parts.append("<p><strong>Still holds:</strong> " + " ".join(_e(x) for x in holds) + "</p>")
    label = "Not checked here" if _not_run_only(check) else "Does not hold"
    parts.append(f"<p><strong>{label}:</strong> " + " ".join(_e(x) for x in fails) + "</p>")
    statuses = {c.name: c.status for c in check.checks}
    if any(_record_fails(rc) for rc in check.records):
        parts.append("<p>Do not rely on the records marked as failing in the Records table.</p>")
    elif statuses.get("records") == "pass" and statuses.get("signatures") in ("pass", "withheld"):
        # An id that recomputes shows only that a record is internally
        # consistent; who made it rests on a signature that checks.
        sealed = (
            "So each record is as the holder of its signing key sealed it"
            if statuses["signatures"] == "pass"
            else "So each signed record is as the holder of its signing key sealed it; a record with no "
            "signature shows only that its content matches its id, not who made it"
        )
        parts.append("<p>" + _e(f"{sealed}. {_cannot_show(check)}") + "</p>")
    for f in known:
        _, cause, step = _FINDINGS[f]
        parts.append(
            f"<p><strong>Likely cause:</strong> {_e(_cap(cause))}. <strong>Next step:</strong> {_cap(step)}.</p>"
        )
    if not known:
        parts.append(f"<p><strong>Next step:</strong> {_e(_cap(_NEXT_DEFAULT))}.</p>")
    return '<h2>What this means</h2><div class="meaning">' + "".join(parts) + "</div>"


def _cannot_show(check: EvidenceFileCheck) -> str:
    """What the failing items would have shown, from the verifier's own
    sentence for each of them when it passes. A check the verifier has no
    sentence for is left out."""
    from capsule_evidence.evidence_file import Check

    claims = [Check(c.name, "pass").plain for c in check.checks if c.status == "fail"]
    if check.witness is not None and check.witness.status == "fail":
        claims.append(Check("witnesses", "pass").plain)
    claims = [c[:1].lower() + c[1:].rstrip(".") for c in claims if c and c != "pass"]
    return "It cannot show that " + "; or that ".join(claims) + "." if claims else ""


def _closing(check: EvidenceFileCheck, carried: list) -> str:
    """The page's last line: what it shows and what it does not. The first
    form only when the records and signatures checks both passed and nothing
    on the page failed, and every record the file carries has its own result,
    intact and signed; a sound file with no witness receipt still gets it."""
    passed = {c.name for c in check.checks if c.status == "pass"}
    ids = sorted(str(r.get("capsule_id")) if isinstance(r, dict) else "" for r in carried)
    each = sorted(str(r.capsule_id) for r in check.records) == ids and all(r.identity_ok and r.signature == "authored" for r in check.records)
    confirmed = check.ok and {"records", "signatures"} <= passed and each
    shows = (
        "every record here is signed and unchanged since it was signed."
        if confirmed
        else "not everything in this file could be confirmed; the marks above show what was."
    )
    return _e(
        f"In short: {shows} This page does not show who holds the signing key or whether what the records "
        "say is true."
    )


def _not_cited(depth: int) -> str:
    if depth == 0:
        return _e("Any record this file's records point to. The file does not promise to include them.")
    return f"Anything cited more than {depth} step{'s' if depth != 1 else ''} back from the newest record."


_TIME = re.compile(r"(\d{4}-\d{2}-\d{2}[Tt]\d{2}:\d{2}:\d{2})(\.\d+)?([Zz]|[+-](?:[01]\d|2[0-3]):[0-5]\d)?", re.ASCII)
_MONTHS = ("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")


def _time(value: object) -> str:
    """A time as a person reads it, naming its zone (actionstate#3993): "Oct 1, 2026, 23:04 UTC". Seconds and fractions
    are shown when not zero, so two times never read the same; an offset is kept; a time the file gives without a zone
    says so; anything that is not such a time is printed as it stands."""
    text = str(value)
    m = _TIME.fullmatch(text)
    if m is None:
        return text
    try:
        at = datetime.strptime(m.group(1).upper(), "%Y-%m-%dT%H:%M:%S")
    except ValueError:
        return text
    clock = f"{at:%H:%M}"
    fraction = (m.group(2) or "").rstrip("0").rstrip(".")
    if at.second or fraction:
        clock += f":{at:%S}{fraction}"
    zone = m.group(3)
    if zone is None:
        said = " (time zone not stated)"
    elif zone in ("Z", "z", "+00:00"):
        said = " UTC"
    elif zone == "-00:00":  # RFC 9557: the time is UTC, the writer's local offset is not said
        said = " UTC (local offset not stated)"
    else:
        said = f" UTC{zone}"
    return f"{_MONTHS[at.month - 1]} {at.day}, {at.year}, {clock}{said}"


def _record_fields(record: dict) -> tuple[str, str, str]:
    attestation = record.get("model_attestation")
    model = attestation.get("model_id") if isinstance(attestation, dict) else None
    effect = record.get("effect")
    effect_type = effect.get("type") if isinstance(effect, dict) else None
    action = record.get("record_type") or record.get("action_type") or ""
    when = record.get("timestamp", "")  # absent is empty; anything else that is not text is shown as the file writes it
    return when if isinstance(when, str) else json.dumps(when), str(action) + (f" · {effect_type}" if effect_type else ""), str(model or "")


def _witness_name(ts_url: str, witness_directory: Any) -> str:
    """A receipt's witness as the reader should know it: the name the witness
    directory given to the check lists for its endpoint, with its host, or the
    host alone when no directory was given or none lists it."""
    host = _e(ts_url.split("://", 1)[-1])
    if witness_directory is None:
        return host
    from capsule_evidence.witness_directory import row_for

    try:
        row = row_for(witness_directory, ts_url)
    except (TypeError, ValueError, AttributeError):
        row = None
    name = row.get("name") if isinstance(row, dict) else None
    return f"{_e(name)} ({host})" if isinstance(name, str) and name.strip() else host


def _witness_fact(check: EvidenceFileCheck, witness_directory: Any = None) -> str:
    """The witness line: each receipt's witness, whether it checked, and what
    a receipt attests (capsule-viewer#505): that the signed checkpoint was
    registered with that witness, which vouches for the checkpoint only."""
    if not check.witness_receipts:
        return "none checked: " + _e(check.witness.plain if check.witness else "no receipt in the file")
    words = {
        "pass": "verified, under a key this verifier knows for that witness",
        "withheld": "not checked (no key known)",
        "fail": "<strong>does not verify</strong> against this file&#x27;s signed checkpoint",
    }
    receipts = " · ".join(
        f"{_witness_name(r['ts_url'], witness_directory)}: {words.get(r['status'], _e(r['status']))}"
        for r in check.witness_receipts
    )
    # A registration shows the checkpoint existed by the time it was
    # registered; it says nothing about continuity or the records.
    attests = (
        "A verified receipt shows that this file's signed checkpoint was registered with that witness, so it "
        "existed by then. It says nothing about what the records say or about this file's other checks."
    )
    if any(r["status"] != "pass" for r in check.witness_receipts):
        attests += " A receipt that was not checked or does not verify shows no registration."
    return f'{receipts}<div class="muted">{_e(attests)}</div>'


def render_report_html(
    bundle: Any, check: EvidenceFileCheck, *, source: str = "", witness_directory: Any = None
) -> str:
    """The report page for ``bundle`` given capsule-evidence's ``check`` of it.
    ``witness_directory``, the parsed ``witnesses.json`` the check was given,
    only names each receipt's witness; nothing is checked against it here.

    Raises :class:`BundleMismatch` when ``check`` cannot be shown to be for
    this bundle (see :func:`bind_result`)."""
    bind_result(bundle, check)
    return _page(bundle, check, source, witness_directory)


def _page(bundle: Any, check: EvidenceFileCheck, source: str, witness_directory: Any = None) -> str:
    status, headline = _overall(check)
    listed = (bundle.get("records") if isinstance(bundle, dict) else None) or []
    records = [r for r in listed if isinstance(r, dict)]
    by_id = {str(r.get("capsule_id")): r for r in records}
    checkpoint = check.checkpoint
    seqs = [r.seq for r in check.records if r.seq is not None]

    checks_html = [_check_item(c, check) for c in check.checks]

    if check.checkpoint_authenticated:
        facts = [
            ("Records", f"{len(records)}" + (f" (log positions {min(seqs)}–{max(seqs)})" if seqs else "")),
            ("Log", _e(checkpoint.get("log_id"))),
            (
                "Checkpoint",
                f"signed {_e(_time(checkpoint.get('timestamp')))} (can be rounded down to the minute) · root <code>{_e(_short(checkpoint.get('root'), 16))}</code>",
            ),
            (
                "Signer",
                f"<code>{_e(_short(checkpoint.get('key_id'), 16))}</code>"
                + (
                    " · signed the checkpoint and every record"
                    # a shared key id is not a checked signature, and a record with no key id names no other key
                    if check.signer_matches_checkpoint and all(r.signature == "authored" for r in check.records)
                    else " · signed the checkpoint; not every record is confirmed as signed by this key"
                ),
            ),
            ("Witness receipts", _witness_fact(check, witness_directory)),
        ]
    else:
        facts = [
            ("Records", f"{len(records)}"),
            (
                "Checkpoint",
                "<strong>does not match its signature</strong>: log, positions and time are unproven"
                if any(c.name == "checkpoint" and c.status == "fail" for c in check.checks)
                else "<strong>no signed checkpoint</strong>: log, positions and time are unproven",
            ),
        ]
    if check.root:
        facts.append(("Root record", f"<code>{_e(check.root)}</code>"))
    facts.append(("File digest", f"<code>{_e(check.bundle_digest)}</code>"))
    if source:
        facts.insert(0, ("File", _e(source)))
    facts_html = "".join(f"<dt>{k}</dt><dd>{v}</dd>" for k, v in facts)

    rows = []
    for rc in sorted(check.records, key=lambda r: (r.seq is None, r.seq or 0)):
        ts, action, model = _record_fields(by_id.get(rc.capsule_id, {}))
        sig_status = {"authored": "pass", "unclaimed": "withheld"}.get(rc.signature, "fail")
        rows.append(
            "<tr>"
            f"<td>{_e(rc.seq)}</td><td>{_e(_time(ts))}</td><td>{_e(action)}</td><td>{_e(model)}</td>"
            f"<td><code>{_e(_short(rc.capsule_id))}</code>{' (root)' if rc.capsule_id == check.root else ''}</td>"
            f'<td><span class="mark {"pass" if rc.identity_ok else "fail"}">{_MARK["pass" if rc.identity_ok else "fail"]}</span></td>'
            f'<td><span class="mark {sig_status}">{_MARK[sig_status]}</span> {_e(rc.signature)}</td>'
            "</tr>"
        )

    not_shown = [
        "Whether any answer was right. The file shows what was recorded, not that it was correct.",
        "Who holds the signing key. A key shows that one holder signed; naming the holder needs a directory or a witness.",
    ]
    completeness = bundle.get("completeness") if isinstance(bundle, dict) else None
    if isinstance(completeness, dict) and completeness.get("payloads_mode") == "selected" and not bundle.get("disclosures"):
        not_shown.insert(0, "The request and response text. The records commit to it by digest only.")
    if check.missing:
        not_shown.append(
            f"{len(check.missing)} cited record(s) not in the file (listed by the file itself): "
            + ", ".join(f"<code>{_e(_short(m))}</code>" for m in check.missing)
        )
    if check.closure_depth is not None:
        not_shown.append(_not_cited(check.closure_depth))
    if seqs and check.checkpoint_authenticated:
        not_shown.append(f"Records outside log positions {min(seqs)}–{max(seqs)}: this file says nothing about them.")
    if not check.checkpoint_authenticated:
        not_shown.insert(0, "That these records are in any committed log, or that none were left out between them.")
    if check.countersignatures:
        not_shown.append(f"{check.countersignatures} countersignature(s): carried, not verified.")
    if check.extensions:
        not_shown.append("Extension blocks, carried but not interpreted: " + ", ".join(_e(x) for x in check.extensions))
    if DEAL_EXTENSIONS.intersection(check.extensions):
        not_shown.append(
            "This page did not check whether the deal details follow the deal rules. To check that, run: "
            f"<code>{DEAL_COMMAND} {_e(shlex.quote(source or 'FILE.json'))}</code>"
        )

    rerun = f"{RERUN_COMMAND} " + _e(shlex.quote(source or "FILE.json"))
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Evidence report</title><style>{_CSS}</style></head><body><main>
<h1>Evidence report</h1>
<div class="muted">The result of checking one evidence file: a set of records and any signatures on them. Checked offline from the file alone.</div>
<div class="verdict {status}"><strong>{_e(headline)}</strong></div>
{_meaning(check)}<h2>What was checked</h2>{_summary(check)}<ul class="checks">{"".join(checks_html)}</ul>
<h2>About this file</h2><dl>{facts_html}</dl>
<h2>Records</h2><div class="scroll"><table>
<thead><tr><th>#</th><th>Time</th><th>Kind</th><th>Model</th><th>Record</th><th>Intact</th><th>Signature</th></tr></thead>
<tbody>{"".join(rows)}</tbody></table></div>
<h2>What this file does not show</h2><ul>{"".join(f"<li>{x}</li>" for x in not_shown)}</ul>
<h2>Check it yourself</h2><p><code>{rerun}</code>, or open the file in any
evidence-bundle/v2 verifier. Anyone can check it; no account is needed.</p>
<p>{_closing(check, listed)}</p>
</main></body></html>
"""


def check_and_render(
    bundle: Any, *, require_signature: bool = False, witness_directory: Any = None, source: str = ""
) -> tuple[EvidenceFileCheck, str]:
    """Run capsule-evidence's verifier on ``bundle`` and render its result.

    The check is capsule-evidence's :func:`check_evidence_file`, called as is;
    this function only passes its arguments through and renders what it
    returns. The result is computed here from this same object, so it is
    bound to it by construction: a file the verifier gives no digest (one
    holding a float, say) still renders as capsule-evidence renders it."""
    from capsule_evidence.evidence_file import check_evidence_file

    check = check_evidence_file(bundle, require_signature=require_signature, witness_directory=witness_directory)
    return check, _page(bundle, check, source, witness_directory)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        prog="python -m capsule_viewer.evidence_report",
        description="Render one readable HTML page from an evidence file (evidence-bundle/v2), offline. "
        "The file is checked by capsule-evidence's verifier; this only draws the page.",
    )
    parser.add_argument("bundle_path", metavar="FILE.json", help="the evidence file")
    parser.add_argument(
        "--witness-directory",
        metavar="WITNESSES.json",
        default=None,
        help="the witnesses (and keys) whose receipts capsule-evidence checks (default: none, so no receipt is checked)",
    )
    parser.add_argument("-o", "--out", metavar="OUTPUT.html", default=None, help="write the page here (default: stdout)")
    parser.add_argument(
        "--require-signature", action="store_true", help="treat a record with no producer signature as a failed check"
    )
    args = parser.parse_args(argv)

    from capsule_evidence.evidence_file import load_evidence_file
    from capsule_evidence.witness_directory import load_directory

    try:
        bundle = load_evidence_file(args.bundle_path)
        directory = load_directory(args.witness_directory) if args.witness_directory else None
    except (ValueError, OSError) as err:
        print(f"report: {err}", file=sys.stderr)
        return 1
    check, page = check_and_render(
        bundle,
        require_signature=args.require_signature,
        witness_directory=directory,
        source=Path(args.bundle_path).name,
    )
    if args.out:
        Path(args.out).write_text(page, encoding="utf-8")
        print(f"report: {check.verdict} — wrote {args.out}")
    else:
        print(page)
    return _VERDICT_EXIT[check.verdict]


if __name__ == "__main__":  # pragma: no cover
    sys.exit(main())

