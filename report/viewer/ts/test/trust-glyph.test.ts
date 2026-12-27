// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// The Action State ball as the trust glyph (capsule-viewer#1285): its state comes from the trust facts only, the three
// states differ in shape and not only colour, and the seal character's posture agrees with the state.

import { glyphWitness } from "../src/evidence-graph-view.js";
import { describe, expect, it } from "vitest";
import {
  TRUST_GLYPH_MOOD,
  TRUST_GLYPH_WORDS,
  trustBall,
  trustGlyphState,
  trustSeal,
  type TrustGlyphState,
} from "../src/trust-glyph.js";

const STATES: TrustGlyphState[] = ["sealed", "incomplete", "conflicting"];

describe("trustGlyphState", () => {
  it("a failed banner is conflicting, whatever the witness says", () => {
    for (const witness of ["verified", "absent", "invalid"] as const)
      expect(trustGlyphState({ bannerState: "failed", witness })).toBe(
        "conflicting",
      );
  });
  it("a verified banner with a passed witness receipt is sealed", () => {
    expect(
      trustGlyphState({ bannerState: "verified", witness: "verified" }),
    ).toBe("sealed");
  });
  it("a verified banner whose holder's ledger witness passed on this copy is sealed", () => {
    expect(
      trustGlyphState({
        bannerState: "verified",
        witness: "absent",
        bookWitnessVerified: true,
      }),
    ).toBe("sealed");
  });
  it("a verified banner with no witness receipt reads Checks passed, never sealed (#3418)", () => {
    expect(
      trustGlyphState({ bannerState: "verified", witness: "absent" }),
    ).toBe("checked");
  });
  it("a verified banner with a witness this page could not check is incomplete", () => {
    for (const witness of ["not-checked", "invalid", undefined] as const)
      expect(trustGlyphState({ bannerState: "verified", witness })).toBe(
        "incomplete",
      );
  });
  it("an incomplete or refused banner is incomplete, never sealed", () => {
    for (const bannerState of ["incomplete", "unable"])
      expect(trustGlyphState({ bannerState, witness: "verified" })).toBe(
        "incomplete",
      );
  });
});

describe("the drawn glyph", () => {
  it("each state draws its own shapes, so the three differ without colour", () => {
    const outlines = STATES.map((s) =>
      [...trustBall(document, s).children]
        .map(
          (n) => `${n.tagName}:${n.getAttribute("d") ?? n.getAttribute("r")}`,
        )
        .join("|"),
    );
    expect(new Set(outlines).size).toBe(3);
  });
  it("Checks passed draws the open ball, under its own name", () => {
    const svg = trustBall(document, "checked");
    expect(svg.getAttribute("aria-label")).toBe(
      "Checks run here passed. Some things were not checked.",
    );
    expect(svg.innerHTML).toBe(trustBall(document, "incomplete").innerHTML);
  });
  it("names its state in words for assistive technology", () => {
    for (const s of STATES) {
      const svg = trustBall(document, s, 16);
      expect(svg.getAttribute("role")).toBe("img");
      expect(svg.getAttribute("aria-label")).toBe(TRUST_GLYPH_WORDS[s]);
      expect(svg.getAttribute("data-trust-glyph")).toBe(s);
      expect(svg.getAttribute("width")).toBe("16");
    }
  });
  it("the seal character's posture agrees with the state", () => {
    expect(TRUST_GLYPH_MOOD).toEqual({
      sealed: "done",
      checked: "waiting",
      incomplete: "waiting",
      conflicting: "not_as_agreed",
    });
    for (const s of STATES)
      expect(trustSeal(document, s).getAttribute("data-seal")).toBe(
        TRUST_GLYPH_MOOD[s],
      );
  });
});

describe("the witness state the glyph is drawn from (#3418)", () => {
  const chain = { extensions: { "parent-log-witness/v1": {} } };
  it.each([
    ["no witness evidence", {}, "absent"],
    ["a chain of its own", chain, "not-checked"],
    ["a top-level receipt", { receipts: [{ witness: "w" }] }, "not-checked"],
    ["an empty receipt list", { receipts: [] }, "absent"],
    [
      "a composed member's checkpoint witness",
      {
        extensions: {
          "composed/v1": {
            members: [{ bundle: { checkpoint: { witnesses: [{}] } } }],
          },
        },
      },
      "not-checked",
    ],
    [
      "a composed member's chain",
      { extensions: { "composed/v1": { members: [{ bundle: chain }] } } },
      "not-checked",
    ],
  ])("with %s", (_, bundle, state) => {
    expect(glyphWitness(bundle, "absent")).toBe(state);
  });
});
