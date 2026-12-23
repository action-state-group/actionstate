"""Thin helpers the two exercise scripts share: call capsulectl, read its JSON."""

import concurrent.futures
import datetime
import hashlib
import json
import os
import pathlib
import re
import subprocess
import tempfile
import threading

_FRACTIONAL_SECONDS = re.compile(r"\.(\d+)")


def parse_rfc3339(timestamp):
    """capsulectl stamps appended_at with Go's RFC3339Nano, which trims trailing
    zeros from the fractional seconds -- so the digit count varies record to
    record (".39222" as readily as ".781403"). Python's fromisoformat before 3.11
    only accepts exactly 0, 3 or 6 fractional digits and raises on anything else
    (seen in practice: a Close capsule's real wall-clock append time, 5 digits,
    crashed a second daily-judge-and-close run that lists every published capsule
    including it). Pad or truncate to 6 digits so any valid RFC3339 timestamp
    parses, whatever the producer trimmed."""
    ts = timestamp.replace("Z", "+00:00")
    m = _FRACTIONAL_SECONDS.search(ts)
    if m:
        frac = (m.group(1) + "000000")[:6]
        ts = ts[:m.start()] + "." + frac + ts[m.end():]
    return datetime.datetime.fromisoformat(ts)


class EvidenceUnavailable(Exception):
    """A consequential step produced no record. The run stops at this step."""


class CapsuleDoesNotVerify(EvidenceUnavailable):
    """`capsulectl verify` refused one capsule: its signature or identity does not check out."""


class UntrustedSigner(EvidenceUnavailable):
    """One capsule's signature is not refused, but its signer is not among the
    reader's trusted keys (or the profile has none): trust was not established,
    which is not evidence of tampering."""


# What capsulectl prints when trust, not the signature, is what failed:
# capsule-cli cli/command.go (record shape, SafeError for ErrUntrustedSigner),
# cli/verify_capsule.go (bare shape), and both shapes' "no trusted key" report.
_UNTRUSTED_TEXT = ("not authorized by the profile trusted_keys", "not among the profile's trusted keys")
_NO_TRUSTED_KEY = "not_performed: no trusted key"
# What it prints when it refused the capsule: the bare shape's error line, and the
# record shape's `"...": "failed"` check member on stdout.
_REFUSED = "capsule verification failed"
# capsulectl prints compact JSON ("producer_signature":"failed: ..."), so the
# space after the colon is optional. A bare capsule that carries no signature
# says `"producer_signature":"absent` and exits 3: it is not authenticated.
_FAILED_CHECK = re.compile(r'":\s*"failed')
_ABSENT_SIGNATURE = re.compile(r'"producer_signature":\s*"absent')


# The verbs the core capsulectl answers itself, whatever log the profile keeps (`cll`, `disclose` and the `book` and
# `judge` verbs are the profile's log owner's, a plugin's, and keep theirs). Every capsulectl start discovers and handshakes each plugin on
# its roots, about 0.1 s of a call that otherwise takes 0.01 s, and a report makes thousands of these calls
# (evidencebook#1992, #1993), so they run with no plugin roots.
CORE_VERBS = frozenset({"get", "verify"})
_NO_PLUGINS = []
_LOCK = threading.Lock()  # run() is called from the case readers' threads


def _no_plugin_root():
    """An empty folder, made once per process, that CAPSULECTL_PLUGIN_ROOTS can name: it replaces both
    default roots, so nothing is discovered."""
    with _LOCK:
        if not _NO_PLUGINS:
            _NO_PLUGINS.append(tempfile.TemporaryDirectory(prefix="no-plugins-"))
        return _NO_PLUGINS[0].name


def _env_for(args):
    """The environment one capsulectl call starts in: no plugin roots for a core verb, the caller's otherwise (None)."""
    return dict(os.environ, CAPSULECTL_PLUGIN_ROOTS=_no_plugin_root()) if args and args[0] in CORE_VERBS else None


