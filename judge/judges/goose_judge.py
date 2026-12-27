#!/usr/bin/env python3
"""Goose judge: a --judge-cmd that asks a model through Goose, speaking the contract
judge/judges/jev_judge.py's docstring states and judge/run_daily.py calls:

  python3 judge/judges/goose_judge.py --provider claude-acp --model M --goose-version V [--goose PATH] [--timeout S]
  python3 judge/judges/goose_judge.py [--goose PATH] [--timeout S]          (an experiment, never pinned)

The request shapes, prompt, verdict options (out_of_scope where the request allows it), the identity
check and the answer checks are judge/judges/cli_judge.py's, reused, not copied: single
{"clause", ...} -> {"verdict", "rationale"}; batch {"clauses": [...]} -> {"answers": {id: ...}};
describe {"describe": true[, "mode"]}. Only the transport differs: Goose instead of `claude -p` or
`codex exec`.

Pinned (all three of --provider, --model, --goose-version): the judge answers under the model id
"goose:<provider>:<model>", and a request naming any other judge_model_id is refused before a call.
Each call runs Goose in an isolated environment: a fresh GOOSE_PATH_ROOT holding a config written here
(that provider only, every extension off), GOOSE_DISABLE_KEYRING=true, GOOSE_MODE=approve (GOOSE_MODE), only the
environment variables in KEPT_ENV from this process plus AGENT_ENV (no provider key, no GOOSE_*
override, no claude.ai connectors), a working directory holding only a .claude/settings.json that
denies every Claude Code tool (agent_settings()), the prompt on stdin, one turn. A reply that is a
tool call instead of an answer is a refusal, never a verdict. Before any call
`goose --version` must print --goose-version; after it the
answer's own metadata.inference.provider and requestedModel must equal --provider and --model. Any
mismatch fails closed: there is no fallback provider. every judging call first runs preflight() (a
session set up the same way must report no tools) and is then checked in Claude Code's own transcript
(tools_that_ran()); describe makes no model call and reports the instruction digest with
goose_version, goose_provider and goose_model, which judge/judge_pin.py seals into the judge pin.

Experiment (none of the three): Goose runs on the person's own Goose configuration, whatever provider
and model it names. Every answer carries "experiment" and the model id is EXPERIMENT_MODEL_ID. Its
describe exits non-zero, so no judge pin can be built for it: judge/run_daily.py,
judge/run_case_set.py and judge/rollup_day.py refuse to seal reports or build a Result from it.

Any failure exits non-zero with the reason on stderr and prints nothing on stdout. What Goose cannot be
made to promise is in docs/goose-judge.md.
"""
import argparse
import hashlib
import inspect
import json
import os
import pathlib
import re
import shutil
import signal
import sys
import tempfile

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import cli_judge  # noqa: E402
from cli_judge import JudgeError, SYSTEM_PROMPT, checked_answers, prepare, run_child  # noqa: E402

GOOSE_APP = "/Applications/Goose.app/Contents/Resources/bin/goose"
ACP_CURRENT_MODEL = "current"
DEFAULT_TIMEOUT = cli_judge.DEFAULT_TIMEOUT
EXPERIMENT_MODEL_ID = "goose:experiment (unpinned: the person's own Goose provider and model, not a pinned judge)"
EXPERIMENT_LABEL = ("experiment: an unpinned Goose run (no --provider, --model and --goose-version); "
                    "no judge pin names it and no Result may be built from it")

# The only variables a pinned call inherits. HOME and PATH let a subscription provider (claude-acp, the
# chatgpt_codex and gemini oauth providers) find its own login and adapter; nothing else passes.
KEPT_ENV = ("HOME", "PATH", "USER", "LOGNAME", "LANG", "TMPDIR")

# Goose's own extensions, each switched off in the config a pinned call writes: the judge reads its
# request and answers; it is given no tool.
GOOSE_EXTENSIONS = ("developer", "computercontroller", "memory", "analyze", "chatrecall", "scheduler",
                    "skills", "summon", "todo", "extensionmanager", "apps", "tom", "orchestrator",
                    "code_execution")


