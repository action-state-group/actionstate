// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { expect, it } from "vitest";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import {
  linkConversations,
  recordAddress,
  ruleWord,
} from "../src/report-levels.js";
import {
  spotCheckCard,
  spotCheckGaps,
  spotCheckToggle,
  type SpotCheck,
  type SpotCheckRule,
} from "../src/spot-check.js";

const PIN = "1ef1a583" + "0".repeat(56);
const RATIONALE =
  "jev choice: not_met (probabilities={'met': 0.05, 'not_met': 0.91, 'not_evaluable': 0.04}, confidence=0.91)";

function rule(over: Partial<SpotCheckRule> = {}): SpotCheckRule {
  return {
    name: "Within fare rules",
    ref: "policy_compliance.within_fare_rules",
    worded: ruleWord("not_met", "yes", DEFAULT_WORDS.lines),
    verdict: "not_met",
    drawnVerdict: "not_met",
    wording: {
      text: "A change, refund or fee the agent applied is one the fare's rules permit for that ticket.",
      source: "sealed",
    },
    rationale: RATIONALE,
    noNote: "The judge left no notes.",
    judgePinDigest: PIN,
    reportState: "disclosed",
    ...over,
  };
}

function spot(over: Partial<SpotCheck> = {}): SpotCheck {
  return {
    transcript: {
      state: "verified",
      transcriptRecordId: "tx",
      turns: [
        {
          role: "user",
          content: "Can I change this to the morning flight?",
          toolCalls: [],
        },
        {
          role: "assistant",
          content: "Yes. A $75 change fee applies.",
          toolCalls: [
            { name: "apply_fee", arguments: '{"amount":75,"reason":"change"}' },
          ],
        },
      ],
    },
    caseRecord: "case1",
    rules: [rule()],
    ...over,
  };
}

for (const grouping of ["lines", "groups"] as const)
  it(`${grouping}: the card draws three columns, the turns, the sealed rule wording, the verdict and the judge's words`, () => {
    const W = DEFAULT_WORDS[grouping];
    const card = spotCheckCard(spot(), W);
    const cols = [...card.querySelectorAll<HTMLElement>("[data-column]")].map(
      (c) => c.dataset.column,
    );
    expect(cols).toEqual(["happened", "criterion", "verdict"]);
    const happened = card.querySelector('[data-column="happened"]')!;
    expect(happened.querySelectorAll("li.turn")).toHaveLength(2);
    expect(happened.querySelector("[data-tool-call=apply_fee]")).not.toBeNull();
    expect(happened.querySelector(".sc-h")!.textContent).toBe(
      "What happened · 2 messages, 1 tool call",
    );
    const criterion = card.querySelector('[data-column="criterion"]')!;
    expect(criterion.querySelector("blockquote")!.textContent).toContain(
      "the fare's rules permit",
    );
    const verdict = card.querySelector('[data-column="verdict"]')!;
    expect(verdict.querySelector(".pill")!.textContent).toBe("not met");
    // the judge's words: 91% sure it is not met, from the sealed rationale
    expect(verdict.querySelector(".sc-q")!.textContent).toBe(
      W.t("judge.note.sure", { p: 91 }),
    );
    expect(verdict.querySelector("[data-judge]")!.textContent).toBe(
      "confidence 0.91",
    );
  });

it("several rules share one conversation: it is drawn once, each rule is a row of criterion and verdict", () => {
  const card = spotCheckCard(
    spot({
      rules: [
        rule(),
        rule({
          ref: "x.y",
          name: "Other rule",
          worded: ruleWord("met", "yes", DEFAULT_WORDS.lines),
          verdict: "met",
          drawnVerdict: "met",
        }),
      ],
    }),
    DEFAULT_WORDS.lines,
  );
  expect(card.querySelectorAll("li.turn")).toHaveLength(2);
  expect(card.querySelectorAll("[data-column=happened]")).toHaveLength(1);
  expect(
    [...card.querySelectorAll<HTMLElement>("[data-column=criterion]")].map(
      (c) => c.dataset.spotRule,
    ),
  ).toEqual(["policy_compliance.within_fare_rules", "x.y"]);
  expect(
    card
      .querySelector<HTMLElement>("[data-column=happened]")!
      .style.getPropertyValue("--span"),
  ).toBe("2");
});

