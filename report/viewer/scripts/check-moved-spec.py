#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""Check that the spec text moved from agent-action-capsule changed only as declared.

spec/presentation-contract-v0.md, spec/contract-report-module-v1.md and
spec/presentation-builder-v0.md moved here from agent-action-capsule (AAC#379).
For each, this script reads the AAC source at the pinned revision AAC_REV,
applies the declared edits below, and checks that what results equals this
repository's file paragraph by paragraph, byte for byte. It prints, for each
paragraph, its AAC lines and its lines here, so a reviewer checks the declared
edits instead of every word.

The declared edits, per file, are the only differences allowed:

- INSERTS: new paragraphs (the licence line and the move note) after an AAC line.
- REMOVALS: AAC line ranges that stay in agent-action-capsule, each replaced by
  a citation.
- REWRITES: (old, new) pairs. Each old string occurs exactly once in the text
  that is kept, and is replaced by the new one. They are repository paths and
  "this repository" phrasing that now must name agent-action-capsule, and the
  clauses kept from a paragraph whose other parts stay there.
- AMENDMENTS: (old, new) pairs made after the move, in this repository, each
  naming the change that made it. They are not part of the move.

Usage:
    python3 scripts/check-moved-spec.py [--aac PATH]
    python3 scripts/check-moved-spec.py --rev    # print AAC_REV

PATH (or the AAC_CHECKOUT environment variable) is a clone of
agent-action-capsule that holds AAC_REV. Without one the check is skipped with
a message, and exits 0; CI always gives one.
"""
from __future__ import annotations

import argparse
import os
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

AAC_REV = "60a5b119a1a979b1970d22caec8577eac0bb59e8"

# The builder spec's chart-specs paragraph (capsule-viewer#82), amended in whole.
CHART_SPECS_PARAGRAPH = (
    "**Chart specs.** `charts` is an ordered list of chart specs, each a Vega-Lite v5 document in the\n"
    "closed subset of `docs/design/chart-spec.md`, checked against the dataset the bundle's Evidence\n"
    "Result names (`plan_ref` and `dataset_ref`, agent-action-capsule `spec/evidence-result-v0.md`\n"
    "§7.3). After resolving, the builder checks every spec against the scoped, verified bundle; when\n"
    "any spec fails, it writes no page in any packaging and fails with `PresentationBuildError`, naming\n"
    "each failing spec by its position and its refusal reason. A bundle that did not verify, or whose\n"
    "root is not a Result naming a disclosed dataset, fails every spec (`chart-no-dataset`). The\n"
    "`html` and `embedded` packagings carry the specs in the page's render options; the page runtime\n"
    "checks them again and draws each in L1, or the core's notice in place of a spec that fails. The\n"
    "`static` page carries the drawn charts and no spec. A `fragment` cannot carry them\n"
    "(`fragment-has-charts`). The page's \"How this page was checked\" section states each spec's\n"
    "SHA-256, over its JCS. An entry with a `view` member is a calendar or by-period view\n"
    "(`docs/design/report-views.md`), a set of chart specs checked together; it is checked, carried\n"
    "and stated the same way. With no `charts`, every packaging is unchanged byte for byte. The Go\n"
    "offline builder (`OfflineOptions.Charts`) checks the specs with `go/chartspec` and carries them\n"
    "the same way."
)
REPO = Path(__file__).resolve().parent.parent

# Citations to text that stays in agent-action-capsule: its
# spec/verification-display-v0.md, which keeps the presentation contract's
# section numbers, and its REGISTRY.md section 14 deprecation table (AAC#379).
def vd(section: str) -> str:
    return f"agent-action-capsule's `spec/verification-display-v0.md` {section}"


DEPRECATION = "agent-action-capsule's `spec/REGISTRY.md` §14"
LICENCE_LINE = "<!-- SPDX-License-Identifier: BSD-3-Clause -->"


def move_note(source: str) -> str:
    return (
        "> **Moved.** This document moved here from agent-action-capsule's\n"
        f"> `{source}` at `{AAC_REV}`\n"
        "> (AAC#379). It changed only by the declared edits that `scripts/check-moved-spec.py` lists\n"
        "> and checks: repository paths that now name agent-action-capsule, and citations where text\n"
        "> that stays there was. It is BSD-3-Clause, as it was there (agent-action-capsule's\n"
        "> `LICENSING.md` section 2; the text is `LICENSE-BSD-3-Clause`), not Apache-2.0 like the rest\n"
        "> of this repository."
    )


@dataclass
class Move:
    source: str
    target: str
    inserts: list = field(default_factory=list)  # (after AAC line, text)
    removals: list = field(default_factory=list)  # (first AAC line, last AAC line, citation)
    rewrites: list = field(default_factory=list)  # (old, new)
    amendments: list = field(default_factory=list)  # (old, new, the change that made it)


CONTRACT = Move(
    source="spec/presentation-contract-v0.md",
    target="spec/presentation-contract-v0.md",
    inserts=[
        (0, LICENCE_LINE),
        (1, move_note("spec/presentation-contract-v0.md")),
    ],
    removals=[
        # Section 4.2: the deprecation table goes to AAC REGISTRY section 14.
        (
            325,
            333,
            "  The aliases `outcome-report/v1` and `eu-ai-act-compliance/v1` have no reader and no manifest\n"
            "  (capsule-viewer#97): a block of either is engaged whenever present and selects nothing. The releases\n"
            f"  that deprecated and removed them are in {DEPRECATION}.",
        ),
        # Section 6.1: the check lists, their words and the word rules.
        (
            542,
            576,
            "The verification page's check lists, their words and the word rules for the verification\n"
            f"page's own text are in {vd('§6.1')}.",
        ),
        # Section 6.2: the banner's purpose, its states and the states table.
        (
            586,
            602,
            "The verification banner, its states, its line for each state and the details line under it\n"
            f"are in {vd('§6.2')}. The rules below bind a module.",
        ),
        # Section 7.1: evidentiary words.
        (
            633,
            659,
            "Evidentiary words, the three mechanisms that bind them and the placements that are forbidden\n"
            f"are in {vd('§7.1')}.",
        ),
        # Section 7.2: the sha256-jcs-nonce256 construction.
        (
            663,
            683,
            f"The `sha256-jcs-nonce256` construction is in\n{vd('§7.2')}.",
        ),
    ],
    rewrites=[
        # Status: AAC paths.
        (
            "beside `spec/evidence-result-v0.md` and\n`spec/evidence-plan-ir-v0.md`",
            "beside agent-action-capsule's `spec/evidence-result-v0.md` and\n`spec/evidence-plan-ir-v0.md`",
        ),
        # Dependency boundary: AAC paths.
        ("(`ts/src/bundle.ts`)", "(agent-action-capsule's `ts/src/bundle.ts`)"),
        (
            "(`spec/REGISTRY.md` sections 13 and 14)",
            "(agent-action-capsule's `spec/REGISTRY.md` sections 13 and 14)",
        ),
        (
            "(`spec/evidence-result-v0.md` section 8): header chrome",
            "(agent-action-capsule's `spec/evidence-result-v0.md` section 8): header chrome",
        ),
        # Section 1: "Verified" is defined in AAC.
        (
            "- **Verified**: the bundle passed the viewer's verification gate (graph closure, interval\n"
            "  coverage, per-record membership proven or unbound, every record's identity, every disclosure\n"
            "  a match or withheld). Today this is `bundleVerified` in `ts/src/presentation-registry.ts`.",
            "- **Verified**: the bundle passed the viewer's verification gate, defined in\n"
            f"  {vd('§1').replace(chr(10), chr(10) + '  ')}.",
        ),
        # Section 4.2: the block is AAC's.
        (
            "- `contract-report/v1` (`spec/contract-report-v1.md`)",
            "- `contract-report/v1` (agent-action-capsule's `spec/contract-report-v1.md`)",
        ),
        # Section 6: AAC path.
        (
            "Generalized from `spec/evidence-result-v0.md` section 8",
            "Generalized from agent-action-capsule's `spec/evidence-result-v0.md` section 8",
        ),
        # Section 6.2: keep the module clause of the states' bullet list.
        (
            "- **checking** is drawn as soon as rendering starts and stays until the checks finish. No\n"
            "  record, module region or verdict is drawn while it is shown.\n"
            "- **verified** is drawn only for a `valid` verdict: every one of the bundle's own checks ran on\n"
            "  this page and passed. A runtime that cannot run one of them (for example, one that cannot\n"
            "  authenticate the checkpoint) draws **incomplete** instead.\n"
            "- **failed** is drawn whenever one of the bundle's own checks failed, whether or not the\n"
            "  records are still shown.\n"
            "- **unable to verify** means the runtime could not run the checks at all. It is never drawn\n"
            "  as failed.\n"
            "- \"Records shown\" is what the checks allow. A presentation refusal",
            "- A presentation refusal",
        ),
        # Section 6.2: keep the module clause of the fixed-text paragraph.
        (
            "The banner's line for each state, and the details line under it naming the checks behind an\n"
            "incomplete or failed verdict, are the core's own fixed text, like the lists of section 6.1.\n"
            "No module, wording pack or bundle supplies, selects or alters them, and a viewer discards a\n"
            "module that changes, moves or hides the banner or its details line while it renders, as it\n"
            "discards one whose `render` fails. The banner line names no\n"
            "internal token. The details line carries the labels the bundle draft requires, such as\n"
            "`checkpoint_unverified`. `vectors/viewer-core-text/core-text.json` holds the exact\n"
            "fixed words of each state and of each check-list line, and a viewer's words MUST equal it.",
            "A viewer discards a module that changes, moves or hides the banner or its details line while\n"
            "it renders, as it discards one whose `render` fails.",
        ),
        # I1: the refusal's words are AAC's.
        (
            "The refusal's text is the core's:\n"
            "  \"This bundle did not verify. Its records, rows and payloads are not shown; the verification\n"
            "  page below lists which checks failed.\" An ambiguity error",
            f"The refusal's text is the core's, in\n  {vd('section 8, I1').replace(chr(10), chr(10) + '  ')}.\n  An ambiguity error",
        ),
        # I3: the evidence-identifier clause is AAC's.
        (
            "- **I3. Theme, wording, locale and depth never change evidence identifiers.** The bundle\n"
            "  digest, every `capsule_id`, every disclosure digest, `composed_digest` and every identifier\n"
            "  inside a payload are the same whatever theme, wording pack, locale or depth renders them.\n"
            "  None of those four is ever inside a digest-committed payload of the evidence.",
            "- **I3. Theme, wording, locale and depth never change evidence identifiers.** Stated in\n"
            f"  {vd('section 8, I3').replace(chr(10), chr(10) + '  ')}.",
        ),
        # Section 10: conformance also needs the AAC document.
        (
            "- A viewer conforms when it satisfies section 8.",
            "- A viewer conforms when it satisfies section 8 and the rules in\n"
            f"  {vd('§1, §6.1, §6.2, §7.1, §7.2, I1 and I3').replace(chr(10), chr(10) + '  ')}.",
        ),
        # Appendix A: the view is in this repository.
        (
            "(`ts/src/evidence-graph-view.ts`, now in capsule-viewer,\n`action-state-group/capsule-viewer`)",
            "(`ts/src/evidence-graph-view.ts`)",
        ),
        (
            "five page shapes and one floor. `spec/contract-report-v1.md` added",
            "five page shapes and one floor. agent-action-capsule's `spec/contract-report-v1.md` added",
        ),
        # Appendix C: AAC paths.
        (
            "1. `spec/evidence-result-v0.md` section 8 names",
            "1. agent-action-capsule's `spec/evidence-result-v0.md` section 8 names",
        ),
        (
            "   `ts/src/presentation.ts` reads",
            "   agent-action-capsule's `ts/src/presentation.ts` reads",
        ),
        (
            "not a row of\n   `spec/REGISTRY.md` section 14.",
            "not a row of\n   agent-action-capsule's `spec/REGISTRY.md` section 14.",
        ),
    ],
    amendments=[
        # Section 3: a module may ask the runtime for a check under the reader's
        # own settings (capsule-viewer#183, the History card's witness line).
        (
            "figure from verified content (a coverage count, a per-bucket total) and MUST then show a\n"
            "disagreement with the producer's stated figure as a disagreement, never silently prefer either.",
            "figure from verified content (a coverage count, a per-bucket total) and MUST then show a\n"
            "disagreement with the producer's stated figure as a disagreement, never silently prefer either.\n\n"
            "A module MAY ask the runtime for a check that depends on the reader's own settings, through a\n"
            "function the runtime's global names for that purpose (today `readerAnchorWitness`, for the\n"
            "History card's witness line, capsule-viewer#183). The module passes the bundle-carried bytes and\n"
            "draws the answer; the runtime hashes and verifies, under a setting that never comes from the\n"
            "bundle (the reader's witness list). The module still calls no verifier and recomputes nothing\n"
            "itself, and the answer is not a verification result: it never changes the banner or the core's\n"
            "checks. It can change the module's own state in one case: a carried checkpoint that is not the\n"
            "anchor's makes the block unreadable.",
            "capsule-viewer#183: the reader-setting check a module asks the runtime for",
        ),
        # Section 3: the deal receipt's preimage and witness checks
        # (capsule-viewer#214, evidencebook-deal#94).
        (
            "checks. It can change the module's own state in one case: a carried checkpoint that is not the\n"
            "anchor's makes the block unreadable.",
            "checks. It can change the module's own state in one case: a carried checkpoint that is not the\n"
            "anchor's makes the block unreadable.\n\n"
            "The same holds for a check a module's line needs that is a digest or proof over verified content\n"
            "(capsule-viewer#214, for the deal receipt): `paymentPreimageCheck` compares a Lightning\n"
            "settlement leg's preimage with its `ln.payment_hash` (lightning-v0 `preimage_verified`), and\n"
            "`readerCadenceWitness` walks a deal bundle's `x-cadence-witness/v0` chain from the context's own\n"
            "authenticated checkpoint to the cadence checkpoint and checks its receipts under the reader's\n"
            "witness list. The second takes the context itself, never bytes the module chose. Each answers\n"
            "`PASS`, `FAIL`, `NOT_PRESENT` or `NOT_CHECKED`; a module draws a line as passed only on `PASS`, and\n"
            "a check the page cannot run is `NOT_CHECKED`, never a pass.",
            "capsule-viewer#214: the deal receipt's preimage and witness checks",
        ),
        # Section 3: the History card's signature check (capsule-viewer#211).
        (
            "`PASS`, `FAIL`, `NOT_PRESENT` or `NOT_CHECKED`; a module draws a line as passed only on `PASS`, and\n"
            "a check the page cannot run is `NOT_CHECKED`, never a pass.",
            "`PASS`, `FAIL`, `NOT_PRESENT` or `NOT_CHECKED`; a module draws a line as passed only on `PASS`, and\n"
            "a check the page cannot run is `NOT_CHECKED`, never a pass.\n"
            "\n"
            "`readerCardSignature` answers the History card's \"signed\" (capsule-viewer#211). It takes the\n"
            "context and reads the context's own strict verdict for the root record's producer signature:\n"
            "`PASS`, with the record's `key_id`, when it verifies under the key the record names; `FAIL` when\n"
            "it does not; `NOT_PRESENT` when the record claims no signature; `NOT_CHECKED` when the page has\n"
            "no strict verdict. A pass names a key; it never says who holds it.",
            "capsule-viewer#211: the History card's signature check",
        ),
        # Section 3: the runtime's own cadence-witness check is retired; the
        # parent-log witness is AAC's strict result (capsule-viewer#237).
        (
            "settlement leg's preimage with its `ln.payment_hash` (lightning-v0 `preimage_verified`), and\n"
            "`readerCadenceWitness` walks a deal bundle's `x-cadence-witness/v0` chain from the context's own\n"
            "authenticated checkpoint to the cadence checkpoint and checks its receipts under the reader's\n"
            "witness list. The second takes the context itself, never bytes the module chose. Each answers\n",
            "settlement leg's preimage with its `ln.payment_hash` (lightning-v0 `preimage_verified`). A deal\n"
            "bundle's parent-log witness is agent-action-capsule's to check, in the context's strict result\n"
            "(`parentWitness`); the runtime has no check of its own for it (capsule-viewer#237). The check answers\n",
            "capsule-viewer#237: the runtime's cadence-witness check retired",
        ),
        # Section 6.2: the witness notice joins the banner's frame
        # (capsule-viewer#162, evidencebook#209).
        (
            "A viewer discards a module that changes, moves or hides the banner or its details line while\n"
            "it renders, as it discards one whose `render` fails.",
            "Under a verified or incomplete banner whose checkpoint signature verified, the core draws a\n"
            "**witness notice** when agent-action-capsule's strict witness check passed no receipt: the\n"
            "bundle then checks only against its holder's own signatures, so it could be a private copy of\n"
            "the log. Like the details line, the notice is the core's own fixed text. A banner whose witness\n"
            "check passed draws none, and a failed one already says the bundle failed.\n\n"
            "A viewer discards a module that changes, moves or hides the banner, its details line or its\n"
            "witness notice while it renders, as it discards one whose `render` fails.",
            "capsule-viewer#162: the witness notice",
        ),
        # Section 7.4: the reserved core. key prefix, from Steven Mih's closed
        # agent-action-capsule PR #356, with the schema rule, its negative and
        # its mutant. #356's renderer refusal and its words are not carried; the
        # load-time refusal sentence is capsule-viewer#87's.
        (
            "neither ever comes from the bundle, and the manifest still carries no title (section 4.1).",
            "neither ever comes from the bundle, and the manifest still carries no title (section 4.1).\n\n"
            "**Reserved prefix.** Every key that begins `core.` is reserved for the core's own text, which\n"
            "no pack supplies. A pack MUST NOT carry such a key, and the schema rejects one\n"
            "(`neg-wording-pack-core-key.json`). A renderer MUST refuse such a pack, as it refuses a pack whose\n"
            "bytes do not hash to its `wording_sha256`, and then shows the core's own fallback labels.",
            "agent-action-capsule#356, carried with the moved schema (AAC#379); the load-time refusal is capsule-viewer#87",
        ),
        # Section 9.1: the core strip opens L0 on a Result page
        # (capsule-viewer#81).
        (
            "| L0 | what matters | The module's headline over verified content: one screen, no scrolling at a phone's width, every figure on it traceable to L1. | The module. |",
            "| L0 | what matters | On a verified bundle whose root is an Evidence Result, the core strip first; then the module's headline over verified content: one screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip), then the module. |",
            "capsule-viewer#81: the core strip",
        ),
        (
            "The core's part of L2 is always present and always comes before any module detail in L2.",
            "On a verified bundle whose root is an Evidence Result, L0 opens with the **core strip**, drawn by\n"
            "the core and never by a module: the mock-judge mark when a cited report names a mock judge, then\n"
            "the Result's sealed `aggregate` as it is, coverage first and then each bucket's count beside its\n"
            "denominator, the evaluated population (agent-action-capsule's `spec/evidence-result-v0.md`\n"
            "section 3). The strip shows no percentage and no single figure, and it is the same in every\n"
            "format, with scripts off and in print. Nothing a module, a section or a composed layout supplies\n"
            "goes above it: a module that puts any node before the strip or between the banner and L0, or that\n"
            "changes, moves or hides the strip, is discarded for the refusal like one whose `render` throws\n"
            "(section 4.3). A bundle whose root is no Result draws no strip, and a module that draws the\n"
            "core's marks of a Result's counts on such a page (the strip, a bucket tally or list, or a\n"
            "count-mismatch marker) is discarded the same way. A module's own figures in L0 follow the strip\n"
            "and stay traceable to L1.\n\n"
            "The core's part of L2 is always present and always comes before any module detail in L2.",
            "capsule-viewer#81: the core strip",
        ),
        # Section 9.1: a Result page opens with its result, before the banner
        # (capsule-viewer#605, Steven's ruling u1629).
        (
            "this order, after the header chrome and the verification banner:",
            "this order, after the header chrome and the verification banner, except on a page whose root is an\n"
            "Evidence Result whose state is verified or incomplete, where L0 comes right after the header chrome\n"
            "and the banner follows L0 (below):",
            "capsule-viewer#605: a Result page's order",
        ),
        (
            "goes above it: a module that puts any node before the strip or between the banner and L0, or that",
            "goes above it: a module that puts any node before the strip or between the header chrome and L0, or that",
            "capsule-viewer#605: a Result page's order",
        ),
        (
            "and stay traceable to L1.\n"
            "\n"
            "The core's part of L2 is always present",
            "and stay traceable to L1.\n"
            "\n"
            "On a page whose root is an Evidence Result whose state is verified or incomplete, the page's order\n"
            "is the header chrome, L0 (the core strip, the core's check counts, then the module's headline), the\n"
            "verification banner with its details line and witness notice, L1, then L2. The check counts say how many of the page's checks\n"
            "passed, failed and were not checked, and link to each requirement row the module marked as having\n"
            "Not met results; they are the core's, drawn right after the strip, and a module draws no copy of\n"
            "them. Every other page keeps the banner first, before any record: while the checks run\n"
            "(checking), a refused, failed or unable-to-verify bundle, and any page with no Result strip, as\n"
            "agent-action-capsule's `spec/verification-display-v0.md` section 6.2 says; that section's amendment\n"
            "for the Result page's order is agent-action-capsule#735.\n"
            "\n"
            "The core's part of L2 is always present",
            "capsule-viewer#605: a Result page's order",
        ),
        # Section 9.1: the Result page's order in section 6.2's wording as
        # agent-action-capsule#735 merged it at da5e92ef (agent-action-capsule#734).
        (
            "this order, after the header chrome and the verification banner, except on a page whose root is an\n"
            "Evidence Result whose state is verified or incomplete, where L0 comes right after the header chrome\n"
            "and the banner follows L0 (below):",
            "this order, after the header chrome and the verification banner, except on a page whose root is an\n"
            "Evidence Result and whose banner state is verified or incomplete, where L0 begins right after the\n"
            "header chrome and the banner follows L0's opening (below):",
            "agent-action-capsule#734: section 6.2's merged wording",
        ),
        (
            "| L0 | what matters | On a verified bundle whose root is an Evidence Result, the core strip first; then the module's headline over verified content: one screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip), then the module. |",
            "| L0 | what matters | On a verified bundle whose root is an Evidence Result, the core strip and the core's check counts first, then one line from the module that states the Result; then the module's headline over verified content. One screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip and the counts), then the module. |",
            "agent-action-capsule#734: section 6.2's merged wording",
        ),
        (
            "On a page whose root is an Evidence Result whose state is verified or incomplete, the page's order\n"
            "is the header chrome, L0 (the core strip, the core's check counts, then the module's headline), the\n"
            "verification banner with its details line and witness notice, L1, then L2. The check counts say how many of the page's checks\n"
            "passed, failed and were not checked, and link to each requirement row the module marked as having\n"
            "Not met results; they are the core's, drawn right after the strip, and a module draws no copy of\n"
            "them. Every other page keeps the banner first, before any record: while the checks run\n"
            "(checking), a refused, failed or unable-to-verify bundle, and any page with no Result strip, as\n"
            "agent-action-capsule's `spec/verification-display-v0.md` section 6.2 says; that section's amendment\n"
            "for the Result page's order is agent-action-capsule#735.",
            "On a page whose root is an Evidence Result and whose banner state is verified or incomplete, the\n"
            "page's order is the header chrome, L0's opening, the verification banner with its details line and\n"
            "witness notice, the rest of L0, L1, then L2. L0's opening holds the Result's aggregate with any\n"
            "notice that qualifies it (the core strip, its mock-judge mark included), the page's check counts\n"
            "with links to the Result's claims whose `verdict` is `not_met`, and one line from the module that\n"
            "states the Result, which is the module's first node in L0; nothing else comes before the banner. The\n"
            "check counts say how many of the page's checks passed, failed and were not checked; they are the\n"
            "core's, drawn right after the strip, and a module draws no copy of them. Every other page keeps the\n"
            "banner first, before any record: while the checks run (checking), when the state is failed\n"
            "(including a refusal under that document's section 8) or unable to verify, and on any page whose\n"
            "root is not an Evidence Result, as agent-action-capsule's `spec/verification-display-v0.md` section\n"
            "6.2 says, in the wording agent-action-capsule#735 merged at `da5e92ef` and amended by\n"
            "agent-action-capsule#750 at `86162f1a`.",
            "agent-action-capsule#734: section 6.2's merged wording",
        ),
        # Section 9.2: the shell mapping defers to section 9.1's Result-page
        # order (agent-action-capsule#734).
        (
            "creates inside `#app` at render time, after the header and the banner. The shell's base",
            "creates inside `#app` at render time, after the header and the banner, or on a Result page in\n"
            "section 9.1's order. The shell's base",
            "agent-action-capsule#734: section 6.2's merged wording",
        ),
        # Section 9.1: the L0 row says what the order paragraph says L0's
        # opening holds, and the order paragraph follows section 6.2's
        # requirement-row link as agent-action-capsule#767 merged it at
        # 5822407c (capsule-viewer#881).
        (
            "| L0 | what matters | On a verified bundle whose root is an Evidence Result, the core strip and the core's check counts first, then one line from the module that states the Result; then the module's headline over verified content. One screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip and the counts), then the module. |",
            "| L0 | what matters | On a verified bundle whose root is an Evidence Result, the core strip (the Result's aggregate with any notice that qualifies it) and the core's check counts with links to the Result's claims whose `verdict` is `not_met` first, then one line from the module that states the Result; when the banner state is verified or incomplete, these come before the banner (below). Then the module's headline over verified content. One screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip and the counts), then the module. |",
            "capsule-viewer#881: the L0 row says the 9.1 prose",
        ),
        (
            "states the Result, which is the module's first node in L0; nothing else comes before the banner. The\n"
            "check counts say how many",
            "states the Result, which is the module's first node in L0; nothing else comes before the banner. A\n"
            "link to a module's row for one requirement counts as a link to the Result's claims on that\n"
            "requirement whose `verdict` is `not_met` when it gives the row's label and the number of those\n"
            "claims, never one verdict for the row (agent-action-capsule's `spec/evidence-result-v0.md` section\n"
            "3), and following it opens the row with every one of those claims shown in it and focus on the\n"
            "first. The check counts say how many",
            "agent-action-capsule#767: section 6.2's requirement-row link",
        ),
        (
            "agent-action-capsule#750 at `86162f1a`.",
            "agent-action-capsule#750 at `86162f1a` and agent-action-capsule#767 at `5822407c`.",
            "agent-action-capsule#767: section 6.2's requirement-row link",
        ),
        # Section 9.1: the answer opens a Result page; the strip and the counts
        # follow the banner (capsule-viewer#1282, ruled on capsule-viewer#1298).
        (
            "the core strip (the Result's aggregate with any notice that qualifies it) and the core's check counts with links to the Result's claims whose `verdict` is `not_met` first, then one line from the module that states the Result; when the banner state is verified or incomplete, these come before the banner (below). Then the module's headline over verified content. One screen, no scrolling at a phone's width, every figure on it traceable to L1. | The core (the strip and the counts), then the module. |",
            "one line from the module that states the Result, in the Result's own unit (for example, conversations), first, then the core strip (the Result's aggregate with any notice that qualifies it) and the core's check counts with links to the Result's claims whose `verdict` is `not_met`; when the banner state is verified or incomplete, the line comes before the banner and the strip and the counts follow it (below). Then the module's headline over verified content. One screen, no scrolling at a phone's width, every figure on it traceable to L1. | The module (the line), the core (the strip and the counts), then the module. |",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        (
            "On a verified bundle whose root is an Evidence Result, L0 opens with the **core strip**, drawn by\n"
            "the core and never by a module:",
            "On a verified bundle whose root is an Evidence Result, the page carries the **core strip**, drawn by\n"
            "the core and never by a module, in a region of its own after the module's one line (below):",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        (
            "goes above it: a module that puts any node before the strip or between the header chrome and L0, or that\n"
            "changes, moves or hides the strip,",
            "goes above it in its region: a module that puts any node before the strip, between the banner and the\n"
            "strip's region, or between the header chrome and L0, or that changes, moves, hides or reorders the strip,",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        (
            "count-mismatch marker) is discarded the same way. A module's own figures in L0 follow the strip\n"
            "and stay traceable to L1.",
            "count-mismatch marker) is discarded the same way. A module's own figures in L0 stay traceable to\n"
            "L1.",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        (
            "page's order is the header chrome, L0's opening, the verification banner with its details line and\n"
            "witness notice, the rest of L0, L1, then L2. L0's opening holds the Result's aggregate with any\n"
            "notice that qualifies it (the core strip, its mock-judge mark included), the page's check counts\n"
            "with links to the Result's claims whose `verdict` is `not_met`, and one line from the module that\n"
            "states the Result, which is the module's first node in L0; nothing else comes before the banner. A",
            "page's order is the header chrome, L0's opening, the verification banner with its details line and\n"
            "witness notice, the core strip with the core's check counts, the rest of L0, L1, then L2. L0's\n"
            "opening is one line from the module that states the Result, which is the module's first node in L0;\n"
            "nothing else comes before the banner. The core strip (the Result's aggregate with any notice that\n"
            "qualifies it, its mock-judge mark included) and the page's check counts with links to the Result's\n"
            "claims whose `verdict` is `not_met` follow the banner, in a region of their own. A",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        # Section 6.2 and 9.1: the banner line and the witness notice are one
        # trust statement (capsule-viewer#1298).
        (
            "check passed draws none, and a failed one already says the bundle failed.",
            "check passed draws none, and a failed one already says the bundle failed.\n\n"
            "The banner's line and the witness notice are one trust statement\n"
            "(agent-action-capsule's `spec/verification-display-v0.md` §6.2, agent-action-capsule#854): where\n"
            "the line already names the missing witness, no notice repeats it. A bundle whose checks all passed\n"
            "while no outside witness has vouched for its log is `incomplete` (`data-verdict=\"valid\"`), never\n"
            "verified: the statement draws no green tick and never \"Unchanged since it was sealed\" alone, and no\n"
            "module changes, moves or hides it.",
            "capsule-viewer#1298: one trust statement",
        ),
        (
            "page's order is the header chrome, L0's opening, the verification banner with its details line and\n"
            "witness notice,",
            "page's order is the header chrome, L0's opening, the trust statement (the verification banner with\n"
            "its details line and any witness notice),",
            "capsule-viewer#1298: the trust statement in the page order",
        ),
        # Section 4.2: what the descriptor's `verified` does not say
        # (capsule-viewer#1398).
        (
            "- `verified`: whether the bundle passed the verification gate.",
            "- `verified`: whether the bundle passed the verification gate. It means the page may be drawn,\n"
            "  not that the checkpoint's signature was checked.",
            "capsule-viewer#1398: `verified` is the draw gate",
        ),
        # The EU compliance alias reader is removed (capsule-viewer#97 step 4, #55).
        (
            '  - `outcome-report/v1`: engaged only when `enabled` is `true`;\n  - `eu-ai-act-compliance/v1`: engaged only when `enabled` is `true` and at least one\n    obligation is recognizable.',
            '  - `outcome-report/v1`: engaged only when `enabled` is `true`.',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            "control flow: `report/v1` rows, then a Result root with `outcome-report/v1`, then a Result root\nwith `eu-ai-act-compliance/v1` (read only when `outcome-report/v1` is absent), then the generic\nResult page, then the `evaluation-summary/v1` graph, then the no-aggregate note. That gives\nfive page shapes and one floor. agent-action-capsule's `spec/contract-report-v1.md` added one manifest after the\nregistry: a Result root that opts into `contract-report/v1` takes it ahead of both cards, and\nit draws the generic Result page. They are expressed here as seven manifests, six specific and",
            "control flow: `report/v1` rows, then a Result root with `outcome-report/v1`, then (until capsule-viewer#97) a Result root\nwith `eu-ai-act-compliance/v1`, whose reader and manifest are gone, then the generic\nResult page, then the `evaluation-summary/v1` graph, then the no-aggregate note. That gave\nfive page shapes and one floor; four page shapes and one floor remain. agent-action-capsule's `spec/contract-report-v1.md` added one manifest after the\nregistry: a Result root that opts into `contract-report/v1` takes it ahead of the outcome card, and\nit draws the generic Result page. They are expressed here as six manifests, five specific and",
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            'the oracle the checker compares resolution with, with that one branch added. All seven have',
            'the oracle the checker compares resolution with, with that one branch added. All six have',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '| `aac.builtin.result-compliance/v0` (deprecated) | false / 1 | profile `result_version:evidence-result-v0`; extension `eu-ai-act-compliance/v1` | profile `spec_version:report/v1`; extensions `contract-report/v1`, `outcome-report/v1` |\n| `aac.builtin.result/v0` | false / 1 | profile `result_version:evidence-result-v0` | profile `spec_version:report/v1`; extensions `contract-report/v1`, `outcome-report/v1`, `eu-ai-act-compliance/v1` |',
            '| `aac.builtin.result/v0` | false / 1 | profile `result_version:evidence-result-v0` | profile `spec_version:report/v1`; extensions `contract-report/v1`, `outcome-report/v1` |',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '"The contract report ahead of both cards and the Result page" is their `forbids` of\n`contract-report/v1`. "Compliance only when outcome is absent" is the compliance manifest\'s `forbids` of\n`outcome-report/v1`. "Rows first" is every Result manifest\'s `forbids` of',
            '"The contract report ahead of the outcome card and the Result page" is their `forbids` of\n`contract-report/v1`. "Rows first" is every Result manifest\'s `forbids` of',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            'The fallback tier has one member, so it has no pair. The fifteen pairs of the specific tier, each',
            'The fallback tier has one member, so it has no pair. The ten pairs of the specific tier, each',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '| contract-report / compliance | compliance forbids `contract-report/v1`. |\n',
            '',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '| rows / compliance | compliance forbids `spec_version:report/v1`. |\n',
            '',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '| outcome-report / compliance | compliance forbids `outcome-report/v1`, which outcome-report requires. |\n',
            '',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '| compliance / result | result forbids `eu-ai-act-compliance/v1`, which compliance requires. |\n| compliance / graph | graph forbids `result_version:evidence-result-v0`. |\n',
            '',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            "| contract report (generic Result page) | Result root, `contract-report/v1` engaged, with or without either card's block | contract-report: both cards and result forbid the extension. |\n| outcome-report card | Result root, `outcome-report/v1` enabled, no `contract-report/v1` | outcome-report: compliance and result forbid the extension; rows is not matched; graph forbids the Result profile. |\n| compliance card | Result root, `outcome-report/v1` not enabled, compliance enabled with an obligation, no `contract-report/v1` | compliance. |",
            "| contract report (generic Result page) | Result root, `contract-report/v1` engaged, with or without the outcome card's block | contract-report: the outcome card and result forbid the extension. |\n| outcome-report card | Result root, `outcome-report/v1` enabled, no `contract-report/v1` | outcome-report: result forbids the extension; rows is not matched; graph forbids the Result profile. |",
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            'The checker enumerates 3,072 (descriptor, audience, format) cases (verified or not; four',
            'The checker enumerates 1,536 (descriptor, audience, format) cases (verified or not; four',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            '`outcome-report/v1`, `eu-ai-act-compliance/v1` and `composed/v1`; graph model builds or not; two audiences; three',
            '`outcome-report/v1` and `composed/v1`; graph model builds or not; two audiences; three',
            'capsule-viewer#97, #55 (the EU compliance blocks are no longer read)',
        ),
        (
            'object with no members;\n  - `outcome-report/v1`: engaged only when `enabled` is `true`.',
            'object with no members.',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            "control flow: `report/v1` rows, then a Result root with `outcome-report/v1`, then (until capsule-viewer#97) a Result root\nwith `eu-ai-act-compliance/v1`, whose reader and manifest are gone, then the generic\nResult page, then the `evaluation-summary/v1` graph, then the no-aggregate note. That gave\nfive page shapes and one floor; four page shapes and one floor remain. agent-action-capsule's `spec/contract-report-v1.md` added one manifest after the\nregistry: a Result root that opts into `contract-report/v1` takes it ahead of the outcome card, and\nit draws the generic Result page. They are expressed here as six manifests, five specific and",
            "control flow: `report/v1` rows, then a Result root with `outcome-report/v1`, then a Result root\nwith `eu-ai-act-compliance/v1` (both readers and manifests are gone, capsule-viewer#97), then the generic\nResult page, then the `evaluation-summary/v1` graph, then the no-aggregate note. That gave\nfive page shapes and one floor; three page shapes and one floor remain. agent-action-capsule's `spec/contract-report-v1.md` added one manifest after the\nregistry: a Result root that opts into `contract-report/v1` takes it ahead of the generic Result page, and\nit draws a contract report. They are expressed here as five manifests, four specific and",
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'All six have',
            'All five have',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| `aac.builtin.result-outcome-report/v0` (deprecated) | false / 1 | profile `result_version:evidence-result-v0`; extension `outcome-report/v1` | profile `spec_version:report/v1`; extension `contract-report/v1` |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'profile `spec_version:report/v1`; extensions `contract-report/v1`, `outcome-report/v1` |',
            'profile `spec_version:report/v1`; extension `contract-report/v1` |',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '"The contract report ahead of the outcome card and the Result page"',
            '"The contract report ahead of the Result page"',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'The ten pairs of the specific tier',
            'The six pairs of the specific tier',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| contract-report / outcome-report | outcome-report forbids `contract-report/v1`, which contract-report requires. |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| rows / outcome-report | outcome-report forbids `spec_version:report/v1`, which rows requires. |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| outcome-report / result | result forbids `outcome-report/v1`. |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| outcome-report / graph | graph forbids `result_version:evidence-result-v0`, which outcome-report requires. |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| outcome-report card | Result root, `outcome-report/v1` enabled, no `contract-report/v1` | outcome-report: result forbids the extension; rows is not matched; graph forbids the Result profile. |\n',
            '',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            "with or without the outcome card's block | contract-report: the outcome card and result forbid the extension. |",
            'with or without an `outcome-report/v1` block | contract-report: result forbids the extension. |',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '| Result page | Result root, no card or contract report engaged |',
            '| Result page | Result root, no contract report engaged (an `outcome-report/v1` block counts for nothing) |',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'The checker enumerates 1,536',
            'The checker enumerates 768',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '`outcome-report/v1` and `composed/v1`; graph model builds',
            '`composed/v1`; graph model builds',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'every subset of `contract-report/v1`,\n',
            'every subset of `contract-report/v1` and\n',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            "setting inside a presentation extension such as `outcome-report/v1`'s `percentages`, and any\nother",
            'setting inside a presentation extension, and any\nother',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
    ],
)

CONTRACT_REPORT_MODULE = Move(
    source="spec/contract-report-v1.md",
    target="spec/contract-report-module-v1.md",
    inserts=[
        (0, LICENCE_LINE),
        (1, move_note("spec/contract-report-v1.md")),
    ],
    removals=[
        # Section 1: the block stays in AAC.
        (
            28,
            38,
            "The block is defined in agent-action-capsule's `spec/contract-report-v1.md` §1 (AAC#379).",
        ),
        # Section 5: the earlier kinds stay in AAC.
        (
            164,
            169,
            "The earlier kinds are in agent-action-capsule's `spec/contract-report-v1.md` §5, and their\n"
            f"deprecation in {DEPRECATION}.",
        ),
    ],
    amendments=[
        # Section 2: a requirement the run did not cover (capsule-viewer#96,
        # from agent-action-capsule#355) is drawn as a not-run row.
        (
            "- **Copied facts are labelled as copied.**",
            '- **Requirements not covered** (ER §3, `requirements_covered`). When the Result lists what it covered\n' +
            '  and a cited contract record names other requirements, a module that draws the rules (the Outcomes\n' +
            '  card) MAY show each of those in a group of its own as a row marked not covered. Such a row has no\n' +
            '  claims and no tally, and counts in no conversation, bucket, summary or sentence: the run never\n' +
            "  judged it. The word is the pack's own key (§3), not a core one.\n" +
            "- **Copied facts are labelled as copied.**",
            "capsule-viewer#96: rows for requirements the run did not cover",
        ),
        # Section 2: the copied-facts note is printed once where its two places
        # meet (capsule-viewer#995; Sherlock2's ruling on #993, item 12).
        (
            "  presents either fact as verified.",
            "  presents either fact as verified. Where the two places are adjacent (the out-of-scope count is\n"
            "  the last tile and the as-of line follows the tiles), one note labels both and is printed once,\n"
            "  in the as-of line.",
            "capsule-viewer#995: the copied-facts note once where its places meet",
        ),
        # Section 2: the core strip draws the sealed aggregate (capsule-viewer#81).
        (
            "- **Summary first.** It shows the Result's sealed `aggregate` as it is: coverage, then the",
            "- **Summary first.** The core strip shows the Result's sealed `aggregate` first in L0\n"
            "  (presentation contract §9.1), before anything the module draws; the module adds no second copy\n"
            "  of it. The strip shows it as it is: coverage, then the",
            "capsule-viewer#81: the core strip",
        ),
        (
            "and the buckets list claims; the module labels",
            "and the buckets list claims; the strip labels",
            "capsule-viewer#81: the core strip",
        ),
        # Section 2 and 3: a row's requirement tier, read from the page's contract (capsule-viewer#199).
        (
            "- **Groups.** A row's group is",
            '- **Requirement tier.** A page MAY be built with a compiled Evidence Contract (presentation builder\n'
            "  section 1, `contract`). The module then reads each row's `tier` from it by (`contract_ref`,\n"
            "  `requirement_ref`): the row's tier is the contract's when `contract_ref` is the contract's\n"
            '  `<id>@<version>` and the contract lists the requirement with a `tier`; otherwise it is not stated,\n'
            "  never `must_have`. A row with no claim to read `contract_ref` from takes the Result's one\n"
            '  `contract_ref`, when it cites only one. Rows are drawn in tier sections, in this order: must-have,\n'
            '  then informational (reported, never in the answer), then rows whose tier is not stated, and a\n'
            "  group heads each section it has rows in. Each row shows its tier. The module's derived lines (a\n"
            "  conversation's or session's result, the headline, a group's worst line) leave out rows the\n"
            '  contract marks informational; a row whose tier is not stated stays in them. The sealed aggregate\n'
            "  the core strip shows is the producer's and counts every claim, so when the Result has an\n"
            '  informational row the module says, in L0, that the sealed result counts informational rows and\n'
            "  its derived lines do not. With a contract, the module also states the must-have totals in L0: the\n"
            "  Result's sealed `buckets` claim ids (calibration claims left out) counted by the contract's tier,\n"
            "  as Met, Not met, Could not decide and, when the Result has that bucket, Out of scope, of the\n"
            "  must-have evaluations, with the informational count apart, the contract's id and sha256, the\n"
            "  number of claims whose tier the contract does not state (in neither count, never guessed to be\n"
            "  must-have) and the number of must-have claims that failed verification (still counted under\n"
            "  their sealed verdict). The Result's `tier` (judged or recomputed) is a different field and is not\n"
            "  read. With no contract, no row shows a tier and the module says the totals count every\n"
            "  requirement in force.\n"
            "- **Groups.** A row's group is",
            "capsule-viewer#199",
        ),
        (
            '| `status.<value>` | The lowercased EvidenceStatus, for example `withheld`. |',
            '| `status.<value>` | The lowercased EvidenceStatus, for example `withheld`. |\n'
            "| `requirement_tier.<value>` | A row's requirement tier (§2): `must_have`, `informational`, `unstated`. |",
            "capsule-viewer#199",
        ),
        # The contract texts' keys, and when a pack takes over the page (capsule-viewer#97).
        (
            "| `requirement_tier.<value>` | A row's requirement tier (§2): `must_have`, `informational`, `unstated`. |",
            "| `requirement_tier.<value>` | A row's requirement tier (§2): `must_have`, `informational`, `unstated`. |\n| `report.contract_ref` | The one `contract_ref` the pack's contract texts are written for. |\n| `report.regulation`, `.rubric_version`, `.quality_protocol`, `.quality_cadence`, `.quality_note` | The regulation the report is about, the rubric's version, and the quality protocol, how often it runs and its note. |\n| `group.<segment>.citation`, `.summary`, `.method`, `.applicability`, `.judged_term.<n>` | A group's citation, plain-language summary, method, applicability note and judged terms, numbered from 1. |\n| `row.<requirement_ref>.rule_id`, `.finding_id`, `.finding_owner`, `.finding`, `.finding_severity`, `.finding_recommendation` | A row's rule identifier and finding template: its id and owner, with either what was observed or a severity and a recommendation. |",
            "capsule-viewer#97",
        ),
        (
            'requirements (ER §1). In a Result that cites several contracts, rows and groups show their raw\nidentifiers.',
            "requirements (ER §1). In a Result that cites several contracts, rows and groups show their raw\nidentifiers.\n\n**Contract texts** (capsule-viewer#97). The `group.*` keys other than `.title`, the `row.*.rule_id`\nand `row.*.finding*` keys and the `report.*` keys other than `.title` and `.summary` are read only\nwhen `report.contract_ref` equals the one `contract_ref` the Result cites. A pack that takes over\nthe page (below) and names another contract contributes no `row.*` or `group.*` words either, and the\npage says which contract it names. A grouping that draws obligations and has no text for the cited\ncontract says so and names it, and every requirement still shows its ref and verdict. Both sentences\nare locked entries. The module's default packs carry no contract's text. Whether an obligation is in\nforce is read from the sealed claims (§2), never from a pack.\n\n**Layout and the earlier kinds.** A host pack names its layout in `layout.grouping`; the built-in\ndefault packs name theirs the same way. A pack takes over the page, selecting the layout and\nsupplying every word with no earlier kind's block read, when it declares `report.contract_ref` or\nthe bundle carries no earlier block. Otherwise (no pack, a pack with no `layout.grouping`, or a pack\nof page words only over a bundle that still carries an earlier block) the page is drawn as before,\nfrom that block, until the block's reader is removed.",
            "capsule-viewer#97",
        ),
        # Claimless rows read the contract only when every non-calibration claim cites it (capsule-viewer#1044).
        (
            "  never `must_have`. A row with no claim to read `contract_ref` from takes the Result's one\n"
            "  `contract_ref`, when it cites only one. Rows are drawn in tier sections, in this order: must-have,\n",
            "  never `must_have`. A row with no claim to read `contract_ref` from takes the contract's\n"
            "  `<id>@<version>` when every claim of the Result other than its calibration claims\n"
            "  (`type: calibration`, which cite a contract of their own) cites it, and is otherwise not stated:\n"
            "  a Result whose other claims cite two contracts that share a requirement id reads a claimless row\n"
            "  as not stated, never as the other contract's tier. Rows are drawn in tier sections, in this order: must-have,\n",
            "capsule-viewer#1044",
        ),
        # A conversation with only informational rules has its own status; the single-tier drawing (capsule-viewer#1044).
        (
            "  contract marks informational; a row whose tier is not stated stays in them. The sealed aggregate\n",
            "  contract marks informational; a row whose tier is not stated stays in them. A conversation or\n"
            "  session with no must-have or not-stated rule that applied, and an informational rule with a\n"
            "  result (a verdict other than not applicable, out of scope or no claim), is not read as one to\n"
            "  which nothing applied: it has a status of its own, shown with its own words and neither\n"
            "  resolved nor missed. The Outcomes (`lines`) grouping counts it on its own line, headline part\n"
            "  and, on a case-set page, tile, and keeps its informational rules drawn under their tier; the EU\n"
            "  AI Act (`groups`) grouping counts it on its own headline part. An informational rule with no\n"
            "  result leaves it as one to which nothing applied. In the Outcomes grouping, when every rule the\n"
            "  page draws is must-have under the contract, the page draws no tier chips and no tier sections,\n"
            "  uses the untiered footnote, and states in L0 that every rule is must-have in place of the split\n"
            "  totals below; any other mix, a contract whose drawn rules are all informational included, draws\n"
            "  chips, sections and the split totals. The EU AI Act grouping always draws them. The sealed aggregate\n",
            "capsule-viewer#1044",
        ),
        # The core strip's card says the sealed figures count informational rows (capsule-viewer#1044, #1163).
        (
            '  informational row the module says, in L0, that the sealed result counts informational rows and\n'
            '  its derived lines do not.',
            '  informational row the page says, once, that the sealed result counts informational rows and\n'
            "  its derived lines do not. A host page says it in the core strip's card, under the figures, as part\n"
            '  of the strip the host holds a module to, in every grouping; never on the generic Result page a\n'
            '  report falls back to, and not on a page redrawn after the report is refused. A module rendered\n'
            "  with no core strip says it in L0. In every grouping an informational rule's Not met link on the\n"
            "  first screen also carries the pack's `requirement_tier.informational` word: in the EU AI Act and\n"
            '  generic groupings, a Not met link whose counted failures are all informational under their own\n'
            "  claim's contract; in the Outcomes grouping, the link of a rule drawn as informational.",
            "capsule-viewer#1044, #1163",
        ),
        # Section 2 and 3: the producer's reason for an unavailable claim
        # (capsule-viewer#344, from agent-action-capsule#658 / ER §4.4).
        (
            "- **`x-` members** (ER §8a) are never read.\n",
            "- **`x-` members** (ER §8a) are never read.\n"
            "- **Reasons** (ER §4.4). A claim's `reason` is the producer's token for why the claim is unavailable\n"
            "  or why its grade stopped short of `countersigned`. A module that draws a claim's row (the generic\n"
            "  grouping) shows it beside the claim's verdict, and on a decided claim beside its grade, labelled as\n"
            "  the producer's statement; a claim not yet in force shows it under its readiness label. The words are\n"
            "  the pack's (`row.<requirement_ref>.reason.<code>`, §3, in a Result citing one contract), else the\n"
            "  core's for the four tokens ER §4.4 registers, else the raw token. A `finding` token is drawn as a\n"
            "  warning; a `setting` token and an unregistered token are drawn neutrally, an unregistered one always\n"
            "  as its raw value, never as a pack sentence. A row's summary says that some claim of the row gives a\n"
            "  reason. A claim that failed verification shows none. The cards that draw no claim row (Outcomes,\n"
            "  EU) do not show reasons. Reasons are display-only: the module reads `reason` to draw it and to\n"
            "  nothing else, so no verdict, grade, tally, bucket, count or check changes with it. The module reads\n"
            "  the claim's `reason` member only, never an `x-` member (ER §8a), so a reason a producer keeps under\n"
            "  an `x-` name is not shown.\n",
            "capsule-viewer#344: the producer's reason beside the claim",
        ),
        # Section 2: the five x- members a contract-report page reads, each
        # display-only (capsule-viewer#1193; Sherlock2's door confirmation).
        (
            "- **`x-` members** (ER §8a) are never read.\n",
            "- **`x-` members** (ER §8a). A contract-report page reads exactly the five `x-` members below and\n"
            "  no other (capsule-viewer#1193). Each is display-only: none changes a claim's verdict, tier, grade\n"
            "  or support, the aggregate or its buckets, a row's tally or a count of evaluations, or a check.\n"
            "  Each value drawn from one is either checked against the sealed records or worded as the\n"
            "  producer's statement, never as a fact. A member absent, or in a shape other than the one named,\n"
            "  is not read, and what it would feed reads \"not stated\" or is not drawn. Reading any other `x-`\n"
            "  member is a change to this list.\n"
            "  - `x-evaluation-suite` (document): the EU header's evaluation pin. It is drawn only when the member\n"
            "    is an object whose `suites` is a list of exactly one object with a string `name` and a\n"
            "    non-negative whole-number `cases`, and whose `cases_not_stating` is 0; a string `revision` is\n"
            "    drawn beside the name, any other `revision` is left out. No sealed record checks it: it is worded\n"
            "    as the producer's statement.\n"
            "  - `x-deployment` (document): the EU header's Deployer and Agent under test lines\n"
            "    (capsule-viewer#1464, evidencebook#1681; Sherlock2's ruling). It is an object whose `deployer`\n"
            "    and `agent_under_test` are each read on their own: only a non-empty string is drawn, and a line\n"
            "    whose key is absent, blank or not a string reads \"Not stated by the producer\" while the other\n"
            "    still shows. Apart from `entries` below, other keys are ignored. It is the only source of either line: they are never read\n"
            "    from a file name, a host or a signer key (a signer says who sealed, not who deployed). No sealed\n"
            "    record checks it: it is worded as the producer's statement.\n"
            "    `entries` is read on a rule report's first screen only: a string of decimal digits, the number of\n"
            "    entries of the agent's tool-call log the report covers. It is drawn as the log owner's statement.\n"
            "    Absent or in another shape, nothing is drawn. Nor is it drawn when the file has a declaration that\n"
             "    cannot be read: that screen then draws no note.\n"
            "  - `x-case-set-comparison` (document): the EU sentence on this report beside its companion report.\n"
            "    It is read only when `companion_pack` is a string. When `result` is a string, `same_members` a\n"
            "    boolean and `members.here`, `members.there` and `members.in_both` non-negative whole numbers, the\n"
            "    sentence says the members are the same only when `same_members` is true and the three counts are\n"
            "    equal, and otherwise gives the three counts and the lengths of the lists `only_here`,\n"
            "    `only_there` and `conversation_differs` (\"not stated\" for a list that is absent); either way it\n"
            "    is worded as the producer's comparison, never as a shared seal. Otherwise only the companion pack\n"
            "    and the producer's string `note` (\"not stated\" when absent) are drawn, worded as the producer's\n"
            "    statement. No sealed record checks it.\n"
            "  - `x-human-regrades` (document): the EU judge-by-person comparison, its agreement count (k of n,\n"
            "    never a percentage) and each obligation card's calibration line. It is read only when `state`\n"
            "    is a string; otherwise the EU page reads the calibration summaries the Result's calibration\n"
            "    claims cite, as it does with no member. Each `pairs` entry is checked against the sealed records\n"
            "    in order: its `claim` is a judged claim the card counts; its `rating`, not already taken by an\n"
            "    earlier pair that passed, is cited by its `calibration_claim`, a calibration claim of this\n"
            "    Result; and it links to its `report`. Where the claim's first citation is a report the page\n"
            "    opened from a case, that report's own id must be `report`; else the claim must cite `report`;\n"
            "    else, on a case set whose claim cites a case bundle the page does not open, the link is the\n"
            "    producer's statement. A disclosed `human-rating/v1` rating must have rated `report`. A pair\n"
            "    that fails is not drawn and is counted as refused. A withheld rating, or a disclosed one that is\n"
            "    not a readable `human-rating/v1` record, is drawn with no person's verdict. A count that rests on\n"
            "    a pair whose link is the producer's is worded as the producer's statement. An obligation card\n"
            "    with no comparable pair says first that a stated pair cannot be compared, then that one was\n"
            "    refused, and only then the line `state` picks (none in the window, awaiting a summary, no pair);\n"
            "    that line and the tile's value with no pair are worded as what this Result or the producer\n"
            "    states, with no number. The producer's `note` for a state other than `rated` is drawn marked as\n"
            "    the producer's. The host also reads `state`: `rated_awaiting_summary` keeps it from drawing an\n"
            "    empty calibration section. The calendar's weekly blind-check column is drawn only when every\n"
            "    calibration claim can be read and placed in a week: a week with a sealed rater still names it, a\n"
            "    week without one is left empty, and a calendar with no rater in any drawn week has no column.\n"
            "    Only a drawn column with an empty week adds one line, once under that grid, that re-grades await a summary.\n"
            "    Neither the section nor the column contradicts the statement.\n"
            "  - `x-judge-pin` (claim): the judge provenance. Its `pin_digest` must be a string; a `pin` object\n"
            "    is read as the pin's components. It is used only for a claim whose tier is not `recomputed` and\n"
            "    whose cited record names no pin the page can read: a report withheld or not carried, a cited\n"
            "    record that is not a report, or a disclosed report with no `judge_pin_digest`, never a\n"
            "    `recomputed_determination` report. Its digest is counted with the pins the reports state, and\n"
            "    the count of pins the producer states is drawn with it. A model is named only when every\n"
            "    use of that digest gives components, they are the same, and they recompute to it. The core strip's judge pin\n"
            "    line, a case's judge pin, and the EU header's judge model, when they rest on it in any part, are\n"
            "    worded as the producer's statement. The mock and stand-in judge lines read a model id from\n"
            "    components that recompute to the pin, the producer's included: a producer's statement that its\n"
            "    judge was a placeholder only lowers what a reader may take from the verdicts, so it is drawn as\n"
            "    the caution it is (capsule-viewer#828).\n",
            "capsule-viewer#1193, #1464: the x- members a contract-report page reads",
        ),
        # Section 2: the deal receipts a report page may carry
        # (capsule-viewer#228).
        (
            "- **Other sealed records.** A module MAY also show other sealed records of the bundle (for example\n",
            "- **Deal receipts** (capsule-viewer#228). A page may carry, beside the bundle, the receipt of each deal\n"
            "  a report's claims are about: the page's `receipts` setting maps a deal id to that deal's receipt\n"
            "  bundle, as the JSON text the node served. A claim's deal id is the entry for its `id` in the page's\n"
            "  `receiptDeals` setting when the page carries one, and a claim with no entry has none. The page's\n"
            "  builder sets it: evidencebook's report takes a claim's deal from the subject of the records the claim\n"
            "  cites (evidencebook#116). Without that setting, a claim's deal id is its `id` before the first `::`,\n"
            "  as the inference-deals Result writes it, and a claim with no `::` has none. Only a page that carries\n"
            "  the `receipts` setting (possibly empty) draws anything for it, and only the generic grouping draws a\n"
            "  claim's row.\n"
            "  Under each claim of a deal whose receipt is carried, the module draws an \"Open receipt\" control\n"
            "  (`generic.receipt.open`, closed again by `generic.receipt.close`); under a claim of a deal whose\n"
            "  receipt is not carried it says `generic.receipt.not_carried`, with no control, and never \"no\n"
            "  record\": the page lists the deal, so a missing receipt is a fault of how the page was built. A deal\n"
            "  whose entry is `null` is a receipt the holder's disclosure policy keeps off the page on purpose; it says\n"
            "  `generic.receipt.withheld` instead, with no control, and is not a fault. A deal whose entry is\n"
            "  `{\"state\": \"not-closed\"}` had no settlement or delivery recorded when the page was built, so it has no\n"
            "  receipt yet; it says `generic.receipt.not_closed` (\"No receipt: this deal had not closed when this page\n"
            "  was built.\"), with no control, and is not a fault (capsule-viewer#358). A deal whose entry is\n"
            "  `{\"state\": \"unsealed\"}` is a deal the node sealed no deal for, so no receipt can exist for it; it says\n"
            "  `generic.receipt.unsealed` (\"No receipt: this node sealed no deal for this exchange.\"), with no control\n"
            "  (evidencebook#2481). The entry may add `\"reason\"`: `paid` reads the same; `served`, `no_invoice` and\n"
            "  `missed` (paid, on a version that should have sealed one) say `generic.receipt.unsealed_served`,\n"
            "  `unsealed_no_invoice` and `unsealed_missed`, which add to that sentence; `records_only` says\n"
            "  `generic.receipt.unsealed_records_only` (the report read the terms or payment, not the exchange). An\n"
            "  unknown reason reads as none. Only `missed` is a fault. The module also draws the claims of those deals\n"
            "  apart from the others, after the sealed deals' in-force rows (before the not-yet-in-force section), in up\n"
            "  to three groups, each under a heading that counts its deals, each once whatever its claim count: the\n"
            "  missed (`generic.receipt.unsealed_group_missed`), the paid (`unsealed_group_paid`), then the rest\n"
            "  (`unsealed_group`); after another group the paid and the rest take `unsealed_group_paid_other` and\n"
            "  `unsealed_group_other`. Any other object entry reads as\n"
            "  not carried. Opening\n"
            "  verifies the carried bundle with the runtime's verifier and draws it, under the claim, with the\n"
            "  receipt module the page also carries (`capsulectl.deal-view/v0` or `capsulectl.deal-view-composed/v0`):\n"
            "  the receipt's own cases and words are that module's, and this module adds none. A bundle that is not\n"
            "  JSON says `generic.receipt.unreadable`, one that does not pass its checks says\n"
            "  `generic.receipt.unverified` (a failed check is never worded as a load error), and a verified one no\n"
            "  receipt module takes says `generic.receipt.no_module`; none draws a fallback page, and the report is\n"
            "  unchanged. The module pairs a claim with a receipt by the deal id key alone and cannot check that the\n"
            "  receipt is that deal's (a claim's deal id is the producer's own index, not an id the receipt carries):\n"
            "  that filing is the page builder's, and the module trusts it. The page\n"
            "  reaches nothing outside itself. These seven strings are locked entries (§3): a pack cannot reword them.\n"
            "- **Other sealed records.** A module MAY also show other sealed records of the bundle (for example\n",
            "capsule-viewer#228: a deal line opens the receipt module",
        ),
        (
            "The module pairs a claim with a receipt by the deal id key alone and cannot check that the\n"
            "  receipt is that deal's (a claim's deal id is the producer's own index, not an id the receipt carries):\n"
            "  that filing is the page builder's, and the module trusts it. The page\n"
            "  reaches nothing outside itself. These seven strings are locked entries (§3): a pack cannot reword them.",
            "The module pairs a claim with a receipt by the deal id key. When the claim carries\n"
            "  `subject_bundle` (ER §4.5), the module also computes the carried bundle's bundle digest and compares\n"
            "  it with the member's digest before it draws anything for the claim: a different bundle says\n"
            "  `generic.receipt.different`, with no control, and is never worded as a load error or a failed check;\n"
            "  an equal one draws the control as above, and opening still shows the receipt's own checks, since a\n"
            "  match is not a pass. A text that is not JSON is not compared and opens as unreadable; JSON with no JCS\n"
            "  form has no bundle digest, so it cannot be the named bundle and reads as a different one. A claim with no\n"
            "  `subject_bundle` is paired by the key alone, a filing that is the page builder's and that the module\n"
            "  trusts (capsule-viewer#353). The comparison is display-only: no verdict, grade, tally, bucket or count\n"
            "  changes with it. The page\n"
            "  reaches nothing outside itself. These strings are locked entries (§3): a pack cannot reword them.",
            "capsule-viewer#353: a carried receipt is compared with the claim's subject_bundle",
        ),
        (
            "| `row.<requirement_ref>.label`, `.detail`, `.not_evaluable` | A row's name, its explanation, and the note shown when its claims are not evaluable. |\n",
            "| `row.<requirement_ref>.label`, `.detail`, `.not_evaluable` | A row's name, its explanation, and the note shown when its claims are not evaluable. |\n"
            "| `row.<requirement_ref>.reason.<code>` | The pack's sentence for a claim's `reason` token `<code>` (§2). `<code>` is a token ER §4.4 registers, other than `label`, `detail` and `not_evaluable`, which would name another row key. With no sentence for a token, the module shows the core's words for a registered token and the raw token for any other, never nothing. |\n",
            "capsule-viewer#344",
        ),
        # Section 'Summary first': the strip follows the banner (capsule-viewer#1282).
        (
            "- **Summary first.** The core strip shows the Result's sealed `aggregate` first in L0\n"
            "  (presentation contract §9.1), before anything the module draws; the module adds no second copy\n"
            "  of it.",
            "- **Summary first.** The core strip shows the Result's sealed `aggregate` in its own region after\n"
            "  the banner, below the module's one line (presentation contract §9.1); the module adds no second\n"
            "  copy of it.",
            "capsule-viewer#1282: the answer opens a Result page and the strip follows the banner (Sherlock2's ruling, capsule-viewer#1298)",
        ),
        # Sections 2 and 3: a Result's stated applicability_as_of is shown
        # beside the generated date (capsule-viewer#1022, ER 4.3).
        (
            "  Whenever any claim carries `applies_from`, later or not, the summary shows the as-of date, the\n"
            "  `YYYY-MM-DD` UTC date of `generated_at`, through `applicability.as_of`.",
            "  Whenever any claim carries `applies_from`, later or not, or the Result carries\n"
            "  `applicability_as_of`, the summary shows the as-of date. A Result that carries the member shows it\n"
            "  through `applicability.as_of.stated`, labelled as stated by the producer, and shows the\n"
            "  UTC date of `generated_at` beside it through `applicability.generated_on`, never one\n"
            "  in place of the other; without the member the as-of date is the UTC date of `generated_at`, through\n"
            "  `applicability.as_of`. The date is written as \"Nov 28, 2026\", with English month names, never the\n"
            "  reader's locale.",
            "capsule-viewer#1022: both dates of an Evidence Result",
        ),
        (
            "fills with the `YYYY-MM-DD` UTC date of `generated_at`, with no locale formatting.",
            "fills with the UTC date of `generated_at` written as \"Nov 28, 2026\", with no locale formatting.",
            "capsule-viewer#1022: the product's date form",
        ),
        (
            "| `contract_fact.note` | The label",
            "| `applicability.as_of.stated`, `applicability.generated_on` | The as-of phrase for a stated `applicability_as_of` (labelled as the producer's) and the phrase for the UTC date of `generated_at` beside it; each with exactly one `{date}` slot, else the bare date. |\n"
            "| `contract_fact.note` | The label",
            "capsule-viewer#1022: the words for the two dates",
        ),
        # The EU compliance alias reader is removed (capsule-viewer#97 step 4, #55), and a pack describes a record's own output (capsule-viewer#1322).
        (
            "of page words only over a bundle that still carries an earlier block) the page is drawn as before,\nfrom that block, until the block's reader is removed.",
            'of page words only over a bundle that still carries an `outcome-report/v1` block) the page is drawn\nas before, from that block, until its reader is removed. The EU blocks (`eu-ai-act-compliance/v1`\nand `eu-ai-act-obligations-report/v2`) are no longer read: such a block never selects a layout and\nthe verification page lists it as not interpreted. A Result that carries one and neither a\npack-laid-out `contract-report/v1` block nor a valid `outcome-report/v1` block draws the generic report.',
            'capsule-viewer#97, #55 and #1322',
        ),
        (
            "**Missing words.** Each layer is checked on its own (PC §7.4), and a refused layer contributes no\nwords. When every layer is refused, the core's own fallback labels are shown, and a word with none\nis shown as its raw token or identifier. Otherwise, after layering, a word whose entry is missing\nor whose assembled key is not a valid `WordingKey` is shown as its raw token or identifier. A\nmissing `report.title` shows no title. Nothing is guessed. Other keys a pack carries are the\nmodule's own.",
            "**Missing words.** Each layer is checked on its own (PC §7.4), and a refused layer contributes no\nwords. When every layer is refused, the core's own fallback labels are shown, and a word with none\nis shown as its raw token or identifier. Otherwise, after layering, a word whose entry is missing\nor whose assembled key is not a valid `WordingKey` is shown as its raw token or identifier. A\nmissing `report.title` shows no title. Nothing is guessed. Other keys a pack carries are the\nmodule's own.\n\n**A record's own output (capsule-viewer#1322).** A producer's pack may describe the disclosed\n`agent_output` of a record it sealed, so the record page reads as labelled lines instead of raw\nJSON: `record.payload.<member>.label` names a member of that payload, and `record.payload.<member>.format` is\n`text` (the default), `amount` (a decimal string shown exactly as sealed, never parsed or rounded) or\n`list` (an array shown comma-separated). The page draws the lines only when the pack names at least\none member and the payload is a verified object. Each label is drawn as the producer's words, never\nas something the page checked, and apart from the integrity ladder, which is unchanged. A member the\npack does not name is drawn raw and marked as not described by the producer; nothing is guessed. The\nwhole payload stays one click away. These keys are not `report.`, `group.` or `row.` words and apply\nwhatever the grouping or the number of contracts.",
            'capsule-viewer#97, #55 and #1322',
        ),
        (
            'contract-report module. The built-in Result page and the two earlier display cards forbid',
            'contract-report module. The built-in Result page and the earlier outcome card forbid',
            'capsule-viewer#97, #55 and #1322',
        ),
        (
            "supplying every word with no earlier kind's block read, when it declares `report.contract_ref` or\nthe bundle carries no earlier block. Otherwise (no pack, a pack with no `layout.grouping`, or a pack\nof page words only over a bundle that still carries an `outcome-report/v1` block) the page is drawn\nas before, from that block, until its reader is removed. The EU blocks (`eu-ai-act-compliance/v1`\nand `eu-ai-act-obligations-report/v2`) are no longer read: such a block never selects a layout and\nthe verification page lists it as not interpreted. A Result that carries one and neither a\npack-laid-out `contract-report/v1` block nor a valid `outcome-report/v1` block draws the generic report.",
            "supplying every word. The earlier kinds' blocks (`outcome-report/v1`, `eu-ai-act-compliance/v1` and\n`eu-ai-act-obligations-report/v2`) are no longer read: such a block never selects a layout and the\nverification page lists it as not interpreted. A Result that carries one and no pack-laid-out\n`contract-report/v1` block draws the generic report.",
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            'contract-report module. The built-in Result page and the earlier outcome card forbid\n`contract-report/v1`',
            'contract-report module. The built-in Result page forbids\n`contract-report/v1`',
            'capsule-viewer#97, #55 (the outcome-report/v1 alias is no longer read)',
        ),
        (
            '`contract-report/v1` block draws the generic report.',
            '`contract-report/v1` block draws the generic report. A pack that names `lines` or `groups` over a\nResult whose claims do not all fit one card (they cite several contracts, other than the paired\ncalibration claims of the one contract, or a claim is not a requirement claim the card can place) draws the built-in Result page, which lists every claim by\nverdict, instead: a card never merges a claim into another or leaves one out.',
            'capsule-viewer#97, #55 (a card never drops a claim)',
        ),
    ],
    rewrites=[
        ("# The contract-report/v1 Extension — v1", "# The contract-report/v1 Module — v1"),
        (
            "**Status.** Informational, kept in this repository. It changes no Internet-Draft. It defines one\n"
            "Evidence Bundle extension kind, `contract-report/v1`, registered in `REGISTRY.md` §14. The block",
            "**Status.** Informational. It changes no Internet-Draft. It defines how a presentation module\n"
            "draws the Evidence Bundle extension kind `contract-report/v1`, which agent-action-capsule's\n"
            "`spec/contract-report-v1.md` §1 defines and its `spec/REGISTRY.md` §14 registers. The block",
        ),
        (
            "Its companion schema is\n`schemas/contract-report-v1.json`.",
            "The block's schema is\nagent-action-capsule's `schemas/contract-report-v1.json`.",
        ),
        # The block and its schema are agent-action-capsule's; this document governs only how a
        # module draws it.
        (
            "Where the schema and this document disagree, this document\ngoverns.",
            "agent-action-capsule's `spec/contract-report-v1.md` governs the block and its\n"
            "schema; this document governs only how a module draws it.",
        ),
        (
            "**Owns:** the block (§1), how a contract-report module reads the Result (§2), the wording keys the\n"
            "kind defines (§3), and the manifest a contract-report module registers with (§4).",
            "**Owns:** how a contract-report module reads the Result (§2), the wording keys the\n"
            "kind defines (§3), and the manifest a contract-report module registers with (§4). The block (§1)\n"
            "and the earlier kinds (§5) are agent-action-capsule's `spec/contract-report-v1.md`.",
        ),
        (
            "| ER | `spec/evidence-result-v0.md` |",
            "| ER | agent-action-capsule's `spec/evidence-result-v0.md` |",
        ),
        (
            "(PC §4.2's deprecation table)",
            f"({DEPRECATION})",
        ),
    ],
)

BUILDER = Move(
    source="spec/presentation-builder-v0.md",
    target="spec/presentation-builder-v0.md",
    inserts=[
        (0, LICENCE_LINE),
        (1, move_note("spec/presentation-builder-v0.md")),
    ],
    rewrites=[
        (
            "The reference builder lives in capsule-viewer\n"
            "(`ts/src/presentation-builder.ts` and `ts/src/presentation-mount.ts` there, with this\n"
            "repository's `ts/src/presentation-fragment.ts`)",
            "The reference builder lives in this repository\n"
            "(`ts/src/presentation-builder.ts`, `ts/src/presentation-mount.ts` and\n"
            "`ts/src/presentation-fragment.ts`)",
        ),
        ("(`ts/src/bundle.ts`)", "(agent-action-capsule's `ts/src/bundle.ts`)"),
        (
            "shared vectors are `ts/test/testdata/presentation-fragment-vectors.json`",
            "shared vectors are agent-action-capsule's `vectors/bundle/fragment/vectors.json`",
        ),
    ],
    amendments=[
        # Section 2.4: a receipt the module cannot check shows `incomplete`
        # and states no result (capsule-viewer#1214).
        (
            "page where the two differ.",
            "page where the two differ. One exception: on a verified bundle whose receipt module cannot check\n"
            "the file, the rendered content shows `incomplete`, `data-built-verification` and `verification`\n"
            "carry that shown state, and no result sentence is written.",
            "capsule-viewer#1214",
        ),
        # Section 1.1 and section 2's static page: every toggle's body is
        # built, and the page's size is reported and checked against a
        # budget (capsule-viewer#67).
        (
            "| `static-carries-script` | `static` | The rendered page holds a script element or an event-handler attribute. | |",
            "| `static-carries-script` | `static` | The rendered page holds a script element or an event-handler attribute. | |\n"
            "| `static-body-unbuilt` | `static` | A toggle's body could not be built at build time, so it would open empty. | `unbuilt` (each such toggle's summary text, or the tag of a pending body that is not a toggle) |\n"
            "| `static-too-large` | `static` | The page, with every toggle's body built, is over its size budget. | `bytes`, `limit` |",
            "capsule-viewer#67",
        ),
        (
            "an event-handler attribute, which the CSP would block anyway.",
            "an event-handler attribute, which the CSP would block anyway.\n"
            "\n"
            "**Every body is built.** Where script runs, a toggle's body is built the first time it opens.\n"
            "The static page runs none, so before it is written the builder builds every body still pending,\n"
            "with the same builders the toggles run, and leaves every toggle open or closed as the depth left\n"
            "it: a reader who opens any toggle sees what the offline file shows there. Each conversation is\n"
            "kept once, in the core's records section, and the cards link to it. A body the builder cannot\n"
            "build is refused (`static-body-unbuilt`), never written as an empty toggle.\n"
            "\n"
            "**Size.** The result returns the page's size in UTF-8 bytes (`bytes`) and the budget it was\n"
            "checked against (`limit`). The budget is 16 MiB by default (`STATIC_PAGE_DEFAULT_BUDGET`); a\n"
            "caller MAY lower or raise it (`maxStaticBytes`, a positive integer). A page over it is refused\n"
            "(`static-too-large`, naming the size and the budget), never written with bodies left out. A\n"
            "monthly report is a few megabytes: the 451-record outcome fixture builds to about 6.0 MB and\n"
            "the 80-session compliance fixture to about 2.2 MB, the same at every depth.",
            "capsule-viewer#67",
        ),
        # Section 2.2 and 2.3: the Go fragment encoder and the embedded
        # snippet, in TypeScript and Go (action-state-group/capsule-cli#254).
        (
            "permalink is shared as the offline file or the static page.",
            "permalink is shared as the offline file or the static page.\n"
            "\n"
            "**Go.** `BuildPresentationFragment` (go/emitter) packages the same fragment: for the same scoped\n"
            "bundle, runtime and settings it writes the same token and URL, and refuses the same over-long ones\n"
            "with `*FragmentTooLargeError`. It takes the module id the caller resolved as `Presentation`\n"
            "(`\"auto\"` when empty), and an empty `Title` or `ThemeCSS` is treated as unset. Seeded vectors\n"
            "generated by the TypeScript builder (`go/emitter/testdata/fragment-vectors.json`) hold the two\n"
            "together.",
            "action-state-group/capsule-cli#254",
        ),
        (
            "The host page owns its own\nCSP.",
            "The host page owns its own\n"
            "CSP.\n"
            "\n"
            "**Snippet.** Given the core runtime, the result also carries `html`: a snippet a host page inlines\n"
            "where the presentation goes, which makes `mount`'s call with the same options. It holds the core\n"
            "runtime and each module as inline scripts, an empty `<div data-aac-embedded>`, the scoped bundle as\n"
            "a `<script type=\"application/json\">` data element, and a bootstrap that reads the bundle with\n"
            "`JSON.parse` and calls `renderEvidenceGraph` on that element with `mount`'s options (audience,\n"
            "`format: \"embedded\"`, depth, wording), written as JCS. The snippet carries no CSP. The result's\n"
            "`scriptSources` and `styleSources` are the hash sources of its inline scripts and of the stylesheets\n"
            "the core runtime and the modules insert. A host CSP that allows them, with no `'unsafe-inline'`,\n"
            "runs it. Title and theme are the host's. Unlike `mount`, the snippet takes no caller registry. It\n"
            "resolves, as the offline file does, with the default registry the core runtime holds, which its\n"
            "module scripts register with (`registerPresentation`), so a module that is only in the caller's\n"
            "registry does not render. Go's `BuildEmbeddedHTML` (go/emitter) writes the same bytes and sources,\n"
            "held together by seeded vectors that the TypeScript builder generates\n"
            "(`go/emitter/testdata/embedded-vectors.json`).",
            "action-state-group/capsule-cli#254",
        ),
        # Section 1, 1.1 and 2.1: chart specs (capsule-viewer#82).
        (
            "`wording` (a\n  wording pack's exact text and its `wording_sha256`), `maxFragmentLength`, `viewerUrl`.",
            "`wording` (a\n  wording pack's exact text and its `wording_sha256`), `charts` (a list of chart specs, below),\n  `maxFragmentLength`, `viewerUrl`.",
            "capsule-viewer#82",
        ),
        (
            "A page with no\nmodule stylesheets is unchanged byte for byte.",
            "A page with no\nmodule stylesheets is unchanged byte for byte.\n\n"
            + CHART_SPECS_PARAGRAPH,
            "capsule-viewer#82",
        ),
        (
            "| `runtime-missing` | `html`, `fragment` | No core runtime was given. | |",
            "| `fragment-has-charts` | `fragment` | The build has `charts`, which a fragment does not carry. | |\n"
            "| `runtime-missing` | `html`, `fragment` | No core runtime was given. | |",
            "capsule-viewer#82",
        ),
        (
            "select, scoping a bundle that did not verify) is not a packaging question: it is thrown, by both\n"
            "calls, as it is for every target alike.",
            "select, scoping a bundle that did not verify, a chart spec that does not match) is not a\n"
            "packaging question: it is thrown, by both calls, as it is for every target alike.",
            "capsule-viewer#82",
        ),
        (
            "depth and the wording pack. The page carries",
            "depth, the wording pack and the chart specs. The shell's `<noscript>` line tells a reader with\n"
            "scripts off that the page needs them and that a copy without scripts is built with\n"
            "`render-report --format static`. The page carries",
            "capsule-viewer#82",
        ),
        (
            "With the default settings (audience `\"*\"`, no depth, no wording) the builder writes exactly the\n"
            "page `emitEvidenceGraphHtml(bundle, runtime)` writes, byte for byte.",
            "With the default settings (audience `\"*\"`, no depth, no wording, no charts) the builder writes\n"
            "exactly the page `emitEvidenceGraphHtml(bundle, runtime)` writes, byte for byte.",
            "capsule-viewer#82",
        ),
        # Section 1, 2.1 and 2.2: the compiled contract as a setting (capsule-viewer#199).
        (
            "  wording pack's exact text and its `wording_sha256`), `charts` (a list of chart specs, below),\n"
            '  `maxFragmentLength`, `viewerUrl`.',
            "  wording pack's exact text and its `wording_sha256`), `contract` (a compiled Evidence Contract's\n"
            '  exact text and its `contract_sha256`, below), `charts` (a list of chart specs, below),\n'
            '  `maxFragmentLength`, `viewerUrl`.',
            "capsule-viewer#199",
        ),
        (
            'offline builder (`OfflineOptions.Charts`) checks the specs with `go/chartspec` and carries them\n'
            'the same way.',
            'offline builder (`OfflineOptions.Charts`) checks the specs with `go/chartspec` and carries them\n'
            'the same way.\n'
            '\n'
            '**Contract.** `contract` is a compiled Evidence Contract as distributed: its exact text and the\n'
            'lowercase hex SHA-256 of its UTF-8 bytes (`contract_sha256`). The contract-report module reads one\n'
            "thing from it, each requirement's `tier` (`spec/contract-report-module-v1.md` §2). Before anything\n"
            'is written, the builder checks that the bytes hash to `contract_sha256` and that the text is a\n'
            'JSON object with a non-empty string `id` and `version` and `requirements`, a list of objects each\n'
            'with a non-empty string `id`, no `id` listed twice, and an optional `tier` of `must_have` or\n'
            "`informational`; every other member is the contract's own and is not read. A contract that fails\n"
            'refuses the build in every packaging (`PresentationBuildError`). Every packaging carries it: the\n'
            "`html` and `embedded` packagings in the page's render options, the `fragment` in its payload, and\n"
            'the `static` page drawn with it. The page runtime checks it again; a contract that does not check\n'
            'there is not read, and the page is drawn as it is without one. The page\'s "How this page was\n'
            'checked" section states the contract\'s `<id>@<version>` and its `contract_sha256`. With no\n'
            '`contract`, the builder writes what it writes without the setting for the same runtime and packs;\n'
            'the page draws no tier. The Go offline builder\n'
            '(`OfflineOptions.Contract`, checked with `CheckContract`) applies the same check and writes the same\n'
            'bytes; `go/emitter/testdata/contract-vectors.json` holds the two checks together.',
            "capsule-viewer#199",
        ),
        (
            'bad depth or wording pack, an ambiguous registry,',
            'bad depth, wording pack or contract, an ambiguous registry,',
            "capsule-viewer#199",
        ),
        (
            "depth, the wording pack and the chart specs. The shell's",
            "depth, the wording pack, the contract and the chart specs. The shell's",
            "capsule-viewer#199",
        ),
        (
            'With the default settings (audience `"*"`, no depth, no wording, no charts) the builder writes',
            'With the default settings (audience `"*"`, no depth, no wording, no contract, no charts) the builder writes',
            "capsule-viewer#199",
        ),
        (
            "| `wording` | Optional: `{pack, sha256}`, the pack's exact text and its digest. |",
            "| `wording` | Optional: `{pack, sha256}`, the pack's exact text and its digest. |\n"
            "| `contract` | Optional: `{text, sha256}`, the compiled contract's exact text and its digest (section 1). |",
            "capsule-viewer#199",
        ),
        # Section 4: the acceptance table's checks were split across files so
        # vitest runs them in parallel (capsule-viewer#466); the paragraph
        # names the files that hold them now (capsule-viewer#471).
        (
            "capsule-viewer's `ts/test/presentation-builder.test.ts` checks this over the fixtures for each built-in page shape\n",
            "capsule-viewer's `ts/test/presentation-builder.test.ts`, with the outcome report's rows in\n"
            "`ts/test/presentation-builder-outcome-all.test.ts`, `-outcome-public.test.ts` and\n"
            "`-outcome-counterparty.test.ts`, checks this over the fixtures for each built-in page shape\n",
            "capsule-viewer#471",
        ),
        (
            "1 MB), assert that the fragment is reported unavailable",
            "1 MB), assert in `ts/test/presentation-builder-availability.test.ts` that the fragment is reported unavailable",
            "capsule-viewer#471",
        ),
        (
            "its statement. The same file\nchecks that theme, wording, locale and depth leave every evidence identifier unchanged, and\n"
            "its `ts/test/presentation-builder-browser.test.ts` opens",
            "its statement.\n`presentation-builder.test.ts` checks that theme, wording, locale and depth leave every evidence identifier unchanged, and\n"
            "`ts/test/presentation-builder-browser.test.ts` opens",
            "capsule-viewer#471",
        ),
        # Section 1 and the unavailable reasons: the host options and the page
        # notices the html and embedded packagings carry (capsule-viewer#846).
        (
            "  exact text and its `contract_sha256`, below), `charts` (a list of chart specs, below),\n"
            "  `maxFragmentLength`, `viewerUrl`.",
            "  exact text and its `contract_sha256`, below), `charts` (a list of chart specs, below),\n"
            "  `maxFragmentLength`, `viewerUrl`, and the host options (below).\n"
            "- Host options (capsule-viewer#846), the members Go's `emitter.OfflineOptions` carries: `receipts`,\n"
            "  `receiptsWithheld`, `receiptsNotClosed`, `receiptsUnsealed`, `receiptDeals`, `verifierHint`, `verifyCommand`,\n"
            "  `verifierReport` (a parsed JSON value with no `__proto__` member) and `trustCopy` (`\"shared\"`,\n"
            "  `\"private\"` or `\"\"`), checked as Go checks them; and `notices`, the facts of the diagnostic,\n"
            "  coverage and case-set banners, which the builder words from the viewer's `page-notices` wording\n"
            "  pack and escapes. `html` carries all of them and `embedded` all but `notices`. A `fragment` and a\n"
            "  `static` page carry none of the host options and no `notices`, and an `embedded` snippet no\n"
            "  `notices`: a build that would drop one is `available: false`, reason `host-options-not-carried`,\n"
            "  never silently without it. The host options and `notices` are the caller's own data: `disclose`\n"
            "  scopes only the bundle, so the caller filters receipts, commands, reports and lines for the audience first.",
            "capsule-viewer#846",
        ),
        (
            "| `runtime-missing` | `html`, `fragment` | No core runtime was given. | |",
            "| `host-options-not-carried` | `fragment`, `static`, `embedded` | The build has a host option a `fragment` or `static` page does not carry, or `notices`, which only `html` carries. | |\n"
            "| `runtime-missing` | `html`, `fragment` | No core runtime was given. | |",
            "capsule-viewer#846",
        ),
        (
            "With the default settings (audience `\"*\"`, no depth, no wording, no contract, no charts) the builder writes",
            "With the default settings (audience `\"*\"`, no depth, no wording, no contract, no charts, no host\n"
            "options, no notices) the builder writes",
            "capsule-viewer#846",
        ),
    ],
)

MOVES = [CONTRACT, CONTRACT_REPORT_MODULE, BUILDER]


@dataclass
class Block:
    first: int  # 1-based line numbers in the file it came from
    last: int
    text: str


def blocks(text: str) -> list:
    """Split Markdown into paragraphs at blank lines, keeping fenced code whole."""
    out = []
    lines = text.split("\n")
    if lines and lines[-1] == "":
        lines.pop()
    current: list = []
    first = 0
    fenced = False
    for number, line in enumerate(lines, start=1):
        if line.lstrip().startswith("```"):
            fenced = not fenced
        if line == "" and not fenced:
            if current:
                out.append(Block(first, number - 1, "\n".join(current)))
                current = []
            continue
        if not current:
            first = number
        current.append(line)
    if current:
        out.append(Block(first, len(lines), "\n".join(current)))
    return out


@dataclass
class Expected:
    text: str
    origin: str  # what the reviewer sees: AAC lines and how it came here


def expected_blocks(move: Move, source: str, problems: list) -> list:
    old = blocks(source)
    if "\n\n".join(b.text for b in old) + "\n" != source:
        problems.append(f"{move.source}: the AAC file has blank-line runs this split cannot reproduce")
    removed = {}
    replacement_after = {}
    for first, last, replacement in move.removals:
        covered = [i for i, b in enumerate(old) if b.first >= first and b.last <= last]
        straddling = [b for b in old if b.first < first <= b.last or b.first <= last < b.last]
        if not covered or old[covered[0]].first != first or old[covered[-1]].last != last or straddling:
            problems.append(f"{move.source}: removal L{first}-{last} does not cover whole paragraphs")
            continue
        for i in covered:
            removed[i] = (first, last)
        replacement_after[covered[-1]] = (first, last, replacement)
    texts = {i: b.text for i, b in enumerate(old) if i not in removed}
    kinds = {i: "unchanged" for i in texts}
    for pairs, kind in ((move.rewrites, "rewritten"), (move.amendments, "amended")):
        for pair in pairs:
            old_text, new_text = pair[0], pair[1]
            hits = [i for i, t in texts.items() if old_text in t]
            count = sum(texts[i].count(old_text) for i in hits)
            if count != 1:
                problems.append(f"{move.target}: {kind} text occurs {count} times, not once: {old_text[:60]!r}")
                continue
            texts[hits[0]] = texts[hits[0]].replace(old_text, new_text)
            kinds[hits[0]] = kind if kinds[hits[0]] == "unchanged" else f"{kinds[hits[0]]}+{kind}"
    inserts = {}
    for after, text in move.inserts:
        inserts.setdefault(after, []).append(text)

    out = [Expected(t, "inserted at the top") for t in inserts.get(0, [])]
    for i, b in enumerate(old):
        if i in texts:
            for part in [p.text for p in blocks(texts[i])]:
                out.append(Expected(part, f"AAC L{b.first}-{b.last} {kinds[i]}"))
        if i in replacement_after:
            first, last, citation = replacement_after[i]
            for part in [p.text for p in blocks(citation)]:
                out.append(Expected(part, f"AAC L{first}-{last} removed; citation"))
        for text in inserts.get(b.last, []):
            out.append(Expected(text, f"inserted after AAC L{b.last}"))
    return out


def check(move: Move, aac: Path) -> bool:
    problems: list = []
    try:
        source = subprocess.run(
            ["git", "-C", str(aac), "show", f"{AAC_REV}:{move.source}"],
            check=True,
            capture_output=True,
        ).stdout.decode("utf-8")
    except subprocess.CalledProcessError as exc:
        print(f"FAIL {move.source}: cannot read it at {AAC_REV}: {exc.stderr.decode().strip()}")
        return False
    target_path = REPO / move.target
    if not target_path.is_file():
        print(f"FAIL {move.target}: missing")
        return False
    target = target_path.read_text(encoding="utf-8")
    expected = expected_blocks(move, source, problems)
    actual = blocks(target)

    print(f"\n== AAC {move.source} -> {move.target}")
    for n, e in enumerate(expected):
        a = actual[n] if n < len(actual) else None
        where = f"L{a.first}-{a.last}" if a else "(missing)"
        same = a is not None and a.text == e.text
        print(f"{'  ' if same else 'XX'} {e.origin:<48} -> here {where}")
        if not same:
            problems.append(
                f"{move.target} {where}: differs from {e.origin}\n      expected: {e.text[:200]!r}\n"
                f"      found:    {(a.text if a else '')[:200]!r}"
            )
    for a in actual[len(expected):]:
        problems.append(f"{move.target} L{a.first}-{a.last}: a paragraph no declared edit accounts for")
    if not problems and "\n\n".join(e.text for e in expected) + "\n" != target:
        problems.append(f"{move.target}: paragraphs match but the blank lines between them do not")
    for p in problems:
        print(f"FAIL {p}")
    return not problems


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--aac", help="agent-action-capsule clone holding AAC_REV (default: $AAC_CHECKOUT)")
    parser.add_argument("--rev", action="store_true", help="print AAC_REV and exit (CI fetches it)")
    args = parser.parse_args()
    if args.rev:
        print(AAC_REV)
        return 0
    aac = args.aac or os.environ.get("AAC_CHECKOUT")
    if not aac:
        print(
            "SKIP: no agent-action-capsule checkout given (--aac PATH or AAC_CHECKOUT); "
            f"the moved spec text was not compared with AAC at {AAC_REV}."
        )
        return 0
    ok = all([check(move, Path(aac)) for move in MOVES])
    print(f"\n{'OK' if ok else 'FAILED'}: moved spec text against agent-action-capsule {AAC_REV}")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
