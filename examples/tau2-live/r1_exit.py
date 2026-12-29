"""Every failed run of a demo script prints one R1 failure object (capsule-cli-result/v1, evidencebook#2430) on
stdout; its own message stays on stderr and its exit status is unchanged."""
from __future__ import annotations

import importlib.util
import json
import pathlib
import sys
import traceback

# Loaded by its path (as compiler/pack_compile.py does): range_report.py and the range check run on a Python that
# has not installed this checkout's evidencebook.
_SPEC = importlib.util.spec_from_file_location(
    "tau2_live_evidencebook_failure",
    pathlib.Path(__file__).resolve().parents[2] / "python" / "evidencebook" / "failure.py")
_FAILURE = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(_FAILURE)

_USAGE = 2  # argparse's exit status


class Refusal(SystemExit):
    """A command declining what it was asked (an incomplete case, a pack that does not judge it), as against failing
    at it: exits as SystemExit does, and its object says `refused`."""


class Relayed(SystemExit):
    """Exit 1 on a capsulectl command that failed: the object is that command's own, read from `output`."""

    def __init__(self, output: str):
        super().__init__(1)
        self.output = output


def _say(cause: str) -> None:
    print(json.dumps(_FAILURE.failure(cause), sort_keys=True), flush=True)


def _relay(output: str) -> None:
    """The failed capsulectl command's own classification, else a failed operation: never one made up here."""
    for line in output.splitlines():
        try:
            said = _FAILURE.from_cli(json.loads(line))
        except ValueError:
            continue
        if said is not None:
            print(json.dumps(said, sort_keys=True), flush=True)
            return
    _say("other")


_TOOLS = ("capsulectl", "capsule-engine", "goose")


def _given(path: object) -> bool:
    """True when `path` is, or is inside, something the person named on the command line: a missing case or file of
    theirs is wrong input; a missing tool is not."""
    if path is None or str(path) in _TOOLS:  # a tool that is not installed, even under `--state .`
        return False
    missing = pathlib.Path(str(path)).resolve()
    args = sys.argv[1:]
    end = args.index("--") if "--" in args else len(args)
    # Before `--` a leading dash is an option; after it every argument is a path, dash or not.
    named = [a for a in args[:end] if not a.startswith("-")] + args[end + 1:]
    return any(missing.is_relative_to(pathlib.Path(a).resolve()) for a in named)


def run(main) -> None:
    """Run a script's `main`, adding the R1 object to every way it fails. Ctrl-C is the person stopping it, not a
    failure."""
    try:
        main()
    except Relayed as e:
        _relay(e.output)
        raise
    except SystemExit as e:
        if e.code in (None, 0, 130):
            raise
        # A bare status 2 is argparse's usage error; anything a script did not mark as a refusal is a failure.
        _say("refused" if isinstance(e, Refusal) else "input" if e.code == _USAGE else "other")
        raise
    except (FileNotFoundError, NotADirectoryError, IsADirectoryError) as e:
        given = _given(e.filename)
        if given:  # the person's own path: say which, without a traceback
            # One line whatever the name holds.
            name = str(e.filename).replace("\r", "\\r").replace("\n", "\\n")
            print(f"error: {e.strerror}: {name}", file=sys.stderr)
        else:
            traceback.print_exc()
        _say("input" if given else "other")
        sys.exit(1)
    except ValueError:
        traceback.print_exc()
        _say("input")
        sys.exit(1)
    except Exception as e:
        traceback.print_exc()
        output = getattr(e, "output", None)  # records' and range_report's CapsulectlError
        _relay(output if isinstance(output, str) else "")
        sys.exit(1)
