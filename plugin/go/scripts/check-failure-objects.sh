#!/usr/bin/env bash
# check-failure-objects.sh [--self-test] -- R4.1 (evidencebook#2452, part of
# evidencebook#2426): every command of the launchers this repository builds
# (capsulectl-actionstate, capsulectl-book, capsulectl-deal) prints, when it
# fails, exactly one JSON object on stdout that validates against the published
# capsule-cli-result/v1 schema and its failure definition.
#
# The approach is capsule-evidence's own check (capsule-evidence PR 1044,
# capsulectl/cli/failure_every_command_test.go), which is a test inside that
# repository's cli package and cannot be imported: the same pinned schema, the
# same two uniform failing inputs per command (a flag no command has, and a
# profile that does not exist), the same "exactly one object, valid as a result
# and as a failure" rule, and the same negative self-tests of the checker.
# Commands are read from each launcher's own `--help` tree, so a new command is
# covered with no edit here.
#
# `capsulectl-actionstate check` and `guard check` answer under capsule-engine's
# `guard check` contract (exit 2, one stderr line; plugin/go/cmd/capsulectl-
# actionstate/main.go) and bypass cli.Run, which --help discovery cannot see:
# they are run from explicit argument vectors, and also fail with the object
# (evidencebook#2447) on stdout, exit 2 and exactly one stderr line, for an
# unknown flag and for a valid command line whose stdin is empty.
#
# `capsulectl-deal canary` (run and watch) is exempt by name, and stays so: it is
# an operator monitor that no agent runs, marked narration-exempt (deal/go/
# internal/deal/canary.go), whose plain stderr line and exit 6 alarm are what
# cron and the GitHub workflows read (docs/CANARY.md). capsule-evidence's own
# R4.1 check accepts the same exemption (cli/narration.go, NarrationExempt);
# the coordinator confirmed keeping it (evidencebook#2447).
#
# The schema is the file served at
# https://agentactioncapsule.org/schemas/capsule-cli-result-v1.json, checked
# against the pinned sha256 before use (R4_SCHEMA=FILE reads a local copy
# instead, and is checked the same way). Needs python3 with `jsonschema`, curl
# (unless R4_SCHEMA is set) and Go. Exit 77: the schema or jsonschema is not
# available (the self-test, run from a Go test, then skips).
set -euo pipefail

SCHEMA_URL=https://agentactioncapsule.org/schemas/capsule-cli-result-v1.json
SCHEMA_SHA256=c03debb950bbde5bee0f271ddbb91e329b0877297dbfec09c49e47387e9694fd

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

sha256() { if command -v sha256sum >/dev/null; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }

python3 -I -c 'import jsonschema, referencing' 2>/dev/null || { echo "check-failure-objects: python3 jsonschema is not installed" >&2; exit 77; }

schema=$work/schema.json
if [ -n "${R4_SCHEMA:-}" ]; then
  cp "$R4_SCHEMA" "$schema"
else
  curl -fsS --connect-timeout 10 --max-time 60 --retry 3 -o "$schema" "$SCHEMA_URL" || { echo "check-failure-objects: cannot fetch $SCHEMA_URL" >&2; exit 77; }
fi
got=$(sha256 "$schema")
if [ "$got" != "$SCHEMA_SHA256" ]; then
  echo "check-failure-objects: the schema's sha256 is $got, want $SCHEMA_SHA256 (a schema change moves this pin in the same pull request)" >&2
  exit 1
fi

mode=run
if [ "${1:-}" = "--self-test" ]; then mode=self-test; fi

bin=$work/bin
if [ "$mode" = run ] && [ -n "${R4_BINDIR:-}" ]; then
  bin=$R4_BINDIR # prebuilt capsulectl-actionstate, -book and -deal (to try another core)
elif [ "$mode" = run ]; then
  mkdir -p "$bin"
  (cd "$root/plugin/go" && go build -o "$bin/capsulectl-actionstate" ./cmd/capsulectl-actionstate)
  (cd "$root/deal/go" && go build -o "$bin/capsulectl-deal" ./cmd/capsulectl-deal)
  (cd "$root/report/go" && go build -o "$bin/capsulectl-book" ./cmd/capsulectl-book)
fi

python3 -I - "$mode" "$schema" "$work" <<'PY'
import json, os, re, subprocess, sys, tempfile
from jsonschema import Draft202012Validator

mode, schema_path, work = sys.argv[1:4]
schema = json.load(open(schema_path))
result_v = Draft202012Validator(schema)
from referencing import Registry, Resource
registry = Registry().with_resource(schema["$id"], Resource.from_contents(schema))
failure_v = Draft202012Validator({"$ref": schema["$id"] + "#/$defs/failure"}, registry=registry)


def check_one_failure_object(stdout):
    """Return an error string unless stdout is exactly one object valid as a
    capsule-cli-result/v1 result and as a failure."""
    dec = json.JSONDecoder()
    objs, i, s = [], 0, stdout
    while True:
        while i < len(s) and s[i].isspace():
            i += 1
        if i >= len(s):
            break
        try:
            obj, i = dec.raw_decode(s, i)
        except ValueError as e:
            return "stdout is not a stream of JSON objects (%s): %r" % (e, stdout)
        objs.append(obj)
    if len(objs) != 1:
        return "want exactly one object, got %d: %r" % (len(objs), stdout)
    if not isinstance(objs[0], dict):
        return "the value is not an object: %r" % stdout
    e = next(iter(result_v.iter_errors(objs[0])), None)
    if e:
        return "does not validate as a result: %s" % e.message
    e = next(iter(failure_v.iter_errors(objs[0])), None)
    if e:
        return "does not validate as a failure: %s" % e.message
    return None


