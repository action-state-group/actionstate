// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A sent History card says what it states about received disputes (capsule-viewer#900, Steven's ruling A in Buzz
// thread 1a21b06d, event 18647cbc; Sherlock2's words): one line under the counts, read from the signed card's own
// `disputes.received` tally and never computed, naming each outcome it counts with the adverse one first and no deal
// count. A card with none, the holder's own page and a card that did not verify draw no dispute words; a tally that does
// not read refuses the page that would draw it. The card is the record the bundle's `root` names.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  buildHistoryView,
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";
import {
  canonicalText,
  KESTREL,
  kestrelPage,
  standardPage,
} from "./history-view-card-disputes-input.js";

const SEP =
  " These are separate tallies in the signed file: one deal can carry several disputes, and this page does not match disputes to deals.";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
// The page of a card with no received disputes, as drawn before the line existed (it adds nothing there).
const GOLDEN = join(
  here,
  "goldens",
  "history-view-disputes",
  "zero-disputes-page.html",
);

function page(input: unknown): HTMLElement {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div)).toBe(true);
  return div;
}
const line = (p: HTMLElement): string | undefined =>
  p
    .querySelector('[data-history="disputes-received"]')
    ?.textContent?.replace(/\s+/gu, " ")
    .trim();

/** Kestrel's card with its card's `disputes.received` replaced (re-bound to a verify answer for the new text). */
function withReceived(received: unknown, over: Json = {}): Json {
  const doc = JSON.parse(canonicalText(KESTREL)) as {
    root: string;
    disclosures: Record<string, { agent_input: Record<string, unknown> }>;
  };
  const card = doc.disclosures[doc.root]!.agent_input;
  if (received === undefined) delete card["disputes"];
  else (card["disputes"] as Json)["received"] = received;
  return { ...kestrelPage({ text: JSON.stringify(doc) }), ...over };
}
const tally = (byOutcome: Record<string, number>, of?: number): Json => {
  const all = {
    against: 0,
    for: 0,
    no_finding: 0,
    open: 0,
    split: 0,
    withdrawn: 0,
    ...byOutcome,
  };
  const n = Object.values(all).reduce((a, x) => a + x, 0);
  return {
    of: of ?? n,
    by_outcome: { ...all, of: of ?? n },
    by_forum: { auto: 0, external: n, network: 0, of: n, rail: 0 },
  };
};

