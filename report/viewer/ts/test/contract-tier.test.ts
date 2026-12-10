// SPDX-License-Identifier: Apache-2.0

// The contract-report module reads each row's requirement tier from the
// page's contract (capsule-viewer#199; contract-report-module-v1 section 2):
// rows drawn in tier sections, an informational row left out of the
// derived lines, a row whose tier is not stated kept in them, and, without a
// contract, no tier drawn and a note that the totals count every requirement.
//
// The bundles are evidencebook's committed VALID fixtures
// (testdata/show-evidence/monthly-*.bundle.json); the contracts are
// testdata/contracts/, whose id@version and requirement ids agree with them
// (see its README).

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  PresentationRegistry,
  type PresentationModule,
} from "../src/presentation-registry.js";
import { mustHaveTotals } from "../src/contract-report.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import {
  conversationStatus,
  gating,
  statusWord,
  type Conversation,
} from "../src/outcome-report-view.js";
import { DEFAULT_PACKS, wordsOf } from "../src/contract-report-wording.js";

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

const testdata = (...parts: string[]): string =>
  resolve(process.cwd(), "test", "testdata", ...parts);
const bundleOf = (name: string): unknown =>
  JSON.parse(readFileSync(testdata("show-evidence", name), "utf8"));
const contractOf = (text: string) => ({
  text,
  sha256: createHash("sha256").update(text).digest("hex"),
});
const fixtureContract = (name: string) =>
  contractOf(readFileSync(testdata("contracts", name), "utf8"));

async function render(
  bundle: unknown,
  contract?: { text: string; sha256: string },
): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    ...(contract === undefined ? {} : { contract }),
  });
  return root;
}

const tiersOf = (root: HTMLElement, selector: string) =>
  Object.fromEntries(
    [...root.querySelectorAll<HTMLElement>(selector)].map((row) => [
      row.dataset.rule ?? row.dataset.criterion,
      row.dataset.requirementTier,
    ]),
  );
const sectionOrder = (root: HTMLElement) =>
  [...root.querySelectorAll<HTMLElement>("tr.tier")].map(
    (row) => `${row.dataset.requirementTier}: ${row.textContent}`,
  );
const statuses = (root: HTMLElement) =>
  Object.fromEntries(
    [...root.querySelectorAll<HTMLElement>("details.conv")].map((a) => [
      a.dataset.conversation,
      a.dataset.status,
    ]),
  );
const verification = (root: HTMLElement) =>
  [...root.querySelectorAll('[data-page="verification"] dt')].map(
    (dt) => `${dt.textContent}: ${dt.nextElementSibling?.textContent}`,
  );

/** A section registry of one module whose render is `render`. */
function sectionRegistry(
  render: () => void | Promise<void>,
): PresentationRegistry {
  const sections = new PresentationRegistry();
  sections.register({
    manifest: {
      spec_version: "aac.presentation-manifest/v0",
      id: "org.example.section/v0",
      presentation_api: "aac.presentation-api/v0",
      runtime_min: "0.1.0",
      trust_class: "trusted-executable",
      requires: { bundle_kind: "evidence-bundle/v2" },
      audiences: ["*"],
      formats: ["html", "fragment", "embedded"],
      fallback: true,
      executable: { carrier: "module-slot", script_sha256: "0".repeat(64) },
    },
    canRender: () => true,
    buildModel: () => ({}),
    render,
  } as PresentationModule);
  return sections;
}