it("what the card does not show is said once, not drawn: who produced each message, when a rule is met, the blind adjudication", () => {
  const card = spotCheckCard(
    spot({ rules: [rule(), rule({ ref: "x.y" })] }),
    DEFAULT_WORDS.lines,
  );
  // A card says none of it (#1281) ...
  expect(card.querySelectorAll(".sc-gap")).toHaveLength(0);
  // ... the page says it once, above the cards.
  const gaps = [
    ...spotCheckGaps(DEFAULT_WORDS.lines).querySelectorAll(".sc-gap"),
  ].map((g) => g.textContent);
  expect(gaps).toEqual([
    expect.stringContaining("Who produced each message"),
    expect.stringContaining("not when it counts as met"),
    expect.stringContaining(
      "These cards do not show whether a second, blind check",
    ),
  ]);
  expect(card.textContent).not.toMatch(/concur|adjudicator said/i);
});

it("a conversation the report does not tie says so in the first column and draws no turns or produced-by line", () => {
  const card = spotCheckCard(
    spot({ transcript: { state: "absent" } }),
    DEFAULT_WORDS.lines,
  );
  const happened = card.querySelector('[data-column="happened"]')!;
  expect(happened.querySelector("li.turn")).toBeNull();
  expect(happened.querySelector(".absent")!.textContent).toBe(
    "This report has no transcript for this conversation. Its conversation record is listed under Proofs.",
  );
  expect(happened.querySelector(".sc-gap")).toBeNull();
  expect(happened.querySelector(".sc-h")!.textContent).toBe("What happened");
});

it("a rule whose wording is not stated, or reported differently, draws no wording", () => {
  for (const source of ["unstated", "mixed"] as const) {
    const card = spotCheckCard(
      spot({ rules: [rule({ wording: { text: "NOT_STATED", source } })] }),
      DEFAULT_WORDS.lines,
    );
    const criterion = card.querySelector('[data-column="criterion"]')!;
    expect(criterion.querySelector("blockquote")).toBeNull();
    expect(criterion.textContent).not.toContain("NOT_STATED");
    expect(criterion.querySelector("[data-wording]")!.textContent).toContain(
      source === "mixed" ? "different wordings" : "not in this bundle",
    );
  }
});

it("without a rationale the verdict column says why there is none, and shows no confidence", () => {
  const card = spotCheckCard(
    spot({
      rules: [
        rule({
          rationale: undefined,
          noNote:
            "The judge's notes are not in this bundle: its reports are withheld.",
          judgePinDigest: undefined,
        }),
      ],
    }),
    DEFAULT_WORDS.lines,
  );
  const verdict = card.querySelector('[data-column="verdict"]')!;
  expect(verdict.textContent).toContain("its reports are withheld");
  expect(verdict.querySelector("[data-judge]")).toBeNull();
});

it("the spot check sits in place in its case's card, under its heading, no toggle of its own (#963), and none for no rules", () => {
  expect(
    spotCheckToggle(spot({ rules: [] }), DEFAULT_WORDS.lines),
  ).toBeUndefined();
  const block = spotCheckToggle(spot(), DEFAULT_WORDS.lines)!;
  expect(block.localName).toBe("div");
  expect(block.dataset.section).toBe("spot-check");
  expect(block.querySelector("h4")!.textContent).toBe(
    "Spot check, side by side",
  );
  expect(block.querySelectorAll(".sc-card")).toHaveLength(1);
  expect(block.querySelector("details")).toBeNull();
});

it("a page that runs no script keeps the conversation once: the card's chat becomes a link to the record", () => {
  const page = document.createElement("main");
  const record = document.createElement("details");
  record.className = "cv-record";
  const anchor = document.createElement("span");
  anchor.className = "cv-record-anchor";
  anchor.id = "record-tx";
  record.append(anchor);
  const block = spotCheckToggle(spot(), DEFAULT_WORDS.lines)!;
  page.append(block, record);
  expect(page.querySelectorAll("li.turn")).toHaveLength(2);
  expect(linkConversations(page)).toBe(1);
  expect(page.querySelectorAll("li.turn")).toHaveLength(0);
  const link = page.querySelector<HTMLAnchorElement>(
    ".sc-happened a.chat-static",
  )!;
  expect(link.hidden).toBe(false);
  expect(link.getAttribute("href")).toBe("#record-tx");
  // the rule's wording and verdict stay
  expect(page.querySelector('[data-column="verdict"] .pill')).not.toBeNull();
});

// capsule-viewer#1079: a case-set card draws no separate conversation block,
// so the spot check's first column carries its link to the record.
function recordsSection(): HTMLDetailsElement {
  const record = document.createElement("details");
  record.className = "cv-record";
  const anchor = document.createElement("span");
  anchor.className = "cv-record-anchor";
  anchor.id = recordAddress("tx");
  record.append(anchor);
  return record;
}

