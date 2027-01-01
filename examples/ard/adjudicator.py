# SPDX-License-Identifier: Apache-2.0
"""The demo's adjudicator: a capsulectl-deal profile of its own (one key for its records and its checkpoints, the key every
agreement names), run by the operator, which rules with capsulectl's own verbs (evidencebook#861, design note
``docs/skills/design/861-four-books.md``; capsulectl at the run sheet's pin):

1. A party sends it the dispute it raised (``deal dispute``'s file).
2. It asks each party for its books: a ``deal_adjudicator_copy/1`` evidence request over the deal's correlation. Each
   party's agent answers on its own with ``deal respond``: its whole deal book and the copy it holds of the other side's
   (u207, u211: full disclosure; four books).
   With its answer each party sends the deal's signed offer, from its own copy: it says which side owes each row, and
   a capsulectl whose ``deal ruling`` takes ``--offer`` reads it there (evidencebook#1386).
3. No person decides (Ethan, 2026-11-26, evidencebook-skills#416: nobody sits at a screen to click Rule). Once both
   sides answered, or :data:`RULE_AFTER_S` after asking with the answer that came, ``deal ruling check`` reports whether
   the books decide the row (evidencebook ``xdealv1.DecideCase``: only the owing side's own latest signed statement
   that the row was not met decides it). When it does, ``deal ruling --decided-by RECORD --answer A [--answer B]``
   seals it over the books read (``xdealv1.GatherCase``); otherwise nothing is sealed and the case keeps the reason it
   needs a person. A side whose own book was not shown is read only from records it signed, as the other side holds
   them (u211 item 2).
4. Its checkpoint carries the ruling's stamp to the witness every agreement names; the ruling file, written again
   after the stamp, carries the receipt, and each party enters it with ``deal receive``.
5. ``deal ruling entries`` reads whether each party entered it, from the copies they send back.

Everything travels through the stage's files (:mod:`wire`), as every other deal step does. No adjudication rule is
written here: capsulectl applies evidencebook's (``CheckCase``, ``GatherCase``, ``SealRuling``, ``EntryOf``)."""
from __future__ import annotations

import hashlib
import json
import os
import subprocess
import threading
import time
from dataclasses import dataclass
from typing import Callable
from pathlib import Path
from urllib.parse import urlsplit

import party as pt
import link
import wire
from cast import ADJUDICATOR, SCENARIO

#: The challenge window: 7 days (Steven, ops u214, 2026-11-24: "was 30; agents act fast").
CHALLENGE_DAYS = 7
#: The remedy a ruling against the seller orders, by the row it rules not met, and the days it is due in from the ruling
#: (evidencebook#1818, script v6 run 11: inside the battery warranty the ruling orders a repair). A row not named here
#: gets no remedy in the ruling. Read by the screens that say the ruling (screens.remedy_words), so they name what the
#: ruling ordered and never another remedy.
REMEDIES = {"warranty_battery": "repair"}
REMEDY_DAYS = 14


def remedy(row: str, value: str, against: str, now: float) -> dict | None:
    """The remedy a ruling of ``value`` against ``against`` on ``row`` orders (``deal ruling --remedy-kind
    --remedy-due``): its kind from :data:`REMEDIES`, due :data:`REMEDY_DAYS` days after ``now``; None for any other."""
    kind = REMEDIES.get(row)
    if kind is None or value != "not_met" or against != "seller":
        return None
    return {"kind": kind, "due": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now + REMEDY_DAYS * 86400))}
#: Scenario B's rule 4 adds the repair a battery-warranty ruling orders (Sherlock2 on #1920, Buzz a40f1faf: the remedy
#: must be in the rules the agreement cites); scenario A's rules are unchanged.
_REPAIR_RULE = ("\n   When it rules that a seller did not meet a battery warranty, it orders the seller to make a repair\n"
                f"   within {REMEDY_DAYS} days of its decision." if SCENARIO == "b" else "")
#: The rules the agreements name: what the adjudicator rules on. The stage serves the page; its SHA-256 is the agreement's
#: ``rules_digest``.
RULES_TEXT = f"""Adjudicator: rules

The operator runs this adjudicator and every party here, so it is not independent of the parties.

1. It rules on one row of an x-deal-v1 deal whose agreement names it, when a party disputes that row.
2. It asks each party for its books: its own deal book and the copy it holds of the other side's. With them, each
   party sends the deal's signed offer, which says which side owes each row. It rules against a side only on records
   that side signed itself, and not against a side none of whose records it read.
3. Its ruling says whether the row was met. It is final for the row; either side may challenge it within
   {CHALLENGE_DAYS} days, and a challenge is recorded beside the ruling and never replaces it.
4. It orders no payment and moves no money.{_REPAIR_RULE}
5. When the side a ruling would go against has itself stated, in a record it signed, that the row was not met, and has
   not stated otherwise since, the adjudicator rules without a person. Otherwise it does not rule, and the case waits
   for a person.
"""
#: The derivation of the adjudicator's request for a party's books (evidencebook ``xdealv1.DerivationAdjudicatorCopy``).
DERIVATION = "deal_adjudicator_copy/1"


class AdjudicatorError(RuntimeError):
    pass


_TAKES_OFFER: dict[str, bool] = {}


def takes_offer(binary: str) -> bool:
    """Whether this ``capsulectl-deal`` takes ``deal ruling [check] --offer`` (evidencebook#1386; not in the v0.1.5
    release, which refuses the flag). Asked once per binary; a binary that cannot be asked is assumed to take it, and is
    asked again."""
    if not binary:
        return False
    if binary not in _TAKES_OFFER:
        try:
            out = subprocess.run([binary, "ruling", "check", "--help"], capture_output=True, text=True,
                                 stdin=subprocess.DEVNULL, timeout=30)
        except (OSError, subprocess.SubprocessError):
            return True
        if out.returncode != 0:
            return True
        _TAKES_OFFER[binary] = "--offer " in out.stdout + out.stderr
    return _TAKES_OFFER[binary]