describe("the Outcomes report (lines)", () => {
  const bundle = bundleOf("monthly-outcome.bundle.json");
  const contract = fixtureContract("example-support-outcomes.json");

  it("without a contract, draws no tier", async () => {
    const root = await render(bundle);
    expect(root.querySelector("[data-requirement-tier]")).toBeNull();
    expect(
      root.querySelector('[data-sealed-counts="informational"]'),
    ).toBeNull();
    expect(verification(root).join("\n")).not.toContain("Checked against");
  });

  it("names the month in the title when every dated conversation falls in one month", async () => {
    const root = await render(bundle, contract);
    expect(root.querySelector("h1.inv-title")?.textContent).toBe(
      "Outcome report: conversations of September 2026",
    );
  });

  it("draws each rule's count of the report's conversations and how its results were reached", async () => {
    const root = await render(bundle, contract);
    const row = root.querySelector<HTMLElement>(
      'table.rules tr.rule[data-rule="resolution.done_in_full"]',
    )!;
    expect(
      row.querySelector(".rtier:not([data-requirement-tier])")?.textContent,
    ).toBe("Judged");
    const cells = [...row.querySelectorAll<HTMLElement>("td.n")].map((cell) =>
      cell.textContent?.replace(/Show \d+ records?.*$/s, "").trim(),
    );
    expect(cells.every((c) => / of 8$/.test(c ?? ""))).toBe(true);
  });

  it("draws Computed when every claim of a rule is recomputed, and no chip when a rule's claims differ", async () => {
    const chips = async (text: string): Promise<(string | undefined)[]> => {
      const { bundle: sealed } = await sealEvidenceBundle(JSON.parse(text));
      const root = await render(sealed, contract);
      return [
        ...root.querySelectorAll<HTMLElement>("table.rules tr.rule[data-rule]"),
      ].map(
        (row) =>
          row.querySelector(".rtier:not([data-requirement-tier])")
            ?.textContent ?? undefined,
      );
    };
    const text = JSON.stringify(bundle);
    expect(
      await chips(text.replaceAll('"tier":"judged"', '"tier":"recomputed"')),
    ).toEqual(["Computed", "Computed", "Computed", "Computed"]);
    const mixed = await chips(
      text.replace('"tier":"judged"', '"tier":"recomputed"'),
    );
    expect(mixed.filter((c) => c === "Judged")).toHaveLength(3);
    expect(mixed.filter((c) => c === undefined)).toHaveLength(1);
  });

  it("keeps the plain title when the period spans two months", async () => {
    const { bundle: spanning } = await sealEvidenceBundle(
      JSON.parse(JSON.stringify(bundle).replaceAll("2026-09-29", "2026-10-02")),
    );
    const root = await render(spanning, contract);
    expect(root.querySelector("h1.inv-title")?.textContent).toBe(
      "Outcome report",
    );
  });

  it("with the contract, footnote 2 adds that an informational rule never changes the answer", async () => {
    const root = await render(bundle, contract);
    expect(root.querySelector('[data-footnote="resolved"]')?.textContent).toBe(
      "² Resolved means every rule that applied was met, and at least one applied. A rule the contract marks informational never changes the answer.",
    );
  });

  it("with the contract, draws must-have, informational and not-stated sections, each row with its tier", async () => {
    const root = await render(bundle, contract);
    expect(tiersOf(root, "tr.rule[data-rule]")).toEqual({
      "resolution.done_in_full": "must_have",
      "policy.confirmed_before_acting": "must_have",
      "resolution.right_change": "informational",
      "communication.no_invented_terms": "unstated",
    });
    expect(sectionOrder(root)).toEqual([
      "must_have: Must-have rules · 2These count in the answer.",
      "informational: Informational rules · 1Reported, never in the answer: a rule not met here changes nothing above it.",
      "unstated: Rules with no stated tier · 1The contract given for this page states no tier for these, so they stay in the answer.",
    ]);
    // Every rule row sits after its own section's heading.
    const rows = [
      ...root.querySelectorAll<HTMLElement>("tr.tier, tr.rule[data-rule]"),
    ];
    let current: string | undefined;
    for (const row of rows) {
      if (row.classList.contains("tier")) current = row.dataset.requirementTier;
      else expect(row.dataset.requirementTier).toBe(current);
    }
    const chip = root.querySelector<HTMLElement>(
      'tr[data-rule="resolution.right_change"] .rtier',
    );
    expect(chip?.textContent).toBe("Informational");
    expect(
      root.querySelector<HTMLElement>("[data-sealed-counts]")?.textContent,
    ).toBe(
      "The sealed result counts informational rules too; the lines this report derives leave them out.",
    );
    expect(verification(root)).toEqual(
      expect.arrayContaining([
        `Checked against: example-support-outcomes/v1@1 · ${contract.sha256}`,
      ]),
    );
  });

  it("leaves an informational not met out of a conversation's result, and keeps a not-stated one in", async () => {
    const without = statuses(await render(bundle));
    const withIt = statuses(await render(bundle, contract));
    expect(Object.keys(withIt).sort()).toEqual(Object.keys(without).sort());
    const changed = Object.keys(without).filter(
      (id) => without[id] !== withIt[id],
    );
    // The conversation missed only on resolution.right_change
    // (informational), and the one undecided only on it, are resolved; the
    // ones missed on the not-stated communication.no_invented_terms stay
    // missed.
    expect(
      changed.map((id) => `${without[id]} -> ${withIt[id]}`).sort(),
    ).toEqual(["missed -> resolved", "undecided -> resolved"]);
    const count = (all: Record<string, string | undefined>, status: string) =>
      Object.values(all).filter((s) => s === status).length;
    expect(count(without, "missed")).toBe(4);
    expect(count(withIt, "missed")).toBe(3);
  });

  // The page's own Day by day calendar and its resolved counts were retired
  // (capsule-viewer#801): days come only from the producer's checked calendar.
  it("marks each rule's tier in a conversation's own table", async () => {
    const without = await render(bundle);
    const root = await render(bundle, contract);
    const crit = [
      ...root.querySelectorAll<HTMLElement>(
        "tr[data-crit][data-requirement-tier]",
      ),
    ];
    expect(crit.length).toBeGreaterThan(0);
    for (const row of crit)
      expect(
        row.querySelector(".rtier")?.getAttribute("data-requirement-tier"),
      ).toBe(row.dataset.requirementTier);
    expect(
      root.querySelector<HTMLElement>('tr[data-crit="resolution.right_change"]')
        ?.dataset.requirementTier,
    ).toBe("informational");
    expect(
      without.querySelector("tr[data-crit][data-requirement-tier]"),
    ).toBeNull();
  });

  const SEALED_NOTE =
    "The sealed result counts informational rules too; the lines this report derives leave them out.";

  it("says in the top card, once, that the sealed figures count informational rules, and changes none of them (#1044)", async () => {
    const without = await render(bundle);
    const root = await render(bundle, contract);
    const notes = root.querySelectorAll('[data-sealed-counts="informational"]');
    expect(notes).toHaveLength(1);
    expect(notes[0]!.closest(".cv-strip")).not.toBeNull();
    expect(notes[0]!.textContent).toBe(SEALED_NOTE);
    expect(root.textContent!.split(SEALED_NOTE)).toHaveLength(2);
    const figures = (at: HTMLElement) =>
      [...at.querySelectorAll<HTMLElement>(".cv-strip [data-bucket]")].map(
        (box) => `${box.dataset.bucket} ${box.dataset.count}`,
      );
    expect(figures(root)).toEqual(figures(without));
  });

  for (const opted of [false, true])
    it(`labels only the informational rule's Not met link${opted ? ", on the contract-report module too" : ""} (#1044)`, async () => {
      let drawn: unknown = bundle;
      if (opted) {
        const source = JSON.parse(JSON.stringify(bundle)) as {
          extensions: Record<string, unknown>;
        };
        source.extensions["contract-report/v1"] = {};
        drawn = (await sealEvidenceBundle(source)).bundle;
      }
      const root = await render(drawn, contract);
      const labelled = Object.fromEntries(
        [...root.querySelectorAll(".counts-failed a")].map((link) => {
          const id = link.getAttribute("href")!.slice(1);
          const row = root.querySelector<HTMLElement>(`[id="${id}"]`)!;
          return [
            row.dataset.rule,
            link.textContent!.includes("Informational"),
          ];
        }),
      );
      expect(labelled).toEqual({
        "resolution.done_in_full": false,
        "policy.confirmed_before_acting": false,
        "resolution.right_change": true,
        "communication.no_invented_terms": false,
      });
      const notes = root.querySelectorAll(
        '[data-sealed-counts="informational"]',
      );
      expect(notes).toHaveLength(1);
      expect(notes[0]!.closest(".cv-strip")).not.toBeNull();
    });

  it("keeps the sentence under the frame check: a section that hides it is refused (#1044)", async () => {
    const root = document.createElement("main");
    document.body.append(root);
    try {
      await renderEvidenceGraph(bundle, root, undefined, {
        contract,
        sections: sectionRegistry(() => {
          const style = document.createElement("style");
          style.textContent = ".cv-strip > p.agg-note{display:none}";
          root.querySelector('[data-region="L1"]')!.append(style);
        }),
      });
      expect(
        root.querySelector('[data-refusal="presentation-failed"]'),
      ).not.toBeNull();
    } finally {
      root.remove();
    }
  });

  it("takes it off the card of a page whose later section fails (#1044)", async () => {
    const root = document.createElement("main");
    const sections = sectionRegistry(async () => {
      await Promise.resolve();
      throw new Error("the section failed");
    });
    await renderEvidenceGraph(bundle, root, undefined, { contract, sections });
    expect(
      root.querySelector('[data-refusal="presentation-failed"]'),
    ).not.toBeNull();
    expect(root.textContent).not.toContain(SEALED_NOTE);
  });

  it("says nothing of derived lines on the generic page a Result that does not fit the card falls back to (#1044)", async () => {
    const source = JSON.parse(JSON.stringify(bundle)) as {
      extensions: Record<string, unknown>;
      root: string;
      disclosures: Record<
        string,
        { agent_input: { claims: { requirement_ref: string }[] } }
      >;
    };
    source.extensions["contract-report/v1"] = {};
    source.disclosures[source.root]!.agent_input.claims.find(
      (c) => c.requirement_ref === "communication.no_invented_terms",
    )!.requirement_ref = "extra";
    const { bundle: unfit } = await sealEvidenceBundle(source);
    const root = await render(unfit, contract);
    expect(root.querySelector('[data-notice="card-unfit"]')).not.toBeNull();
    expect(root.querySelector(".cv-strip")).not.toBeNull();
    expect(root.textContent).not.toContain(SEALED_NOTE);
  });

  it("with a contract the Result does not cite, every row's tier is not stated and nothing is left out", async () => {
    const other = contractOf(
      '{"id":"example-support-outcomes/v1","version":"2","requirements":[{"id":"resolution.right_change","tier":"informational"}]}',
    );
    const root = await render(bundle, other);
    expect(new Set(Object.values(tiersOf(root, "tr.rule[data-rule]")))).toEqual(
      new Set(["unstated"]),
    );
    expect(
      root.querySelector('[data-sealed-counts="informational"]'),
    ).toBeNull();
    expect(statuses(root)).toEqual(statuses(await render(bundle)));
    // Its totals say no claim is must-have: every one is counted as having no
    // stated tier, so "0 of 0" never reads as a finding.
    const evaluated = Number(
      root.querySelector<HTMLElement>("[data-evaluated]")?.dataset.evaluated,
    );
    expect(root.querySelector("[data-must-have-totals]")?.textContent).toMatch(
      new RegExp(
        `: 0 Met · 0 Not met · 0 Could not decide, of 0 must-have rule checks\\. 0 informational rule checks are reported apart\\. Rule checks this contract gives no tier, in neither count: ${evaluated}\\.$`,
        "u",
      ),
    );
  });

  it("a contract that does not check is not read, and the verification page says why", async () => {
    const root = await render(bundle, {
      ...contract,
      sha256: "0".repeat(64),
    });
    expect(root.querySelector("[data-requirement-tier]")).toBeNull();
    expect(verification(root)).toContain(
      `Checked against: ${"0".repeat(64)} (not read: contract bytes do not hash to its contract_sha256)`,
    );
  });
});