describe("a sent card's received disputes (#900)", () => {
  it("Kestrel's card, ruled against, says so in the decided words under its counts", () => {
    const p = page(kestrelPage());
    expect(line(p)).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 ruled against Kestrel Print)." +
        SEP,
    );
    // the real deal's count is still the card's, beside the line
    // in Steven's count words on a card someone was sent (u704, #937)
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toBe(
      "10 of 11 counted deals met their terms, 1 didn't go as agreed.",
    );
    // H10 (#2422): the disputes are a block of their own right after the outcome card, not a line inside it.
    expect(
      p.querySelector(
        ".cvh-outcome + .cvh-disputes [data-history=disputes-received]",
      ),
    ).not.toBeNull();
    // no deal count is put on the disputes: one deal can carry several
    expect(line(p)).not.toMatch(/\bof \d+|\d+ deals?\b/u);
  });

  it("a card with no name for its holder says them", () => {
    expect(line(page(kestrelPage({ holder: {} })))).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 ruled against them)." +
        SEP,
    );
  });

  it("names every outcome it counts, the adverse one first, and only those", () => {
    const p = page(
      withReceived(
        tally({
          withdrawn: 1,
          for: 2,
          split: 1,
          no_finding: 1,
          open: 3,
          against: 2,
        }),
      ),
    );
    expect(line(p)).toBe(
      "Disputes received from other parties, across all counted deals: 10 (2 ruled against Kestrel Print, 3 still open, 2 ruled for Kestrel Print, 1 split, 1 no finding, 1 withdrawn)." +
        SEP,
    );
    expect(line(page(withReceived(tally({ for: 1 }), { holder: {} })))).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 ruled for them)." +
        SEP,
    );
  });

  it("each number is the card's own, marked with where in the card it was read", () => {
    const html = historyViewHtml(kestrelPage());
    const at = html.indexOf('data-history="disputes-received"');
    const el = html.slice(at, html.indexOf("</p>", at));
    expect(el).toMatch(/disputes\/received\/of/u);
    expect(el).toMatch(/disputes\/received\/by_outcome\/against/u);
  });

  it("with sample deals mixed in and not split out, the dispute counts are still the file's, and the sample count is only labelled (#2422 H4)", () => {
    // Sherlock's ruling on #2422: samples are labelled, never subtracted, so nothing is withheld for them.
    const { sample_outcomes: _so, ...unsplit } = kestrelPage();
    const p = page(unsplit);
    expect(line(p)).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 ruled against Kestrel Print)." +
        SEP,
    );
    expect(p.querySelector('[data-history="sample"]')?.textContent).toBe(
      "This history may include sample data. The signed file does not mark which deals.",
    );
  });

  it("the counted tile is plural for any count but 1 (#911)", () => {
    const p = page(standardPage("small-and-zero-shared"));
    expect(
      p.querySelector('[data-tile="counted"] .cvh-tile-label')?.textContent,
    ).toBe("Deals counted");
    // The file's own total, sample deals included (#2422 H5): 11 deals, so the plural label.
    expect(
      page(kestrelPage()).querySelector('[data-tile="counted"] .cvh-tile-label')
        ?.textContent,
    ).toBe("Deals counted");
  });

  it("a card that did not verify shows no dispute words", () => {
    const p = page(kestrelPage({ verdict: "INVALID" }));
    expect(line(p)).toBeUndefined();
    expect(p.textContent).not.toMatch(/dispute/iu);
    // nor the seal's words: they follow the counts' rule (#910, Sherlock2, ops u571)
    expect(p.textContent).not.toMatch(/didn't go as agreed/iu);
  });

  it("a card with no received disputes is drawn as before: no line", () => {
    const input = standardPage("small-and-zero-shared");
    const p = page(input);
    expect(line(p)).toBeUndefined();
    expect(p.textContent).not.toMatch(/dispute/iu);
    const html = historyViewHtml(input);
    if (process.env.UPDATE_GOLDENS === "1") writeFileSync(GOLDEN, html);
    expect(html).toBe(readFileSync(GOLDEN, "utf8"));
  });

  it("a card that carries no disputes member draws no line", () => {
    expect(line(page(withReceived(undefined)))).toBeUndefined();
  });

  it("the holder's own page draws none (its deals page has its own tile)", () => {
    // person-own: the holder's own copy, whose root card counts 1 received dispute, in the vectors' own frame
    const frame = (
      JSON.parse(
        readFileSync(
          join(here, "..", "..", "vectors", "history-view", "cases.json"),
          "utf8",
        ),
      ) as { cases: Record<string, Json> }
    ).cases["card-yours-empty"]!;
    const { machine: _m, ...ownFrame } = frame;
    const card = standardPage("person-own");
    const p = page({ ...ownFrame, machine: card["machine"] });
    expect(p.querySelector('[data-history="top-line"]')).not.toBeNull();
    expect(line(p)).toBeUndefined();
  });

  it.each([
    ["received missing", { _drop: true }],
    ["a bucket that is not a count", { ...tally({ against: 1 }), of: "1" }],
    [
      "buckets that do not add up to of",
      {
        ...tally({ against: 1 }),
        of: 2,
        by_outcome: { ...(tally({ against: 1 }).by_outcome as Json), of: 2 },
      },
    ],
    [
      "by_outcome.of not the tally's of",
      {
        ...tally({ against: 1 }),
        by_outcome: { ...(tally({ against: 1 }).by_outcome as Json), of: 2 },
      },
    ],
    [
      "by_forum counting the disputes differently",
      {
        ...tally({ against: 1 }),
        by_forum: { auto: 0, external: 2, network: 0, of: 2, rail: 0 },
      },
    ],
    [
      "by_forum buckets that do not add up to its of",
      {
        ...tally({ against: 1 }),
        by_forum: { auto: 0, external: 2, network: 0, of: 1, rail: 0 },
      },
    ],
    [
      "by_forum missing",
      { of: 1, by_outcome: tally({ against: 1 }).by_outcome },
    ],
    [
      "an outcome the spec does not have",
      {
        ...tally({ against: 1 }),
        by_outcome: { ...(tally({ against: 1 }).by_outcome as Json), lost: 0 },
      },
    ],
  ])("a tally that does not read refuses the sent page: %s", (_, received) => {
    const input =
      "_drop" in (received as Json)
        ? (() => {
            const doc = JSON.parse(canonicalText(KESTREL)) as {
              root: string;
              disclosures: Record<string, { agent_input: Json }>;
            };
            delete (doc.disclosures[doc.root]!.agent_input["disputes"] as Json)[
              "received"
            ];
            return kestrelPage({ text: JSON.stringify(doc) });
          })()
        : withReceived(received);
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
    if (!built.ok)
      expect(built.reasons.join("\n")).toContain(
        "its card's received disputes are not a tally",
      );
    // the same card that did not verify is not refused for it: it draws no counts at all
    const invalid = {
      ...input,
      machine: {
        ...(input["machine"] as Json),
        verify: {
          ...((input["machine"] as Json)["verify"] as Json),
          verdict: "INVALID",
        },
      },
    };
    expect(buildHistoryView(invalid).ok).toBe(true);
  });
});

