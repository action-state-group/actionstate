# SPDX-License-Identifier: Apache-2.0
"""The unilateral receipt module, ``capsuleviewer.receipt.unilateral/v0``: one
party's own receipt for one deal, over an ``x-deal-v0`` bundle that carries no
composition and is not a seller's copy (its manifest forbids the seller kind,
and ``canRender`` declines a copy whose sealed records show a seller's side,
``role.sealed_side``: the seller receipt, ``seller.py``, is that copy's).

Depth (presentation contract section 9):

* **L0, what matters:** the deal, the item, the amount and where it stands;
  for a shared copy, which audience it was cut for and what was left out; the
  witness and countersign rungs. A part whose step is withheld shows WITHHELD
  in its place, never a guess.
* **L1, why:** what you asked (in your words, only when their opening matches
  the sealed commitment), what the agent proposed and how it was checked, what
  you approved, the merchant's own evidence, what the agent did, where the deal
  stands, statements made to the other side, what was told to whom, dates,
  cancellations, anomalies and what the receipt does not claim. Each step
  shows its disclosure state and its place in the log; a disclosed step also
  shows the facts it seals.
* **L2, verify:** the verifier's checks as reported, then every record with
  its disclosure state, place in the log and signing key, who sealed them and
  the wording pack this page was worded with.

One level of details (the consumer convention): L0 is always visible, and L1
and L2 are each one ``<details>``; nothing inside them is a ``<details>``, so
a reader never opens a toggle inside a toggle. An item's steps, a merchant
email and a cancellation are sections inside L1, shown when L1 is open.

A ``keep`` copy, the owner's own file, carries the PRIVATE banner in L0: a
share sheet can still forward this file, and the banner is what says it is
not the copy to send. A copy cut for anyone else never carries it.

Every word on the page is the wording pack's or the sealed report's (shown as
capsulectl's sealed text). Nothing is read from a bundle-carried presentation
setting. The module never verifies: the gate and every disclosure state arrive
decided, and committed words go through the core's binding service.

One instance renders one page: it is made with that page's wording pack,
depth, audience and the verifier's assurance for that bundle, and holds the
kit only for the render it is in.
"""
from __future__ import annotations

import json
import re
from collections.abc import Iterable, Mapping, Sequence
from dataclasses import dataclass
from html import escape
from importlib import resources

from ..binding import check_opening
from ..context import VerifiedBundleContext
from ..kit.components import VERIFICATION_OUTCOMES, EvidenceItem, Markup, Metric, VerificationResult
from ..kit.contract import KitServices, ModuleManifest
from ..registry import Manifest
from ..verifier_report import Assurance
from ..wording import PLACEHOLDER, WordingPack
from .model import Binder, Committed, Fact, Item, Move, ReceiptModel, ReceiptUnavailable, Step, build_receipt
from .role import SELLER_KIND, sealed_side, seller_kind_engaged
from .sides import ACTIONS, CASE_TONE, Missing, plain_date, plain_time