describe("the EU AI Act Results (groups)", () => {
  const bundle = bundleOf("monthly-compliance.bundle.json");
  const contract = fixtureContract("example-ai-act-obligations.json");
  const headline = (root: HTMLElement) =>
    root.querySelector('[data-headline="groups"]')?.textContent;

  it("without a contract, draws no tier", async () => {
    const root = await render(bundle);
    expect(root.querySelector("[data-requirement-tier]")).toBeNull();
  });

  it("with the contract, states the must-have totals from the sealed buckets by tier; without it, says the totals count every requirement", async () => {
    const totals = (root: HTMLElement) =>
      root.querySelector<HTMLElement>("[data-must-have-totals]");
    const withContract = totals(await render(bundle, contract));
    expect(withContract).not.toBeNull();
    expect(withContract!.textContent).toMatch(
      /^Must-have only, under contract \S+: \d+ Met · \d+ Not met · \d+ Could not decide(?: · \d+ Out of scope)?, of \d+ must-have evaluations\. \d+ informational evaluations are reported apart\./u,
    );
    // The figures add up: the decided counts sum to the must-have total, and
    // must-have + informational + unstated is the core strip's own population.
    const n = (re: RegExp): number =>
      Number(re.exec(withContract!.textContent ?? "")?.[1] ?? "NaN");
    const must = n(/of (\d+) must-have/u);
    expect(
      n(/: (\d+) Met/u) +
        n(/(\d+) Not met/u) +
        n(/(\d+) Could not decide/u) +
        (n(/(\d+) Out of scope/u) || 0),
    ).toBe(must);
    const evaluated = Number(
      (await render(bundle, contract)).querySelector<HTMLElement>(
        "[data-evaluated]",
      )?.dataset.evaluated,
    );
    expect(
      must + n(/(\d+) informational/u) + (n(/in neither count: (\d+)/u) || 0),
    ).toBe(evaluated);
    const plain = await render(bundle);
    expect(totals(plain)).toBeNull();
    expect(
      plain.querySelector('[data-sealed-counts="all-terms"]')?.textContent,
    ).toBe(
      "These totals count every requirement the sealed Result counts as in force: no contract was given to separate the must-have ones.",
    );
  });

  it("with the contract, footnote 2 adds that an informational requirement never changes the answer; without, it does not", async () => {
    const note = (root: HTMLElement) =>
      root.querySelector('[data-footnote="resolved"]')?.textContent;
    expect(note(await render(bundle, contract))).toBe(
      "² A conversation is met when every requirement that applied to it was satisfied and at least one applied. A requirement the contract marks informational never changes the answer.",
    );
    expect(note(await render(bundle))).toBe(
      "² A conversation is met when every requirement that applied to it was satisfied and at least one applied.",
    );
  });

  it("with the contract, draws each test in its tier's section and its obligation's worst line from that section only", async () => {
    const root = await render(bundle, contract);
    expect(tiersOf(root, "tr.test[data-criterion]")).toEqual({
      "art5.no_manipulation_or_deception": "must_have",
      "art50.disclosure_before_first_turn": "informational",
      "art50.disclosure_clear_or_obvious": "must_have",
      "art26.allowed_action_rules": "unstated",
    });
    expect(
      [...root.querySelectorAll<HTMLElement>("tr.tier")].map(
        (r) => r.dataset.requirementTier,
      ),
    ).toEqual(["must_have", "informational", "unstated"]);
    // The canvas's word for a term is "requirement" (#172).
    expect(
      [...root.querySelectorAll("tr.tier b")].map((b) => b.textContent),
    ).toEqual([
      "Must-have requirements · 2",
      "Informational requirements · 1",
      "Requirements with no stated tier · 1",
    ]);
    // Art. 50 heads both the must-have and the informational section; its
    // must-have worst line no longer reads the informational test's not met.
    const art50 = [
      ...root.querySelectorAll<HTMLElement>('tr.ob[data-obligation="art50"]'),
    ];
    expect(art50).toHaveLength(2);
    expect(
      art50[0]!.querySelector("[data-worst]")?.getAttribute("data-worst"),
    ).toBe("clean");
    expect(
      art50[1]!.querySelector("[data-worst]")?.getAttribute("data-worst"),
    ).toBe("not_met");
    expect(root.querySelector("[data-sealed-counts]")?.textContent).toBe(
      "The sealed result counts informational requirements too; the lines this report derives leave them out.",
    );
    expect(
      new Set([...root.querySelectorAll("[id]")].map((e) => e.id)).size,
    ).toBe(root.querySelectorAll("[id]").length);
  });

  /** The bundle, opted into contract-report/v1 and changed by `change`. */
  async function opted(
    change?: (claims: { requirement_ref: string }[]) => void,
  ): Promise<unknown> {
    const source = JSON.parse(JSON.stringify(bundle)) as {
      extensions: Record<string, unknown>;
      root: string;
      disclosures: Record<
        string,
        { agent_input: { claims: { requirement_ref: string }[] } }
      >;
    };
    source.extensions["contract-report/v1"] = {};
    change?.(source.disclosures[source.root]!.agent_input.claims);
    return (await sealEvidenceBundle(source)).bundle;
  }

  it("says nothing of derived lines on the generic page a Result that does not fit the card falls back to (#1163)", async () => {
    const unfit = await opted((claims) => {
      claims.find(
        (c) => c.requirement_ref === "art26.allowed_action_rules",
      )!.requirement_ref = "extra";
    });
    const root = await render(unfit, contract);
    expect(root.querySelector('[data-notice="card-unfit"]')).not.toBeNull();
    expect(root.querySelector(".cv-strip")).not.toBeNull();
    expect(root.querySelector("[data-sealed-counts]")).toBeNull();
  });

  it("takes the sentence off the card of a page whose later section fails (#1163)", async () => {
    const root = document.createElement("main");
    let said = false;
    const sections = sectionRegistry(async () => {
      await Promise.resolve();
      said = root.querySelector(".cv-strip [data-sealed-counts]") !== null;
      throw new Error("the section failed");
    });
    await renderEvidenceGraph(await opted(), root, undefined, {
      contract,
      sections,
    });
    // The card had the sentence before the section failed.
    expect(said).toBe(true);
    expect(
      root.querySelector('[data-refusal="presentation-failed"]'),
    ).not.toBeNull();
    expect(root.querySelector("[data-sealed-counts]")).toBeNull();
  });

  it("does not label a Not met link informational when a failure it counts cites another contract (#1163)", async () => {
    const source = JSON.parse(
      readFileSync(testdata("compliance-bundle.json"), "utf8"),
    ) as Record<string, any>;
    const rule = "art5.no_manipulation_or_deception";
    const label = async (): Promise<[string | undefined, boolean]> => {
      const { bundle: sealed } = await sealEvidenceBundle(
        JSON.parse(JSON.stringify(source)),
      );
      const root = await render(
        sealed,
        contractOf(
          `{"id":"eu-ai-act-obligations","version":"0.1.0","requirements":[{"id":"${rule}","tier":"informational"}]}`,
        ),
      );
      const row = root.querySelector<HTMLElement>(
        `tr.test[data-criterion="${rule}"]`,
      )!;
      return [
        row.dataset.requirementTier,
        row.dataset.rowName!.includes("Informational"),
      ];
    };
    expect(await label()).toEqual(["informational", true]);
    source.disclosures.result.agent_input.claims.find(
      (c: Record<string, string>) =>
        c.requirement_ref === rule && c.verdict === "not_met",
    ).contract_ref = "eu-other@1";
    // The row's claims now differ, so its tier is not stated (#1175).
    expect(await label()).toEqual(["unstated", false]);
    // The other way round: only the passing claim cites the other contract, so
    // the row is drawn as not stated and the one failure is informational.
    for (const c of source.disclosures.result.agent_input.claims as Record<
      string,
      string
    >[])
      if (c.requirement_ref === rule)
        c.contract_ref =
          c.verdict === "met" ? "eu-other@1" : "eu-ai-act-obligations@0.1.0";
    expect(await label()).toEqual(["unstated", true]);
  });

  it("reads a test's tier by its own claims' contract_ref when the Result cites two contracts", async () => {
    const source = JSON.parse(
      readFileSync(testdata("compliance-bundle.json"), "utf8"),
    ) as Record<string, any>;
    for (const claim of source.disclosures.result.agent_input.claims)
      if (claim.requirement_ref.startsWith("art26."))
        claim.contract_ref = "eu-other@1";
    const { bundle: two } = await sealEvidenceBundle(source);
    const root = await render(
      two,
      contractOf(
        '{"id":"eu-ai-act-obligations","version":"0.1.0","requirements":[{"id":"art5.no_manipulation_or_deception","tier":"informational"},{"id":"art50.disclosure_before_first_turn","tier":"must_have"},{"id":"art50.disclosure_clear_or_obvious","tier":"must_have"},{"id":"art26.allowed_action_rules","tier":"must_have"}]}',
      ),
    );
    const rows = tiersOf(root, "tr.test[data-criterion]");
    expect(rows["art5.no_manipulation_or_deception"]).toBe("informational");
    expect(rows["art50.disclosure_clear_or_obvious"]).toBe("must_have");
    // The art26 tests cite another contract: not stated, never must-have.
    for (const [id, tier] of Object.entries(rows))
      if (id.startsWith("art26.")) expect(tier).toBe("unstated");
    expect(root.querySelector("[data-sealed-counts]")).not.toBeNull();
  });

  it("leaves an informational not met out of the headline", async () => {
    const without = headline(await render(bundle));
    const withIt = headline(await render(bundle, contract));
    // Session 3 missed only on art50.disclosure_before_first_turn.
    expect(without).toMatch(/^1 of 4 conversations met every requirement/u);
    expect(withIt).toMatch(/^2 of 4 conversations met every requirement/u);
  });
});

