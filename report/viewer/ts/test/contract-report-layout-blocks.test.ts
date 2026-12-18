// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Design note contract-report-custom-layouts.md sections 3 and 4.3,
// capsule-viewer#1232: the generic body is cut into catalog blocks, and each
// block's declared disclosure obligations are tested both ways: the page a
// layout draws shows what the block declares, and a layout without the block
// is set aside for the Result that triggers the obligation (case 16).
import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  CASES,
  inlinePack,
  sealed,
  type Case,
} from "./helpers/contract-report-cases.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";
import { BUILTIN_LAYOUTS } from "../src/layouts/builtin.js";
import {
  GENERIC_BLOCK_NAMES,
  INTERNAL_CATALOG,
  OUTCOMES_BLOCK_NAMES,
} from "../src/contract-report-layout.js";
import { fillPendingBodies } from "../src/report-levels.js";
import { LINES_DRAWN } from "../src/outcome-report-view.js";
import {
  layoutRegistry,
  setCarriedLayoutRegistry,
} from "../src/contract-report-layouts.js";
import { GENERIC_DRAWN } from "../src/generic-report-view.js";

const sha = (t: string): string => createHash("sha256").update(t).digest("hex");

/** The generic built-in under another id, with the named blocks left out of its document. */
const genericWithout = (...left: string[]) => withoutBlocks(2, ...left);

/** A built-in (0 Outcomes, 2 generic) under another id, with the named blocks left out of its document. */
function withoutBlocks(
  built: number,
  ...left: string[]
): {
  document: string;
  sha256: string;
} {
  const doc = JSON.parse(BUILTIN_LAYOUTS[built]!.text) as {
    id: string;
    levels: Record<string, { block: string }[]>;
    views: Record<string, { block: string }>;
  };
  doc.id = "test.blocks/v1";
  for (const level of Object.keys(doc.levels))
    doc.levels[level] = doc.levels[level]!.filter(
      (b) => !left.includes(b.block),
    );
  for (const view of Object.keys(doc.views))
    if (left.includes(doc.views[view]!.block)) delete doc.views[view];
  const document = JSON.stringify(doc, null, 2) + "\n";
  return { document, sha256: sha(document) };
}

async function drawn(
  c: Case,
  layout: { document: string; sha256: string },
): Promise<HTMLElement> {
  const made = layoutRegistry([layout]);
  if (!("registry" in made)) throw new Error(JSON.stringify(made.refusal));
  const root = document.createElement("main");
  setCarriedLayoutRegistry(made.registry);
  try {
    await renderEvidenceGraph(await sealed(c), root, undefined, {
      trust: FIXED_TRUST,
      wording: inlinePack({
        "layout.id": "test.blocks/v1",
        "layout.sha256": layout.sha256,
      }),
    });
  } finally {
    setCarriedLayoutRegistry(undefined);
  }
  return root;
}

/** The generic built-in under another id with its L1 blocks in the given order (the other levels as shipped). */
function genericOrdered(l1: string[]): { document: string; sha256: string } {
  const doc = JSON.parse(BUILTIN_LAYOUTS[2]!.text) as {
    id: string;
    levels: Record<string, { block: string }[]>;
  };
  doc.id = "test.blocks/v1";
  doc.levels.L1 = l1.map((block) => ({ block }));
  const document = JSON.stringify(doc, null, 2) + "\n";
  return { document, sha256: sha(document) };
}

/** The generic fixture with one claim not yet in force (the readiness obligation's trigger). */
const LATER: Case = {
  ...CASES.find((x) => x.name === "generic")!,
  name: "generic-later",
  mutate: async (source) => {
    await CASES.find((x) => x.name === "generic")!.mutate?.(source);
    const doc = (
      (source.disclosures as Record<string, unknown>).result as Record<
        string,
        unknown
      >
    ).agent_input as { claims: Record<string, unknown>[] };
    const later = doc.claims[0]!;
    later.applies_from = "2999-01-01";
    // A later claim is in no bucket and outside the population (ER 4.3).
    const aggregate = (doc as unknown as { aggregate: Record<string, unknown> })
      .aggregate;
    const buckets = aggregate.buckets as Record<string, string[]>;
    for (const k of Object.keys(buckets))
      buckets[k] = buckets[k]!.filter((id) => id !== later.id);
    const coverage = aggregate.coverage as Record<string, number>;
    coverage.evaluated_population = coverage.evaluated_population! - 1;
    coverage.not_yet_in_force = 1;
  },
};
const JUDGED = CASES.find((x) => x.name === "outcome-pinned-witnessed")!;

/**
 * What a block always shows when it declares an obligation, and a fixture that
 * triggers the obligation. A declaration with no entry here fails the table
 * test below.
 */