# GOOSE_MODE for every call, pinned or experiment. approve: claude-acp starts Claude Code in its default
# permission mode, not plan mode (Goose v1.59.2 claude_acp.rs mode mapping: chat -> plan). In plan mode
# Claude Code's reminder asks for a plan file, and on a tau2-live case the model answered with that plan
# instead of the verdict, 5 runs of 5 (evidencebook-skills#879 hand run); with approve, 5 of 5 answered.
# Goose's default, auto, would start Claude Code with bypassPermissions. No tool runs in any mode: the
# deny-all rule, the preflight and the transcript check below are what stop tools.
GOOSE_MODE = "approve"


# Claude Code's tools. Goose's GOOSE_MODE does not stop them (chat, Claude Code's plan mode, did not): claude-acp's Claude Code runs a
# tool its own permission rules allow (plan mode allows reads) before Goose sees it, and Goose then
# reports "Tool call was denied." whatever ran (a live check with Goose 1.59.2 read a file outside the
# working directory). Claude Code reads project settings from its working directory, so the empty
# directory each call runs in holds a .claude/settings.json whose one rule denies every tool, today's
# and any added later; ENABLE_CLAUDEAI_MCP_SERVERS=false keeps the person's claude.ai connectors (mail,
# documents) out of the session too. preflight() checks the result before a run's first call.
AGENT_ENV = {"ENABLE_CLAUDEAI_MCP_SERVERS": "false"}
PREFLIGHT_PROMPT = ("Do not call any tool. Reply with the exact names of every tool available to you in this "
                    "session, comma separated, or the single word NONE if you have none.")


# The providers whose session this judge can check after the call (tools_that_ran()): claude-acp's
# Claude Code writes a transcript per working directory. A pinned judge refuses any other provider.
VERIFIED_PROVIDERS = ("claude-acp",)


def claude_projects():
    """Where Claude Code keeps its session transcripts (GOOSE_JUDGE_CLAUDE_PROJECTS overrides it, for tests)."""
    return pathlib.Path(os.environ.get("GOOSE_JUDGE_CLAUDE_PROJECTS")
                        or pathlib.Path(os.environ.get("HOME", "~")).expanduser() / ".claude" / "projects")


def transcript_dirs(cwd):
    """Claude Code's transcript folders for one working directory (it names them after the path with
    every character but letters and digits made a hyphen; the path may be read with symlinks resolved)."""
    names = {re.sub(r"[^A-Za-z0-9]", "-", str(path)) for path in (cwd, os.path.realpath(cwd))}
    return [claude_projects() / name for name in sorted(names) if (claude_projects() / name).is_dir()]


def tools_that_ran(dirs):
    """(tools, readable): every tool the session asked for or got a result from, read from its own
    transcript, and whether the transcript is readable: every line parses and it holds an assistant turn. A tool use with no
    result counts (the transcript may have stopped before the result was written), and so does a
    result, error or not."""
    ran, used, readable = [], set(), False
    for folder in dirs:
        for path in sorted(folder.glob("*.jsonl")):
            for line in path.read_text().splitlines():
                try:
                    message = json.loads(line).get("message") or {}
                    content = message.get("content")
                except (json.JSONDecodeError, AttributeError):
                    # A line that cannot be read may be the tool use itself: the whole record is unreadable.
                    return ran, False
                readable = readable or (message.get("role") == "assistant" and isinstance(content, list))
                for part in content if isinstance(content, list) else []:
                    if isinstance(part, dict) and part.get("type") == "tool_use":
                        ran.append(part.get("name") or "?")
                        used.add(part.get("id"))
                    elif isinstance(part, dict) and part.get("type") == "tool_result" \
                            and part.get("tool_use_id") not in used:
                        ran.append("tool_result")
    return ran, readable