def run(capsulectl, *args, check=True):
    """Run one capsulectl verb and return its JSON result (or None)."""
    env = _env_for(args)
    proc = subprocess.run([capsulectl, *args], capture_output=True, text=True, env=env)
    if check and proc.returncode != 0:
        raise EvidenceUnavailable(f"capsulectl {args[0]} exited {proc.returncode}: {proc.stderr.strip()}")
    out = proc.stdout.strip()
    return json.loads(out) if out else None


def sha256_file(path):
    return hashlib.sha256(pathlib.Path(path).read_bytes()).hexdigest()


def case_books(capsulectl, profile):
    """The case books on a profile's case shelf (`book case list`), [] when it has none (the verb's own
    `{"cases": []}`). Any error, such as a store that cannot be opened, raises EvidenceUnavailable: it is
    never read as an empty shelf, which would let a run report a day with no cases."""
    listed = run(capsulectl, "book", "case", "list", "--profile", profile)
    if not isinstance(listed, dict) or not isinstance(listed.get("cases"), list):
        raise EvidenceUnavailable(f"capsulectl book case list: no cases array in its answer {listed!r}")
    return listed["cases"]


def list_capsules(capsulectl, profile):
    """Every log entry that records a capsule, in log order, paging through."""
    entries, after = [], 0
    while True:
        page = run(capsulectl, "cll", "list", "--profile", profile, "--after", str(after), "--limit", "1000")
        batch = page.get("entries") or []
        if not batch:
            return entries
        entries.extend(batch)
        after = page["next_after"]


def payload(capsulectl, profile, capsule_id):
    """The decoded payload of one stored capsule (readable `get`)."""
    record = run(capsulectl, "get", "--profile", profile, "--capsule-id", capsule_id)
    for artifact in record.get("artifacts") or []:
        if artifact.get("name") == "payload":
            return artifact.get("content")
    return None


# How many `get` processes read a list of capsules at once (run_weekly.OWN_READ_WORKERS, case_shelf.READ_WORKERS).
READ_WORKERS = 8


def payloads(capsulectl, profile, capsule_ids):
    """`payload` of each capsule, in the given order, read READ_WORKERS at a time (evidencebook#2710): a `get`
    only reads, so concurrent reads change nothing. A failed read is raised, the earliest in list order when several
    fail, and no read starts after a failure."""
    stop = threading.Event()

    def read(capsule_id):
        if stop.is_set():
            return None
        try:
            return payload(capsulectl, profile, capsule_id)
        except BaseException:
            stop.set()
            raise

    with concurrent.futures.ThreadPoolExecutor(max_workers=READ_WORKERS) as pool:
        return list(pool.map(read, capsule_ids))


def provenance_mode_of(capsulectl, profile, capsule_id):
    """The `provenance_mode.mode` a stored capsule states ("backfilled", "contemporaneous"), or None
    when it states none or cannot be read: never a guess."""
    try:
        record = run(capsulectl, "get", "--profile", profile, "--capsule-id", capsule_id)
    except EvidenceUnavailable:
        return None
    mode = ((record or {}).get("capsule") or {}).get("provenance_mode")
    return mode.get("mode") if isinstance(mode, dict) else None


def verify(capsulectl, profile, capsule_id, workdir):
    """Authenticate one stored capsule before acting on it: get --raw, then verify."""
    path = pathlib.Path(workdir) / f"{capsule_id}.json"
    if not path.exists():
        run(capsulectl, "get", "--profile", profile, "--capsule-id", capsule_id, "--raw", "--output", str(path))
    verify_file(capsulectl, profile, path, capsule_id)