def rules_digest() -> str:
    return hashlib.sha256(RULES_TEXT.encode()).hexdigest()


#: The public address of the adjudicator's endpoint, ``https://<host>/mcp``, for a dispute with a seller on another host
#: (evidencebook#1744). Unset (the default), the hosted path takes no dispute.
ENV_URL = "ARD_ADJUDICATOR_URL"


#: Set only by the two entry points that take a dispute across hosts (``demo.py run --hosted`` and the hosted seller's
#: ``server.py serve``): the desktop window and the local demo never do, whatever the environment holds.
ENABLED = False


def enable() -> None:
    global ENABLED
    ENABLED = True


def public_url() -> str | None:
    """:data:`ENV_URL`, or None when it is not set or this process has not called :func:`enable`. Anything but ``https://<host>/mcp`` on the default port is refused:
    the endpoint judges signatures against exactly that Host."""
    url = os.environ.get(ENV_URL, "").strip() if ENABLED else ""
    if not url:
        return None
    u = urlsplit(url)
    if u.scheme != "https" or not u.hostname or u.netloc != u.hostname or u.path != "/mcp" or u.query or u.fragment:
        raise ValueError(f"{ENV_URL}={url!r}: use https://<host>/mcp, with no port")
    return url


def public_host() -> str | None:
    url = public_url()
    return urlsplit(url).hostname if url else None


def rules_url() -> str:
    if host := public_host():
        return f"https://{host}/adjudicator/rules"
    return f"http://127.0.0.1:{int(os.environ.get('ARD_STAGE_PORT', '47481'))}/adjudicator/rules"


def agreed_here(named: object) -> str:
    """The adjudicator's key id when ``named`` (an agreement's ``adjudicator`` member) is at this process's configured
    address, else "". A deal that names another address is one this party sends nothing about."""
    if not (host := public_host()) or not isinstance(named, dict):
        return ""
    return str(named.get("key_id") or "") if named.get("rules_url") == f"https://{host}/adjudicator/rules" else ""


def request_for(deal_id: str) -> dict:
    """The adjudicator's request for a party's books of one deal, in the evidence request draft's wire form
    (``min_freshness`` is a bare time)."""
    return {"coverage": {"min_freshness": "2020-01-01T00:00:00Z"}, "derivation": DERIVATION,
            "nonce": os.urandom(16).hex(), "subject": {"correlation": deal_id}}


def _named_file(home: Path) -> Path:
    return Path(home).expanduser() / "stage" / "adjudicator.json"


def named_key(home: Path) -> str:
    """The adjudicator's key as the stage publishes it: the key a party checks the adjudicator's request against."""
    return json.loads(_named_file(home).read_text())["key_id"]


def _now() -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())


def _seed_key(seed_file: Path):
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
    return Ed25519PrivateKey.from_private_bytes(bytes.fromhex(Path(seed_file).read_text().strip()))


def binding_record(adjudicator_seed: Path, party_seed: Path, now: float | None = None) -> dict:
    """The controller-binding record the demo's operator makes (agent-action-capsule ``controllerbinding``,
    ``controller-binding/0``): claim ``same_controller_asserted`` over the adjudicator's record key and one party's, both
    signed by the operator, who holds both seeds. Its window opens a day before it is written and runs a year, so it holds
    at the time a witness stamped a ruling made after it. Each signature is Ed25519 over the JCS bytes of the record without
    ``sigs`` (Python's sorted, compact JSON equals JCS for these string-only members)."""
    now = time.time() if now is None else now

    def at(t: float) -> str:
        return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))
    keys = sorted((_seed_key(adjudicator_seed), _seed_key(party_seed)),
                  key=lambda k: k.public_key().public_bytes_raw().hex())
    ids = [k.public_key().public_bytes_raw().hex() for k in keys]
    record = {"binding_version": "controller-binding/0", "claim": "same_controller_asserted",
              "method": "dual_signature/0", "keys": ids, "issued_at": at(now - 86400), "not_before": at(now - 86400),
              "not_after": at(now + 365 * 86400), "revocation": "revocation_statement/0", "nonce": os.urandom(8).hex()}
    signed = json.dumps(record, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    record["sigs"] = [{"key_id": i, "sig": k.sign(signed).hex()} for i, k in zip(ids, keys)]
    return record


def _mtime(p: Path) -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(p.stat().st_mtime))


_PARTIES: dict[Path, pt.Party] = {}
#: How long a party keeps stamping for a timed answer before it answers without one (answer_requests).
ANSWER_WAIT_S = 45
#: How long a ruling stamp the witness did not take in the foreground keeps being taken in the background.
LATER_S = 180
#: One ask at a time in this process (Adjudicator.ask).
_ASKING = threading.Lock()
#: The background stamp threads started (Adjudicator.stamp), so a caller or a test can wait for them.
LATER: list[threading.Thread] = []
#: How long after asking both sides the adjudicator rules on the answers that came, when one side has not answered
#: (Adjudicator.rule_decided): past ANSWER_WAIT_S, by which a running party answers even without a stamp.
RULE_AFTER_S = 120
#: One ruling step at a time in this process (Adjudicator.rule_decided, Adjudicator.resume).
_RULING = threading.RLock()


def epoch(at: str) -> float:
    """A ``%Y-%m-%dT%H:%M:%SZ`` time as seconds since the epoch."""
    import calendar
    return float(calendar.timegm(time.strptime(at, "%Y-%m-%dT%H:%M:%SZ")))


def case_row(case: dict) -> str:
    """The row a case's dispute is on, from the dispute record itself."""
    row = json.loads(Path(case["dispute"]).read_text()).get("record", {}).get("payload", {}).get("body", {}).get("row")
    if not row:
        raise AdjudicatorError(f"the dispute for {case['deal_id']} names no row")
    return row