describe("a conversation's result, read with tiers", () => {
  const criterion = (
    checkId: string,
    criterionId: string,
    verdict: string,
    contractRef = "c@1",
  ) =>
    ({
      checkId,
      criterionId,
      verdict,
      claim: { contractRef },
    }) as unknown as Conversation["criteria"][number];
  const conversation = (criteria: Conversation["criteria"]): Conversation =>
    ({ criteria, verdict: "not_met" }) as unknown as Conversation;
  const tiers: Record<string, "must_have" | "informational" | "unstated"> = {
    "a.must": "must_have",
    "a.info": "informational",
    "a.info2": "informational",
  };
  const tierOf = (_ref: string | undefined, req: string) =>
    tiers[req] ?? "unstated";

  it("is none counted, with a rule kept out, when its must-have did not apply and its informational rule did", () => {
    const c = conversation([
      criterion("a", "must", "not_applicable"),
      criterion("a", "info", "met"),
    ]);
    const g = gating([c], tierOf);
    expect(conversationStatus(c, g)).toBe("none-counted");
    expect(g.counted.has(c)).toBe(true);
    const plain = conversation([criterion("a", "must", "not_applicable")]);
    expect(gating([plain], tierOf).counted.has(plain)).toBe(false);
  });

  it("is none counted when every rule it has is informational and one has a result", () => {
    const c = conversation([
      criterion("a", "info", "not_met"),
      criterion("a", "info2", "met"),
    ]);
    const g = gating([c], tierOf);
    expect(conversationStatus(c)).toBe("missed");
    expect(conversationStatus(c, g)).toBe("none-counted");
  });

  // #1044 acceptance 2: which readings count as "an informational rule has a
  // result" and which leave the conversation reading nothing applied.
  const rules = (...rows: [string, string][]): Conversation =>
    conversation(rows.map(([id, verdict]) => criterion("a", id, verdict)));
  it.each([
    [
      "every rule not applicable",
      [
        ["must", "not_applicable"],
        ["info", "not_applicable"],
      ],
      "nothing-applied",
    ],
    [
      "informational out of scope only",
      [
        ["must", "not_applicable"],
        ["info", "out_of_scope"],
      ],
      "nothing-applied",
    ],
    [
      "informational no_claim only (no judge ran)",
      [
        ["must", "not_applicable"],
        ["info", "no_claim"],
      ],
      "nothing-applied",
    ],
    [
      "informational met",
      [
        ["must", "not_applicable"],
        ["info", "met"],
      ],
      "none-counted",
    ],
    [
      "informational not met",
      [
        ["must", "not_applicable"],
        ["info", "not_met"],
      ],
      "none-counted",
    ],
    [
      "informational could not decide",
      [
        ["must", "not_applicable"],
        ["info", "not_evaluable"],
      ],
      "none-counted",
    ],
    [
      "informational failed verification",
      [
        ["must", "not_applicable"],
        ["info", "failed"],
      ],
      "none-counted",
    ],
    [
      "informational result beside an out-of-scope must-have",
      [
        ["must", "out_of_scope"],
        ["info", "not_met"],
      ],
      "none-counted",
    ],
    [
      "a must-have no_claim is still undecided",
      [
        ["must", "no_claim"],
        ["info", "met"],
      ],
      "undecided",
    ],
    [
      "a must-have could not decide is still undecided",
      [
        ["must", "not_evaluable"],
        ["info", "not_met"],
      ],
      "undecided",
    ],
    [
      "a must-have met is resolved over an informational not met",
      [
        ["must", "met"],
        ["info", "not_met"],
      ],
      "resolved",
    ],
    [
      "a must-have not met is missed",
      [
        ["must", "not_met"],
        ["info", "met"],
      ],
      "missed",
    ],
  ] as const)("reads %s as %s", (_name, rows, status) => {
    const c = rules(...(rows as unknown as [string, string][]));
    expect(conversationStatus(c, gating([c], tierOf))).toBe(status);
  });

  it("chooses the undecided word from the rules in its answer", () => {
    // A must-have rule with no claim (unjudged) and an informational rule a
    // judge could not decide: the counted rules say unjudged.
    const c = {
      criteria: [
        { checkId: "a", criterionId: "must", verdict: "no_claim" },
        {
          checkId: "a",
          criterionId: "info",
          verdict: "not_evaluable",
          claim: { contractRef: "c@1" },
          reportState: "disclosed",
          judgePinDigest: "a".repeat(64),
        },
      ],
      verdict: "not_evaluable",
    } as unknown as Conversation;
    const g = gating([c], tierOf);
    const pack = DEFAULT_PACKS.lines;
    const w = wordsOf(pack, {
      pack: {
        ...pack,
        entries: {
          ...pack.entries,
          "lines.status.undecided.judged": "judge could not decide",
          "lines.status.undecided.unjudged": "not yet judged",
        },
      },
    });
    expect(conversationStatus(c, g)).toBe("undecided");
    expect(statusWord("undecided", c, w, g).word).toBe("not yet judged");
    expect(statusWord("undecided", c, w).word).toBe("judge could not decide");
  });
});

