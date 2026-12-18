// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Design note contract-report-custom-layouts.md sections 3 and 4.3,
// capsule-viewer#1232: the generic body is cut into catalog blocks, and each
// block's declared disclosure obligations are tested both ways: the page a
// layout draws shows what the block declares, and a layout without the block
// is set aside for the Result that triggers the obligation (case 16).
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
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
  EU_BLOCK_NAMES,
  GENERIC_BLOCK_NAMES,
  INTERNAL_CATALOG,
  OUTCOMES_BLOCK_NAMES,
} from "../src/contract-report-layout.js";
import { fillPanels, fillPendingBodies } from "../src/report-levels.js";
import { LINES_DRAWN } from "../src/outcome-report-view.js";
import { GROUPS_DRAWN } from "../src/compliance-view.js";
import {
  layoutRegistry,
  setCarriedLayoutRegistry,
} from "../src/contract-report-layouts.js";
import { GENERIC_DRAWN } from "../src/generic-report-view.js";

const sha = (t: string): string => createHash("sha256").update(t).digest("hex");

/** The generic built-in under another id, with the named blocks left out of its document. */
const genericWithout = (...left: string[]) => withoutBlocks(2, ...left);

/** A built-in (0 Outcomes, 1 EU, 2 generic) under another id, with the named blocks left out of its document. */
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
      // The EU page is named by the host's selector (its default pack names its layout); the others by their pack.
      ...(c.page === "compliance"
        ? { layoutSelector: { id: "test.blocks/v1", sha256: layout.sha256 } }
        : {
            wording: inlinePack({
              "layout.id": "test.blocks/v1",
              "layout.sha256": layout.sha256,
            }),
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
const outcomesOrdered = (level: string, names: string[]) =>
  outcomesOrderedOf(0, level, names);

/** A built-in under another id with one level's blocks in the given order. */
function outcomesOrderedOf(
  built: number,
  level: string,
  names: string[],
): { document: string; sha256: string } {
  const doc = JSON.parse(BUILTIN_LAYOUTS[built]!.text) as {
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

// ---------------------------------------------------------------------------
// The EU AI Act body (capsule-viewer#1232)
// ---------------------------------------------------------------------------

const EU = CASES.find((x) => x.name === "eu")!;
const EU_REGRADES = CASES.find((x) => x.name === "eu-regrades")!;
/** A calibration claim is cited, the Result states no re-grade, and the summary the claim cites is withheld. */
const EU_UNREAD_CALIBRATION: Case = {
  ...EU_REGRADES,
  name: "eu-unread-calibration",
  mutate: async (source) => {
    await EU_REGRADES.mutate?.(source);
    const doc = (
      (source.disclosures as Record<string, unknown>).result as Record<
        string,
        unknown
      >
    ).agent_input as Record<string, unknown>;
    delete doc["x-human-regrades"];
    for (const claim of (doc.claims as Record<string, unknown>[]).filter(
      (c) => c.type === "calibration",
    ))
      delete (source.disclosures as Record<string, unknown>)[
        (claim.evidence as { digest: string }[])[0]!.digest
      ];
  },
};
const EU_JUDGED = CASES.find((x) => x.name === "eu-pinned-witnessed")!;

/** The EU fixture with every claim of one requirement not yet in force (the readiness obligation's trigger). */
const EU_LATER: Case = {
  ...EU,
  name: "eu-later",
  mutate: async (source) => {
    await EU.mutate?.(source);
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

/** What each EU block always shows when it declares an obligation. */
const EU_EVIDENCE: Readonly<
  Record<string, { selector: string; fixture: Case; obligation: string }[]>
> = {
  "eu.trust": EVIDENCE.trust!.map((e) => ({ ...e, fixture: EU_JUDGED })),
  "judge-checked": [
    {
      obligation: "checks.human",
      selector: '[data-section="human-checks"]',
      fixture: EU_REGRADES,
    },
  ],
  "eu.human-checks": [
    {
      obligation: "checks.human",
      selector: '[data-section="human-checks"]',
      fixture: EU_JUDGED,
    },
  ],
  "eu.not-yet-in-force": [
    {
      obligation: "readiness",
      selector: '[data-section="not-yet-in-force"]',
      fixture: EU_LATER,
    },
  ],
  "eu.proofs.what-ran": [
    {
      obligation: "run.what-ran",
      selector: '[data-section="methodology"]',
      fixture: EU_JUDGED,
    },
  ],
};

/** What each EU block draws of its own on the plain EU page. */
const EU_DRAWS: Readonly<Record<string, { selector: string; fixture?: Case }>> =
  {
    "eu.headline.counts": { selector: '[data-headline="groups"]' },
    "eu.title": { selector: '[data-section="header"] h1' },
    "eu.meta.pack": { selector: '[data-section="header"] .sub' },
    pins: { selector: '[data-section="pins"]' },
    "reports-compared": { selector: '[data-section="reports"]' },
    "eu.tiles": { selector: '[data-section="tiles"]' },
    "summary.tiers": { selector: '[data-section="summary"] table.sum' },
    "eu.not-yet-in-force": {
      selector: '[data-section="not-yet-in-force"]',
      fixture: EU_LATER,
    },
    findings: { selector: '[data-section="findings"]' },
    "eu.canvas-notes": { selector: '[data-footnote="readonly"]' },
    "judge-checked": {
      selector: '[data-section="human-checks"]',
      fixture: EU_REGRADES,
    },
    "eu.human-checks": { selector: '[data-section="human-checks"]' },
    "eu.trust": { selector: '[data-section="trust"]' },
    legend: { selector: '[data-legend="words-and-toggles"]' },
    "eu.proofs.cases": { selector: '[data-section="session-proofs"]' },
    "proofs.obligations": { selector: '[data-section="obligation-detail"]' },
    "proofs.quality": { selector: '[data-section="quality"]' },
    "eu.proofs.what-ran": { selector: '[data-section="methodology"]' },
  };

describe("the EU body is cut into the catalog's blocks (#1232)", () => {
  it("draws a step for exactly the catalog's EU blocks", () => {
    expect([...GROUPS_DRAWN].sort()).toEqual([...EU_BLOCK_NAMES].sort());
    for (const name of EU_BLOCK_NAMES) {
      const spec = INTERNAL_CATALOG.blocks.find((b) => b.name === name);
      expect(spec, name).toBeDefined();
      expect(spec!.frames, name).toEqual(["eu-ai-act"]);
    }
  });

  it("no block name is held by two bodies", () => {
    for (const name of EU_BLOCK_NAMES) {
      expect(GENERIC_BLOCK_NAMES.has(name), name).toBe(false);
      expect(OUTCOMES_BLOCK_NAMES.has(name), name).toBe(false);
    }
    const names = INTERNAL_CATALOG.blocks.map((b) => b.name);
    expect(new Set(names).size).toBe(names.length);
  });

  it("every declared obligation has a test, and no test is for an undeclared one", () => {
    for (const block of INTERNAL_CATALOG.blocks) {
      if (!EU_BLOCK_NAMES.has(block.name)) continue;
      expect(
        [
          ...new Set((EU_EVIDENCE[block.name] ?? []).map((e) => e.obligation)),
        ].sort(),
        block.name,
      ).toEqual([...block.satisfies].sort());
    }
  });

  it("the built-in places every block (the day view's decoration with the views), and the fixtures draw each one", async () => {
    const text = BUILTIN_LAYOUTS[1]!.text;
    for (const name of EU_BLOCK_NAMES)
      expect(text, name).toContain(`"block": "${name}"`);
    const roots = new Map<Case, HTMLElement>();
    for (const [name, want] of Object.entries(EU_DRAWS)) {
      const fixture = want.fixture ?? EU;
      if (!roots.has(fixture)) {
        const root = await drawn(fixture, withoutBlocks(1));
        fillPendingBodies(root);
        roots.set(fixture, root);
      }
      expect(
        roots.get(fixture)!.querySelector(want.selector),
        `${name}: ${want.selector}`,
      ).not.toBeNull();
    }
  });
});

describe("each EU block shows what it declares, and a layout without it is set aside", () => {
  for (const [block, list] of Object.entries(EU_EVIDENCE))
    for (const e of list) {
      it(`${block} shows ${e.obligation} (${e.selector}) when it is the only one that does`, async () => {
        const others =
          block === "judge-checked"
            ? ["eu.human-checks"]
            : block === "eu.human-checks"
              ? ["judge-checked"]
              : [];
        const root = await drawn(e.fixture, withoutBlocks(1, ...others));
        fillPendingBodies(root);
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).toBeNull();
        expect(root.querySelector(e.selector), e.selector).not.toBeNull();
      });
    }
  for (const block of ["eu.not-yet-in-force", "eu.proofs.what-ran", "eu.trust"])
    for (const e of EU_EVIDENCE[block]!) {
      if (block === "eu.trust") continue;
      it(`a layout without ${block} is set aside for a Result that triggers ${e.obligation}`, async () => {
        const root = await drawn(e.fixture, withoutBlocks(1, block));
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).not.toBeNull();
        expect(
          root.querySelector("[data-technical-details]")?.textContent,
        ).toContain(e.obligation);
      });
    }

  it("each block that checks the judge draws what the Result has when it is the only one placed (review of #1604)", async () => {
    // No re-grade statement, a calibration summary that cannot be read: judge-checked alone says so, not "no re-grade is stated".
    const unread = await drawn(
      EU_UNREAD_CALIBRATION,
      withoutBlocks(1, "eu.human-checks"),
    );
    fillPendingBodies(unread);
    expect(unread.querySelector('[data-calibration="unread"]')).not.toBeNull();
    expect(unread.textContent).not.toContain("No re-grade is stated");
    // A re-grade statement: eu.human-checks alone says it (its counts, not the calibration reading).
    const regraded = await drawn(
      EU_REGRADES,
      withoutBlocks(1, "judge-checked"),
    );
    fillPendingBodies(regraded);
    expect(regraded.querySelector("[data-regrade-counts]")).not.toBeNull();
    // Both placed: said once.
    const both = await drawn(EU_REGRADES, withoutBlocks(1));
    fillPendingBodies(both);
    expect(both.querySelectorAll('[data-section="human-checks"]').length).toBe(
      1,
    );
    expect(both.querySelectorAll("[data-regrade-counts]").length).toBe(1);
  });

  it("a layout without either block that checks the judge is set aside for the checks.human a judged Result triggers", async () => {
    const root = await drawn(
      EU_JUDGED,
      withoutBlocks(1, "judge-checked", "eu.human-checks"),
    );
    expect(
      root.querySelector('[data-notice="layout-set-aside"]'),
    ).not.toBeNull();
    expect(
      root.querySelector("[data-technical-details]")?.textContent,
    ).toContain("checks.human");
  });

  it("a layout without the trust block is refused for the provenance every Result triggers", () => {
    expect(layoutRegistry([withoutBlocks(1, "eu.trust")])).toEqual({
      refusal: expect.objectContaining({
        code: "layout-missing-disclosure",
        obligation: "provenance",
      }),
    });
  });

  for (const block of [
    "eu.headline.counts",
    "eu.title",
    "eu.meta.pack",
    "pins",
    "reports-compared",
    "eu.tiles",
    "eu.canvas-notes",
    "legend",
    "eu.proofs.cases",
    "proofs.obligations",
    "proofs.quality",
  ])
    it(`a layout without ${block}, which declares no obligation, still draws the page without it`, async () => {
      const root = await drawn(EU, withoutBlocks(1, block));
      fillPendingBodies(root);
      expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
      expect(root.querySelector(EU_DRAWS[block]!.selector)).toBeNull();
      // The rest of the page is still drawn.
      expect(root.querySelector('[data-section="summary"]')).not.toBeNull();
    });
});

describe("a carried layout cannot break the EU body", () => {
  it("a conversation list without the summary is refused: the cards are the sessions its tests are read in", () => {
    expect(layoutRegistry([withoutBlocks(1, "summary.tiers")])).toEqual({
      refusal: expect.objectContaining({ code: "layout-missing-requirement" }),
    });
  });

  it("a layout with no block that homes the All view's cards is refused", () => {
    expect(layoutRegistry([withoutBlocks(1, "eu.conversation-list")])).toEqual({
      refusal: expect.objectContaining({ code: "layout-no-home" }),
    });
  });

  it("the By obligation view is the block's: its cards are drawn with it and not without it", async () => {
    const open = async (layout: ReturnType<typeof withoutBlocks>) => {
      const root = await drawn(EU, layout);
      fillPanels(root);
      return root.querySelector(
        '[data-view-panel="obligation"] [data-section="obligation-cards"]',
      );
    };
    expect(await open(withoutBlocks(1))).not.toBeNull();
    expect(await open(withoutBlocks(1, "obligation.cards"))).toBeNull();
  });

  it("the day calendar's decoration is the block's, and the page is not set aside without it", async () => {
    const testdata = (name: string): Record<string, unknown> =>
      JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
      ) as Record<string, unknown>;
    const week = async (layout: ReturnType<typeof withoutBlocks>) => {
      const made = layoutRegistry([layout]);
      if (!("registry" in made)) throw new Error(JSON.stringify(made.refusal));
      const root = document.createElement("main");
      document.body.append(root);
      setCarriedLayoutRegistry(made.registry);
      try {
        await renderEvidenceGraph(
          testdata("eu-case-set-week.bundle.json"),
          root,
          undefined,
          {
            ...testdata("eu-case-set-week.options.json"),
            trust: FIXED_TRUST,
            layoutSelector: { id: "test.blocks/v1", sha256: layout.sha256 },
          },
        );
      } finally {
        setCarriedLayoutRegistry(undefined);
      }
      fillPanels(root);
      return root;
    };
    const withBlock = await week(withoutBlocks(1));
    const without = await week(withoutBlocks(1, "day.calendar-decorated"));
    expect(
      without.querySelector('[data-notice="layout-set-aside"]'),
    ).toBeNull();
    expect(withBlock.querySelector(".eu-dm")).not.toBeNull();
    expect(without.querySelector(".eu-dm")).toBeNull();
  }, 60_000);

  it("a layout without the views' blocks draws the rest of the page", async () => {
    const root = await drawn(
      EU,
      withoutBlocks(1, "obligation.cards", "day.calendar-decorated"),
    );
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    expect(root.querySelector('[data-section="summary"]')).not.toBeNull();
  });

  it("the card of the card home is the same sessions the built-in draws: the EU page is the shipped blocks in the shipped order", async () => {
    const root = await drawn(EU, withoutBlocks(1));
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const order = [
      ...root.querySelectorAll(
        '.l0-card, [data-section="reports"], [data-section="tiles"], [data-section="summary"], [data-section="human-checks"], [data-section="trust"]',
      ),
    ].map((e) => (e as HTMLElement).dataset.section ?? "sheet");
    expect(order).toEqual([
      "sheet",
      "reports",
      "tiles",
      "summary",
      "human-checks",
      "trust",
    ]);
  });

  it("blocks that share the sheet and its header keep the layout's order, a block between them its own place", async () => {
    const root = await drawn(
      EU,
      outcomesOrderedOf(1, "L0", [
        "totals.caveats",
        "pins",
        "eu.meta.pack",
        "reports-compared",
        "eu.title",
        "eu.tiles",
      ]),
    );
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const cards = [...root.querySelectorAll(".l0-card")];
    // The first card holds the pins and the pack line; the reports sit between; the title opens a second card.
    expect(cards).toHaveLength(2);
    expect(
      [...cards[0]!.children].map(
        (e) => (e as HTMLElement).dataset.section ?? e.className,
      ),
    ).toEqual(["hd-meta", "pins", "header"]);
    expect(
      [...cards[1]!.children].map((e) => (e as HTMLElement).dataset.section),
    ).toEqual(["header"]);
    expect(cards[0]!.nextElementSibling?.getAttribute("data-section")).toBe(
      "reports",
    );
    expect(cards[1]!.previousElementSibling?.getAttribute("data-section")).toBe(
      "reports",
    );
  });

  it("the readiness section after the summary joins its table, between other blocks it is a table of its own", async () => {
    const joined = await drawn(EU_LATER, withoutBlocks(1));
    expect(
      joined.querySelectorAll(
        '[data-section="summary"] tbody[data-section="not-yet-in-force"]',
      ),
    ).toHaveLength(1);
    const apart = await drawn(
      EU_LATER,
      outcomesOrderedOf(1, "L1", [
        "summary.tiers",
        "findings",
        "eu.not-yet-in-force",
        "eu.canvas-notes",
        "judge-checked",
        "eu.trust",
        "eu.conversation-list",
      ]),
    );
    expect(apart.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    expect(
      apart.querySelectorAll(
        '[data-section="summary"] tbody[data-section="not-yet-in-force"]',
      ),
    ).toHaveLength(0);
    const order = [
      ...apart.querySelectorAll(
        '[data-section="summary"], [data-section="summary-later"], [data-section="canvas-notes"]',
      ),
    ].map((e) => (e as HTMLElement).dataset.section);
    expect(order).toEqual(["summary", "summary-later", "canvas-notes"]);
    // One heading holds each obligation's anchor, across both tables.
    const ids = [...apart.querySelectorAll("tr.ob[id]")].map((e) => e.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("the summary's fold and footnotes close its section after the readiness section", async () => {
    const root = await drawn(EU_LATER, withoutBlocks(1));
    const section = root.querySelector('[data-section="summary"]')!;
    const kids = [...section.children].map(
      (e) => (e as HTMLElement).dataset.section ?? e.tagName.toLowerCase(),
    );
    expect(kids.at(-1)).toBe("footnotes");
    expect(kids.indexOf("table")).toBeLessThan(kids.indexOf("footnotes"));
  });

  it("the human checks and the judge check say it once when both are placed, by the Result's own re-grade statement", async () => {
    const regraded = await drawn(EU_REGRADES, withoutBlocks(1));
    expect(
      regraded.querySelectorAll('[data-section="human-checks"]'),
    ).toHaveLength(1);
    expect(regraded.querySelector(".eu-judge")).not.toBeNull();
    const plain = await drawn(EU, withoutBlocks(1));
    expect(
      plain.querySelectorAll('[data-section="human-checks"]'),
    ).toHaveLength(1);
    expect(plain.querySelector(".eu-judge")).toBeNull();
  });

  it("the proofs drawer's sections follow the layout's order", async () => {
    const root = await drawn(
      EU_JUDGED,
      outcomesOrderedOf(1, "L2", [
        "eu.proofs.what-ran",
        "proofs.quality",
        "eu.proofs.cases",
        "legend",
      ]),
    );
    fillPendingBodies(root);
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    const box = root.querySelector('[data-section="report-proofs"] .pf-b')!;
    const order = [
      ...box.querySelectorAll(
        '[data-section="methodology"], [data-section="quality"], [data-section="session-proofs"], [data-legend="words-and-toggles"]',
      ),
    ].map((e) =>
      e.matches("[data-legend]")
        ? "legend"
        : (e as HTMLElement).dataset.section,
    );
    expect(order.indexOf("methodology")).toBeLessThan(order.indexOf("quality"));
    expect(order.indexOf("quality")).toBeLessThan(
      order.indexOf("session-proofs"),
    );
    expect(order.indexOf("session-proofs")).toBeLessThan(
      order.indexOf("legend"),
    );
  });
});

// capsule-viewer#1602: the Outcomes trust section's judge line reads the
// claims not yet in force too, so a Result whose judged claims are all later
// still names its judge (the shared trigger declares judge.named for it).
describe("the Outcomes judge line counts the claims not yet in force (#1602)", () => {
  /** The pinned, witnessed Outcomes fixture with every claim not yet in force. */
  const ALL_LATER: Case = {
    ...JUDGED,
    name: "outcome-all-later",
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
      for (const claim of doc.claims) claim.applies_from = "2999-01-01";
      const buckets = doc.aggregate.buckets as Record<string, string[]>;
      for (const k of Object.keys(buckets)) buckets[k] = [];
      const coverage = doc.aggregate.coverage as Record<string, number>;
      coverage.not_yet_in_force = doc.claims.length;
      coverage.evaluated_population = 0;
    },
  };

  it("names the judge when every judged claim is not yet in force", async () => {
    const root = await drawn(ALL_LATER, withoutBlocks(0));
    const trust = root.querySelector('[data-section="trust"]');
    expect(trust).not.toBeNull();
    expect(trust!.textContent).not.toContain(
      "no result in this bundle cites a report",
    );
    // The judge line states a judge, as on the page whose claims are in force.
    expect(trust!.querySelector('[data-prov="judge"]')?.textContent).toContain(
      "judge-model-1.2.3",
    );
  });
});