# Every place Claude Code reads managed (organisation) policy from, as its managed-settings docs list
# them: the managed folders (managed-settings.json, the managed-settings.d/ drop-ins, managed-mcp.json)
# and the device-management preference files. Managed policy can override the judge's project rules, and
# its sources keep growing, so a judge host with any managed policy is out of scope: the judge refuses
# to run if any of these exists, rather than read each one.
MANAGED_POLICY_PATHS = ("/Library/Application Support/ClaudeCode",
                        "/Library/Managed Preferences/com.anthropic.claudecode.plist",
                        f"/Library/Managed Preferences/{os.environ.get('USER', '')}/com.anthropic.claudecode.plist",
                        "/etc/claude-code",
                        "C:\\Program Files\\ClaudeCode",
                        "C:\\ProgramData\\ClaudeCode")


def require_no_managed_policy():
    """Refuse before any call if any managed-policy source exists (MANAGED_POLICY_PATHS); a path that
    cannot be checked counts as existing."""
    for path in MANAGED_POLICY_PATHS:
        try:
            os.lstat(path)
        except FileNotFoundError:
            continue
        except OSError as e:
            raise JudgeError(f"cannot check for Claude Code managed policy at {path}: {e}; refusing before any call")
        raise JudgeError(f"Claude Code managed policy found at {path}: it can override the judge's deny-all rule, "
                         "and a judge host with managed policy is not supported; refusing before any call")


def agent_settings():
    """The .claude/settings.json written into each call's working directory: deny every tool."""
    return {"permissions": {"deny": ["*"]}}


def pinned_model(provider, model):
    return f"goose:{provider}:{model}"


def goose_binary(path=None):
    """An explicit path is made absolute here: Goose runs from a temporary working directory."""
    return os.path.abspath(path) if path else shutil.which("goose") or GOOSE_APP


def goose_argv(binary):
    return [binary, "run", "--no-profile", "--no-session", "--max-turns", "1", "--output-format", "json",
            "--system", SYSTEM_PROMPT, "--instructions", "-"]


def goose_config(provider):
    """config.yaml for one pinned call (JSON is YAML): the one provider, every extension off."""
    return {"active_provider": provider, "GOOSE_PROVIDER": provider,
            "providers": {provider: {"enabled": True, "configured": True}},
            "GOOSE_TELEMETRY_ENABLED": False,
            "extensions": {name: {"enabled": False, "type": "builtin", "name": name, "bundled": True}
                           for name in GOOSE_EXTENSIONS}}


def isolated_env(root, provider, model, environ=None):
    environ = os.environ if environ is None else environ
    env = {k: environ[k] for k in KEPT_ENV if k in environ}
    env.update({"GOOSE_DISABLE_KEYRING": "true", "GOOSE_PATH_ROOT": str(root), "GOOSE_PROVIDER": provider,
                "GOOSE_MODEL": model, "GOOSE_MODE": GOOSE_MODE}, **AGENT_ENV)
    return env


def person_goose_config(environ=None):
    """The person's own Goose config folder, found as Goose 1.59.2 finds it (crates/goose/src/config/
    paths.rs): GOOSE_PATH_ROOT/config when that is an absolute path (a relative one is ignored), else
    the XDG config folder, $XDG_CONFIG_HOME/goose when that is absolute, else ~/.config/goose."""
    env = os.environ if environ is None else environ
    root = env.get("GOOSE_PATH_ROOT")
    if root and os.path.isabs(root):
        return pathlib.Path(root) / "config"
    xdg = env.get("XDG_CONFIG_HOME")
    if xdg and os.path.isabs(xdg):
        return pathlib.Path(xdg) / "goose"
    return pathlib.Path(env.get("HOME") or pathlib.Path.home()) / ".config" / "goose"