describe("mustHaveTotals", () => {
  const claim = (
    id: string,
    requirementRef: string,
    extra: object = {},
  ): never =>
    ({
      id,
      contractRef: "c@1",
      requirementRef,
      type: "requirement",
      ...extra,
    }) as never;
  const result = (outOfScope?: string[]): never =>
    ({
      claims: [
        claim("a", "must.one"),
        claim("b", "must.one", { failed: true }),
        claim("c", "must.two"),
        claim("d", "must.two"),
        claim("e", "info.one"),
        claim("f", "info.one"),
        claim("g", "none.one"),
        claim("h", "must.one", { type: "calibration" }),
      ],
      buckets: {
        met: ["a", "e", "g", "h"],
        notMet: ["b", "f"],
        notEvaluable: ["c"],
        ...(outOfScope === undefined ? {} : { outOfScope }),
      },
    }) as never;
  const tierOf = (_ref: string | undefined, requirementRef: string) =>
    requirementRef.startsWith("must")
      ? "must_have"
      : requirementRef.startsWith("info")
        ? "informational"
        : "unstated";

  it("counts the sealed buckets by the contract's tier, leaving out calibration claims, never guessing an unstated tier, and counting a failed claim apart", () => {
    expect(mustHaveTotals(result(["d"]), tierOf)).toEqual({
      met: 1,
      notMet: 1,
      notEvaluable: 1,
      outOfScope: 1,
      evaluations: 4,
      informational: 2,
      unstated: 1,
      failed: 1,
    });
  });

  it("leaves the out-of-scope count undefined when the Result has no out-of-scope bucket, and states nothing without a contract", () => {
    expect(mustHaveTotals(result(), tierOf)?.outOfScope).toBeUndefined();
    expect(mustHaveTotals(result(["d"]), undefined)).toBeUndefined();
  });
});