const EVIDENCE: Readonly<
  Record<string, { selector: string; fixture: Case; obligation: string }[]>
> = {
  trust: [
    {
      obligation: "provenance",
      selector: '[data-section="trust"] [data-trust-row="producer-signatures"]',
      fixture: JUDGED,
    },
    {
      obligation: "provenance",
      selector: '[data-section="trust"] [data-trust-row="witness-receipts"]',
      fixture: JUDGED,
    },
    {
      obligation: "judge.named",
      selector: '[data-section="trust"] [data-trust-row="judge"]',
      fixture: JUDGED,
    },
  ],
  "human-checks": [
    {
      obligation: "checks.human",
      selector: '[data-section="human-checks"]',
      fixture: JUDGED,
    },
  ],
  "not-yet-in-force": [
    {
      obligation: "readiness",
      selector: '[data-section="not-yet-in-force"]',
      fixture: LATER,
    },
  ],
  "proofs.what-ran": [
    {
      obligation: "run.what-ran",
      selector: '[data-section="what-ran"]',
      fixture: JUDGED,
    },
  ],
};

describe("the generic body is cut into the catalog's blocks (#1232)", () => {
  it("draws a step for exactly the catalog's generic blocks", () => {
    expect([...GENERIC_DRAWN].sort()).toEqual([...GENERIC_BLOCK_NAMES].sort());
    for (const name of GENERIC_BLOCK_NAMES)
      expect(
        INTERNAL_CATALOG.blocks.some((b) => b.name === name),
        name,
      ).toBe(true);
  });

  it("every declared obligation has a test below, and no test is for an undeclared one", () => {
    for (const block of INTERNAL_CATALOG.blocks) {
      if (!GENERIC_BLOCK_NAMES.has(block.name)) continue;
      expect(
        [
          ...new Set((EVIDENCE[block.name] ?? []).map((e) => e.obligation)),
        ].sort(),
        block.name,
      ).toEqual([...block.satisfies].sort());
    }
  });
});

describe("each block shows what it declares, and a layout without it is set aside", () => {
  for (const [block, list] of Object.entries(EVIDENCE))
    for (const e of list) {
      it(`${block} shows ${e.obligation} (${e.selector})`, async () => {
        const root = await drawn(e.fixture, genericWithout());
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).toBeNull();
        expect(root.querySelector(e.selector), e.selector).not.toBeNull();
      });
    }
  for (const block of ["human-checks", "not-yet-in-force", "proofs.what-ran"])
    for (const e of EVIDENCE[block]!)
      it(`a layout without ${block} is set aside for a Result that triggers ${e.obligation}`, async () => {
        const root = await drawn(e.fixture, genericWithout(block));
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).not.toBeNull();
        expect(
          root.querySelector("[data-technical-details]")?.textContent,
        ).toContain(e.obligation);
      });
});

describe("a carried layout cannot break the body (review of #1599)", () => {
  it("a conversation list without rows is refused: the cards are the rows' claims", () => {
    const doc = genericWithout("rows");
    expect(layoutRegistry([doc])).toEqual({
      refusal: expect.objectContaining({ code: "layout-missing-requirement" }),
    });
  });

  it("blocks drawn between two of the rows card's blocks keep their own place", async () => {
    const root = await drawn(
      LATER,
      genericOrdered([
        "not-yet-in-force",
        "human-checks",
        "rows",
        "notes.producer",
        "trust",
        "conversation-list",
      ]),
    );
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const order = [
      ...root.querySelectorAll(
        '[data-section="not-yet-in-force"], [data-section="human-checks"], [data-section="rows"]',
      ),
    ].map((e) => (e as HTMLElement).dataset.section);
    // The first card (made for the not-yet-in-force section), the human
    // checks, then the rows' own card: the layout's order.
    expect(order).toEqual(["rows", "not-yet-in-force", "human-checks", "rows"]);
  });
});

// ---------------------------------------------------------------------------
// The Outcomes body (capsule-viewer#1232)
// ---------------------------------------------------------------------------

/** The Outcomes built-in under another id with one level's blocks in the given order. */
function outcomesOrdered(
  level: string,
  names: string[],
): { document: string; sha256: string } {
  const doc = JSON.parse(BUILTIN_LAYOUTS[0]!.text) as {
    id: string;
    levels: Record<string, { block: string }[]>;
  };
  doc.id = "test.blocks/v1";
  doc.levels[level] = names.map((block) => ({ block }));
  const document = JSON.stringify(doc, null, 2) + "\n";
  return { document, sha256: sha(document) };
}