describe("the card is the bundle's root record", () => {
  it("draws the record the bundle's root names, not the first one", () => {
    // small-and-zero-shared's root is its 6th record (3 deals, no received disputes); its first record counts 5 deals
    // with 1 received dispute
    const p = page(standardPage("small-and-zero-shared"));
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toContain(
      "of 3 counted deals",
    );
  });

  it("refuses a bundle whose root names no record it carries", () => {
    const doc = JSON.parse(canonicalText(KESTREL)) as Json;
    doc["root"] = "00".repeat(32);
    const built = buildHistoryView(kestrelPage({ text: JSON.stringify(doc) }));
    expect(built.ok).toBe(false);
    if (!built.ok)
      expect(built.reasons.join("\n")).toContain(
        "its root names no record it carries",
      );
  });

  it("refuses neg-percentage-member, whose root card carries an outcomes member SH §4 does not have", () => {
    const built = buildHistoryView(standardPage("neg-percentage-member"));
    expect(built.ok).toBe(false);
    if (!built.ok)
      expect(built.reasons.join("\n")).toContain(
        "its card's outcomes carry a member SH §4 does not have",
      );
  });

  it("keeps the verify answer bound to the text drawn", () => {
    const input = kestrelPage();
    const m = input["machine"] as {
      text: string;
      verify: { bundle_digest: string };
    };
    expect(m.verify.bundle_digest).toBe(sha256Hex(m.text));
  });
});

describe("the taken-in sentence (actionstate#3792)", () => {
  const SENTENCE =
    "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show.";
  const said = (p: HTMLElement) =>
    [...p.querySelectorAll('[data-history="disputes-taken-in-only"]')].map(
      (e) => e.textContent?.trim(),
    );

  it("stands once on a page that prints a count of disputes", () => {
    expect(said(page(kestrelPage()))).toEqual([SENTENCE]);
  });

  it("is not said where the page prints no count of disputes", () => {
    expect(said(page(withReceived(undefined)))).toEqual([]);
    expect(said(page(withReceived(tally({}))))).toEqual([]);
  });
});