def self_test():
    good = ('{"spec_version":"capsule-cli-result/v1","voice":"error","hold":true,"say":"x","error":"x",'
            '"error_class":"operation_failed","requirement":"other","reason":"x","retryable":false,'
            '"available_actions":[]}')
    cases = [
        (good + "\n", False, "one valid object"),
        (good + "\n" + good + "\n", True, "two objects"),
        ("", True, "no object"),
        ('{"spec_version":"capsule-cli-result/v1","voice":"error","error":"x"}\n', True, "an old-style failure"),
        ("plain text\n", True, "not JSON"),
    ]
    bad = 0
    for out, want_err, name in cases:
        err = check_one_failure_object(out)
        if (err is not None) != want_err:
            print("self-test FAIL: %s: got %r" % (name, err), file=sys.stderr)
            bad += 1
    return bad


bad = self_test()
if mode == "self-test":
    sys.exit(1 if bad else 0)
if bad:
    sys.exit(1)

bindir = os.environ.get("R4_BINDIR") or os.path.join(work, "bin")
HELP_ENTRY = re.compile(r"^  ([a-z][a-z0-9-]*)  +\S")


def run(binary, args, env):
    p = subprocess.run([binary] + args, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                       env=env, timeout=120)
    return p.returncode, p.stdout, p.stderr


def commands(binary, env, path):
    """The subcommands listed in `path --help`, read from the launcher's own tree."""
    code, out, err = run(binary, path + ["--help"], env)
    if code != 0:
        raise SystemExit("%s %s --help exit %d: %s" % (binary, path, code, err))
    subs, in_cmds, seen_usage = [], False, False
    if "[command] --help" not in out:
        return subs  # a leaf: cobra prints this line only for a command with subcommands
    for line in out.splitlines():
        if line == "Usage:":
            seen_usage = True  # the description above it may hold indented lists that are not commands
        if seen_usage and line and not line.startswith(" ") and line.endswith(":"):
            # A section header: the command groups list commands, the rest do not.
            in_cmds = line not in ("Usage:", "Flags:", "Global Flags:", "Added to core commands:", "Examples:")
            continue
        m = HELP_ENTRY.match(line)
        if in_cmds and m and m.group(1) != "help":
            subs.append(m.group(1))
    return subs


def walk(binary, env, path):
    """Every command path of the launcher's tree, groups and leaves alike."""
    if len(path) > 6:
        raise SystemExit("%s: the tree is deeper than 6 at %s" % (binary, path))
    subs = commands(binary, env, path)
    paths = [path] if path else []
    for s in subs:
        paths.extend(walk(binary, env, path + [s]))
    return paths


# Registered commands `--help` does not list (hidden protocol verbs that go
# through the same cli.Run), so the tree walk would miss them.
HIDDEN = {"capsulectl-actionstate": ["check-plugin"], "capsulectl-book": ["history-check"],
          "capsulectl-deal": ["check-adapter"]}
# The launchers' own tree: the commands their --help lists, recursively.
# `deal canary` is an operator monitor marked narration-exempt: its failure keeps
# its plain stderr line and no object, as capsule-evidence's own check accepts
# (cli/narration.go, NarrationExempt; deal/go/internal/deal/canary.go).
EXEMPT = {("capsulectl-deal", "canary")}
# Shortcut paths that bypass cli.Run (the `guard` group and `check` are hidden
# from --help): [argument vector, whether a refusal exits 2 with one stderr line].
SHORTCUTS = {"capsulectl-actionstate": [["check"], ["check", "--emit", "external-check-result/v0"], ["guard", "check"]]}
failures, total = [], 0
for name in ("capsulectl-actionstate", "capsulectl-book", "capsulectl-deal"):
    binary = os.path.join(bindir, name)
    home = tempfile.mkdtemp(dir=work)
    env = {"PATH": os.environ.get("PATH", ""), "HOME": home, "XDG_CONFIG_HOME": home,
           "XDG_DATA_HOME": home, "CAPSULE_PROFILE": "", "NO_COLOR": "1"}
    paths = walk(binary, env, []) + [[h] for h in HIDDEN.get(name, [])]
    paths = [p for p in paths if p[0] not in ("check", "guard") or name != "capsulectl-actionstate"]
    for sc in SHORTCUTS.get(name, []):
        for tail in (["--no-such-flag-r41"], []):
            args = sc + tail
            code, out, err = run(binary, args, env)
            total += 1
            if code != 2:
                failures.append("%s %s: want exit 2, got %d" % (name, " ".join(args), code))
            if len(err.strip().splitlines()) != 1:
                failures.append("%s %s: want exactly one stderr line, got %r" % (name, " ".join(args), err[:200]))
            e = check_one_failure_object(out)
            if e:
                failures.append("%s %s (exit %d, stderr %r): %s" % (name, " ".join(args), code, err[:200], e))
    if len(paths) < 3:
        failures.append("%s: the tree was not enumerated: %s" % (name, paths))
        continue
    for path in paths:
        if (name, path[0]) in EXEMPT:
            continue
        for i, tail in enumerate((["--no-such-flag-r41"], ["--profile", "r41-missing-profile"])):
            args = path + tail
            code, out, err = run(binary, args, env)
            if code == 0:
                if i == 0:
                    failures.append("%s %s: an unknown flag must fail every command (exit 0)" % (name, " ".join(path)))
                continue  # a missing profile is not a failure for every command
            total += 1
            e = check_one_failure_object(out)
            if e:
                failures.append("%s %s (exit %d, stderr %r): %s" % (name, " ".join(args), code, err[:200], e))

for f in failures:
    print("FAIL " + f, file=sys.stderr)
print("%d failing runs validated, %d findings" % (total, len(failures)))
sys.exit(1 if failures else 0)
PY
