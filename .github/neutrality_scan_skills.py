#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Neutrality gate — fail the build if reserved vocabulary appears in this repo.

This repository is a neutral public surface (the evidence-book skills for
the Agent Action Capsule specification). A small set of concepts is reserved
and must not appear here. The reserved list is deliberately NOT stored in this
repository — a public gate that enumerated the terms would itself disclose them.
Instead the list is supplied at run time via the ``NEUTRALITY_TERMS`` repository
secret, and this script is pure matching logic parameterized by that secret.

Fail-closed: if the secret is absent/empty the gate errors (exit 2) rather than
passing silently — a missing list must never read as "clean".

Secret schema (JSON):
    {"substring": [...], "word": [...], "allow_phrases": [...]}
  - substring   : matched case-insensitively anywhere
  - word        : matched case-insensitively at word boundaries (low-collision
                  short names that must not false-positive inside other words)
  - allow_phrases: already-public sentences that legitimately carry a token; a
                  match is exempt ONLY when it falls inside the span of such a
                  phrase on the same line — not every occurrence of the token on
                  the line (two-occurrence fix: track spans, not just presence).

Reading: only regular files inside the scanned root are read. The root itself
must not be a symbolic link (exit 2). A path whose
own name or any parent directory is a symbolic link, or that resolves outside
the root, is skipped and never opened. Tracked names are listed with
``git ls-files -z``, so a name git would quote (a non-ASCII character, a
newline, a quote) is still scanned.