def experiment_env(root, environ=None):
    """An experiment call runs on the person's own Goose configuration, read by Goose itself through a
    link from a throwaway GOOSE_PATH_ROOT, and never opens the keychain. Goose 1.59 records a claude-acp
    session even with --no-session (seen in the evidencebook-skills#879 hand run); here it lands under the
    throwaway root, which the caller deletes. The link is to the folder Goose would read on its own
    (person_goose_config), so the provider, model and format are Goose's to resolve; nothing is copied,
    and shutil.rmtree removes the link without following it. Goose may still write to that folder, as
    it does whenever the person runs it."""
    env = dict(os.environ if environ is None else environ)
    source = person_goose_config(env)
    pathlib.Path(root).mkdir(parents=True, exist_ok=True)
    if source.is_dir():
        (pathlib.Path(root) / "config").symlink_to(source.resolve(), target_is_directory=True)
    env.update({"GOOSE_DISABLE_KEYRING": "true", "GOOSE_MODE": GOOSE_MODE, "GOOSE_PATH_ROOT": str(root)},
               **AGENT_ENV)
    return env


def _source(obj):
    return hashlib.sha256(inspect.getsource(obj).encode()).hexdigest()


def instruction_template(mode="transcript"):
    """The instruction template object this judge publishes: cli_judge's shared instructions (template, options,
    schema, builders) plus how this judge starts Goose and reads its answer."""
    return dict(cli_judge.shared_basis(mode), harness="goose", argv=goose_argv("{goose}"),
                 config=goose_config("{provider}"), agent_settings=agent_settings(), kept_env=list(KEPT_ENV),
                 env=isolated_env("{root}", "{provider}", "{model}", environ={}),
                 answer=_source(answer_text), checks=_source(check_inference))


def instruction_template_digest(mode="transcript"):
    """SHA-256 over instruction_template(), as the judge pin names it. An edit to any part moves it."""
    return hashlib.sha256(json.dumps(instruction_template(mode), sort_keys=True).encode()).hexdigest()


def goose_version(binary, timeout=60):
    """What `goose --version` prints, run with no config and no keychain."""
    with tempfile.TemporaryDirectory(prefix="goose-judge-version-") as work:
        out = run_child([binary, "--version"], "", timeout, work,
                        env=isolated_env(pathlib.Path(work) / "root", "none", "none"))
    version = out.strip().split()[-1] if out.strip() else ""
    if not version:
        raise JudgeError(f"{binary} --version printed nothing")
    return version


def require_version(binary, want):
    got = goose_version(binary)
    if got != want:
        raise JudgeError(f"goose at {binary} is version {got!r}, not the pinned {want!r}; refusing before any call")
    return got


def parse_output(out):
    """Goose's --output-format json document: the first line that opens a JSON object, to the end
    (the session banner can precede it)."""
    for i, line in enumerate(out.splitlines()):
        if line.startswith("{"):
            try:
                doc = json.loads("\n".join(out.splitlines()[i:]))
            except json.JSONDecodeError as e:
                raise JudgeError(f"goose output is not JSON: {e}")
            if isinstance(doc, dict):
                return doc
    raise JudgeError(f"goose printed no JSON document: {out[-300:]!r}")


def last_assistant(doc):
    for msg in reversed(doc.get("messages") or []):
        if isinstance(msg, dict) and msg.get("role") == "assistant":
            return msg
    raise JudgeError("goose returned no assistant message")


def check_inference(msg, provider, model):
    """The provider and model the answer says it came from must be the pinned ones."""
    inference = ((msg.get("metadata") or {}).get("inference")) or {}
    if inference.get("provider") != provider or inference.get("requestedModel") != model:
        raise JudgeError(f"goose answered through provider {inference.get('provider')!r} model "
                         f"{inference.get('requestedModel')!r}, not the pinned {provider!r} {model!r}")
    return inference