def decision(home: Path, deal_id: str) -> dict | None:
    """What ``deal ruling check`` said of a case when the adjudicator last checked it, with the answers it read; None
    before then."""
    f = wire.path(home, ADJUDICATOR, deal_id, "decision")
    return json.loads(f.read_text()) if f.is_file() else None


def answer_digests(answers: dict) -> dict[str, str]:
    """Each side's answer file's SHA-256 (``""`` for one not on disk). ``answers`` maps a side to its file, or to a case
    answer that names it (``{"file": ...}``)."""
    out = {}
    for side, a in answers.items():
        f = Path(a["file"] if isinstance(a, dict) else a)
        out[side] = hashlib.sha256(f.read_bytes()).hexdigest() if f.is_file() else ""
    return out


def needs_person(d: dict | None, answers: dict) -> bool:
    """``deal ruling check`` said, on exactly these answers, that the case needs a person (a check capsulectl could not
    run is not that, and neither is a decisive one whose seal is still to come). A side that answered again since, with
    other records (a seller that signed a statement after its owner accepted a warranty claim, #1818), is checked again."""
    return bool(d) and bool(d.get("needs_person")) and not d.get("retry") and \
        sorted(d.get("answers", {})) == sorted(answers) and \
        ("digests" not in d or d["digests"] == answer_digests(answers))


def stamped(home: Path, deal_id: str) -> bool:
    """The witness took the stamp of the ruling on this deal and the stamped ruling went to both parties."""
    return wire.path(home, ADJUDICATOR, deal_id, "ruling-stamped").is_file()


def _rules_digests(files: list[Path]) -> set[str]:
    """Every adjudicator ``rules_digest`` the agreements in these answer files name."""
    found: set[str] = set()

    def walk(v) -> None:
        if isinstance(v, dict):
            if isinstance(v.get("rules_digest"), str) and "key_id" in v:
                found.add(v["rules_digest"])
            for x in v.values():
                walk(x)
        elif isinstance(v, list):
            for x in v:
                walk(x)
    for f in files:
        try:
            walk(json.loads(f.read_text()))
        except (OSError, ValueError):
            continue
    return found


def _older_rules(answers: dict[str, str]) -> bool:
    """The agreements in these answers name adjudicator rules other than the ones published now."""
    named = _rules_digests([Path(f) for f in answers.values()])
    return bool(named) and named != {rules_digest()}


