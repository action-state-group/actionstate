"""The wording base layer: `wording/en.json`, the one place that says how a machine enum reads to a person.

    word(enum)     -> "could not decide"   (the user's word for a verdict enum)
    title(enum)    -> "Could not decide"   (the same word at the head of a column or a sentence)
    phrase(name)   -> the word under `words`, by its name (not_this_packs_concern)
    overrides(entries) -> the `verdict.<enum>` entries of a pack's wording that say something else
    skill_block()  -> the lines the terms-pack-author skill carries between its wording markers

    python3 compiler/wording_base.py check WORDING.json [SHA256]   exit 1 naming each entry that overrides the four (and, given SHA256, when the bytes read differ from it)
    python3 compiler/wording_base.py skill-block          print the skill's block (paste it between the markers)

The user sees four words: met, missed, could not decide, not this pack's concern (Terms Pack Studio
PRD section 5, "One wording layer"). The machine enums are untouched; this file only maps them. A pack's own
wording cannot override the four (evidencebook#1725): `overrides` names the entries that try.
"""
from __future__ import annotations

import hashlib
import json
import pathlib

PATH = pathlib.Path(__file__).resolve().parent.parent / "wording" / "en.json"
VERDICT_PREFIX = "verdict."

_base = None


def _load():
    global _base
    if _base is None:
        data = json.loads(PATH.read_text(encoding="utf-8"))
        words, enums = data["words"], data["enums"]
        for enum, name in enums.items():
            if name not in words:
                raise ValueError(f"{PATH}: enum {enum!r} names the word {name!r}, which `words` does not hold")
        _base = (words, enums)
    return _base


def phrase(name):
    return _load()[0][name]


def word(enum):
    words, enums = _load()
    return words[enums[enum]]


def title(enum):
    w = word(enum)
    return w[:1].upper() + w[1:]


def overrides(entries):
    """The keys of a pack's wording entries `verdict.<enum>` whose enum the base layer owns and whose text is
    not the base layer's word (compared without regard to the case of the first letter)."""
    _, enums = _load()
    found = []
    for key, text in entries.items():
        if key.startswith(VERDICT_PREFIX) and key[len(VERDICT_PREFIX):] in enums:
            if not isinstance(text, str) or text.strip().casefold() != word(key[len(VERDICT_PREFIX):]).casefold():
                found.append(key)
    return sorted(found)


SKILL_BEGIN = "<!-- wording:begin (generated from wording/en.json; compiler/tests/test_wording_base.py keeps it equal) -->"
SKILL_END = "<!-- wording:end -->"


def skill_block():
    """The vocabulary lines of the terms-pack-author skill, built from the base layer so the skill never holds its own copy."""
    w = phrase
    return "\n".join((
        SKILL_BEGIN,
        f'The whole vocabulary for a verdict is: {w("met")}, {w("missed")}, {w("could_not_decide")}, and "{w("not_this_packs_concern")}"',
        "for a term another pack decides. Use no other word for a verdict, and never say a machine value such as",
        "`not_evaluable` or `not_met` to the seller.",
        SKILL_END))


def _main(argv):
    if len(argv) == 1 and argv[0] == "skill-block":
        print(skill_block())
        return 0
    if len(argv) in (2, 3) and argv[0] == "check":
        try:
            raw = pathlib.Path(argv[1]).read_bytes()
            if len(argv) == 3 and hashlib.sha256(raw).hexdigest() != argv[2]:
                print("the wording pack's bytes are not the ones its digest names")
                return 1
            entries = json.loads(raw.decode("utf-8")).get("entries", {})
        except (OSError, ValueError, AttributeError) as e:
            print(f"cannot read the wording pack: {e}")
            return 1
        clash = overrides(entries)
        if clash:
            print(f"{', '.join(clash)} would override the shared wording (wording/en.json)")
        return 1 if clash else 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    import sys
    sys.exit(_main(sys.argv[1:]))
