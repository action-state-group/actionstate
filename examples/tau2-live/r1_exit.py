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


def _say(cause: str) -> None:
    print(json.dumps(_FAILURE.failure(cause), sort_keys=True), flush=True)


def run(main) -> None:
    """Run a script's `main`, adding the R1 object to every way it fails. Ctrl-C is the person stopping it, not a
    failure."""
    try:
        main()
    except SystemExit as e:
        if e.code in (None, 0, 130):
            raise
        # A bare status 2 is argparse's usage error; anything a script did not mark as a refusal is a failure.
        _say("refused" if isinstance(e, Refusal) else "input" if e.code == _USAGE else "other")
        raise
    except (FileNotFoundError, NotADirectoryError, IsADirectoryError, ValueError):
        traceback.print_exc()
        _say("input")
        sys.exit(1)
    except Exception:
        traceback.print_exc()
        _say("other")
        sys.exit(1)
