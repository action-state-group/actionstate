"""The R1 failure object (capsule-cli-result/v1) for the compiler's commands (actionstate#3181): every failed run
prints one on stdout; its message stays on stderr and its exit status is unchanged. The object is
python/evidencebook/failure.py's, loaded by its path as examples/ard/r1.py loads it."""
from __future__ import annotations

import importlib.util
import json
import pathlib
import sys
import traceback



def failure(cause, **kwargs):
    """python/evidencebook/failure.py's object, loaded when a command fails: a tree without python/ still imports."""
    path = pathlib.Path(__file__).resolve().parents[1] / "python" / "evidencebook" / "failure.py"
    spec = importlib.util.spec_from_file_location("compiler_evidencebook_failure", path)
    helper = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(helper)
    return helper.failure(cause, **kwargs)


def say(cause, **kwargs):
    print(json.dumps(failure(cause, **kwargs), indent=2))


def refused(issues, cause="input"):
    """A command's own refusal: its `valid` and `issues` in the same object. Returns the exit status."""
    say(cause, valid=False, issues=issues)
    return 1


def guard():
    """For a script's own run, before its other imports: a dependency that will not import still prints the object."""
    def hook(kind, value, tb):
        say("other")
        sys.__excepthook__(kind, value, tb)
    sys.excepthook = hook


def run(main, argv):
    """`main(argv)`'s exit status, with the object for every way it fails without printing its own."""
    import yaml

    try:
        return main(argv)
    except SystemExit as e:  # argparse's usage error
        if e.code not in (None, 0):
            say("input" if e.code == 2 else "other")
        raise
    except (FileNotFoundError, NotADirectoryError, IsADirectoryError, ValueError, yaml.YAMLError):
        traceback.print_exc()
        say("input")
    except Exception:
        traceback.print_exc()
        say("other")
    return 1