@dataclass(frozen=True)
class Adjudicator:
    """The adjudicator's profile under the demo home (``<home>/adjudicator``)."""

    home: Path

    @property
    def party(self) -> pt.Party:
        """The adjudicator's profile, opened once per home in this process."""
        home = Path(self.home).expanduser()
        if home not in _PARTIES:
            _PARTIES[home] = pt.Party(home, ADJUDICATOR)
        return _PARTIES[home]

    @property
    def key_file(self) -> Path:
        return Path(self.home).expanduser() / ADJUDICATOR / "adjudicator.key"

    def create(self) -> Adjudicator:
        """Make the key once (``capsulectl deal key generate``) and the profile on it, records and checkpoints alike: an
        agreement names the adjudicator by that one key, and its case book's stamp proof binds to it."""
        self.key_file.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        if not self.key_file.exists():
            run = subprocess.run([os.environ.get("CAPSULECTL_DEAL", "capsulectl-deal"), "key", "generate", "--output",
                                  str(self.key_file)], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
            if run.returncode != 0:
                raise AdjudicatorError(f"capsulectl key generate failed: {run.stderr.strip()}")
        self.party.create("node", key_file=str(self.key_file))
        wire.write_atomic(_named_file(self.home), json.dumps(self.named()).encode())
        return self

    @property
    def key_id(self) -> str:
        from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
        seed = bytes.fromhex(self.key_file.read_text().strip())
        return Ed25519PrivateKey.from_private_bytes(seed).public_key().public_bytes_raw().hex()

    def named(self) -> dict:
        """How an agreement names this adjudicator: its key and its published rules."""
        return {"key_id": self.key_id, "rules_digest": rules_digest(), "rules_url": rules_url()}

    # -- the cases ---------------------------------------------------------------------------------

    def _takes_offer(self) -> bool:
        return takes_offer(getattr(getattr(self.party, "ctl", None), "binary", ""))

    def offers(self, deal_id: str) -> list[Path]:
        """The signed offers the parties sent for this deal."""
        files = (wire.path(self.home, ADJUDICATOR, deal_id, f"offer-{side}") for side in ("buyer", "seller"))
        return [f for f in files if f.is_file()]

    def _run_with_offer(self, deal_id: str, args: list[str]) -> dict:
        """``deal ruling`` or ``deal ruling check`` with ``--offer``, where this capsulectl takes it. capsulectl checks the
        offer against the case; one it refuses never stalls a case the other party's offer serves."""
        offers = self.offers(deal_id) if self._takes_offer() else []
        for i, offer in enumerate(offers):
            try:
                return self.party.run(*args, "--offer", str(offer))
            except pt.Refused as exc:
                if "--offer" not in str(exc) or i == len(offers) - 1:
                    raise
        return self.party.run(*args)

    def ask(self) -> list[str]:
        """For each dispute sent here that it has not asked about yet: ask the deal's buyer and seller for their books
        (one request each, through the stage). Returns the deals asked about now."""
        asked = []
        with _ASKING:  # the window's ask-on-arrival loop and ard_case's own ask never send a request twice
            for deal_id, _f in wire.pending(self.home, ADJUDICATOR, "dispute"):
                if wire.path(self.home, ADJUDICATOR, deal_id, "asked").is_file():
                    continue
                parties = json.loads(wire.path(self.home, ADJUDICATOR, deal_id, "parties").read_text())
                for side in ("buyer", "seller"):
                    wire.hand_json(self.home, ADJUDICATOR, parties[side], deal_id, "adjrequest", request_for(deal_id))
                wire.send_json(self.home, ADJUDICATOR, deal_id, "asked", {"at": _now(), **parties})
                asked.append(deal_id)
        return asked

    def cases(self) -> list[dict]:
        """Each dispute sent here: its deal, the parties, when they were asked, the answers that came back, the ruling."""
        out = []
        for deal_id, f in wire.pending(self.home, ADJUDICATOR, "dispute"):
            asked_f = wire.path(self.home, ADJUDICATOR, deal_id, "asked")
            parties = json.loads(wire.path(self.home, ADJUDICATOR, deal_id, "parties").read_text())
            answers = {}
            for side in ("buyer", "seller"):
                a = wire.path(self.home, ADJUDICATOR, deal_id, f"answer-{side}")
                if a.is_file():
                    offer = wire.path(self.home, ADJUDICATOR, deal_id, f"offer-{side}")
                    answers[side] = {"file": a, "at": _mtime(a), "offer": offer.is_file()}
            ruling = wire.path(self.home, ADJUDICATOR, deal_id, "ruling")
            out.append({"deal_id": deal_id, "dispute": f, "parties": parties, "answers": answers,
                        "asked_at": json.loads(asked_f.read_text())["at"] if asked_f.is_file() else "",
                        "ruling": json.loads(ruling.read_text()) if ruling.is_file() else None,
                        "decision": decision(self.home, deal_id)})
        return out

    def gather(self, seconds: float = 30) -> list[dict]:
        """Ask about each new dispute, then wait up to ``seconds`` for both sides of every open case to answer. Returns the
        cases as they stand."""
        self.ask()
        stop = time.monotonic() + seconds
        while True:
            cases = self.cases()
            if time.monotonic() >= stop or all(len(c["answers"]) == 2 or c["ruling"] for c in cases):
                return cases
            time.sleep(1)

    def check(self, case: dict, answers: dict[str, str]) -> dict:
        """What evidencebook's rule says of the case over these answers (``deal ruling check``, which seals nothing):
        ``decisive`` (against, value, the deciding record) or ``needs_person`` with the reason."""
        args = ["ruling", "check", "--deal", case["deal_id"], "--row", case_row(case), "--dispute", str(case["dispute"])]
        for side in ("buyer", "seller"):
            if side in answers:
                args += ["--answer", answers[side]]
        return self._run_with_offer(case["deal_id"], args)

    def rule(self, case: dict, row: str, value: str, against: str, decided_by: str = "",
             answers: dict[str, str] | None = None, ordered: dict | None = None) -> dict:
        """Record the ruling with ``deal ruling`` over ``answers`` (by default the answers that came back), final for the
        row; with ``decided_by``, only as ``deal ruling check`` decides it on that record. The same ruling again seals
        nothing and writes the file again with the receipts the shelf holds by then. The record keeps the answers and
        the deciding record it was sealed on, so a resend never reads an answer that came later."""
        p = self.party
        if answers is None:
            answers = {side: str(a["file"]) for side, a in case["answers"].items()}
        args = ["ruling", "--deal", case["deal_id"], "--row", row, "--value", value, "--against", against, "--final",
                "--dispute", str(case["dispute"])]
        for side in ("buyer", "seller"):
            if side in answers:
                args += ["--answer", answers[side]]
        if decided_by:
            args += ["--decided-by", decided_by]
        if ordered:  # the remedy (:func:`remedy`), its due time fixed when first decided so a resend seals nothing new
            args += ["--remedy-kind", ordered["kind"], "--remedy-due", ordered["due"]]
        out = p.tmp("ruling.json")
        try:
            done = self._run_with_offer(case["deal_id"], [*args, "--out", out])
        except pt.Refused as exc:
            raise AdjudicatorError(str(exc)) from None
        record = {"ruling": done.get("ruling", ""), "sealed": done.get("sealed"), "row": row, "value": value,
                  "against": against, "file": out, "books": done.get("books", {}), "answers": answers,
                  "decided_by": decided_by, "remedy": ordered}
        wire.send_json(self.home, ADJUDICATOR, case["deal_id"], "ruling", record)
        return record

    def rule_decided(self, now: float | None = None) -> list[str]:
        """The adjudicator's own step, with no person: for each case not ruled yet whose answers are in (both sides, or
        the ones that came within :data:`RULE_AFTER_S` of asking), ask ``deal ruling check`` and, when it decides the
        row, seal the ruling on the deciding record, take its stamp and send it to both parties. A case the check does
        not decide keeps the reason (:func:`decision`) and is checked again when another answer arrives. Under one lock
        and on the case read again inside it, so the window's loop and a terminal run never seal twice. Returns the
        deals ruled now."""
        now = time.time() if now is None else now
        ruled = []
        with _RULING:
            for case in self.cases():
                if case["ruling"] or not case["answers"] or not case["asked_at"]:
                    continue
                waited = now - epoch(case["asked_at"])
                if len(case["answers"]) < 2 and waited < RULE_AFTER_S:
                    continue
                answers = {side: str(a["file"]) for side, a in case["answers"].items()}
                before = decision(self.home, case["deal_id"])
                if before and before.get("decisive"):
                    # a decisive check whose seal did not finish (capsulectl may have sealed it before it failed): it
                    # is tried again on the answers and the deciding record it was decided on, never on an answer
                    # that came since, since capsulectl refuses a second final ruling that differs
                    d, answers = before, before["answers"]
                elif needs_person(before, answers):
                    continue  # the check did not decide on these answers: wait for another
                elif self._takes_offer() and not self.offers(case["deal_id"]) and not _older_rules(answers):
                    # the check cannot run without it: the case says so until one arrives (flow.ruling_lines)
                    wire.send_json(self.home, ADJUDICATOR, case["deal_id"], "decision",
                                   {"no_offer": True, "answers": answers})
                    continue
                else:
                    digests = answer_digests(answers)  # before the check reads them: a later change is decided again
                    d = self._decide(case, answers)
                    if d.get("decisive"):  # the remedy's due time counts from this decision, kept with it
                        k = d["decisive"]
                        d["decided_at"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now))
                        d["remedy"] = remedy(case_row(case), k["value"], k["against"], epoch(d["decided_at"]))
                    wire.send_json(self.home, ADJUDICATOR, case["deal_id"], "decision",
                                   {**d, "answers": answers, "digests": digests})
                if not d.get("decisive"):
                    continue
                k = d["decisive"]
                try:  # a seal that fails is tried again next round: a decisive check is never cached as done
                    r = self.rule(case, case_row(case), k["value"], k["against"], decided_by=k["record_id"],
                                  answers=answers, ordered=d.get("remedy"))
                except AdjudicatorError as exc:
                    self.party.log(f"sealing the ruling on {case['deal_id']}: {exc}")
                    continue
                ruled.append(case["deal_id"])
                try:
                    self.stamp({**case, "ruling": r})
                except Exception as exc:  # noqa: BLE001: sent again by resume() on the next round
                    self.party.log(f"sending the ruling on {case['deal_id']}: {exc!r}")
        return ruled

    def _decide(self, case: dict, answers: dict[str, str]) -> dict:
        """``deal ruling check``, unless the deal's agreement names rules other than the ones published now (a home
        made before the rules changed): no ruling without a person is made under rules the agreement does not name."""
        if _older_rules(answers):
            return {"needs_person": "the deal's agreement names older adjudicator rules than the ones published now; "
                                    "reset this home and seed it again"}
        try:
            return self.check(case, answers)
        except pt.Refused as exc:
            self.party.log(f"deal ruling check on {case['deal_id']}: {exc!r}")
            return {"needs_person": f"capsulectl could not check the case: {exc}", "retry": True}  # tried next round

    def resume(self) -> list[str]:
        """Every round of the window's loop, for each ruling sealed earlier, sealing nothing new: a ruling not yet sent
        to both parties (the send failed, or the window closed first) is sent again, and a ruling whose stamp the
        witness has not taken is stamped again in the background (:meth:`_stamp_later`) whenever no stamp is under way,
        so this window keeps asking for as long as it is open. Each is marked only once it has succeeded. Returns the
        deals sent again now."""
        done = []
        with _RULING:
            for case in self.cases():
                if not case["ruling"]:
                    continue
                if not wire.path(self.home, ADJUDICATOR, case["deal_id"], "ruling-sent").is_file():
                    try:
                        self._send_ruling(case, False)
                        done.append(case["deal_id"])
                    except Exception as exc:  # noqa: BLE001: tried again on the next round
                        self.party.log(f"sending the ruling on {case['deal_id']} again: {exc!r}")
                if pt.witnessed() and not stamped(self.home, case["deal_id"]):
                    self._stamp_later(case, LATER_S)
        return done

    def stamp(self, case: dict, seconds: float = 12, later: float = LATER_S) -> bool:
        """Wait for the scheduled checkpoint so the witness stamps the ruling, write the ruling file again with the
        receipt, and hand it to both parties. True when the stamp was delivered within ``seconds`` (never without a
        witness); the ruling goes to the parties either way. A stamp the witness did not take in time (it answers
        slowly under load, evidencebook-skills#307) keeps being taken in the background for up to ``later`` seconds,
        and the ruling goes to both parties again with its receipt when it is: each party then records its time
        (flow.enter_rulings takes a ruling file that arrives again). A delivered stamp is marked, so a window opened
        again does not send it once more (:meth:`resume`)."""
        p = self.party
        stamped = False
        if pt.witnessed():
            try:
                p.wait_checkpoint(seconds)
                stamped = True
            except pt.Refused:
                pass
        self._send_ruling(case, stamped)
        if pt.witnessed() and not stamped and later > 0:
            self._stamp_later(case, later)
        return stamped

    def _stamp_later(self, case: dict, later: float) -> None:
        """Keep taking the ruling's stamp in the background for up to ``later`` seconds, one thread per deal at a time,
        and send the ruling again with its receipt once it is taken."""
        name = f"ruling-stamp-{case['deal_id'][5:13]}"
        if any(t.name == name and t.is_alive() for t in LATER):
            return
        p = self.party

        def go() -> None:
            try:
                p.wait_checkpoint(later)
                self._send_ruling(case, True)
            except Exception as exc:  # noqa: BLE001: resume() starts another on a later round
                p.log(f"stamping the ruling on {case['deal_id']}: {exc!r}")
        t = threading.Thread(target=go, name=name, daemon=True)
        t.start()
        LATER.append(t)

    def _send_ruling(self, case: dict, stamped: bool) -> None:
        """Write the ruling file again (with the receipts the shelf holds by then), over the answers it was sealed on,
        and hand it to both parties. Under the adjudicator party's lock, so a background resend and a ruling made in
        the window never write the same wire files at once (wire.send writes through one temporary path per file)."""
        record = case["ruling"]
        with self.party._lock:
            again = self.rule(case, record["row"], record["value"], record["against"],
                              decided_by=record.get("decided_by", ""), answers=record.get("answers"),
                              ordered=record.get("remedy"))
            basis = {k: record.get(k, "") for k in ("row", "value", "against", "decided_by")}
            for side in ("buyer", "seller"):
                wire.hand_json(self.home, ADJUDICATOR, case["parties"][side], case["deal_id"], "basis", basis)  # first
                wire.hand_to_buyer(self.home, ADJUDICATOR, case["parties"][side], case["deal_id"], "ruling", again["file"])
            self._send_binding(case)
            wire.send_json(self.home, ADJUDICATOR, case["deal_id"], "ruling-sent", {"at": _now()})
            if stamped:
                wire.send_json(self.home, ADJUDICATOR, case["deal_id"], "ruling-stamped", {"at": _now()})

    def _send_binding(self, case: dict) -> None:
        """Hand the deal's buyer the controller-binding record (:func:`binding_record`), for every ruled deal: the buyer's
        ``deal report`` passes it with the ruling file, so the report says the adjudicator is not independent (the operator
        runs both). Written once per deal and kept, so a ruling sent again never moves the window. Not sent to the seller:
        a hosted seller is not the operator's party, and only a party the operator runs carries the shared-operator claim."""
        buyer = case["parties"]["buyer"]
        seed = Path(self.home).expanduser() / buyer / "deal" / "signing.seed"
        dest = (wire.path(self.home, buyer, case["deal_id"], "binding") if wire.transport() == "wire" else
                wire.outbox_path(self.home, ADJUDICATOR, buyer, case["deal_id"], "binding"))
        if dest.exists() or not seed.is_file():
            return
        wire.hand_json(self.home, ADJUDICATOR, buyer, case["deal_id"], "binding", binding_record(self.key_file, seed))

    def entries(self, case: dict, deadline: float | None = None) -> list[dict]:
        """Whether each party entered the ruling, from the copies they sent back after entering it
        (``deal ruling entries``). With ``deadline`` (``time.monotonic``) the read is over by then or refused."""
        args = ["ruling", "entries", "--deal", case["deal_id"], "--ruling", case["ruling"]["ruling"]]
        sent = 0
        for side in ("buyer", "seller"):
            book = wire.path(self.home, ADJUDICATOR, case["deal_id"], f"book-{side}")
            proof = wire.path(self.home, ADJUDICATOR, case["deal_id"], f"proof-{side}")
            if book.is_file():
                args += ["--copy", str(book)] + (["--proof", str(proof)] if proof.is_file() else [])
                sent += 1
        if not sent:
            return []
        if deadline is not None:
            return self.party.run_by(deadline, *args)["entries"]
        return self.party.run(*args)["entries"]


