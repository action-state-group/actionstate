// SPDX-License-Identifier: BSD-3-Clause
// The Action State ball as the page's trust glyph (capsule-viewer#1285): the one mark, in three shapes, that the
// trust line and each case card draw, and the seal character's posture that goes with it. The state is computed from
// the trust facts only (the banner's state and the witness status), never from a business outcome, so a case that is
// not met leaves the glyph as the evidence says.

import { ballShapes, sealShapes, type SealShape } from "./seal-shapes.js";
import type { WitnessStatus } from "./report-provenance.js";

export type TrustGlyphState =
  | "sealed"
  | "checked"
  | "partial"
  | "incomplete"
  | "conflicting";

/**
 * The headline of an x-deal-v1 copy: what this page checked when it was opened, never "Sealed" or "Checks passed" above
 * the deal rules it does not run (actionstate#4117; the receipt's new first screen, actionstate#4599).
 */
export const DEAL_PARTIAL_HEADLINE = "Checked when you opened it";

/**
 * The line under it: what was not run, and where the command that runs it is. The command itself stands in the page's
 * technical details (the receipt's "Check it again" row), not on the first screen (actionstate#4572 finding 4).
 */
export const DEAL_PARTIAL_LINE =
  "The deal rules were not run on this page. The command that runs them is under “Check it yourself” in the technical details.";

/**
 * The line where the page has no “Check it yourself” section (a presentation that draws no receipt recheck part): it
 * carries the command itself, as before the new first screen (actionstate#4117; PR #4633 review, finding 4).
 */
export const DEAL_PARTIAL_LINE_RUN =
  "This page did not check whether the deal details follow the deal rules. To check that, run: ";
export const DEAL_PARTIAL_COMMAND = "capsulectl deal verify --bundle <file>";

/** What the glyph says in words, for the accessible name and the visible word beside it. */
export const TRUST_GLYPH_WORDS: Readonly<Record<TrustGlyphState, string>> = {
  sealed: "Sealed",
  checked: "Checks passed",
  partial: DEAL_PARTIAL_HEADLINE,
  incomplete: "Incomplete",
  conflicting: "Conflicting",
};

/** The seal character's posture for each state (the sheet's Balance, Waiting and Uh-oh). */
export const TRUST_GLYPH_MOOD: Readonly<Record<TrustGlyphState, string>> = {
  sealed: "done",
  checked: "waiting",
  partial: "waiting",
  incomplete: "waiting",
  conflicting: "not_as_agreed",
};

/** The limit line under "Checks passed", and under an x-deal-v1 copy's own line (actionstate#3418, Sherlock's words). */
export const CHECKS_PASSED_LIMIT =
  "Not checked here: an outside witness. This file carries no witness receipt.";

/**
 * The glyph's state from the facts the banner and the witness line draw from (actionstate#3418). A failed banner is
 * conflicting. Where every check passed (the verdict is `valid`, the banner verified or incomplete only for want of a
 * witness, and nothing else left open): sealed when a witness check passed (a receipt in the file, or the holder's
 * verifier on this copy), "Checks passed" when the file carries no witness receipt. Everything else, a receipt carried
 * but not checked, an unsigned page, a refused file, is incomplete. Where the file holds deal rules this page does not
 * run (`dealRules`, an x-deal-v1 copy), what would be sealed or "Checks passed" is "Checked in part" (actionstate#4117).
 */
export function trustGlyphState(facts: {
  readonly bannerState: string;
  readonly witness: WitnessStatus | undefined;
  readonly bookWitnessVerified?: boolean;
  /** The verifier's verdict, `valid` where every check it ran passed. */
  readonly verdict?: string;
  /** Something else is not checked: a refusal, records outside the checkpoint, a module that refused the file. */
  readonly open?: boolean;
  /** The file is an x-deal-v1 copy, whose deal rules only capsulectl checks. */
  readonly dealRules?: boolean;
}): TrustGlyphState {
  if (facts.bannerState === "failed") return "conflicting";
  const passed =
    facts.open !== true &&
    (facts.bannerState === "verified" ||
      (facts.bannerState === "incomplete" && facts.verdict === "valid"));
  if (!passed) return "incomplete";
  const witnessed =
    facts.witness === "verified" || facts.bookWitnessVerified === true;
  if (!witnessed && facts.witness !== "absent") return "incomplete";
  if (facts.dealRules === true) return "partial";
  return witnessed ? "sealed" : "checked";
}

const SVG_NS = "http://www.w3.org/2000/svg";

function drawn(
  doc: Document,
  shapes: readonly SealShape[],
  svg: SVGElement,
): SVGElement {
  for (const [tag, attrs] of shapes) {
    const node = doc.createElementNS(SVG_NS, tag);
    for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
    svg.append(node);
  }
  return svg;
}

/** The ball for `state`, `size` px (16 to 32 on the pages), named for assistive technology. */
export function trustBall(
  doc: Document,
  state: TrustGlyphState,
  size = 20,
  /** False where the state is also written beside the ball, so assistive technology reads it once. */
  named = true,
): SVGElement {
  const svg = doc.createElementNS(SVG_NS, "svg");
  for (const [k, v] of Object.entries({
    viewBox: "0 0 100 100",
    width: String(size),
    height: String(size),
    ...(named
      ? { role: "img", "aria-label": TRUST_GLYPH_WORDS[state] }
      : { "aria-hidden": "true" }),
    focusable: "false",
    class: "cv-trust-glyph",
    "data-trust-glyph": state,
  }))
    svg.setAttribute(k, v);
  // "Checks passed" and "Checked in part" are never the sealed ball: each is drawn as the open one (#3418, #4117).
  return drawn(
    doc,
    ballShapes(
      state === "checked" || state === "partial" ? "incomplete" : state,
    ),
    svg,
  );
}

/** The seal character in the posture that agrees with `state`: decorative, the ball and the words say the state. */
export function trustSeal(
  doc: Document,
  state: TrustGlyphState,
  size = 40,
): SVGElement {
  const mood = TRUST_GLYPH_MOOD[state];
  const svg = doc.createElementNS(SVG_NS, "svg");
  for (const [k, v] of Object.entries({
    viewBox: "0 0 120 120",
    width: String(size),
    height: String(size),
    "aria-hidden": "true",
    focusable: "false",
    class: "cv-trust-seal",
    "data-seal": mood,
    "data-trust-seal": state,
  }))
    svg.setAttribute(k, v);
  return drawn(doc, sealShapes(mood, size), svg);
}