/** The Outcomes fixture with one requirement not yet in force (the readiness obligation's trigger). */
const OUTCOME_LATER: Case = {
  ...CASES.find((x) => x.name === "outcome-pinned-witnessed")!,
  name: "outcome-later",
  mutate: async (source) => {
    await JUDGED.mutate?.(source);
    const doc = (
      (source.disclosures as Record<string, unknown>).result as Record<
        string,
        unknown
      >
    ).agent_input as {
      claims: Record<string, unknown>[];
      aggregate: Record<string, unknown>;
    };
    const ref = doc.claims[0]!.requirement_ref;
    const later = new Set<string>();
    for (const claim of doc.claims)
      if (claim.requirement_ref === ref) {
        claim.applies_from = "2999-01-01";
        later.add(String(claim.id));
      }
    const buckets = doc.aggregate.buckets as Record<string, string[]>;
    for (const k of Object.keys(buckets))
      buckets[k] = buckets[k]!.filter((id) => !later.has(id));
    const coverage = doc.aggregate.coverage as Record<string, number>;
    coverage.evaluated_population = coverage.evaluated_population! - later.size;
    coverage.not_yet_in_force = later.size;
  },
};
const OUTCOME = CASES.find((x) => x.name === "outcome")!;

/** What each Outcomes block always shows when it declares an obligation. */
const OUTCOMES_EVIDENCE: Readonly<
  Record<string, { selector: string; fixture: Case; obligation: string }[]>
> = {
  "outcomes.trust": EVIDENCE.trust!,
  "outcomes.human-checks": EVIDENCE["human-checks"]!,
  "outcomes.not-yet-in-force": [
    {
      obligation: "readiness",
      selector: '[data-section="not-yet-in-force"]',
      fixture: OUTCOME_LATER,
    },
  ],
  "outcomes.proofs.what-ran": EVIDENCE["proofs.what-ran"]!,
};

/** What each Outcomes block draws of its own on the plain Outcomes page. */
const OUTCOMES_DRAWS: Readonly<Record<string, string>> = {
  "outcomes.headline.counts": '[data-headline="lines"]',
  "meta.pack": '[data-section="meta"]',
  "lines.report": '[data-section="lines"]',
  "canvas-notes": '[data-footnote="readonly"]',
  rules: '[data-section="rules"]',
  "outcomes.not-yet-in-force": '[data-section="not-yet-in-force"]',
  "outcomes.human-checks": '[data-section="human-checks"]',
  "outcomes.trust": '[data-section="trust"]',
  "proofs.cases": '[data-section="report-proofs"] .pf-b p.na',
  "proofs.terms": '[data-section="terms"]',
  "outcomes.proofs.what-ran": '[data-section="what-ran"]',
};

describe("the Outcomes body is cut into the catalog's blocks (#1232)", () => {
  it("draws a step for exactly the catalog's Outcomes blocks", () => {
    expect([...LINES_DRAWN].sort()).toEqual([...OUTCOMES_BLOCK_NAMES].sort());
    for (const name of OUTCOMES_BLOCK_NAMES) {
      const spec = INTERNAL_CATALOG.blocks.find((b) => b.name === name);
      expect(spec, name).toBeDefined();
      expect(spec!.frames, name).toEqual(["outcomes"]);
    }
  });

  it("no block name is held by two bodies", () => {
    for (const name of OUTCOMES_BLOCK_NAMES)
      expect(GENERIC_BLOCK_NAMES.has(name), name).toBe(false);
    const names = INTERNAL_CATALOG.blocks.map((b) => b.name);
    expect(new Set(names).size).toBe(names.length);
  });

  it("every declared obligation has a test, and no test is for an undeclared one", () => {
    for (const block of INTERNAL_CATALOG.blocks) {
      if (!OUTCOMES_BLOCK_NAMES.has(block.name)) continue;
      expect(
        [
          ...new Set(
            (OUTCOMES_EVIDENCE[block.name] ?? []).map((e) => e.obligation),
          ),
        ].sort(),
        block.name,
      ).toEqual([...block.satisfies].sort());
    }
  });

  it("the built-in places every block, and the fixtures draw each one", async () => {
    const text = BUILTIN_LAYOUTS[0]!.text;
    for (const name of OUTCOMES_BLOCK_NAMES)
      expect(text, name).toContain(`"block": "${name}"`);
    const roots = new Map<Case, HTMLElement>();
    for (const [name, selector] of Object.entries(OUTCOMES_DRAWS)) {
      // A page with a claim not yet in force draws that section; the others draw on a plain judged page.
      const fixture =
        name === "outcomes.not-yet-in-force" ? OUTCOME_LATER : JUDGED;
      if (!roots.has(fixture)) {
        const root = await drawn(fixture, withoutBlocks(0));
        fillPendingBodies(root);
        roots.set(fixture, root);
      }
      expect(
        roots.get(fixture)!.querySelector(selector),
        `${name}: ${selector}`,
      ).not.toBeNull();
    }
  });
});