Output redaction: matched terms are NOT printed unless ``NEUTRALITY_REVEAL`` is
set to a truthy value (1, true, yes, on) on a run outside GitHub Actions.
Without it, a failing run prints one constant verdict: no term, path, line or
count. GitHub masks only the whole secret value in a log, never a term parsed
out of it, so CI never sets it, and under GitHub Actions (``GITHUB_ACTIONS`` is
``true``) the opt-in is refused whatever it says: a pull request runs its own
copy of the workflow but the base commit's scanner, so a pull request that
changed the workflow's ``"false"`` pin, and its step that discards this
scanner's output, would otherwise print terms in its own public log. A
maintainer sets it locally, with the term list, running the
trusted scanner (main's, or a pull request's base commit's, never an untrusted
pull request's own copy) to see where a hit is.

Usage: python .github/neutrality_scan_skills.py [ROOT=.]
       python .github/neutrality_scan_skills.py --self-test
Exit 0 = clean; 1 = reserved vocabulary found (file:line and term only with
NEUTRALITY_REVEAL, outside GitHub Actions); 2 = misconfig.
"""
from __future__ import annotations

import contextlib
import io
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

SCAN_SUFFIXES = (
    ".html", ".py", ".go", ".rs", ".sh", ".md", ".rst", ".txt", ".xml", ".toml", ".cfg",
    ".yml", ".yaml", ".json",
)

# Well-known extensionless text files that must also be scanned.
SCAN_NAMES = frozenset({"NOTICE", "COPYING", "README"})


def _load_config() -> tuple[re.Pattern[str], tuple[str, ...]]:
    raw = os.environ.get("NEUTRALITY_TERMS", "").strip()
    if not raw:
        print(
            "error: NEUTRALITY_TERMS secret is empty or unset. The neutrality "
            "gate is fail-closed — configure the repository secret. (On fork PRs "
            "secrets are withheld by design; run this gate on same-repo PRs.)",
            file=sys.stderr,
        )
        raise SystemExit(2)
    try:
        cfg = json.loads(raw)
    except json.JSONDecodeError as exc:
        print(f"error: NEUTRALITY_TERMS is not valid JSON: {exc}", file=sys.stderr)
        raise SystemExit(2) from exc
    # A mis-shaped list is refused, never guessed at: a mapping read as a list
    # of its keys, or a non-string entry, would scan for something other than
    # the list. The messages name the field, never a value.
    if not isinstance(cfg, dict):
        print(
            "error: NEUTRALITY_TERMS must be a JSON object "
            '({"substring": [...], "word": [...], "allow_phrases": [...]}).',
            file=sys.stderr,
        )
        raise SystemExit(2)
    fields: dict[str, tuple[str, ...]] = {}
    for key in ("substring", "word", "allow_phrases"):
        value = cfg.get(key, [])
        if not isinstance(value, list) or not all(isinstance(v, str) and v for v in value):
            print(f"error: NEUTRALITY_TERMS field {key!r} must be a list of non-empty strings.",
                  file=sys.stderr)
            raise SystemExit(2)
        fields[key] = tuple(value)
    substring, word = fields["substring"], fields["word"]
    allow = fields["allow_phrases"]  # kept verbatim: matching is case-insensitive, on the original line
    if not substring and not word:
        print("error: NEUTRALITY_TERMS carries no terms.", file=sys.stderr)
        raise SystemExit(2)
    parts = [re.escape(t) for t in substring]
    parts += [r"\b" + re.escape(t) + r"\b" for t in word]
    return re.compile("|".join(parts), re.IGNORECASE), allow


def _line_offenders(line: str, pattern: re.Pattern[str], allow: tuple[str, ...]) -> list[str]:
    """Return reserved-vocabulary hits in *line* that are NOT inside an allow-phrase span.

    Each allow-phrase match creates a character span [start, end) over the
    line itself.  A vocabulary hit is exempt only when its entire span falls
    inside one of those allow-phrase spans.  Two occurrences of the same term on
    one line are therefore handled correctly: one inside a phrase → exempt, one
    outside → flagged.  The spans are found on the original string, never a
    lowered copy: lowering can change a line's length (U+0130 becomes two
    characters) and shift every later offset (evidencebook#1290, imported from
    capsule-engine's scanner).
    """
    # Overlapping phrase matches are included by the lookahead.
    allow_spans = [
        (m.start(), m.start() + len(m.group(1)))
        for phrase in allow
        if phrase
        for m in re.finditer("(?=(" + re.escape(phrase) + "))", line, re.IGNORECASE)
    ]

    hits: list[str] = []
    for m in pattern.finditer(line):
        ms, me = m.start(), m.end()
        # Exempt only if this hit's span is fully contained within an allow span.
        if any(s <= ms and me <= e for s, e in allow_spans):
            continue
        hits.append(m.group(0))
    return hits


def _git_tracked_files(root: Path) -> list[Path] | None:
    """Every tracked path, exactly. ``-z`` separates names with NUL and never
    quotes them: without it, a name holding a non-ASCII character, a newline
    or a quote comes back quoted, names no file, and would be skipped."""
    r = subprocess.run(["git", "ls-files", "-z"], cwd=root, capture_output=True)
    if r.returncode != 0:
        return None
    return [root / os.fsdecode(f) for f in r.stdout.split(b"\0") if f]


def _read_regular_file(root: Path, path: Path) -> str | None:
    """The text of *path* when it is safe to read, else ``None``.

    Safe means: no component from *root* down to *path* is a symbolic link, the
    resolved path is inside the resolved *root*, and it is a regular file. The
    file is opened without following a link at its last component, and checked
    again after opening, so a link swapped in after the checks is not followed
    either. A file that cannot be opened (deleted mid-scan, a permission race)
    is skipped the same way.
    """
    try:
        rel = path.relative_to(root)
    except ValueError:
        return None
    current = root
    for part in rel.parts:
        current = current / part
        if current.is_symlink():
            return None
    try:
        if not path.resolve().is_relative_to(root.resolve()):
            return None
        if not stat.S_ISREG(path.lstat().st_mode):
            return None
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0))
    except OSError:
        return None
    try:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            return None
        with os.fdopen(fd, "rb") as fh:
            fd = -1
            return fh.read().decode("utf-8", errors="replace")
    except OSError:
        return None
    finally:
        if fd >= 0:
            os.close(fd)


def _reveal_matches() -> bool:
    """Whether matched terms may be printed. Redaction is the default.

    The reserved list is withheld from this repository so that it is not
    public; echoing a matched term into a public build log republishes it, and
    Actions masks only the whole ``NEUTRALITY_TERMS`` value, not the terms this
    script parses out of it. Even ``path:line`` describes text the submitter
    wrote, so one candidate per line would turn the log into an oracle: the
    redacted verdict carries nothing that varies with the input.

    Under GitHub Actions (``GITHUB_ACTIONS`` is ``true``) the opt-in is refused
    whatever ``NEUTRALITY_REVEAL`` says. A pull request runs its own copy of
    .github/workflows/neutrality-skills.yml but the base commit's scanner, so a pull
    request that changed the workflow's ``"false"`` pin would otherwise make
    this scanner print terms. Today the workflow's scan step also discards
    this scanner's stdout and stderr, so a changed pin alone reaches no log;
    this guard keeps the scanner itself safe for any run with
    ``GITHUB_ACTIONS=true`` (which GitHub sets on every Actions run) whose
    output is kept, such as a changed capture or another workflow or step.
    The opt-in is meant for a local run only.
    """
    if os.environ.get("GITHUB_ACTIONS", "").strip().lower() == "true":
        return False
    return os.environ.get("NEUTRALITY_REVEAL", "").strip().lower() in (
        "1", "true", "yes", "on",
    )


def scan(
    root: Path,
    pattern: re.Pattern[str],
    allow: tuple[str, ...],
    reveal: bool | None = None,
) -> list[str]:
    """Offenders under *root*: ``path:line: 'term'`` per hit when *reveal*,
    else ``path:line: N reserved term(s) (redacted)`` per line. ``main`` prints
    neither form unless revealing; the redacted form only counts offenders."""
    if reveal is None:
        reveal = _reveal_matches()
    tracked = _git_tracked_files(root)
    candidates: list[Path] = tracked if tracked is not None else sorted(root.rglob("*"))
    offenders: list[str] = []
    for path in candidates:
        path = Path(path)
        if path.suffix.lower() not in SCAN_SUFFIXES and path.name not in SCAN_NAMES:
            continue
        if ".git/" in str(path):
            continue
        text = _read_regular_file(root, path)
        if text is None:
            continue
        rel = path.relative_to(root)
        for i, line in enumerate(text.splitlines(), 1):
            hits = _line_offenders(line, pattern, allow)
            if not hits:
                continue
            if reveal:
                offenders.extend(f"{rel}:{i}: {tok!r}" for tok in hits)
            else:
                n = len(hits)
                offenders.append(f"{rel}:{i}: {n} reserved term{'' if n == 1 else 's'} (redacted)")
    return offenders


#: The one line a non-revealing failing run prints. It must not vary with the input.
WITHHELD_VERDICT = (
    "NEUTRALITY VIOLATION: reserved vocabulary present. Details are withheld; to "
    "see where, run the trusted scanner locally (this repository's main, or a "
    "pull request's base commit; never an untrusted pull request's own copy) "
    "with the term list and NEUTRALITY_REVEAL=1, which is refused when "
    "GITHUB_ACTIONS=true."
)


def _run_self_tests() -> None:
    """Two-occurrence test: span-based allow-phrase exemption.

    One occurrence of the term inside the allow-phrase span → exempt.
    One occurrence outside → flagged.  Both on the same line.
    """
    errors: list[str] = []
    pattern = re.compile(r"reserved", re.IGNORECASE)
    allow: tuple[str, ...] = ("use of reserved keyword",)

    # Occurrence entirely outside any allow-phrase → must be flagged.
    line1 = "reserved word found here"
    hits1 = _line_offenders(line1, pattern, allow)
    if hits1 != ["reserved"]:
        errors.append(
            f"two-occurrence test 1 failed: expected ['reserved'], got {hits1!r}"
        )

    # Occurrence inside the allow-phrase → must be exempt.
    line2 = "see use of reserved keyword in docs"
    hits2 = _line_offenders(line2, pattern, allow)
    if hits2 != []:
        errors.append(
            f"two-occurrence test 2 failed: expected [], got {hits2!r}"
        )

    # Two occurrences on the same line: one inside the phrase (exempt), one outside (flagged).
    line3 = "reserved is bad but use of reserved keyword is documented"
    hits3 = _line_offenders(line3, pattern, allow)
    if len(hits3) != 1 or hits3[0].lower() != "reserved":
        errors.append(
            f"two-occurrence test 3 failed: expected exactly one 'reserved', got {hits3!r}"
        )

    # Redaction is the default: with NEUTRALITY_REVEAL unset, a hit yields the
    # one constant verdict and never the term. The stand-in term is made up.
    term = "zzplaceholderterm"
    saved = {k: os.environ.pop(k, None)
             for k in ("NEUTRALITY_REVEAL", "NEUTRALITY_TERMS", "GITHUB_ACTIONS")}
    try:
        os.environ["NEUTRALITY_TERMS"] = json.dumps({"substring": [term]})
        with tempfile.TemporaryDirectory() as td:
            (Path(td) / "doc.md").write_text(f"clean\n{term} here\n", encoding="utf-8")
            buf = io.StringIO()
            with contextlib.redirect_stdout(buf):
                rc = main([td])
        if rc != 1 or buf.getvalue() != WITHHELD_VERDICT + "\n":
            errors.append(f"redaction-default test failed: rc={rc}, output={buf.getvalue()!r}")

        # Under GitHub Actions no value opts in; outside it the truthy values do.
        for reveal_value, actions, expected in (
            ("", "", False), ("0", "", False), ("false", "", False),
            ("1", "", True), ("true", "", True), ("YES", "", True), ("1", "false", True),
            ("1", "true", False), ("on", "TRUE", False), ("1", " true ", False),
            ("", "true", False),
        ):
            for k, v in (("NEUTRALITY_REVEAL", reveal_value), ("GITHUB_ACTIONS", actions)):
                if v:
                    os.environ[k] = v
                else:
                    os.environ.pop(k, None)
            if _reveal_matches() is not expected:
                errors.append(
                    f"reveal-env test failed: NEUTRALITY_REVEAL={reveal_value!r} "
                    f"GITHUB_ACTIONS={actions!r} should be {expected}"
                )
    finally:
        for k, v in saved.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v

    # The whole output of a real run, as a child process like CI's: under
    # GitHub Actions the opt-in is refused, so a hit prints only the constant
    # verdict on stdout and nothing on stderr; outside it, the local opt-in
    # still shows path:line and the term. The child gets the stand-in term
    # list, never one inherited from the caller's environment.
    child_env = {k: v for k, v in os.environ.items()
                 if k not in ("NEUTRALITY_REVEAL", "NEUTRALITY_TERMS", "GITHUB_ACTIONS")}
    child_env["NEUTRALITY_TERMS"] = json.dumps({"substring": [term]})
    child_env["NEUTRALITY_REVEAL"] = "1"
    with tempfile.TemporaryDirectory() as td:
        (Path(td) / "doc.md").write_text(f"clean\n{term} here\n", encoding="utf-8")
        for actions in ("true", None):
            env = dict(child_env)
            if actions is not None:
                env["GITHUB_ACTIONS"] = actions
            r = subprocess.run(
                [sys.executable, "-I", str(Path(__file__).resolve()), td],
                env=env, capture_output=True, text=True, check=False,
            )
            if actions is not None:
                if (r.returncode, r.stdout, r.stderr) != (1, WITHHELD_VERDICT + "\n", ""):
                    errors.append(
                        f"Actions-refusal test failed: expected exit 1, the verdict and "
                        f"empty stderr, got {r.returncode} {r.stdout!r} {r.stderr!r}"
                    )
            elif r.returncode != 1 or f"doc.md:2: '{term}'" not in r.stdout:
                errors.append(
                    f"local opt-in test failed: expected exit 1 and doc.md:2 with the "
                    f"term, got {r.returncode} {r.stdout!r} {r.stderr!r}"
                )

    if errors:
        print("NEUTRALITY SELF-TEST FAILURES:")
        for e in errors:
            print(f"  {e}")
        raise SystemExit(1)

    print("neutrality self-test: OK (span-based allow-phrase exemption; redacted by "
          "default; reveal refused under GitHub Actions)")


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv

    if argv and argv[0] == "--self-test":
        _run_self_tests()
        return 0

    root = Path(argv[0]) if argv else Path(".")
    if root.is_symlink():
        # Every check below the root compares against the root itself, so a
        # linked root would let the scan read the link's target.
        print("error: the scan root must not be a symbolic link.", file=sys.stderr)
        return 2
    pattern, allow = _load_config()
    reveal = _reveal_matches()
    offenders = scan(root, pattern, allow, reveal=reveal)
    if offenders:
        if not reveal:
            print(WITHHELD_VERDICT)
            return 1
        print(f"NEUTRALITY VIOLATION: reserved vocabulary present ({len(offenders)} hit(s)):")
        for o in offenders:
            print(f"  {o}")
        print("\nThis public repo must carry none of the reserved vocabulary. "
              "Remove the flagged content.")
        return 1
    print("OK: no reserved vocabulary found.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
