// SPDX-License-Identifier: BSD-3-Clause
// The Action State ball as the page's trust glyph (capsule-viewer#1285): the one mark, in three states, that the
// trust line and each case card draw, and the seal character's posture that goes with it. The state is computed from
// the trust facts only (the banner's state and the witness status), never from a business outcome, so a case that is
// not met leaves the glyph as the evidence says.

import { ballShapes, sealShapes, type SealShape } from "./seal-shapes.js";
import type { WitnessStatus } from "./report-provenance.js";

export type TrustGlyphState =
  | "sealed"
  | "checked"
  | "incomplete"
  | "conflicting";

/** What the glyph says in words, for the accessible name and the visible word beside it. */
export const TRUST_GLYPH_WORDS: Readonly<Record<TrustGlyphState, string>> = {
  sealed: "Sealed",
  checked: "Checks run here passed. Some things were not checked.",
  incomplete: "Incomplete",
  conflicting: "Conflicting",
};

/** The seal character's posture for each state (the sheet's Balance, Waiting and Uh-oh). */
export const TRUST_GLYPH_MOOD: Readonly<Record<TrustGlyphState, string>> = {
  sealed: "done",
  checked: "waiting",
  incomplete: "waiting",
  conflicting: "not_as_agreed",
};

/** The limit line under "Checks passed" (actionstate#3418, Sherlock's words). */
export const CHECKS_PASSED_LIMIT =
  "Not checked here: an outside witness. This file carries no witness receipt.";

/**
 * The glyph's state from the facts the banner and the witness line draw from (actionstate#3418). A failed banner is
 * conflicting. Where every check passed (the verdict is `valid`, the banner verified or incomplete only for want of a
 * witness, and nothing else left open): sealed when a witness check passed (a receipt in the file, or the holder's
 * verifier on this copy), "Checks passed" when the file carries no witness receipt. Everything else, a receipt carried
 * but not checked, an unsigned page, a refused file, is incomplete.
 */
export function trustGlyphState(facts: {
  readonly bannerState: string;
  readonly witness: WitnessStatus | undefined;
  readonly bookWitnessVerified?: boolean;
  /** The verifier's verdict, `valid` where every check it ran passed. */
  readonly verdict?: string;
  /** Something else is not checked: a refusal, records outside the checkpoint, a module that refused the file. */
  readonly open?: boolean;
}): TrustGlyphState {
  if (facts.bannerState === "failed") return "conflicting";
  const passed =
    facts.open !== true &&
    (facts.bannerState === "verified" ||
      (facts.bannerState === "incomplete" && facts.verdict === "valid"));
  if (!passed) return "incomplete";
  if (facts.witness === "verified" || facts.bookWitnessVerified === true)
    return "sealed";
  return facts.witness === "absent" ? "checked" : "incomplete";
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
  // "Checks passed" is never the sealed ball: it is drawn as the open one (#3418).
  return drawn(
    doc,
    ballShapes(state === "checked" ? "incomplete" : state),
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