# -- what a party does with the adjudicator ---------------------------------------------------------

def send_dispute(home: Path, dispute_file: Path, deal_id: str, buyer: str, seller: str) -> None:
    """The buyer hands its dispute to the adjudicator, with who the deal's buyer and seller are on the stage. Refused when
    the endpoint has not taken both (they stay queued and go on a later sync)."""
    named = json.dumps({"buyer": buyer, "seller": seller}).encode()
    # one batch, in this order: the endpoint takes a dispute only of a named deal
    files = [("parties", named), ("dispute", Path(dispute_file).read_bytes())]
    if public_url():  # the endpoint takes no parties over the network then: :func:`name_parties` wrote them
        files = files[1:]
    if not link.batch_to_adjudicator(home, buyer, deal_id, files):
        raise pt.Refused("the adjudicator's endpoint has not taken the dispute yet; it goes on the next sync")


#: How long after a dispute arrives a hosted seller still asks the adjudicator for anything: the wait to rule, then the
#: ruling's stamp and the proof of the entry.
DISPUTE_OPEN_S = RULE_AFTER_S + LATER_S


def open_dispute(handled: Path, now: float) -> bool:
    """Whether a party's ``handled`` folder holds a dispute taken less than :data:`DISPUTE_OPEN_S` ago (the mark's text is
    the time it was sealed)."""
    for f in handled.glob("*.dispute"):
        try:
            if now - float(f.read_text()) < DISPUTE_OPEN_S:
                return True
        except (OSError, ValueError):
            continue
    return False


