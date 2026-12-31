# SPDX-License-Identifier: Apache-2.0
"""Which readers have a shared case, for the differential checks
(docs/PORT-PARITY.md, "A case one reader does not have").

A case of a shared set may carry "readers": ["go","python"]; without it, every
reader has the case. A side that is not listed is still asked and must refuse
it, so a "valid" from that side fails the check.
"""

NAMES = ("go", "python", "rust")


def lacking(case, sides):
    """The sides of sides that case does not list, sorted."""
    if not isinstance(case, dict) or "readers" not in case:
        return []
    listed = case["readers"]
    if not isinstance(listed, list) or "go" not in listed or any(n not in NAMES for n in listed):
        raise ValueError(f"readers {listed!r} names go, and only {NAMES}")
    return sorted(s for s in sides if s not in listed)


def refusal(answer):
    """Whether an answer line of a differential side is a refusal: an error, a
    stage (alone, or a list with its text) or "not valid", never "ok", a value or
    "skip"."""
    if answer.startswith(('{"error"', '{"stage"', '[')) or answer == '{"valid":false}':
        return True
    return answer.startswith('"') and answer not in ('"ok"', '"skip"')


def check(marked, answers):
    """What is wrong with the answers to the marked cases. marked holds
    (name, case, indices) or (name, case, indices, want): the answers each side
    gave about that case. A side the case lists answers as Go does, or gives
    want where the vector states it; a side it does not list refuses at least
    one of them; no side skips one."""
    wrong = []
    for name, case, indices, *want in marked:
        lacks = lacking(case, answers)
        for side, got in sorted(answers.items()):
            mine = [got[i] for i in indices]
            if '"skip"' in mine:
                wrong.append(f"{name}: {side} skips it")
            elif side in lacks:
                if mine[0] == '"ok"' or not any(refusal(a) for a in mine):
                    wrong.append(f"{name}: its readers do not list {side}, and {side} accepts it: {mine[0][:200]}")
            elif want and mine[0] != want[0]:
                wrong.append(f"{name}: want {want[0]}, {side} answers {mine[0][:200]}")
            elif mine != [answers["go"][i] for i in indices]:
                wrong.append(f"{name}: {side} and go disagree")
    return wrong


def report(prefix, marked, answers):
    """Prints how many shared cases are marked and what is wrong with them, and
    returns whether anything is."""
    wrong = check(marked, answers)
    print(f"{prefix}: {len(marked)} shared cases a side does not have, {len(wrong)} unexpected results")
    for line in wrong:
        print(f"  {line}")
    return bool(wrong)