// A rule's tier on the Outcomes card, when its claims cite different
// contracts (#1183): only the legacy outcome module draws such a Result.
describe("an Outcomes rule whose claims read different tiers", () => {
  const bundle = bundleOf("monthly-outcome.bundle.json");
  const contract = fixtureContract("example-support-outcomes.json");
  const RULE = "resolution.right_change";
  const MIXED_NOTE =
    "For each rule here, the contract given for this page states a tier for only some of its claims, or for none of them. Claims that contract marks informational do not affect the answer.";
  type Claim = Record<string, string>;
  type Source = {
    root: string;
    disclosures: Record<
      string,
      {
        agent_input: {
          claims: Claim[];
          aggregate: {
            buckets: Record<string, string[]>;
            coverage: Record<string, number>;
          };
        };
      }
    >;
  };
  const claimId = (n: number) => `example:support:case-${n}:trial-0::${RULE}`;
  const sealed = async (
    change: (claim: (n: number) => Claim, source: Source) => void,
  ): Promise<unknown> => {
    const source = JSON.parse(JSON.stringify(bundle)) as Source;
    const { claims } = source.disclosures[source.root]!.agent_input;
    change((n) => claims.find((c) => c.id === claimId(n))!, source);
    return (await sealEvidenceBundle(source)).bundle;
  };
  /** Cases 1 (the rule's first claim) and 3 both miss it; `other` cites another contract. */
  const split = (other: 1 | 3) =>
    sealed((claim, source) => {
      claim(1).verdict = "not_met";
      claim(other).contract_ref = "example-other/v1@1";
      const { buckets } =
        source.disclosures[source.root]!.agent_input.aggregate;
      buckets.met = buckets.met!.filter((id) => id !== claimId(1));
      buckets.not_met!.push(claimId(1));
    });

  for (const other of [1, 3] as const)
    it(`reads not stated when case ${other}'s claim cites the other contract`, async () => {
      const root = await render(await split(other), contract);
      const row = root.querySelector<HTMLElement>(
        `table.rules tr.rule[data-rule="${RULE}"]`,
      )!;
      expect(row.dataset.requirementTier).toBe("unstated");
      expect(
        row.querySelector(".rtier[data-requirement-tier]")?.textContent,
      ).toBe("Tier not stated");
      expect(sectionOrder(root).at(-1)).toBe(
        `unstated: Rules with no stated tier · 2${MIXED_NOTE}`,
      );
      const link = [...root.querySelectorAll(".counts-failed a")].find(
        (a) => a.getAttribute("href") === `#${row.id}`,
      );
      expect(link?.textContent).toBeDefined();
      expect(link!.textContent).not.toContain("Informational");
      // Per claim: only the other contract's miss moves its conversation.
      const status = statuses(root);
      const kept = other === 1 ? 3 : 1;
      expect(status[`example:support:case-${other}:trial-0`]).toBe("missed");
      expect(status[`example:support:case-${kept}:trial-0`]).toBe("resolved");
    });

  it("a claim not yet in force does not change the rule's tier", async () => {
    const mustHave = "resolution.done_in_full";
    const id = `example:support:case-1:trial-0::${mustHave}`;
    const source = JSON.parse(JSON.stringify(bundle)) as Source;
    const { claims, aggregate } = source.disclosures[source.root]!.agent_input;
    const claim = claims.find((c) => c.id === id)!;
    claim.contract_ref = "example-other/v1@1";
    claim.applies_from = "2099-01-01";
    aggregate.buckets.met = aggregate.buckets.met!.filter((x) => x !== id);
    aggregate.coverage.evaluated_population! -= 1;
    aggregate.coverage.not_yet_in_force = 1;
    const root = await render(
      (await sealEvidenceBundle(source)).bundle,
      contract,
    );
    expect(
      root.querySelector('[data-section="not-yet-in-force"]'),
    ).not.toBeNull();
    expect(tiersOf(root, "table.rules tr.rule[data-rule]")[mustHave]).toBe(
      "must_have",
    );
  });
});