def mark_for(named: dict) -> str:
    """A hosted seller's mark of a disputable deal: the adjudicator's key and the address the agreement names."""
    return json.dumps([named.get("key_id"), named.get("rules_url")])


def marked_key(mark: Path) -> str:
    """The adjudicator's key of a marked deal, "" when there is no mark or the configured address has changed since."""
    try:
        key, url = json.loads(mark.read_text())
    except (OSError, ValueError, TypeError):
        return ""
    return agreed_here({"key_id": key, "rules_url": url})


def record_of(file: Path) -> tuple[str, str]:
    """The record type and deal id a record file states, read before it is kept: ``deal receive`` then verifies that the
    record is what it states. ("", "") when the file holds no record."""
    try:
        record = json.loads(Path(file).read_text())["record"]  # what one party hands another: the record under "record"
        block = (record.get("payload") or record.get("agent_input"))["x-deal-v1"]
        return str(block["record_type"]), str(block["deal_id"])
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return "", ""


def name_parties(home: Path, deal_id: str, buyer: str, seller: str, buyer_key: str, seller_key: str) -> None:
    """The buyer's own process names a deal's two parties and their keys to its adjudicator, from the agreement both
    signed. The public endpoint judges every call about the deal against these keys."""
    link.register(home, seller, seller_key)
    wire.send_json(home, ADJUDICATOR, deal_id, "keys", {"buyer": buyer_key, "seller": seller_key})
    wire.send_json(home, ADJUDICATOR, deal_id, "parties", {"buyer": buyer, "seller": seller})


#: How ``deal respond``'s refusals begin when the share gate holds back the copy (capsulectl-deal's deal_share_gate.go and
#: deal_v1_report.go: a private value, a card number, a code, a personal detail): final for that request. Any other
#: refusal is raised.
SHARE_REFUSALS = ("refusing to write the shared copy", "refusing to write the audit copy")