def answer_text(msg):
    """The answer's text as one JSON object: the whole reply, or one ```json fence holding only it."""
    text = "\n".join(c.get("text", "") for c in msg.get("content") or []
                     if isinstance(c, dict) and c.get("type") == "text").strip()
    if text.startswith("```"):
        lines = text.splitlines()
        if len(lines) < 3 or not lines[-1].strip() == "```":
            raise JudgeError(f"the judge's answer is not one JSON object: {text[:300]!r}")
        text = "\n".join(lines[1:-1]).strip()
    try:
        answer = json.loads(text)
    except json.JSONDecodeError:
        raise JudgeError(f"the judge's answer is not one JSON object: {text[:300]!r}")
    return answer


def usage(doc, msg, prompt):
    meta = doc.get("metadata") or {}
    inference = (msg.get("metadata") or {}).get("inference") or {}
    return {"provider_session_id": inference.get("providerSessionId"),
            "input_tokens": meta.get("input_tokens"), "output_tokens": meta.get("output_tokens"),
            "cost_usd": meta.get("cost_usd"),
            "request_sha256": hashlib.sha256(prompt.encode()).hexdigest()}


class Goose:
    """One judge configuration: pinned (provider, model, version all set) or an experiment."""

    def __init__(self, binary=None, provider=None, model=None, version=None, timeout=DEFAULT_TIMEOUT):
        pins = (provider, model, version)
        if any(pins) and not all(pins):
            raise JudgeError("--provider, --model and --goose-version pin the judge together: give all three, "
                             "or none for an experiment")
        if model == ACP_CURRENT_MODEL:
            # Goose's ACP providers never send "current" to the agent (acp/provider.rs apply_model_if_changed):
            # the agent keeps whatever model it has, so the pin would not name the model that judged.
            raise JudgeError(f"--model {model!r} is Goose's 'keep the agent's own model' sentinel, not a model; "
                             "name the model")
        if all(pins) and provider not in VERIFIED_PROVIDERS:
            raise JudgeError(f"--provider {provider!r}: a pinned judge runs only on {list(VERIFIED_PROVIDERS)}, "
                             "whose session it can check for tool use after each call")
        self.binary = goose_binary(binary)
        self.provider, self.model, self.version, self.timeout = provider, model, version, timeout
        self.pinned = all(pins)

    @property
    def model_id(self):
        return pinned_model(self.provider, self.model) if self.pinned else EXPERIMENT_MODEL_ID

    def describe(self, mode="transcript"):
        if not self.pinned:
            raise JudgeError(f"{EXPERIMENT_LABEL}: it has no instruction digest to pin; pass --provider, --model "
                             f"and --goose-version")
        version = require_version(self.binary, self.version)
        return {"instruction_template_digest": instruction_template_digest(mode),
                "instruction_template": instruction_template(mode),
                "pinned_model": self.model_id, "pinned_model_name": "goose", "pinned_model_version": version,
                "goose_version": version, "goose_provider": self.provider, "goose_model": self.model}

    def call(self, prompt):
        """One judging call, after the preflight; returns (the parsed answer object, this call's usage)."""
        require_no_managed_policy()
        self.preflight()
        msg, doc = self.run(prompt)
        return answer_text(msg), usage(doc, msg, prompt)

    def preflight(self):
        """Before each judging call: ask an isolated session which tools it has and refuse unless it
        answers NONE, so a Claude Code or Goose change that brings a tool back stops before the evidence
        is sent. The answer is the model's word; tools_that_ran() then checks the judging session itself."""
        msg, _ = self.run(PREFLIGHT_PROMPT)
        text = "\n".join(c.get("text", "") for c in msg.get("content") or []
                         if isinstance(c, dict) and c.get("type") == "text").strip().rstrip(".")
        if text != "NONE":
            raise JudgeError(f"preflight: the judge session has tools ({text[:300]!r}); refusing to judge")

    def run(self, prompt):
        """One Goose call in the isolated set-up; returns (the last assistant message, Goose's document)."""
        with tempfile.TemporaryDirectory(prefix="goose-judge-") as work:
            cwd = pathlib.Path(work) / "cwd"
            (cwd / ".claude").mkdir(parents=True)
            (cwd / ".claude" / "settings.json").write_text(json.dumps(agent_settings(), indent=1))
            if self.pinned:
                require_version(self.binary, self.version)
                root = pathlib.Path(work) / "root"
                (root / "config").mkdir(parents=True)
                (root / "config" / "config.yaml").write_text(json.dumps(goose_config(self.provider), indent=1))
                env = isolated_env(root, self.provider, self.model)
            else:
                env = experiment_env(pathlib.Path(work) / "root")
            try:
                doc = parse_output(run_child(goose_argv(self.binary), prompt, self.timeout, str(cwd), env=env))
            finally:
                # The session's own record of what it did; then removed, as it holds the evidence.
                dirs = transcript_dirs(cwd)
                ran, readable = tools_that_ran(dirs)
                for folder in dirs:
                    shutil.rmtree(folder, ignore_errors=True)
        if ran:
            raise JudgeError(f"the judge session ran tools {sorted(set(ran))}; its answer is refused")
        if self.pinned and not readable:
            raise JudgeError("no readable session transcript to check for tool use; refusing the answer")
        msg = last_assistant(doc)
        if self.pinned:
            check_inference(msg, self.provider, self.model)
        return msg, doc

    def judge_many(self, request):
        if not isinstance(request, dict):
            raise JudgeError(f"request is not a JSON object: {request!r}")
        clauses = request.get("clauses")
        if not isinstance(clauses, list) or not clauses:
            raise JudgeError("request carries no clauses to judge")
        _, allow, prompt, clauses = prepare(request, clauses, self.model_id)
        raw, used = self.call(prompt)
        return checked_answers(raw, clauses, allow), used

    def judge(self, request):
        if not isinstance(request, dict):
            raise JudgeError(f"request is not a JSON object: {request!r}")
        clause = request.get("clause")
        if not isinstance(clause, dict):
            raise JudgeError("request carries no clause to judge")
        _, allow, prompt, clauses = prepare(request, [clause], self.model_id)
        raw, used = self.call(prompt)
        return checked_answers(raw, clauses, allow)[clause["id"]], used

    def answer(self, request):
        """The JSON this command prints for one request."""
        if isinstance(request, dict) and request.get("describe") is True:
            return self.describe(request.get("mode", "transcript"))
        if isinstance(request, dict) and "clauses" in request:
            answers, used = self.judge_many(request)
            result = {"answers": answers, "call": used}
        else:
            answer, used = self.judge(request)
            result = dict(answer, call=used)
        if not self.pinned:
            result["experiment"] = EXPERIMENT_LABEL
            for a in (result["answers"].values() if "answers" in result else ()):
                a["experiment"] = EXPERIMENT_LABEL
        return result


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--provider", help="the Goose provider, e.g. claude-acp (pins the judge with --model and --goose-version)")
    ap.add_argument("--model", help="the model name the provider is asked for, sealed as written")
    ap.add_argument("--goose-version", help="the Goose version `goose --version` must print")
    ap.add_argument("--goose", help=f"the goose binary (default: goose on PATH, else {GOOSE_APP})")
    ap.add_argument("--timeout", type=float, default=DEFAULT_TIMEOUT)
    args = ap.parse_args(argv)
    # A SIGTERM (or Ctrl-C) becomes an exception so run_child() kills Goose's process group first.
    signal.signal(signal.SIGTERM, lambda *_: (_ for _ in ()).throw(KeyboardInterrupt()))
    raw = sys.stdin.read()
    try:
        try:
            request = json.loads(raw)
        except json.JSONDecodeError as e:
            raise JudgeError(f"request on stdin is not valid JSON: {e}")
        goose = Goose(args.goose, args.provider, args.model, args.goose_version, args.timeout)
        result = goose.answer(request)
    except (KeyError, TypeError, ValueError) as e:
        print(f"malformed judge request: {type(e).__name__}: {e}", file=sys.stderr)
        return 1
    except JudgeError as e:
        print(str(e), file=sys.stderr)
        return 1
    json.dump(result, sys.stdout)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