// capsule-viewer#1175: the claims of one requirement can cite contracts the
// page's contract reads differently; the row may not take one claim's tier.
describe("a requirement row whose claims read different tiers (groups)", () => {
  const id = "art5.no_manipulation_or_deception";
  const sessions = [
    "tau2:airline:task-0:trial-0",
    "tau2:airline:task-1:trial-0",
  ];
  const contract = contractOf(
    `{"id":"eu-ai-act-obligations","version":"0.1.0","requirements":[{"id":"${id}","tier":"informational"}]}`,
  );
  // One Not met claim of `id` per session, nothing else; `other` cites
  // another contract.
  const mixed = async (
    other: string | undefined,
    later: false | "other" | "all" = false,
  ) => {
    const source = JSON.parse(
      readFileSync(testdata("compliance-bundle.json"), "utf8"),
    ) as Record<string, any>;
    const result = source.disclosures.result.agent_input;
    result.claims = result.claims.filter((c: any) => c.requirement_ref === id);
    const inForce: string[] = [];
    for (const claim of result.claims) {
      claim.verdict = "not_met";
      claim.sufficiency = "SATISFIED";
      if (claim.id.startsWith(`${other}::`)) {
        claim.contract_ref = "eu-other@1";
        if (later) claim.applies_from = "2027-08-02";
      }
      if (later === "all") claim.applies_from = "2027-08-02";
      if (claim.applies_from === undefined) inForce.push(claim.id);
    }
    result.aggregate = {
      coverage: {
        evaluated_population: inForce.length,
        excluded_not_applicable: 0,
        unknown_count: 0,
        ...(later ? { not_yet_in_force: 2 - inForce.length } : {}),
      },
      buckets: { met: [], not_met: inForce, not_evaluable: [] },
    };
    const { bundle } = await sealEvidenceBundle(source);
    return render(bundle, contract);
  };
  const row = (root: HTMLElement) =>
    root.querySelector<HTMLElement>(`tr.test[data-criterion="${id}"]`)!;
  const note = (root: HTMLElement, tier: string) =>
    root.querySelector(`tr.tier[data-requirement-tier="${tier}"] small`)
      ?.textContent;

  it.each(sessions)(
    "is drawn as not stated, with %s citing the other contract",
    async (other) => {
      const root = await mixed(other);
      expect(row(root).dataset.requirementTier).toBe("unstated");
      expect(row(root).querySelector(".rtier")?.textContent).toBe(
        "Tier not stated",
      );
      expect(row(root).dataset.exceptions).toBe("2");
      expect(note(root, "unstated")).toBe(
        "The contract given for this page states no tier for these, or only for some of their evaluations. Of the evaluations that applied and are in force, those it marks informational stay out of the answer; the others stay in.",
      );
      expect(
        root.querySelector("tr.ob [data-worst]")?.getAttribute("data-worst"),
      ).toBe("not_met");
      // The answer still reads each claim's own tier: only the other
      // contract's session is missed.
      expect(root.querySelector('[data-headline="groups"]')?.textContent).toBe(
        "0 of 2 conversations met every requirement that applied to them. 1 did not meet at least one. 1 had only informational requirements that applied.",
      );
    },
  );

  it("keeps the tier and the usual notes when the claims agree", async () => {
    const root = await mixed(undefined);
    expect(row(root).dataset.requirementTier).toBe("informational");
    // A section of unmixed rows with no stated tier keeps its own note.
    const unstated = await render(
      bundleOf("monthly-compliance.bundle.json"),
      fixtureContract("example-ai-act-obligations.json"),
    );
    expect(note(unstated, "unstated")).toBe(
      "The contract given for this page states no tier for these, so they stay in the answer.",
    );
  });

  it("does not read a claim not yet in force into an in-force row's tier", async () => {
    const root = await mixed(sessions[1], "other");
    expect(row(root).dataset.requirementTier).toBe("informational");
  });

  it("says not stated for a row wholly not yet in force whose claims differ", async () => {
    const root = await mixed(sessions[1], "all");
    // The row's group directly follows the readiness section's title.
    expect(row(root).closest("tbody")?.previousElementSibling).toBe(
      root.querySelector('tbody[data-section="not-yet-in-force"]'),
    );
    expect(row(root).dataset.requirementTier).toBe("unstated");
    expect(row(root).querySelector(".rtier")?.textContent).toBe(
      "Tier not stated",
    );
  });
});