def answer_requests(home: Path, p: pt.Party, me: str, side: str, say,
                    requester: Callable[[str], str] | None = None) -> list[str]:
    """Answer each request the adjudicator sent this party, in full (``deal respond``): its whole deal book and the copy it
    holds of the other side's. ``side`` is this party's side (``buyer`` or ``seller``). The requester is the adjudicator key
    the stage publishes; capsulectl answers only when that key is the adjudicator the deal's agreement names (the request
    itself carries no signature). ``requester``: for a party with no stage of its own (a hosted seller), the adjudicator key of a
    deal as that deal's agreement names it, "" to answer nothing about it; such a party answers only a request about the
    deal it arrived for. Returns the deals answered now."""
    done = []
    link.from_adjudicator(me)
    for deal_id, f in wire.pending(home, me, "adjrequest"):
        key = requester(deal_id) if requester else ""
        if requester and not (key and _asks_about(f, deal_id)):
            continue  # no deal of its adjudicator's, or a request naming another deal's books
        mark = p.dir / "handled" / f"{deal_id}.adjanswer"
        again = mark.parent / f"{deal_id}.adjanswer.again"  # answer_again: the book changed since an answer began (Codex on #1920)
        if mark.exists() and not again.exists():
            if _asks_about(f, deal_id):
                _send_offer_late(home, p, deal_id, side, say)
            continue
        if again.exists():  # answered from an older book: answered again as if for the first time, so a try that
            mark.unlink(missing_ok=True)  # fails or waits for its stamp is retried on later rounds like any first answer
        again.unlink(missing_ok=True)  # before the book is read: a change after this asks for another answer
        out = p.tmp("answer.json")
        # An answer rests on a checkpoint, as a report does, and the records it carries are timed only by a stamp the
        # witness took before it was made. So it waits for a taken stamp, retried on later rounds, for up to
        # ANSWER_WAIT_S after the request first came; past that it goes anyway (its records then read untimed), so a
        # witness that keeps failing never leaves the adjudicator without an answer.
        first = p.dir / "handled" / f"{deal_id}.adjrequest-seen"
        if not first.exists():
            first.parent.mkdir(exist_ok=True)
            first.write_text(str(time.time()))
        try:
            p.wait_checkpoint(12)
        except pt.Refused:
            if time.time() - float(first.read_text() or 0) < ANSWER_WAIT_S:
                continue  # stamped again on the next round
            say(f"the adjudicator's request for deal {deal_id[5:13]}: {pt.WITNESS_NAME} took no stamp in "
                f"{ANSWER_WAIT_S} s; answered without one (your records read untimed)")
        # read before ``deal respond`` adds its records, while the checkpoint just taken still covers the book
        offer = _signed_offer(p, deal_id) if _asks_about(f, deal_id) else None
        try:
            got = p.run("respond", "--request", str(f), "--requester", key or named_key(home), "--output", out)
        except pt.Refused as exc:
            if "after its last checkpoint" in str(exc):
                continue  # a record sealed since the stamp: stamped again on the next round
            if not any(said in str(exc) for said in SHARE_REFUSALS):
                raise
            # this party's records refuse to give the copy: its answer to the request, not the end of the run; the
            # adjudicator rules on what it has
            got = {"outcome": "refused", "error": str(exc)}
        if got.get("outcome") != "artifact":
            p.log(f"the adjudicator's request for deal {deal_id}: deal respond said {json.dumps(got)}")
            say(f"the adjudicator's request for deal {deal_id[5:13]} was not answered: your records refused it for your "
                "books, so it is not tried again")
            mark.parent.mkdir(exist_ok=True)
            mark.touch()  # a refusal is final for that request: it is not tried again every round
            continue
        if offer:  # before the answer, so the adjudicator never has an answer still waiting for its offer
            link.to_adjudicator(home, me, deal_id, f"offer-{side}", offer)
        if not link.to_adjudicator(home, me, deal_id, f"answer-{side}", out):
            continue  # queued, not taken yet: not said as sent; answered again on a later round
        say(books_sent_line(deal_id, bool(offer)))  # before the mark: a stop between the two never loses the line
        mark.parent.mkdir(exist_ok=True)
        mark.touch()
        done.append(deal_id)
    return done


def answer_again(p: pt.Party, deal_id: str) -> None:
    """Have the adjudicator's request for ``deal_id`` answered again, with what this party's book now holds: an answer
    under way when this is called still leaves the next round to answer (:func:`answer_requests`)."""
    (p.dir / "handled").mkdir(exist_ok=True)
    (p.dir / "handled" / f"{deal_id}.adjanswer.again").touch()


def _asks_about(request: Path, deal_id: str) -> bool:
    """Whether a request is about the deal its file is named for, the one ``deal respond`` checks the requester for: only
    then does that deal's offer go with the answer."""
    try:
        return json.loads(request.read_text())["subject"]["correlation"] == deal_id
    except (OSError, ValueError, KeyError, TypeError):
        return False


def _signed_offer(p: pt.Party, deal_id: str, wait: float = 0) -> str | None:
    """The deal's signed offer pair, as this party's own copy holds it (``deal report --bundle``, ``book.offer``), written
    to a file; None when the copy cannot be made or holds none (logged; tried again by :func:`_send_offer_late`)."""
    try:
        copy = json.loads(p.bundle(deal_id, "keep", wait=wait).read_text())
        offer = copy["extensions"]["x-deal-v1"]["book"]["offer"]
    except (pt.Refused, OSError, ValueError, KeyError, TypeError) as exc:
        p.log(f"deal {deal_id}: no signed offer to send the adjudicator yet: {exc!r}")
        return None
    return p.write("offer.json", offer)


def _send_offer_late(home: Path, p: pt.Party, deal_id: str, side: str, say) -> None:
    """For a request answered without the offer (before the offer was sent at all, or when the copy could not be made):
    send it once. A request that was refused has no answer at the adjudicator and gets nothing."""
    if (not link.adjudicator_has(home, p.name, deal_id, f"answer-{side}")
            or link.adjudicator_has(home, p.name, deal_id, f"offer-{side}")):
        return
    offer = _signed_offer(p, deal_id, wait=12)
    if offer and link.to_adjudicator(home, p.name, deal_id, f"offer-{side}", offer):
        say(f"the signed offer of deal {deal_id[5:13]} sent to the adjudicator")


def books_sent_line(deal_id: str, offer: bool = True) -> str:
    """A party's books going to the adjudicator, as its activity says it (an event, evidencebook-skills#336)."""
    what = ("your own book, the copy you hold of the other side's, and the deal's signed offer" if offer else
            "your own book and the copy you hold of the other side's")
    return f"the adjudicator asked for your books of deal {deal_id[5:13]}: sent in full ({what})"


