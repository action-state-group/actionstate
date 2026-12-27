"""The judge pin's input, built in one place for judge/run_daily.py (which seals
it) and judge/rollup_day.py (which recomputes it to scope the rollup).

`capsulectl judge pin` hashes model id, prompt digest, axes digest and the flat
sampling_params map. A pin must also move when anything that changes a verdict
moves, so two more digests and the confidence threshold ride in sampling_params
(string and integer values are what `judge pin` accepts there):

  - pack_source_digest: the compiled contract's digest of its whole pack source
    (compiler/pack_compile.py:source_digest). Every criterion edit and every switch
    flip (out_of_scope_verdict, done_in_full_refusal_aware, a claim_when_on
    rewording) changes it.
  - instruction_template_digest: the digest of what the judge command sends to
    its model besides the clause wording and the evidence values -- for
    judge/judges/jev_judge.py the instruction template, options and state layout
    (sample builder, state() function, airline_facts extractors) -- as the judge
    command itself reports it (`{"describe": true}` on stdin ->
    `{"instruction_template_digest": ...}`).
    judge-prompt.md is pinned too, but a judge that builds its instructions in code
    is pinned by what it sends, not by a file it may never read.
  - min_confidence_micros: the compiled judge.min_confidence, scaled to an integer
    (`judge pin` refuses floats), when set.

A judge that runs a harness names it too: judge/judges/goose_judge.py describes
goose_version, goose_provider and goose_model, and they ride in sampling_params beside
the instruction digest, so the pin (and the Result's `x-judge-pin.pin`, which carries
this input) names the Goose version, provider and model that judged. All three or none,
each a non-empty string, and the caller's judge model id must be the one the judge
answers under ("goose:<provider>:<model>"). A judge that describes none of them pins
exactly as before.
"""
import json
import shlex
import subprocess

from capsulectl_calls import EvidenceUnavailable, sha256_file

DEFAULT_JUDGE_TIMEOUT = 600


def describe_judge(cmd, timeout=DEFAULT_JUDGE_TIMEOUT):
    """Ask the judge command which instruction template it sends, and anything else it pins (a
    harness's version, provider and model). Returns its description, a dict holding at least a
    64-character instruction_template_digest. Refuses (fails closed) when the command cannot say:
    a judge whose instructions cannot be pinned is not a pinned judge."""
    try:
        proc = subprocess.run(shlex.split(cmd), input=json.dumps({"describe": True}),
                              capture_output=True, text=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        raise EvidenceUnavailable(f"judge did not describe itself within {timeout}s")
    except OSError as e:
        raise EvidenceUnavailable(f"judge command could not run: {e}")
    if proc.returncode != 0:
        raise EvidenceUnavailable(f"judge describe exited {proc.returncode}: {proc.stderr.strip()}")
    try:
        described = json.loads(proc.stdout)
        digest = described["instruction_template_digest"]
    except (json.JSONDecodeError, KeyError, TypeError):
        raise EvidenceUnavailable(f"judge did not report an instruction_template_digest: {proc.stdout[:200]!r}")
    if not isinstance(digest, str) or len(digest) != 64:
        raise EvidenceUnavailable(f"judge reported a malformed instruction_template_digest: {digest!r}")
    return described


def template_of(described):
    """The instruction template object a judge's description publishes, or None: a bare digest (pin_input takes
    one) and a judge that publishes no object have none."""
    template = described.get("instruction_template") if isinstance(described, dict) else None
    return template if isinstance(template, dict) else None


def min_confidence_micros(spec):
    value = (spec.get("judge") or {}).get("min_confidence")
    if value is None:
        return None
    return int(round(value * 1_000_000))


HARNESS_KEYS = ("goose_version", "goose_provider", "goose_model")
# Goose's ACP providers never send this model name to the agent: it means "keep the agent's own".
UNPINNED_MODEL_NAMES = ("current",)


def harness_pin(described, judge_model_id):
    """The harness fields a judge's description pins ({} for a judge that reports none), checked:
    all three or none, non-empty strings, a real model name, and the caller's model id and the
    judge's own `pinned_model` both "goose:<provider>:<model>"."""
    if isinstance(described, str):
        described = {}
    named = {k: described[k] for k in HARNESS_KEYS if k in described}
    if not named:
        if isinstance(judge_model_id, str) and judge_model_id.startswith("goose:"):
            raise EvidenceUnavailable(f"judge model id {judge_model_id!r} names Goose, but the judge describes no "
                                      f"Goose version, provider and model to pin")
        return {}
    if set(named) != set(HARNESS_KEYS) or not all(isinstance(v, str) and v.strip() for v in named.values()):
        raise EvidenceUnavailable(f"judge describes an incomplete Goose pin {named!r}: it needs all of {list(HARNESS_KEYS)}")
    if named["goose_model"] in UNPINNED_MODEL_NAMES:
        raise EvidenceUnavailable(f"goose_model {named['goose_model']!r} does not name a model")
    want = f"goose:{named['goose_provider']}:{named['goose_model']}"
    if judge_model_id != want or described.get("pinned_model") != want:
        raise EvidenceUnavailable(f"judge model id {judge_model_id!r} and the judge's own {described.get('pinned_model')!r} "
                                  f"must both be {want!r}, the model the Goose judge answers under")
    return named


def pin_input(spec, root, judge_model_id, described):
    """The exact JSON `capsulectl judge pin` is given. Pure apart from hashing the
    prompt and axes files the spec names. `described` is describe_judge()'s result (or a
    bare instruction_template_digest, for a judge that pins nothing else)."""
    digest = described if isinstance(described, str) else described["instruction_template_digest"]
    harness = harness_pin(described, judge_model_id)
    sampling = dict(spec["judge"].get("sampling_params") or {})
    reserved = ({"pack_source_digest", "instruction_template_digest", "min_confidence_micros"} | set(HARNESS_KEYS)) & set(sampling)
    if reserved:
        raise EvidenceUnavailable(f"judge.sampling_params uses reserved key(s) {sorted(reserved)!r}")
    if spec.get("pack_source_digest"):
        sampling["pack_source_digest"] = spec["pack_source_digest"]
    sampling["instruction_template_digest"] = digest
    sampling.update(harness)
    micros = min_confidence_micros(spec)
    if micros is not None:
        sampling["min_confidence_micros"] = micros
    return {"model_id": judge_model_id,
            "prompt_digest": sha256_file(root / spec["judge"]["prompt"]),
            "axes_digest": sha256_file(root / spec["judge"]["axes"]),
            "sampling_params": sampling}
