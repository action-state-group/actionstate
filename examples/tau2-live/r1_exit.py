"""Every failed run of a demo script prints one R1 failure object (capsule-cli-result/v1, evidencebook#2430) on
stdout; its own message stays on stderr and its exit status is unchanged."""
from __future__ import annotations

import json
import sys
import traceback

from evidencebook.failure import failure

_USAGE = 2  # argparse's exit status


def _say(cause: str) -> None:
    print(json.dumps(failure(cause), sort_keys=True), flush=True)


def run(main) -> None:
    """Run a script's `main`, adding the R1 object to every way it fails. Ctrl-C is the person stopping it, not a
    failure."""
    try:
        main()
    except SystemExit as e:
        if e.code in (None, 0, 130):
            raise
        # A message is the script's own refusal; a bare status 2 is argparse's usage error.
        _say("input" if e.code == _USAGE else "refused" if isinstance(e.code, str) else "other")
        raise
    except (FileNotFoundError, NotADirectoryError, IsADirectoryError, ValueError):
        traceback.print_exc()
        _say("input")
        sys.exit(1)
    except Exception:
        traceback.print_exc()
        _say("other")
        sys.exit(1)