def verify_file(capsulectl, profile, path, label):
    """Verify one capsule file (a record or a bare capsule) under the profile's
    trusted keys. Raises CapsuleDoesNotVerify, UntrustedSigner or, when
    capsulectl gave no verdict at all, EvidenceUnavailable."""
    result = subprocess.run([capsulectl, "verify", "--profile", profile, "--capsule", str(path)], capture_output=True, text=True,
                            env=_env_for(("verify",)))
    if result.returncode != 0:
        said = result.stderr.strip()
        # Untrusted first: the bare shape's "key_id is not among the trusted keys"
        # message also starts with "capsule verification failed".
        if any(t in said or t in result.stdout for t in _UNTRUSTED_TEXT) or _NO_TRUSTED_KEY in result.stdout:
            raise UntrustedSigner(f"capsule {label}: signer not in the trusted keys: {said}")
        if _REFUSED in said or _FAILED_CHECK.search(result.stdout) or _ABSENT_SIGNATURE.search(result.stdout):
            raise CapsuleDoesNotVerify(f"capsule {label} does not verify: {said}")
        # No verdict: a killed process, a bad profile, a capsulectl that could not
        # run. That is a tool failure for the whole run, never a finding about this capsule.
        raise EvidenceUnavailable(f"capsulectl verify gave no verdict for {label} "
                                  f"(exit {result.returncode}): {said}")


def committed_on(entry, day):
    return parse_rfc3339(entry["appended_at"]).date() == day


AGENT_MODEL_PATTERN = re.compile(r"[A-Za-z0-9._-]+")


def check_agent_model(model):
    """The one check on a case's agent_model, shared by the writer
    (examples/quickstart/tau2_reader.py, at seal time) and every reader (case_id_of).
    The model goes into the case id, the ActionID and, via the case id, file
    names (per-case results), so it is restricted to
    [A-Za-z0-9._-]+: no ':' (the case id's own separator) and no '/' (a path
    separator). Real ids such as Bedrock's `...-v1:0` or `openai/gpt-4.1` are
    refused rather than sealed in a form every reader would later refuse: the
    book is append-only. Returns the model; raises ValueError otherwise."""
    if not isinstance(model, str) or not AGENT_MODEL_PATTERN.fullmatch(model):
        raise ValueError(f"case agent_model must match [A-Za-z0-9._-]+ (no ':' or '/'), got {model!r}")
    return model


CASE_KEYS = ("benchmark", "domain", "task_id", "trial")


def case_id_of(case):
    """The one case_id convention every reader of a sealed tau2 case shares
    (judge/run_daily.py, judge/rollup_day.py's per-case output filenames,
    judge/report_spec.py's own case rows) -- examples/quickstart/tau2_reader.py's own
    `case` block shape (benchmark/domain/task_id/trial, plus agent_model when
    sealed with --case-model), never redefined per-caller."""
    if not isinstance(case, dict):
        raise ValueError(f"case block must be an object, got {type(case).__name__}")
    missing = [key for key in CASE_KEYS if key not in case]
    if missing:  # a case block another writer sealed: named here, never a KeyError that stops a whole report
        raise ValueError(f"case block has no {' or '.join(missing)}; a case id needs {', '.join(CASE_KEYS[:-1])} "
                         f"and {CASE_KEYS[-1]}")
    model = case.get("agent_model")
    if model is not None:  # examples/quickstart/tau2_reader.py rows --case-model: one agent's run of a task+trial
        check_agent_model(model)
        return f"{case['benchmark']}:{case['domain']}:{model}:task-{case['task_id']}:trial-{case['trial']}"
    return f"{case['benchmark']}:{case['domain']}:task-{case['task_id']}:trial-{case['trial']}"


def publish(capsulectl, profile, request, workdir, name):
    """Seal one record into the book. The request's Timestamp is fixed by the
    caller, so publishing the same record again returns the same capsule."""
    path = pathlib.Path(workdir) / f"{name}.request.json"
    path.write_text(json.dumps(request, sort_keys=True))
    return run(capsulectl, "publish", "--profile", profile, "--request", str(path))["capsule_id"]


def seal_request(action_id, operator, developer, timestamp, body):
    return {
        "spec_version": "capsule-seal-request/v1",
        "capsule": {"ActionID": action_id, "ActionType": "fyi", "Operator": operator,
                    "Developer": developer, "Timestamp": timestamp},
        "payload": body,
    }