DEPTHS = ("L0", "L1", "L2")
# The values this module fills, per wording key; every other key takes none.
PLACEHOLDERS: Mapping[str, frozenset[str]] = {
    # The v1 deal receipt (static/receipt_core.js, kind "deal"; evidencebook#461 section 9)
    # has no Python twin; these name the pack's placeholders for it.
    "deal.start.by": frozenset({"by"}),
    "deal.as_of": frozenset({"at"}),
    "deal.row.value": frozenset({"value"}),
    "deal.row.remedy": frozenset({"remedy"}),
    "deal.row.ruling": frozenset({"value", "side"}),
    "deal.row.ruling.bare": frozenset({"value"}),
    "deal.row.check": frozenset({"check"}),
    "deal.rests.own": frozenset({"size"}),
    "deal.rests.counterparty": frozenset({"counted"}),
    "deal.rests.fork": frozenset({"at"}),
    "deal.rests.witnesses": frozenset({"count"}),
    "shared.counterparty": frozenset({"kinds"}),
    "shared.adjudicator": frozenset({"kinds"}),
    "countersign.some": frozenset({"statuses"}),
    "summary.standalone": frozenset({"status"}),
    "merchant.order": frozenset({"order"}),
    "merchant.signature": frozenset({"text"}),
    "merchant.seal": frozenset({"text"}),
    "merchant.approved_basis": frozenset({"basis"}),
    "lifecycle.as_of": frozenset({"text", "at"}),
    "lifecycle.later": frozenset({"text", "at"}),
    "step.position": frozenset({"n", "at"}),
    "verify.tested": frozenset({"verifier", "checks"}),
    "verify.reported": frozenset({"verifier"}),
    "verify.checks_all": frozenset({"checks", "outcome"}),
    "verify.check_one": frozenset({"name", "outcome"}),
    # A node's own log is a self-report, so "Checked by" would be wrong; the key is for views that
    # show one (the mesh-llm console, #376). No receipt module draws it.
    "verify.self_reported": frozenset({"verifier", "checks"}),
    "record.short": frozenset({"head", "tail"}),
    "step.line": frozenset({"text"}),
    "step.log": frozenset({"seq", "leaf", "log"}),
    "provenance.by": frozenset({"producers"}),
    "summary.sealed": frozenset({"producer"}),
    "summary.lines": frozenset({"producer"}),
    "merchant.intro": frozenset({"producer"}),
    "wording.provenance": frozenset({"id", "sha"}),
    # The bilateral module's (``bilateral.py``); one pack words both.
    "deal.agree": frozenset({"deal"}),
    "deal.one": frozenset({"deal"}),
    "deal.mismatch": frozenset({"deals"}),
    "party.heading": frozenset({"role", "member"}),
    "join.line": frozenset({"basis", "declared", "derived"}),
    "corroboration.redundant": frozenset({"reasons"}),
    # The receipt's sides (``sides.py``).
    "sides.half": frozenset({"role"}),
    "sides.missing.absence": frozenset({"start", "end"}),
    "sides.missing.refusal.policy_declined": frozenset({"date"}),
    # The errand's journey: capsulectl's own keys, mirrored (tests/test_receipt_journey.py).
    "journey.agent.act.pay": frozenset({"amount"}),
    "journey.agent.act.pay.within": frozenset({"amount", "limit"}),
    "journey.agent.chose.item": frozenset({"item"}),
    "journey.agent.couldnt": frozenset({"reason"}),
    "journey.agent.couldnt.who": frozenset({"reason", "who"}),
    "journey.agent.options": frozenset({"count"}),
    "journey.agent.told": frozenset({"classes", "who"}),
    **{f"journey.user.{answer}.{kind}": frozenset({"amount"}) for answer in ("approved", "declined") for kind in ("commit", "offer", "pay")},
    **{f"journey.user.{answer}.share_contact": frozenset({"classes"}) for answer in ("approved", "declined")},
    "journey.user.switched": frozenset({"who"}),
    "journey.user.switched.item": frozenset({"item"}),
}
SHARED_AUDIENCES = ("counterparty", "adjudicator")


def _load(name: str) -> Manifest:
    return json.loads(resources.files(__package__).joinpath(name).read_text(encoding="utf-8"))


def draft_manifest(raw: Manifest) -> ModuleManifest:
    """The kit contract's draft manifest type, from the contract's JSON form."""
    requires, forbids = raw["requires"], raw.get("forbids", {})
    return ModuleManifest(
        id=raw["id"],
        bundle_kind=requires["bundle_kind"],
        audiences=tuple(raw["audiences"]),
        formats=tuple(raw["formats"]),
        profiles=tuple(requires.get("profiles", ())),
        extensions_required=tuple(requires.get("extensions", {}).get("required", ())),
        forbids=tuple(forbids.get("profiles", ())) + tuple(forbids.get("extensions", ())),
        fallback=raw["fallback"],
        priority=raw.get("priority", 0),
        namespace=raw["spec_version"],
    )


def _forbidding_the_seller_kind(raw: Manifest) -> Manifest:
    """*raw* with ``SELLER_KIND`` added to its forbidden extensions: a seller's
    copy is the seller receipt's (``seller.py``), never this module's."""
    forbids = raw["forbids"]
    return {**raw, "forbids": {**forbids, "extensions": [*forbids["extensions"], SELLER_KIND]}}


UNILATERAL_MANIFEST = _forbidding_the_seller_kind(_load("manifest-unilateral.json"))


def unilateral_manifest(forbid_profiles: Sequence[str] = ()) -> Manifest:
    """The module's manifest, with *forbid_profiles* added to its ``forbids``.

    The shipped manifest names no producer's profile. A deployment that also
    registers a module selected by a producer-named profile (a rules module,
    say) passes that profile here at render time, like the wording pack, so the
    two can never both match one bundle (contract section 4.4: precedence is
    stated with ``forbids``, never with a number)."""
    forbids = UNILATERAL_MANIFEST["forbids"]
    extra = [p for p in forbid_profiles if p not in forbids["profiles"]]
    return {**UNILATERAL_MANIFEST, "forbids": {**forbids, "profiles": [*forbids["profiles"], *extra]}}


@dataclass(frozen=True)
class Levels:
    """One copy, drawn: L0's headline and notes, L1's and L2's sections, and
    whether each opens at the page's depth."""

    headline: Markup
    notes: tuple[Markup, ...]
    l1: tuple[str, ...]
    l2: tuple[str, ...]
    l1_open: bool
    l2_open: bool


def _m(text: str) -> Markup:
    return Markup(text)


def _el(tag: str, content: str, **attrs: str) -> Markup:
    # ``class_`` is ``class``; every other ``_`` in a keyword is ``-`` (``data_record`` -> ``data-record``).
    rendered = "".join(f' {k.rstrip("_").replace("_", "-")}="{escape(v, quote=True)}"' for k, v in attrs.items())
    body = content if isinstance(content, Markup) else escape(content)
    return _m(f"<{tag}{rendered}>{body}</{tag}>")