describe("each Outcomes block shows what it declares, and a layout without it is set aside", () => {
  for (const [block, list] of Object.entries(OUTCOMES_EVIDENCE))
    for (const e of list) {
      it(`${block} shows ${e.obligation} (${e.selector})`, async () => {
        const root = await drawn(e.fixture, withoutBlocks(0));
        fillPendingBodies(root);
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).toBeNull();
        expect(root.querySelector(e.selector), e.selector).not.toBeNull();
      });
    }
  for (const block of [
    "outcomes.human-checks",
    "outcomes.not-yet-in-force",
    "outcomes.proofs.what-ran",
  ])
    for (const e of OUTCOMES_EVIDENCE[block]!)
      it(`a layout without ${block} is set aside for a Result that triggers ${e.obligation}`, async () => {
        const root = await drawn(e.fixture, withoutBlocks(0, block));
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).not.toBeNull();
        expect(
          root.querySelector("[data-technical-details]")?.textContent,
        ).toContain(e.obligation);
      });

  it("a layout without the trust block is refused for the provenance every Result triggers", () => {
    expect(layoutRegistry([withoutBlocks(0, "outcomes.trust")])).toEqual({
      refusal: expect.objectContaining({
        code: "layout-missing-disclosure",
        obligation: "provenance",
      }),
    });
  });

  for (const block of [
    "outcomes.headline.counts",
    "meta.pack",
    "lines.report",
    "canvas-notes",
    "proofs.cases",
    "proofs.terms",
  ])
    it(`a layout without ${block}, which declares no obligation, still draws the page without it`, async () => {
      const root = await drawn(OUTCOME, withoutBlocks(0, block));
      fillPendingBodies(root);
      expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
      expect(root.querySelector(OUTCOMES_DRAWS[block]!)).toBeNull();
      // The rest of the page is still drawn.
      expect(root.querySelector('[data-section="rules"]')).not.toBeNull();
    });
});

describe("a carried layout cannot break the Outcomes body", () => {
  it("a conversation list without the rules is refused: the cards are the rules' conversations", () => {
    expect(layoutRegistry([withoutBlocks(0, "rules")])).toEqual({
      refusal: expect.objectContaining({ code: "layout-missing-requirement" }),
    });
  });

  it("a layout with no block that homes the All view's cards is refused", () => {
    expect(
      layoutRegistry([withoutBlocks(0, "outcomes.conversation-list")]),
    ).toEqual({
      refusal: expect.objectContaining({ code: "layout-no-home" }),
    });
  });

  it("a layout without the contact view's block draws the rest of the page", async () => {
    const root = await drawn(OUTCOME, withoutBlocks(0, "contact.history"));
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    expect(root.querySelector('[data-section="rules"]')).not.toBeNull();
  });

  it("the contact view's block needs the obligation view's, which supplies the claims it groups", () => {
    expect(
      layoutRegistry([withoutBlocks(0, "outcomes.obligation.rows")]),
    ).toEqual({
      refusal: expect.objectContaining({ code: "layout-missing-requirement" }),
    });
  });

  it("blocks that share the sheet keep the layout's order, and the footnotes close it", async () => {
    const root = await drawn(
      OUTCOME,
      outcomesOrdered("L0", ["canvas-notes", "lines.report", "meta.pack"]),
    );
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const pad = root.querySelector(".pad")!;
    expect(
      [...pad.children].map((e) => (e as HTMLElement).dataset.section ?? "?"),
    ).toEqual(["lines", "meta", "footnotes"]);
  });

  it("the proofs drawer's sections follow the layout's order", async () => {
    const root = await drawn(
      JUDGED,
      outcomesOrdered("L2", [
        "outcomes.proofs.what-ran",
        "proofs.terms",
        "proofs.cases",
      ]),
    );
    fillPendingBodies(root);
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const box = root.querySelector('[data-section="report-proofs"] .pf-b')!;
    const order = [
      ...box.querySelectorAll(
        '[data-section="what-ran"], [data-section="terms"], p.na, [data-tamper-note]',
      ),
    ].map((e) =>
      e.matches("p.na")
        ? "cases"
        : ((e as HTMLElement).dataset.section ?? "tamper"),
    );
    expect(order.at(0)).toBe("what-ran");
    expect(order.indexOf("terms")).toBeLessThan(order.indexOf("cases"));
    expect(order.at(-1)).toBe("tamper");
  });
});
