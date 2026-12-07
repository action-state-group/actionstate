# SPDX-License-Identifier: Apache-2.0
"""One source for the count wording (evidencebook-skills#740): every prompt, skill, recipe and doc says a count the way
:mod:`wording` does, and the phrasings the rulings retired (Sherlock2, buzz 0f981e8d and ec98a3d6) appear nowhere."""
from __future__ import annotations

import re
from pathlib import Path
from types import SimpleNamespace

import pytest

import buyer
import flow
import screens
import wire
import wording

ARD = Path(__file__).resolve().parents[1]
ROOT = ARD.parents[1]
SKILL_DIRS = ("buy-with-evidence", "sell-with-evidence")


def _scanned():
    """Every prompt, skill, recipe, doc and source the scan covers: text under demo/ard and skills/, except the vendored
    viewer, the tests (which hold the retired words as negative cases) and the module that names them."""
    for base in (ARD, ROOT / "skills"):
        for p in sorted(base.rglob("*")):
            parts = p.relative_to(ROOT).parts
            if (not p.is_file() or p.suffix not in {".md", ".py", ".yaml", ".sh"} or "vendor" in parts or "tests" in parts
                    or p == ARD / "wording.py"):
                continue
            yield p


def _squash(s: str) -> str:
    return re.sub(r"\s+", " ", s)


def _flat(text: str) -> str:
    """A file's text as a reader meets it: adjacent Python string literals joined and every wrap of a line undone, so a
    phrase split across lines or literals is still one phrase."""
    return _squash(re.sub(r"([\"'])\s*[fr]?\1", "", text))


def test_no_prompt_skill_recipe_or_doc_uses_a_retired_count_phrasing():
    found = []
    for p in _scanned():
        flat = _flat(p.read_text())
        for label, rx in wording.RETIRED:
            for m in rx.finditer(flat):
                found.append(f"{p.relative_to(ROOT)}: {label}: ...{flat[max(0, m.start() - 30):m.end() + 30]}...")
    assert not found, "retired count wording:\n" + "\n".join(found)


def test_the_scan_sees_a_phrase_split_across_lines_and_literals():
    for text in ("a card of 2 still open\nto dispute", '"2 still " \n  "open to dispute"', '"2 still " "open to dispute"'):
        assert any(rx.search(_flat(text)) for _, rx in wording.RETIRED), text


@pytest.mark.parametrize("line", [
    "2 deals · you fell short on none · 2 still open to dispute",
    "2 with terms still open to dispute",
    "2 deals · you fell short on none · 2 still open",
    "the deals that are still open to dispute",
    "you fell short on none, 2 not final yet",
    "2 can still be disputed, still open",
    "2 deals · you fell short on none · 2 open",
    "you did not fall short on the 1 decided deal · 1 not final yet",
])
def test_the_scan_catches_each_retired_phrasing(line):
    assert any(rx.search(line) for _, rx in wording.RETIRED), line


@pytest.mark.parametrize("line", [
    "2 deals: 1 ruled for you, 1 still open",  # the page's headline: an open deal
    "Disputes received from other parties, across all counted deals: 1 (1 still open).",  # the page's line
    "The payment term is still open to dispute until Dec 9.",  # one deal's own line
    "Another part of the deal is still open to dispute, so this deal is too.",
    "11 deals, 0 didn't go as agreed, 1 not final yet",  # third-party card
    "Kestrel Print's card says: Disputes received from other parties, across all counted deals: 1 (1 still open).",
])
def test_the_scan_allows_the_pages_own_open_and_a_deals_own_line(line):
    assert not any(rx.search(line) for _, rx in wording.RETIRED), line


def test_the_card_line_reads_the_module(monkeypatch):
    """Change a word in the module and the tool's line changes: the tool holds no copy of its own."""
    monkeypatch.setattr(wording, "CAN_STILL_BE_DISPUTED", "SENTINEL-OWN")
    monkeypatch.setattr(wording, "NOT_FINAL_YET", "SENTINEL-OTHER")
    monkeypatch.setattr(wording, "DEAL_STILL_OPEN", "SENTINEL-DEAL")
    card = {"outcomes": {"of": 2, "did_not_hold": 0, "undecided": 2}, "disputes": {}}
    assert "2 SENTINEL-OWN" in screens.card_line(card, own=True)
    assert "2 SENTINEL-OTHER" in screens.card_line(card)
    ruled = {"rows": [{"id": "paid_as_agreed", "status": "waiting"},
                      {"id": "delivered", "status": "ruled", "ruling": {"value": "not_met", "against": "seller"}}]}
    assert "SENTINEL-DEAL" in screens.ruled_for_buyer(ruled, "Kestrel Print")[0]


def test_the_hosted_lines_are_the_modules():
    assert screens.HOSTED_AFTER_DEAL is wording.HOSTED_AFTER_DEAL
    assert screens.HOSTED_CARD_NOTE is wording.HOSTED_CARD_NOTE and screens.HOSTED_CARD_NOTE_OWN is wording.HOSTED_CARD_NOTE_OWN
    assert wording.HOSTED_AFTER_DEAL.startswith("Your deal is on this seller's card within about a minute and "
                                                f"{wording.CAN_STILL_BE_DISPUTED} for 7 days.")
    assert screens.HOSTED_CARD_NOTE_OWN.endswith(wording.HOSTED_NOT_FINAL_NOTE)