def _hand(home: Path, me: str, deal_id: str, kind: str, file: str | Path) -> None:
    """Hand the adjudicator a file, or raise: a queued file is not yet its, so nothing is recorded as sent and the
    caller's next round tries again."""
    if not link.to_adjudicator(home, me, deal_id, kind, file):
        raise pt.Refused(f"the adjudicator's endpoint has not taken the {kind} yet")


#: The words of capsulectl's refusal of a proof for a copy no stamp covers yet (``deal checkpoint proof``).
NO_STAMP_YET = "no stamp covers the checkpoint"


def _covering_proof(p: pt.Party, deal_id: str, copy: Path, wait: float = 30) -> Path:
    """The stamp proof of ``copy``. A report makes its own checkpoint and waits for no tick, so right after a step no
    stamp covers it yet: then the next tick is waited for, and the proof made of that same copy."""
    try:
        return p.proof(deal_id, copy)
    except pt.Refused as exc:
        if NO_STAMP_YET not in str(exc):
            raise
    p.wait_checkpoint(wait, witness=False)
    return p.proof(deal_id, copy)


def send_book(home: Path, p: pt.Party, deal_id: str, side: str, say) -> Path:
    """After entering a ruling, send the adjudicator this party's copy (``deal report --share adjudicator``) so it can read
    the entry (``deal ruling entries``), with the stamp proof of the checkpoint it rests on. Returns the copy sent."""
    copy = p.bundle(deal_id, "adjudicator", "the deal's adjudicator")
    proof = _covering_proof(p, deal_id, copy)  # before anything is handed over: a retry must not send a second copy
    _hand(home, p.name, deal_id, f"book-{side}", copy)
    _hand(home, p.name, deal_id, f"proof-{side}", proof)
    say("your book, with the ruling entered, sent to the adjudicator"
        + ("" if _receipts(proof) or not pt.witnessed() else
           f"; not time-stamped yet ({pt.WITNESS_NAME} has not taken its stamp)"))  # a fact, no promise (#685)
    return copy


#: How often a party looks for the witness's receipt of a book it sent without one (send_proof_once_witnessed).
PROOF_EVERY_S = 20


def _receipts(proof: Path) -> bool:
    try:
        return bool(json.loads(Path(proof).read_text()).get("witness_receipts"))
    except (OSError, ValueError):
        return False


def send_proof_once_witnessed(home: Path, p: pt.Party, deal_id: str, copy: Path, side: str, say) -> Path | str | None:
    """For a book sent before the witness took the stamp it rests on, at most every :data:`PROOF_EVERY_S`: deliver
    pending stamps (``deal tick``), make that copy's stamp proof again and, once it carries the witness's receipt, send it
    to the adjudicator, so ``deal ruling entries`` shows the entry time-stamped (evidencebook-skills#328). A proof is
    always of its own copy (capsulectl binds them). When the book has changed since (a later statement or ruling file),
    no later stamp covers the old copy, so one new copy is made, once per process (a shared copy seals a disclose
    record, so a copy every round would keep changing the book), and, once its own proof carries a receipt, both go.

    Returns the copy whose time-stamped proof was sent, :data:`GAVE_UP` once after :data:`PROOF_GIVE_UP_S` (said, and
    not tried again by this process), or None when there is nothing new this round. The pace and the deadline are this
    process's own (:data:`_PROOF_TRIES`): a reopened window is a new process and starts again, with nothing on disk to
    carry an old deadline over."""
    key, now = (p.dir, deal_id), time.time()
    first, last = _PROOF_TRIES.get(key, (now, 0.0))
    copy = _NEW_COPY.get(key, copy)
    if first is None or now - last < PROOF_EVERY_S:  # gave up in this process, or tried less than PROOF_EVERY_S ago
        return None
    if now - first > PROOF_GIVE_UP_S:
        _PROOF_TRIES[key] = (None, now)
        p.log(f"deal {deal_id}: this party's time-stamped book not sent to the adjudicator in {PROOF_GIVE_UP_S} s; "
              "stopped trying")
        say(f"your book of deal {deal_id[5:13]}: its time-stamp could not be sent to the adjudicator in "
            f"{PROOF_GIVE_UP_S // 60} minutes; the ruling is entered. Reopening this window tries again.")
        return GAVE_UP
    _PROOF_TRIES[key] = (first, now)
    p.tick()
    for c in ([copy] if copy.is_file() else []) + ([None] if key not in _NEW_COPY else []):
        if c is None:  # the book changed since that copy: one new copy, on the checkpoints there are
            try:
                c = p.bundle(deal_id, "adjudicator", "the deal's adjudicator")
            except pt.Refused:
                return None
            _NEW_COPY[key] = c
        try:
            proof = p.proof(deal_id, c)
        except pt.Refused as exc:
            if NO_STAMP_YET not in str(exc):
                raise
            return None  # the next tick covers it
        if _receipts(proof):
            # the book and its own proof go together every time, so a retry after a half-sent pair never leaves the
            # adjudicator one copy's proof beside another copy's book
            _hand(home, p.dir.name, deal_id, f"book-{side}", c)
            _hand(home, p.dir.name, deal_id, f"proof-{side}", proof)
            # the party's log, not the person's screen: this is background bookkeeping that finishes after the run
            # reads as over, and a line after the last answer looked like something was still to do (#1902)
            p.log(f"your book of deal {deal_id[5:13]}, with the ruling entered, is now time-stamped by "
                  f"{pt.WITNESS_NAME}; sent to the adjudicator")
            return c
    return None


#: How long a party keeps looking for its book's witness receipt (send_proof_once_witnessed).
PROOF_GIVE_UP_S = 900
#: send_proof_once_witnessed stopped looking, in this process.
GAVE_UP = "gave up"
#: Per party folder and deal: when this process first tried, and when it last tried (first None: it gave up).
_PROOF_TRIES: dict[tuple[Path, str], tuple[float | None, float]] = {}
#: Per party folder and deal: the one new copy this process made (send_proof_once_witnessed), tried from then on.
_NEW_COPY: dict[tuple[Path, str], Path] = {}
