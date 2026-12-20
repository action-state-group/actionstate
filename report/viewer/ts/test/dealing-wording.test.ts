// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { DEALING_WORDING, dealingSay } from "../src/dealing-wording.js";

/**
 * capsule-viewer#448: the one layer order and status words, as Steven asked
 * for them (2026-11-26) and Sherlock2 worded them (2026-11-28). The surfaces
 * read them from this pack; these tests hold the pack to the ruling.
 */
describe("the dealing wording pack", () => {
  const pack = DEALING_WORDING;

  it("orders the four layers as #448 says", () => {
    expect(pack.layers).toEqual(["verdict", "facts", "trust", "technical"]);
  });

  it("asks the four trust questions in one order", () => {
    expect(pack.trust).toEqual([
      "rewritten",
      "same_story",
      "as_offered",
      "stands_behind",
    ]);
  });

  it("orders Technical details: content, payment steps, checks", () => {
    expect(pack.technical).toEqual(["content", "payment_steps", "checks"]);
  });

  it("holds the six ruled words", () => {
    expect(dealingSay("word.sealed")).toBe("Sealed");
    expect(dealingSay("word.in_checkpoint")).toBe("In a checkpoint");
    expect(dealingSay("trust.same_story.met")).toBe("Confirmed by them");
    expect(dealingSay("word.time_stamped")).toBe("Time-stamped");
    expect(dealingSay("word.countersigned")).toBe("Countersigned");
    expect(dealingSay("trust.stands_behind.met", { name: "N" })).toBe(
      "Countersigned by N",
    );
    expect(dealingSay("noun.deal")).toBe("Deal");
    // A Mesh exchange is a payment, not a deal (capsules-plugin#504).
    expect(dealingSay("noun.payment")).toBe("Payment");
    expect(dealingSay("noun.payments.lower")).toBe("payments");
    expect(dealingSay("wallet_paid.deal", { amounts: "1,000 msat" })).toBe(
      "your wallet paid for this deal: 1,000 msat",
    );
    expect(dealingSay("wallet_paid.payment", { amounts: "1,000 msat" })).toBe(
      "your wallet made this payment: 1,000 msat",
    );
    expect(dealingSay("layer.caveats")).toBe("What this does not show");
    expect(dealingSay("layer.technical")).toBe("Technical details");
  });

  // Sherlock2 replaced the 2026-11-28 words of every rewritten answer and its gloss, the their-copy, not-as-offered
  // and holder-signature answers with plain words on capsule-viewer#913 (Buzz a4eaa1e6, 82cdbe79 and 03df676c).
  it("words every trust answer exactly as Sherlock2 ruled", () => {
    const ruled: [string, Record<string, string>, string][] = [
      ["trust.rewritten.met", {}, "Unchanged since it was logged"],
      ["trust.rewritten.not_checkpointed", {}, "Not logged yet"],
      ["trust.rewritten.not_met", {}, "Doesn't match its log"],
      ["trust.same_story.met", {}, "Confirmed by them"],
      ["trust.same_story.not_met", {}, "They recorded something different"],
      [
        "trust.same_story.not_checked",
        {},
        "Other side's records not checked here",
      ],
      ["trust.same_story.failed", {}, "Their agreement didn't verify"],
      ["trust.rewritten.not_checked", {}, "Log not checked here"],
      ["trust.as_offered.none_due", {}, "No term came due"],
      ["trust.as_offered.open", {}, "Terms not settled yet"],
      ["trust.warning", { answer: "A" }, "A"],
      ["trust.stands_behind.failed", {}, "Countersignature didn't verify"],
      ["trust.stands_behind.not_checked", {}, "Countersignature not checked"],
      ["trust.stands_behind.unsigned", {}, "No signature on this card"],
      [
        "trust.stands_behind.signature_not_checked",
        {},
        "Signature not checked here",
      ],
      [
        "trust.rewritten.gloss",
        {},
        "Logged: added to a log, so a later change would show.",
      ],
      ["trust.as_offered.met", {}, "Every deal went as agreed"],
      ["trust.as_offered.met.one", {}, "The deal went as agreed"],
      ["trust.as_offered.not_met", { k: "5" }, "5 deals didn't go as agreed"],
      [
        "trust.as_offered.not_met.one",
        { k: "1" },
        "1 deal didn't go as agreed",
      ],
      ["trust.as_offered.absent", {}, "No offer in this copy"],
      // capsule-viewer#1411: the model check on a Mesh row compares the record with its advertisement; a paid and a
      // free request alike, so no word of a deal (Sherlock2, Buzz 0092e7f7).
      [
        "trust.as_offered.advertised.met.one",
        {},
        "Record matches the advertisement",
      ],
      [
        "trust.as_offered.advertised.not_met.one",
        { k: "1" },
        "1 record doesn't match its advertisement",
      ],
      [
        "trust.as_offered.advertised.not_met",
        { k: "5" },
        "5 records don't match their advertisement",
      ],
      [
        "trust.as_offered.advertised.absent",
        {},
        "Not compared with an advertisement",
      ],
      ["trust.stands_behind.met", { name: "N" }, "Countersigned by N"],
      [
        "trust.stands_behind.met.not_independent",
        { name: "N" },
        "Countersigned by N · not listed as independent",
      ],
      [
        "trust.stands_behind.name_fallback",
        { role: "Seller", short_key: "ab12cd34" },
        "Seller · ab12cd34",
      ],
      ["trust.stands_behind.not_met.owner", {}, "Only your own signature"],
      ["trust.stands_behind.not_met", {}, "Only the sender signed it"],
    ];
    for (const [key, values, text] of ruled)
      expect(dealingSay(key, values), key).toBe(text);
    const trustKeys = Object.keys(pack.entries).filter((k) =>
      k.startsWith("trust."),
    );
    expect(trustKeys.sort()).toEqual(
      [
        ...ruled.map((r) => r[0]),
        "trust.rewritten.met.time_stamped",
        "trust.rewritten.not_checkpointed.time_stamped",
      ].sort(),
    );
  });

  it("rides the time stamp on the first answer, not a fifth slot", () => {
    expect(dealingSay("trust.rewritten.met.time_stamped", { at: "T" })).toBe(
      "Unchanged since it was logged · Time-stamped T",
    );
    expect(
      dealingSay("trust.rewritten.not_checkpointed.time_stamped", { at: "T" }),
    ).toBe("Not logged yet · Time-stamped T");
    const questions = new Set(
      Object.keys(pack.entries)
        // trust.warning wraps a failed answer; it is not itself an answer slot.
        .filter((k) => k.startsWith("trust.") && k !== "trust.warning")
        .map((k) => k.split(".")[1]),
    );
    expect([...questions].sort()).toEqual([...pack.trust].sort());
  });

  it("refuses a missing key or an unfilled placeholder", () => {
    expect(() => dealingSay("trust.nope")).toThrow(/no entry/);
    expect(() => dealingSay("trust.stands_behind.met")).toThrow(/\{name\}/);
    expect(() => dealingSay("constructor")).toThrow(/no entry/);
    expect(() =>
      dealingSay("trust.stands_behind.name_fallback", { role: "Seller" }),
    ).toThrow(/\{short_key\}/);
    expect(() =>
      dealingSay("trust.stands_behind.name_fallback", { short_key: "ab12" }),
    ).toThrow(/\{role\}/);
  });

  it("takes only the caller's own values, and puts them in literally", () => {
    const inherited = Object.create({ name: "Inherited" }) as Record<
      string,
      string
    >;
    expect(() => dealingSay("trust.stands_behind.met", inherited)).toThrow(
      /\{name\}/,
    );
    expect(dealingSay("trust.stands_behind.met", { name: "$& {role}" })).toBe(
      "Countersigned by $& {role}",
    );
  });

  it("carries words and layer ids only: no verdict, tier or grade words", () => {
    const text = Object.values(pack.entries).join("\n");
    for (const word of [/\bverdict\b/i, /\btier\b/i, /\bgrade\b/i])
      expect(text).not.toMatch(word);
  });

  it("names itself capsuleviewer.dealing.wording/v0", () => {
    expect(pack.id).toBe("capsuleviewer.dealing.wording/v0");
    expect(pack.locale).toBe("en");
  });
});