@pytest.mark.parametrize("name", ["SKILL.md", "AGENTS.md"])
def test_the_seller_skill_carries_the_shared_card_counts_instruction(name):
    # #925: the skill's own two-sentence limit never applies to the card's counts, and the skill says them as the card does
    text = _squash((ROOT / "skills" / "sell-with-evidence" / name).read_text())
    assert _squash(wording.CARD_COUNTS_WORDS) in text
    assert "The card's counts are not a sentence of yours" in text


def test_the_card_counts_instruction_names_no_count_word_the_repeat_rule_forbids():
    # REPEAT_TOOL_WORDS tells an agent never to call a count "open": this one must not bring the word back
    assert "open" not in wording.CARD_COUNTS_WORDS.lower().split()


@pytest.mark.parametrize("skill", SKILL_DIRS)
@pytest.mark.parametrize("name", ["SKILL.md", "AGENTS.md"])
def test_each_skill_carries_the_shared_repeat_instruction_and_no_phrase_of_its_own(skill, name):
    text = _squash((ROOT / "skills" / skill / name).read_text())
    assert _squash(wording.REPEAT_TOOL_WORDS) in text
    for phrase in (wording.CAN_STILL_BE_DISPUTED, wording.NOT_FINAL_YET, wording.DIDNT_GO_AS_AGREED,
                   wording.EVERY_ONE_WENT_AS_AGREED, wording.AND_IT_WENT_AS_AGREED):
        assert phrase not in text, f"{skill}/{name} spells out {phrase!r}: say it in wording.py"


def test_the_instruction_names_no_count_phrase():
    for phrase in (wording.CAN_STILL_BE_DISPUTED, wording.NOT_FINAL_YET, wording.DIDNT_GO_AS_AGREED, "fell short"):
        assert phrase not in wording.REPEAT_TOOL_WORDS


def test_the_goose_prompts_of_the_buyer_and_both_sellers_carry_the_instruction():
    import importlib.util
    spec = importlib.util.spec_from_file_location("ow", ARD / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    for role in ("maya", "alder", "kestrel"):
        assert wording.REPEAT_TOOL_WORDS in ow.PARTIES[role]["prompt"], role
    src = (ARD / "goose" / "open-windows.py").read_text()
    for phrase in (wording.CAN_STILL_BE_DISPUTED, wording.NOT_FINAL_YET):
        assert phrase not in src


@pytest.mark.parametrize("doc", sorted(wording.DOC_PINS))
def test_each_doc_quotes_the_modules_words(doc):
    text = _squash((ARD / doc).read_text())
    for quote in wording.DOC_PINS[doc]:
        assert quote in text, f"{doc} no longer says {quote!r}: update the doc to wording.py (or the pin, with the ruling)"


def test_the_hosted_after_deal_line_in_the_docs_is_the_modules():
    first = wording.HOSTED_AFTER_DEAL_FIRST
    for doc in ("hosted/DESIGN.md",):
        assert _squash(first) in _squash((ARD / doc).read_text()).replace("’", "'"), doc


@pytest.mark.parametrize("witnessed, line", [
    (True, "Signed by the key Kestrel Print's ARD listing names, and time-stamped by Action State's witness. The name is the "
           "listing's, not checked. These are the seller's own counts."),
    (False, "Signed by the key Kestrel Print's ARD listing names. The name is the listing's, not checked. These are the "
            "seller's own counts.")])
def test_before_any_deal_the_signed_line_claims_the_listings_key_not_the_name(witnessed, line):
    """Sherlock2's words (PR 968)."""
    assert screens.signed_line("Kestrel Print", "kestrel", witnessed, counted=True, listed=True) == line
    assert "ARD listing" not in screens.signed_line("Kestrel Print", "kestrel", witnessed, counted=True)


@pytest.mark.parametrize("deals, who", [
    ([], "the key Kestrel Print's ARD listing names"),
    ([SimpleNamespace(seller="kestrel", seller_key="other")], "the key Kestrel Print's ARD listing names"),
    ([SimpleNamespace(seller="kestrel", seller_key="k")], "Kestrel Print")],
    ids=["no deal", "a deal under another key", "a deal under this key"])
def test_the_card_check_line_names_the_seller_as_signer_only_after_a_deal(monkeypatch, tmp_path, deals, who):
    """Sherlock2's words (PR 968)."""
    read = flow.CardRead(card={"outcomes": {}}, anchor="a" * 64, anchor_time="2026-11-25T22:00:00Z", signer="k",
                         verdict="VALID", witness_status="pass", file=tmp_path / "c.json")
    monkeypatch.setattr(flow, "fetch_card", lambda home, m, seller, key: read)
    maya = SimpleNamespace(name="maya", note=lambda *a, **k: {"record_id": "r"})
    entry = {"id": "kestrel", "name": "Kestrel Print", "commitment": {"key_id": "k"}}
    ev = buyer.gather(tmp_path, maya, entry, deals)
    assert screens.check_lines(ev)[0] == (f"✓ History card: signed by {who}, and it checks out, as of "
                                          f"{screens.local_time(read.anchor_time, date=True)}")


def test_an_offer_withdrawn_unanswered_is_no_deal(tmp_path):
    """A reopened window loads every offer it sent: only one the seller agreed names the seller as the card's signer."""
    withdrawn = SimpleNamespace(me="maya", deal_id="deal-1", seller="kestrel", seller_key="k")
    agreed = SimpleNamespace(me="maya", deal_id="deal-2", seller="kestrel", seller_key="k")
    f = wire.path(tmp_path, "maya", "deal-2", "agree")
    f.parent.mkdir(parents=True, exist_ok=True)
    f.write_text("{}")
    assert buyer.agreed_deals(tmp_path, [withdrawn, agreed]) == [agreed]
