# SPDX-License-Identifier: Apache-2.0
"""The R1 failure object on the demo's surfaces (evidencebook#2469, #2591): built by ``python/evidencebook/failure.py``
of this checkout and nowhere else. That one file is loaded by its path: it needs nothing, while the ``evidencebook``
package imports the whole store, which the demo's environments do not install.

R2: an object holds only the fixed words of its cause. No error text, path or key goes into it."""
from __future__ import annotations

import importlib.util
import json
import sys
from pathlib import Path
from typing import Any, Callable

_FILE = Path(__file__).resolve().parents[2] / "python" / "evidencebook" / "failure.py"
_spec = importlib.util.spec_from_file_location("ard_evidencebook_failure", _FILE)
_helper = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_helper)

failure, from_cli, RESERVED = _helper.failure, _helper.from_cli, _helper.RESERVED


def cause_of(exc: BaseException) -> str:
    """The cause of an exception the demo answers: a refusal (a verb's, or the demo's own words) is ``refused``, bad input
    is ``input``, anything else ``other``."""
    said = getattr(exc, "cause", None)  # capsulectl's door (ctl.Refused) names it
    if said:
        return said
    if isinstance(exc, (ValueError, KeyError)):
        return "input"
    return "refused" if isinstance(exc, RuntimeError) else "other"


def of(exc: BaseException) -> dict[str, Any]:
    """The object for ``exc``: capsulectl's own classification of the failure when it printed one, else by :func:`cause_of`."""
    return from_cli(getattr(exc, "printed", None)) or failure(cause_of(exc))


def text(obj: dict[str, Any]) -> str:
    return json.dumps(obj, sort_keys=True)


def say(cause: str, person_has_it: bool = False) -> None:
    """An operator command's failure (evidencebook#2591): the object as the last line of stdout, after the text a person
    reads. The text and the exit code stay as they were."""
    sys.stdout.flush()
    if person_has_it and sys.stdout.isatty():  # the line above said it all, and a person at a terminal reads the object as a
        return  # second failure (#3040)
    print(text(failure(cause)), flush=True)


def block(obj: dict[str, Any]):
    """The object as an MCP content block of its own, marked for the assistant, after the text a person reads."""
    from mcp.types import Annotations, TextContent

    return TextContent(type="text", text=text(obj), annotations=Annotations(audience=["assistant"]))


def read(structured: Any) -> dict[str, Any] | None:
    """The R1 object of a seller's structured result (its R1 fields alone), or None. ``retryable`` is taken only as a
    boolean: the seller writes it."""
    obj = from_cli(structured.get("failure")) if isinstance(structured, dict) else None
    return obj if obj and isinstance(obj["retryable"], bool) else None


def guard(run: Callable[[], Any], cause: str = "other") -> Any:
    """``run`` (a command's ``main``), ending every failing exit with one object (asg R1, evidencebook#1799): a non-zero
    exit code, a ``sys.exit`` message or an uncaught error that the command did not say itself. ``cause`` is for a
    ``sys.exit`` message of the command's own. The text and the exit code stay as they were; where the command leaves
    the object out for a person at a terminal (:func:`say`), none is added."""
    global say
    outer, said = say, []

    def once(why: str, person_has_it: bool = False) -> None:
        said.append(why)
        outer(why, person_has_it)

    say = once
    try:
        code = run()
    except SystemExit as exc:
        if not said and exc.code not in (0, None) and not getattr(exc, "said", False):
            outer("input" if exc.code == 2 else cause)  # 2: argparse's own refusal of the command line
        raise
    except KeyboardInterrupt:
        if not said:
            print()  # a prompt may be waiting on this line: the object is a line of its own
            outer("other")
        raise
    except Exception as exc:
        if not said:
            if isinstance(exc, EOFError):
                print()  # stdin closed at a prompt: the object is a line of its own
            outer(cause_of(exc))
        raise
    finally:
        say = outer
    if type(code) is int and code and not said:  # an int subclass (testbed's Told) is a code already said
        outer("input" if code == 2 else cause)
    return code