def _join(parts: Iterable[str]) -> Markup:
    return Markup("").join(parts)


# The rail a sealed action names when no money moved; stated once near the top of the page.
TEST_RAIL = "simulated"
# The check the page words as its own single time-stamp sentence (the witness rung), not as a test.
WITNESS_CHECK = "witnesses"
_TIME_MARK = "\x00"
# A shown record id: its first eight and last four hex digits; the whole id is one tap away.
SHORT_HEAD, SHORT_TAIL = 8, 4


def _is_rail(f: Fact) -> bool:
    return f.name == "rail" and f.kind == "token"


def _test_money(model: ReceiptModel) -> bool:
    """Every rail the steps name is the simulated one, and at least one is named: only then is "test
    money" true of the deal, and only then is the per-step rail row left to that one line."""
    rails = [f for s in model.steps for f in s.facts if _is_rail(f)]
    return bool(rails) and all(f.value == TEST_RAIL for f in rails)


def time_el(at: str) -> Markup:
    """A sealed instant as a ``data-time`` span: the words say UTC (a script-free page cannot
    know the reader's zone), and the module-slot script rewrites the span into the reader's own."""
    shown = plain_time(at)
    return _el("span", shown, data_time=at) if shown != at else Markup(escape(at))


class UnilateralReceiptModule:
    """``canRender`` / ``buildModel`` / ``render`` over one verified context.
    *pack* supplies every word, *depth* is the shell's opening level,
    *audience* is the audience the page is for (a copy cut for another is
    declined), *assurance* is the verifier's results for this bundle beyond the
    context, *bind* is the core's text-binding service, and *forbid_profiles*
    is render-time manifest configuration (``unilateral_manifest``)."""


    def __init__(
        self,
        pack: WordingPack,
        depth: str = "L0",
        audience: str = "keep",
        assurance: Assurance | None = None,
        bind: Binder = check_opening,
        forbid_profiles: Sequence[str] = (),
    ) -> None:
        if depth not in DEPTHS:
            raise ValueError(f"depth must be one of {DEPTHS}, got {depth!r}")
        self.pack = pack
        self.depth = depth
        self.manifest_json = unilateral_manifest(forbid_profiles)
        self.manifest: ModuleManifest = draft_manifest(self.manifest_json)
        self.audience = audience
        self.assurance = assurance if assurance is not None else Assurance()
        self.bind = bind

    # The page states what the verifier tested itself (``checked_note``), so the shell leaves
    # out its bare outcome badge and the top of the page never says "Verified" alone.
    states_outcome = True

    @property
    def title(self) -> str:
        """The page title: chrome, from the wording pack."""
        return self.w("page.title")

    # ---- the contract -------------------------------------------------------

    def canRender(self, context: VerifiedBundleContext) -> bool:  # noqa: N802 -- the contract's member name
        # A seller's copy, by its packaging or by its own sealed records,
        # is never shown as this module's: a copy whose seller kind was dropped
        # renders no receipt rather than a buyer's (``role.py``).
        if seller_kind_engaged(context) or sealed_side(context) == "seller":
            return False
        try:
            build_receipt(context, self.bind, self.assurance, self.audience)
        except ReceiptUnavailable:
            # Declining is canRender's answer: resolution moves on to the
            # fallback tier (contract 4.3), and nothing of this module is shown.
            return False
        return True

    def buildModel(self, context: VerifiedBundleContext) -> ReceiptModel:  # noqa: N802 -- the contract's member name
        return build_receipt(context, self.bind, self.assurance, self.audience)

    def render(self, model: ReceiptModel, services: KitServices) -> str:
        levels = self.levels(model, services)
        l0: list[str] = []
        if model.demo:
            l0.append(_el("p", self.w("badge.demo"), data_demo="true"))
        l0.append(_el("h2", self.w("page.title.payment" if model.mesh_payment else "page.title")))
        l0.append(self.checked_note(model.verification, model.mesh_payment))
        keep = model.report.audience == "keep"
        if keep:
            l0.append(self.private_banner())
        l0 += [levels.headline, *levels.notes]
        if keep:
            # The holder's own copy and nothing from the other side: no record.
            # The whole page is theirs, so the missing side alone says it.
            l0.append(self.sides("none", [self.missing_half(None, keep=True)], line=False))
        return str(
            _join(
                [
                    _el("div", _join(l0), data_level="L0"),
                    _el("div", services.drilldown(self.w("depth.l1"), *levels.l1, expanded=levels.l1_open) + (self.actions("none") if keep else ""), data_level="L1"),
                    _el("div", services.drilldown(self.w("depth.l2"), *levels.l2, expanded=levels.l2_open), data_level="L2"),
                ]
            )
        )

    def levels(self, model: ReceiptModel, services: KitServices) -> Levels:
        """One copy's content at each depth, drawn with *services*: the pieces
        ``render`` lays out, and a composition lays out once per copy."""
        # The kit for this render; the helpers below draw with it.
        self.kit = services
        l1_open = self.depth in ("L1", "L2")
        return Levels(
            headline=_el("div", self._headline(model), data_headline="true"),
            notes=tuple(self._copy_notes(model)),
            l1=tuple(self._l1(model, l1_open)),
            l2=tuple(self._l2(model)),
            l1_open=l1_open,
            l2_open=self.depth == "L2",
        )

    def private_banner(self) -> Markup:
        """The PRIVATE banner a ``keep`` copy carries in L0, worded by the pack."""
        label = _el("span", self.w("banner.private.label"), class_="cv-badge")
        return _el("p", _join([label, " ", self.w("banner.private.text")]), class_="cv-tone--caution", data_banner="private")

    # ---- the receipt's sides (sides.py) ---------------------------------------

    def sides(self, case: str, halves: Sequence[str], *, keep: bool = True, line: bool = True) -> Markup:
        """The case line (unless *line* is false) and the halves. The case's
        tone is never ``negative``: a missing side is not a finding."""
        parts: list[str] = list(halves)
        if line:
            key = f"sides.case.{case}.shared" if case in ("one_sided", "limit") and not keep else f"sides.case.{case}"
            parts.insert(0, _el("p", self.w(key), class_=f"cv-sides__case cv-tone--{CASE_TONE[case]}", data_case=case))
        return _el("div", _join(parts), class_="cv-sides", data_receipt_case=case)

    def actions(self, case: str) -> Markup:
        """The sentences the holder can say to their agent, one line, on the
        holder's own page only, after L1's drilldown (the design puts them at
        the page's end, so they are not L0)."""
        items = [_el("li", self.w("actions.heading"), class_="cv-actions__heading")]
        items += [_el("li", self.w(k), data_action=k.removeprefix("actions.")) for k in ACTIONS[case]]
        return _el("ul", _join(items), class_="cv-actions", data_actions="true")

    def half(self, kind: str, label: str, body: str, **attrs: str) -> Markup:
        """One side: ``ours`` (blue), ``theirs`` (amber, as received) or
        ``missing`` (grey, dashed)."""
        return _el("div", _join([_el("p", label, class_="cv-half__label"), body]), class_=f"cv-half cv-half--{kind}", data_half=kind, **attrs)

    def missing_half(self, missing: Missing | None, *, keep: bool) -> Markup:
        """The other side when it holds no copy: nothing at all, or an ask
        that went unanswered."""
        if missing is None:
            text = self.w("sides.missing.none")
        elif missing.kind == "refusal":
            text = self.w(f"sides.missing.refusal.{missing.reason}", date=plain_date(missing.window[0]))
        else:
            text = self.w("sides.missing.absence", start=plain_date(missing.window[0]), end=plain_date(missing.window[1]))
        if keep or missing is None or missing.role is None:
            label = self.w("sides.missing.heading")
        else:
            label = missing.role
        attrs = {"data_outcome": missing.kind, "data_party": missing.member} if missing is not None else {"data_outcome": "none"}
        return self.half("missing", label, _el("p", text), **attrs)

    # ---- words --------------------------------------------------------------

    def w(self, key: str, **values: str) -> str:
        """The pack's words for *key*. A key the pack lacks is shown as such,
        never guessed."""
        text = self.pack.fill(key, **values)
        if text is not None:
            return text
        return f"[{key}]"

    def _enum(self, prefix: str, value: str) -> Markup:
        text = self.pack.get(f"{prefix}.{value}")
        if text is not None:
            return Markup(escape(text))
        return _el("span", value, class_="cv-mono", data_unworded=f"{prefix}.{value}")

    def _timed(self, key: str, at: str, **values: str) -> Markup:
        """The pack's words for *key* with the instant *at* drawn by ``time_el`` in its place."""
        # A sealed value may hold the mark itself: it is dropped so it cannot move the instant.
        clean = {k: v.replace(_TIME_MARK, "") for k, v in values.items()}
        before, found, after = self.w(key, at=_TIME_MARK, **clean).partition(_TIME_MARK)
        if not found:
            return Markup(escape(before))
        return _join([before, time_el(at), after])

    def _short(self, capsule_id: str) -> str:
        """A record id, shortened for reading; the page keeps the whole id one tap away."""
        if len(capsule_id) <= SHORT_HEAD + SHORT_TAIL + 1:
            return capsule_id
        return self.w("record.short", head=capsule_id[:SHORT_HEAD], tail=capsule_id[-SHORT_TAIL:])

    def _short_id(self, capsule_id: str) -> Markup:
        """A record id shortened for the records table; the step's own drawer shows the whole id."""
        return _el("span", self._short(capsule_id), class_="cv-mono", data_capsule_id=capsule_id)

    def _p(self, text: str, **attrs: str) -> Markup:
        return _el("p", text, **attrs)

    def _note(self, text: str, **attrs: str) -> Markup:
        return _el("p", text, class_="cv-muted", **attrs)

    # ---- L0 -----------------------------------------------------------------

    def _part(self, part: Fact | str, prefix: str | None = None) -> str:
        if isinstance(part, Fact):
            return str(self._enum(prefix, part.value)) if prefix else part.value
        return self.kit.disclosure_badge(part)

    def _headline(self, model: ReceiptModel) -> Markup:
        h = model.headline
        state = self._enum("state", h.state) if h.state else Markup(escape(self.w("l0.state.missing")))
        # At most three metrics in L0; the deal type is the line they sit under.
        deal_type = _el("p", _join([self.w("l0.deal_type"), ": ", Markup(self._part(h.deal_type, "deal_type"))]), data_deal_type="true")
        return deal_type + self.kit.metric_grid(
            [
                Metric(self.w("l0.item"), Markup(self._part(h.item))),
                Metric(self.w("l0.amount"), Markup(self._part(h.amount))),
                Metric(self.w("l0.state"), state),
            ]
        )

    def _copy_notes(self, model: ReceiptModel) -> list[Markup]:
        """For a shared copy, whom it was cut for and what it leaves out; the
        producer's scope line; the witness and countersign rungs."""
        parts: list[Markup] = []
        if model.report.audience in SHARED_AUDIENCES:
            kinds = ", ".join(model.report.withheld)
            parts.append(self._p(self.w(f"shared.{model.report.audience}", kinds=kinds), data_shared=model.report.audience))
        if model.report.scope:
            parts.append(self._p(model.report.scope, data_sealed_text="scope"))
        parts.append(self._p(self._witness(model), data_rung="witness"))
        parts.append(self._p(self._countersign(model), data_rung="countersign"))
        if _test_money(model):
            parts.append(self._p(self.w("money.test"), class_="cv-tone--caution", data_test_money="true"))
        return parts

    def checked_note(self, result: VerificationResult, plain: bool = False) -> Markup:
        """The verifier's outcome with what it tested and that this page checked none of it:
        the page's top line, in place of the shell's bare outcome badge."""
        wording, tone = VERIFICATION_OUTCOMES[result.outcome]
        pill = _el("span", wording, class_=f"cv-verification__outcome cv-pill cv-tone--{tone}", data_outcome=result.outcome)
        ran = [c for c in result.checks if c.name != WITNESS_CHECK]
        # A mesh payment receipt names each check by what it shows (capsule-viewer#1356).
        def named(name: str) -> object:
            key = f"verify.mesh.{name.replace(' ', '_')}"  # reports write "graph closure"
            return self.w(key) if plain and self.pack.get(key) is not None else name

        # One outcome for every check is said once ("..., all verified"): the phone's L0 stays one screen.
        if ran and len({c.outcome for c in ran}) == 1:
            outcome = VERIFICATION_OUTCOMES[ran[0].outcome][0].lower()
            tested = self.w("verify.checks_all", checks=", ".join(str(named(c.name)) for c in ran), outcome=outcome) if len(ran) > 1 else self.w("verify.check_one", name=named(ran[0].name), outcome=outcome)
        else:
            tested = ", ".join(
                self.w("verify.check_one", name=named(c.name), outcome=self.w("verify.mesh.not_checked") if plain and c.outcome == "not_checked" else VERIFICATION_OUTCOMES[c.outcome][0].lower())
                for c in ran
            )
        if tested:
            text = self.w("verify.tested", verifier=result.verifier, checks=tested)
        else:
            text = self.w("verify.reported", verifier=result.verifier)
        return _el("p", _join([pill, " ", text]), data_checked="true")

    def _witness(self, model: ReceiptModel) -> str:
        if model.witnessed == "pass":
            return self.w("rung.witness_verified")
        if model.witnessed == "fail":
            return self.w("rung.witness_failed")
        if model.witnessed == "withheld":
            return self.w("rung.unwitnessed")
        return self.w("rung.unreported")

    def _countersign(self, model: ReceiptModel) -> str:
        if not model.countersignatures:
            return self.w("countersign.none")
        return self.w("countersign.some", statuses=", ".join(model.countersignatures))

    # ---- steps --------------------------------------------------------------

    def _step(self, step: Step, test_money: bool = False) -> Markup:
        if step.n is not None and step.at:
            label = self._timed("step.position", step.at, n=str(step.n))
        else:
            label = self.w("step.unnumbered")
        log = self.w("step.log", seq=str(step.log.seq), leaf=str(step.log.leaf_index), log=step.log.log_id) if step.log else self.w("step.no_log")
        parts: list[str] = [
            self.kit.evidence_details([EvidenceItem(label, step.disclosure, step.capsule_id, note=log)])
        ]
        if step.line:
            parts.append(self._p(self.w("step.line", text=step.line), data_sealed_text="step-line"))
        if step.disclosure == "disclosed":
            facts = [
                _join([_el("dt", self._fact_label(f.name)), self._fact_value(f)])
                for f in step.facts
                if not (test_money and _is_rail(f))
            ]
            if step.record_type:
                facts.insert(0, _join([_el("dt", self.w("step.type")), _el("dd", step.record_type, class_="cv-mono", data_fact="record_type")]))
            parts.append(_el("dl", _join(facts), data_facts="true"))
        attrs = {"data_record": step.capsule_id, "data_disclosure": step.disclosure}
        if step.log:
            attrs["data_log"] = f"{step.log.log_id}:{step.log.seq}:{step.log.leaf_index}"
        return _el("div", _join(parts), **attrs)

    def _fact_label(self, name: str) -> str:
        """The label of a step's fact *name*."""
        return self.w(f"fact.{name}")

    def _fact_value(self, f: Fact) -> Markup:
        """A token's plain words with its code kept small beside them for checkers; a token
        the pack has no word for, and every amount and count, as sealed."""
        word = self.pack.get(f"value.{f.name}.{f.value.lower()}") if f.kind == "token" else None
        if word is None:
            return _el("dd", f.value, class_="cv-mono", data_fact=f.name)
        if word.lower() == f.value.lower():
            return _el("dd", word, data_fact=f.name, data_token=f.value)  # "Pay pay" would read as a typo
        return _el("dd", _join([word, " ", _el("span", f.value, class_="cv-mono cv-muted", data_code="true")]), data_fact=f.name, data_token=f.value)

    def _steps(self, model: ReceiptModel, ids: Sequence[str]) -> Markup:
        """The steps an item was read from, each as its own record shows it."""
        rows = []
        for cid in ids:
            step = model.step(cid)
            if step is None:
                rows.append(_el("li", _join([self.kit.disclosure_badge("not_present"), " ", _el("span", cid, class_="cv-mono")])))
                continue
            line = step.line or ""
            at = _join([time_el(step.at), " · "]) if step.at else Markup("")
            rows.append(
                _el("li", _join([self.kit.disclosure_badge(step.disclosure), " ", _el("span", _join([at, line]))]), data_step=cid)
            )
        return _el("ol", _join(rows))

    def _item(self, model: ReceiptModel, item: Item, *, open_: bool, prefix: str = "") -> Markup:
        text = _join([prefix, time_el(item.at), " · ", item.text]) if item.at else _join([prefix, item.text])
        if item.flagged:
            text = _join(["⚠️ ", text])
        if not item.steps:
            return self._p(text, data_sealed_text="item")
        # Inside L1 already: the steps are listed under the item, not behind a second toggle.
        return _el("div", _join([self._p(text, data_sealed_text="item"),
                                 self.kit.section(self.w("steps.summary"), self._steps(model, item.steps), level=4)]), data_item="true")

    def _section_steps(self, model: ReceiptModel, section: str) -> list[Markup]:
        test_money = _test_money(model)
        return [self._step(s, test_money) for s in model.steps if s.section == section]

    # ---- L1 -----------------------------------------------------------------

    def _journey_label(self, move: Move) -> str:
        """The words for one move, as capsulectl's deal page words it: a key
        the pack has no word for, or a placeholder with no value, words
        nothing. A reason and the classes told are sealed as tokens; the
        pack's words for them are put in here. An "other" reason is its own
        detail, never a placeholder."""
        template = self.pack.get(move.key)
        if template is None:
            return ""
        facts = dict(move.facts)
        values = {name: value for name, value in facts.items() if name != "detail"}
        if "reason" in facts:
            worded = self.pack.get(f"journey.reason.{facts['reason']}")
            # A reason with no word is said as nothing, as capsulectl's page says it; an "other" with no detail has no value.
            reason = facts.get("detail") if facts["reason"] == "other" else worded or ""
            values.pop("reason", None)
            if reason is not None:
                values["reason"] = reason
        if move.classes is not None:
            named = [self.pack.get(f"class.{c}") or c.replace("_", " ") for c in move.classes]
            values["classes"] = "".join(named) if len(named) < 2 else f"{', '.join(named[:-1])} and {named[-1]}"
        needed = PLACEHOLDER.findall(template)
        if any(name not in values for name in needed):
            return ""
        text = PLACEHOLDER.sub(lambda m: values[m.group(1)], template)
        # A reason the pack has no word for is said as nothing: no empty "()" is left behind
        # (capsulectl's page prints it; capsule-cli#465).
        return re.sub(r"\s+\)", ")", re.sub(r"\s*\(\s*\)", "", text))

    def _journey(self, model: ReceiptModel, open_: bool) -> list[Markup]:
        """"How it went": the errand's moves in order, each as who moved and
        what, opening to the sealed step it was read from. A shared copy
        carries none; a report sealed before journeys has none."""
        r = model.report
        if r.audience in SHARED_AUDIENCES or not r.journey:
            return []
        rows: list[Markup] = []
        said = None
        for move in r.journey:
            step = model.step(move.step) if move.step else None
            # A step this copy does not disclose gives no time: only its row says so.
            when = step.at if step is not None and step.disclosure == "disclosed" else None
            shown = when if when and when != said else None
            said = when or said
            mover = self.pack.get(f"journey_by.{move.by}") or self.w("journey_by.unknown")
            label = self._journey_label(move)
            rows.append(self._item(model, Item(f"{mover} · {label}" if label else mover, (move.step,) if move.step else (), shown), open_=open_))
        return [self.kit.section(self.w("section.journey"), *rows, self._note(self.w("journey_note")))]

    def _committed(self, c: Committed, prefix: str) -> Markup:
        if c.state == "opened" and c.text is not None:
            label = ""
            if c.label:
                worded = self.pack.get(f"class.{c.label}")
                label = f"{worded}: " if worded else ""
            return _join(
                [
                    _el("p", f"{label}“{c.text}”", data_committed=prefix, data_state="opened"),
                    self._note(self.w(f"{prefix}.opened")),
                ]
            )
        if c.state == "committed":
            return _join([self.kit.disclosure_badge("committed"), self._note(self.w(f"{prefix}.committed"), data_committed=prefix, data_state="committed")])
        if c.state in ("withheld", "not_present"):
            return _join([self.kit.disclosure_badge(c.state), self._note(self.w(f"{prefix}.{c.state}"), data_committed=prefix, data_state=c.state)])
        return self._p(self.w(f"{prefix}.mismatch"), data_committed=prefix, data_state="mismatch")

    def _producer(self, model: ReceiptModel) -> str:
        """Who wrote the sealed text, as the records say: the one producer
        every disclosed step names, else "the producer". A page never names a
        tool the record does not (a Goose-sealed report records none)."""
        names = model.producer_names
        # A report carried outside the log is no record of the log, so the
        # steps' producers say nothing of who wrote its text.
        if model.report_checked is None and len(names) == 1 and names[0] is not None:
            return names[0]
        return self.w("provenance.the_producer")

    def _sealed_note(self, model: ReceiptModel) -> Markup:
        """How the report was sealed. A report carried outside the log is
        described by what capsulectl verify reported of it and nothing more:
        this page checks no signature, and does not say the record was
        checked on its own authority."""
        if model.report_checked is None:
            return self._note(self.w("summary.sealed", producer=self._producer(model)), data_sealed="x-deal-v0")
        return self._note(self.w("summary.standalone", status=model.report_checked), data_sealed="x-deal-report")

    def _l1(self, model: ReceiptModel, open_: bool) -> list[str]:
        r = model.report
        out: list[str] = [self._sealed_note(model)]

        out.append(self.kit.section(self.w("section.authorized"), self._committed(model.asked, "asked"), *self._section_steps(model, "authorized")))
        out.extend(self._journey(model, open_))
        out.append(self.kit.section(self.w("section.proposed"), *self._section_steps(model, "proposed")))
        out.append(self.kit.section(self.w("section.approved"), *self._section_steps(model, "approved")))
        out.append(self.kit.section(self.w("section.merchant"), *self._merchant(model, open_)))

        acted: list[str] = [self._note(self.w("summary.lines", producer=self._producer(model)))]
        acted += [self._item(model, i, open_=open_) for i in r.did] or [self._note(self.w("acted.nothing"))]
        if r.money:
            acted.append(self._p(r.money, data_sealed_text="money"))
        acted += self._section_steps(model, "acted")
        if r.did_line:
            acted.append(self._note(r.did_line, data_sealed_text="did-line"))
        out.append(self.kit.section(self.w("section.acted"), *acted))

        if r.lifecycle:
            life: list[str] = [self._p(r.lifecycle, data_sealed_text="lifecycle")]
            life += [
                self._item(model, Item(self._timed("lifecycle.later", i.at or "", text=i.text), i.steps), open_=open_)
                for i in r.later
            ]
            if r.may_change and r.as_of:
                life.append(self._note(self._timed("lifecycle.as_of", r.as_of, text=r.may_change), data_sealed_text="may-change"))
            out.append(self.kit.section(self.w("section.lifecycle"), *life))

        if model.statements:
            heading = f"section.statements.{r.audience}" if r.audience in ("keep", *SHARED_AUDIENCES) else "section.statements.keep"
            body = [self._committed(c, "statement") for c in model.statements]
            out.append(self.kit.section(self.w(heading), *body, *self._section_steps(model, "statements")))

        told = [self._item(model, i, open_=open_) for i in r.told] or [self._note(self.w("told.none"))]
        out.append(self.kit.section(self.w("section.told"), *told, self._note(self.w("told.note"))))

        if r.deadlines:
            lines = _el("ul", _join(_el("li", d.text, data_flagged="true" if d.flagged else "false") for d in r.deadlines))
            extra = [self._note(r.deadline_note)] if r.deadline_note else []
            out.append(self.kit.section(self.w("section.deadlines"), lines, *extra))
        for c in r.cancellations:
            shows = self.kit.section(
                self.w("cancellation.shows"),
                _el("ul", _join(_el("li", p) for p in c.proven)),
                self.kit.section(self.w("cancellation.not_shows"), _el("ul", _join(_el("li", p) for p in c.not_proven)), level=4),
                self._steps(model, c.steps),
                level=3,
            )
            out.append(self.kit.section(self.w("section.cancellation"), shows))

        if not (r.agent_anomalies or r.counterparty_anomalies):
            # One "none", not one per side: nothing is hidden by joining them.
            out.append(self.kit.section(self.w("section.anomalies"), self._note(self.w("anomalies.none"))))
        else:
            anomalies: list[str] = []
            for side, items in (("agent", r.agent_anomalies), ("counterparty", r.counterparty_anomalies)):
                body = [self._item(model, i, open_=open_) for i in items] or [self._note(self.w("anomalies.none"))]
                anomalies.append(self.kit.section(self.w(f"anomalies.{side}"), *body, level=3))
            out.append(self.kit.section(self.w("section.anomalies"), *anomalies))

        other = self._section_steps(model, "other")
        if other:
            out.append(self.kit.section(self.w("section.other"), *other))

        claims = ["claims.tamper", "claims.reported", "claims.merchant"]
        if any(s.disclosure == "withheld" for s in model.steps):
            claims.append("claims.withheld")
        out.append(
            self.kit.section(
                self.w("section.claims"),
                _el("ul", _join(_el("li", self.w(k), data_claim=k) for k in claims)),
                self._note(self.w("claims.scope")),
            )
        )
        return out

    def _merchant(self, model: ReceiptModel, open_: bool) -> list[str]:
        r = model.report
        if not r.merchant:
            return [self._note(self.w("merchant.none"))]
        out: list[str] = [self._note(self.w("merchant.intro", producer=self._producer(model)))]
        if r.email_scope:
            out.append(self._p(r.email_scope, data_sealed_text="email-scope"))
        for m in r.merchant:
            rows = []
            for key, value in m.rows:
                label = self.w("merchant.approved_basis", basis=m.approved_basis) if key == "approved" and m.approved_basis else self.w(f"merchant.{key}")
                rows.append([label, value])
            body: list[str] = [
                self._p(self.w("merchant.signature", text=m.merchant_says), data_merchant_verified="true" if m.verified else "false"),
                self._note(self.w("merchant.seal", text=m.we_say)),
            ]
            if m.key_supplied:
                body.append(self._p(self.w("merchant.key_supplied")))
            if rows:
                body.append(self._facts_table(rows))
            body.append(self._steps(model, m.steps))
            title = self.w("merchant.order", order=m.order_id) if m.order_id else self.w("merchant.email")
            out.append(self.kit.section(title, *body, level=3))
        return out

    def _facts_table(self, rows: Sequence[Sequence[str]]) -> Markup:
        return _el("dl", _join(_join([_el("dt", label), _el("dd", value)]) for label, value in rows))

    # ---- L2 -----------------------------------------------------------------

    def _l2(self, model: ReceiptModel) -> list[str]:
        out: list[str] = [self.kit.verification_details(model.verification)]
        if model.bundle_digest:
            out.append(_el("p", _join([self.w("l2.bundle_digest"), " ", _el("span", model.bundle_digest, class_="cv-mono", data_bundle_digest="true")])))
        rows = []
        for s in model.steps:
            position = str(s.n) if s.n is not None else (self.w("records.report") if s.section == "report" else "")
            kind = s.record_type or self.w("records.unknown")
            log = self.w("step.log", seq=str(s.log.seq), leaf=str(s.log.leaf_index), log=s.log.log_id) if s.log else self.w("step.no_log")
            rows.append([position, kind, self.kit.disclosure_badge(s.disclosure), log, self._short_id(s.capsule_id)])
        out.append(
            self.kit.section(
                self.w("section.records"),
                self.kit.data_table(
                    [self.w("records.step"), self.w("records.kind"), self.w("records.disclosure"), self.w("records.log"), self.w("records.id")],
                    rows,
                ),
                level=3,
            )
        )
        producers = self.w("provenance.then").join(p if p is not None else self.w("provenance.unrecorded") for p in model.producers)
        prov: list[str] = [self._note(self.w("provenance.by", producers=producers), data_provenance="true")]
        if model.report.instructions:
            prov.append(self._note(model.report.instructions, data_sealed_text="instructions"))
        prov.append(self._note(self.w("wording.provenance", id=self.pack.id, sha=self.pack.wording_sha256 or "-")))
        out.append(self.kit.section(self.w("section.provenance"), *prov, level=3))
        return out
