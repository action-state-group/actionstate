/**
 * The receipt's "Is this record intact?" rows and the History card's say a state in the same words (#661, #631).
 *
 * Sherlock2's rule: a check that did not run reads "not checked here", with a reason that is true of the copy after
 * it; "not in this copy" never stands alone and "–" is not a mark. One reader sees both pages, so a state word that
 * differs between the two packs fails here. The `deal.stamp.time_stamped.*` words are badge labels, not check
 * states, and stay out of it.
 */
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { HISTORY_VIEW_WORDING } from "../src/history-view.js";

const root = join(dirname(fileURLToPath(import.meta.url)), "../..");
const parsed = JSON.parse(
  readFileSync(join(root, "go/receipt/wording-en.json"), "utf8"),
) as { entries?: Record<string, string> } & Record<string, string>;
const receipt = (parsed.entries ?? parsed) as Record<string, string>;
const card = HISTORY_VIEW_WORDING.entries as Record<string, string>;

describe("the receipt's check states read as the History card's do", () => {
  it("a test the verifier did not run says the card's reason, word for word", () => {
    expect(receipt["deal.proof.status.withheld"]).toBe(
      card["card.proof.reason.withheld"],
    );
  });

  it("an unchecked witness time stamp says the card's witness reason after its label, named or not", () => {
    for (const key of [
      "deal.proof.witness.open",
      "deal.proof.witness.open_named",
      "deal.proof.witness.open_named_not_listed",
    ])
      expect(receipt[key], key).toContain(
        `: ${card["card.proof.reason.witnessed"]}`,
      );
  });

  it("the lede names the same mark, state and sentence as the card's", () => {
    expect(receipt["deal.proof.lede.partial"]).toBe(
      card["card.proof.lede.partial"],
    );
    expect(receipt["deal.proof.lede.answers.some"]).toContain(
      "a test marked ○ was not among them",
    );
  });

  it("the not-checked state word is the one the card's status words use", () => {
    const word = receipt["deal.trust.state.not_checked"]!.replace(/^○ /u, "");
    expect(word).toBe("not checked here");
    expect(card["card.proof.status.withheld"]).toBe(word);
    expect(card["card.proof.status.absent"]).toBe(word);
  });

  it("no receipt check word says 'not in this copy' or 'not run on this copy' as a state, or draws a '–' mark", () => {
    const check = Object.entries(receipt).filter(
      ([key]) =>
        /^(deal\.proof\.|deal\.trust\.|receipt_page\.check\.)/u.test(key) &&
        !key.startsWith("deal.stamp.time_stamped."),
    );
    expect(check.length).toBeGreaterThan(20);
    for (const [key, text] of check) {
      expect([key, /not run on this copy/u.test(text)]).toEqual([key, false]);
      expect([key, /marked [–-] /u.test(text)]).toEqual([key, false]);
      // "not in this copy" may only follow the state, never be the state.
      expect([key, /(^|: )not in this copy/u.test(text)]).toEqual([key, false]);
    }
  });
});