it("with recordLink the first column links the record above and below the chat, and a nested record gets none (#1079)", () => {
  const plain = spotCheckToggle(spot(), DEFAULT_WORDS.lines)!;
  expect(plain.querySelector("a.chat-records")).toBeNull();
  const block = spotCheckToggle(
    spot({ recordLink: true }),
    DEFAULT_WORDS.lines,
  )!;
  const column = block.querySelector<HTMLElement>('[data-column="happened"]')!;
  const links = column.querySelectorAll<HTMLAnchorElement>("a.chat-records");
  expect(links).toHaveLength(2);
  for (const link of links)
    expect(link.getAttribute("href")).toBe(`#${recordAddress("tx")}`);
  expect(column.firstElementChild!.nextElementSibling!.className).toBe(
    "chat-bar",
  );
  const nested = spotCheckToggle(
    spot({
      recordLink: true,
      transcript: {
        ...spot().transcript,
        transcriptRecordId: "nested:bundle/inner",
      },
    }),
    DEFAULT_WORDS.lines,
  )!;
  expect(nested.querySelector("a.chat-records")).toBeNull();
});

it("a static page with the records anchor keeps one link in the card and the text only under Records (#1079)", () => {
  const page = document.createElement("main");
  const records = recordsSection();
  records.append(document.createTextNode("RECORDS-COPY"));
  page.append(
    spotCheckToggle(spot({ recordLink: true }), DEFAULT_WORDS.lines)!,
    records,
  );
  expect(linkConversations(page)).toBe(1);
  const column = page.querySelector<HTMLElement>('[data-column="happened"]')!;
  expect(column.querySelector(".chat, li.turn, .chat-bar")).toBeNull();
  const links = column.querySelectorAll<HTMLAnchorElement>("a");
  expect(links).toHaveLength(1);
  expect(links[0]!.hidden).toBe(false);
  expect(links[0]!.getAttribute("href")).toBe(`#${recordAddress("tx")}`);
});

it("a static page without the records anchor keeps the chat and its link bars in the card (#1079)", () => {
  const page = document.createElement("main");
  page.append(
    spotCheckToggle(spot({ recordLink: true }), DEFAULT_WORDS.lines)!,
  );
  expect(linkConversations(page)).toBe(0);
  expect(page.querySelectorAll("li.turn")).toHaveLength(2);
  expect(page.querySelectorAll("a.chat-records")).toHaveLength(2);
});

it("clicking the spot check's record link opens the record's entry (#1079)", () => {
  const page = document.createElement("main");
  document.body.append(page);
  const records = recordsSection();
  page.append(
    spotCheckToggle(spot({ recordLink: true }), DEFAULT_WORDS.lines)!,
    records,
  );
  expect(records.open).toBe(false);
  page.querySelector<HTMLAnchorElement>("a.chat-records")!.click();
  expect(records.open).toBe(true);
  page.remove();
});

it("says the withheld wording once, above the first box, when every rule the card opens is withheld (#1332)", () => {
  const withheld = {
    wording: { text: "NOT_STATED", source: "unstated" as const },
    wordingWithheld: true,
  };
  const card = spotCheckCard(
    spot({ rules: [rule(withheld), rule({ ...withheld, ref: "x.y" })] }),
    DEFAULT_WORDS.lines,
  );
  const line = DEFAULT_WORDS.lines.t("spot.term.withheld-all");
  expect(card.textContent!.split(line)).toHaveLength(2);
  expect(card.querySelector("[data-withheld-all] ~ .sc-grid")).not.toBeNull();
  expect(card.textContent).not.toContain(
    DEFAULT_WORDS.lines.t("spot.term.withheld"),
  );
  // One shown wording keeps the per-box line.
  const mixed = spotCheckCard(
    spot({ rules: [rule(), rule({ ...withheld, ref: "x.y" })] }),
    DEFAULT_WORDS.lines,
  );
  expect(mixed.querySelector("[data-withheld-all]")).toBeNull();
  expect(mixed.textContent).toContain(
    DEFAULT_WORDS.lines.t("spot.term.withheld"),
  );
});

it("a recomputed rule carries no judge wording or notes (#1353)", () => {
  const card = spotCheckCard(
    spot({
      rules: [
        rule({
          worded: ruleWord("not_evaluable", "recomputed", DEFAULT_WORDS.lines),
          verdict: "not_evaluable",
          drawnVerdict: "not_evaluable",
          wording: { text: "", source: "unstated" },
          wordingWithheld: true,
          rationale: undefined,
          noNote: "",
          recomputed: true,
        }),
      ],
    }),
    DEFAULT_WORDS.lines,
  );
  expect(card.querySelector(".pill")!.textContent).toBe("could not be checked");
  expect(card.textContent).not.toContain("withholds");
  expect(card.textContent).not.toContain("left no notes");
});
