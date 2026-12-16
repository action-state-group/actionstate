// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Design note contract-report-custom-layouts.md section 8, cases 1, 2, 6, 13
// and 16 on drawn pages: the built-in layouts are ordinary documents; a
// renamed copy of one draws the same page through the internal registry; a
// layout that cannot draw the Result falls back to the default pack's.
import { createHash } from "node:crypto";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { expect, it, describe } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { CASES, inlinePack, sealed } from "./helpers/contract-report-cases.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";
import { unmarkHtml } from "./helpers/unmark-html.js";
import { BUILTIN_LAYOUTS } from "../src/layouts/builtin.js";
import {
  checkLayout,
  checkLayoutForResult,
  INTERNAL_CATALOG,
} from "../src/contract-report-layout.js";
import {
  triggeredObligations,
  setCarriedLayoutRegistry,
  layoutRegistry,
  type LayoutRegistry,
} from "../src/contract-report-layouts.js";

const sha = (t: string): string => createHash("sha256").update(t).digest("hex");

function renamed(
  index: number,
  id: string,
): { document: string; sha256: string } {
  const document = BUILTIN_LAYOUTS[index]!.text.replace(
    /"id": "[^"]+"/u,
    `"id": "${id}"`,
  );
  return { document, sha256: sha(document) };
}

function registryOf(
  ...docs: { document: string; sha256: string }[]
): LayoutRegistry {
  const made = layoutRegistry(docs);
  if (!("registry" in made)) throw new Error(JSON.stringify(made.refusal));
  return made.registry;
}

async function page(
  name: string,
  wording: Record<string, string> | undefined,
  layoutRegistryOption?: LayoutRegistry,
  layoutSelector?: { id: string; sha256: string },
): Promise<HTMLElement> {
  const c = CASES.find((x) => x.name === name)!;
  const root = document.createElement("main");
  setCarriedLayoutRegistry(layoutRegistryOption);
  try {
    await renderEvidenceGraph(await sealed(c), root, undefined, {
      trust: FIXED_TRUST,
      ...(wording === undefined ? {} : { wording: inlinePack(wording) }),
      ...(layoutSelector === undefined ? {} : { layoutSelector }),
    });
  } finally {
    setCarriedLayoutRegistry(undefined);
  }
  return root;
}

/** The page's card without the Technical details row that names the layout. */
function bodyOf(root: HTMLElement): string {
  return unmarkHtml(root.innerHTML)
    .replace(/<dt[^>]*>Layout<\/dt>\s*<dd[^>]*>.*?<\/dd>/gsu, "")
    .replace(/aac\.contract-report\.[a-z-]+\/v1|test\.renamed\/v1/gu, "ID")
    .replace(/[0-9a-f]{64}/gu, (d) => (d.length === 64 ? "H" : d));
}

describe("case 2: a renamed built-in draws the same page", () => {
  it("outcomes", async () => {
    const r = renamed(0, "test.renamed/v1");
    const base = await page("outcome", { "layout.grouping": "lines" });
    const moved = await page(
      "outcome",
      { "layout.id": "test.renamed/v1", "layout.sha256": r.sha256 },
      registryOf(r),
    );
    expect(moved.querySelector('[data-wording="refused"]')).toBeNull();
    expect(bodyOf(moved)).toBe(bodyOf(base));
  });
  it("eu-ai-act", async () => {
    const r = renamed(1, "test.renamed/v1");
    const base = await page("eu", undefined);
    const moved = await page("eu", undefined, registryOf(r), {
      id: "test.renamed/v1",
      sha256: r.sha256,
    });
    expect(moved.querySelector('[data-wording="refused"]')).toBeNull();
    expect(moved.textContent).toContain("test.renamed/v1");
    expect(bodyOf(moved)).toBe(bodyOf(base));
  });
  it("generic", async () => {
    const r = renamed(2, "test.renamed/v1");
    const base = await page("generic", { "layout.grouping": "generic" });
    const moved = await page(
      "generic",
      { "layout.id": "test.renamed/v1", "layout.sha256": r.sha256 },
      registryOf(r),
    );
    expect(bodyOf(moved)).toBe(bodyOf(base));
  });
});

describe("case 13: a host pack cannot carry layout.id or layout.sha256", () => {
  it("is refused with the shipped registry", async () => {
    const root = await page("outcome", {
      "layout.id": "aac.contract-report.outcomes/v1",
      "layout.sha256": BUILTIN_LAYOUTS[0]!.sha256,
    });
    // refused as a whole: the page draws as it does with no pack
    expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
  });
});

describe("case 6: a layout that cannot draw the Result", () => {
  it("a built-in that does not fit draws the generic Result page with the notice", async () => {
    const root = await page("generic", { "layout.grouping": "lines" });
    expect(root.querySelector('[data-notice="card-unfit"]')).not.toBeNull();
    expect(root.querySelector('[data-region="L1"]')).not.toBeNull();
  });
  it("a host-style layout that does not fit falls back to the default pack's layout and says so", async () => {
    const r = renamed(0, "test.renamed/v1");
    const root = await page(
      "generic",
      { "layout.id": "test.renamed/v1", "layout.sha256": r.sha256 },
      registryOf(r),
    );
    const note = root.querySelector('[data-notice="layout-set-aside"]');
    // the card says it in words; the raw reason code stays in Technical details (Sherlock2 on #1572)
    expect(note?.textContent).toContain("could not use");
    expect(note?.textContent).not.toContain("layout-no-home");
    expect(
      root.querySelector("[data-technical-details]")?.textContent,
    ).toContain("layout-no-home");
    // the host pack's words are dropped as a whole; the page reads the default pack's
    expect(root.textContent).toContain("test.renamed/v1");
    expect(root.textContent).toContain("aac.contract-report.generic/v1");
    expect(root.querySelector('[data-notice="card-unfit"]')).toBeNull();
  });
  it("the same host-style layout draws the Result it fits", async () => {
    const r = renamed(2, "test.renamed/v1");
    const root = await page(
      "generic",
      { "layout.id": "test.renamed/v1", "layout.sha256": r.sha256 },
      registryOf(r),
    );
    expect(root.querySelector('[data-notice="layout-set-aside"]')).toBeNull();
    expect(root.textContent).toContain("test.renamed/v1");
  });
});

describe("case 13: legacy packs", () => {
  it("a pack with no layout entry draws the default pack's layout", async () => {
    const root = await page("my-rules", { "report.title": "My Rules" });
    expect(root.querySelector('[data-wording="refused"]')).toBeNull();
    expect(root.textContent).toContain("aac.contract-report.generic/v1");
  });
  it("a layout.grouping-only pack draws the built-in it migrates to", async () => {
    const root = await page("outcome", { "layout.grouping": "lines" });
    expect(root.textContent).toContain("aac.contract-report.outcomes/v1");
  });
  it("layout.grouping beside layout.id is refused", async () => {
    const r = renamed(0, "test.renamed/v1");
    const root = await page(
      "outcome",
      {
        "layout.grouping": "lines",
        "layout.id": "test.renamed/v1",
        "layout.sha256": r.sha256,
      },
      registryOf(r),
    );
    expect(root.textContent).not.toContain("test.renamed/v1");
  });
});

describe("case 16: each built-in against its fixtures, per triggered obligation", () => {
  const OBLIGATIONS = [
    "provenance",
    "judge.named",
    "judge.placeholder",
    "checks.human",
    "readiness",
    "run.what-ran",
  ];
  for (const [i, name] of ["outcomes", "eu-ai-act", "generic"].entries())
    it(`${name} satisfies every obligation any Result can trigger`, () => {
      const checked = checkLayout(BUILTIN_LAYOUTS[i]!.text, INTERNAL_CATALOG, {
        shipped: true,
      });
      if ("refusal" in checked) throw new Error(checked.refusal.code);
      for (const caseSet of [false, true])
        expect(
          checkLayoutForResult(
            checked.layout,
            INTERNAL_CATALOG,
            { caseSet },
            OBLIGATIONS,
          ),
          `${name} caseSet=${caseSet}`,
        ).toBeUndefined();
    });
  for (const c of CASES)
    if (["outcome-report", "compliance", "contract-report"].includes(c.page))
      it(`${c.name}: the page is drawn by its layout, nothing missing or set aside`, async () => {
        const root = await page(
          c.name,
          c.layer === undefined ? undefined : c.layer,
        );
        expect(root.querySelector('[data-notice="layout-missing"]')).toBeNull();
        expect(
          root.querySelector('[data-notice="layout-set-aside"]'),
        ).toBeNull();
        expect(root.textContent).toMatch(
          /aac\.contract-report\.[a-z-]+\/v1 ·/u,
        );
      });
});

describe("review round 1", () => {
  it("a render option cannot hand a page a registry: layout.id stays refused", async () => {
    const r = renamed(2, "test.renamed/v1");
    const root = document.createElement("main");
    const c = CASES.find((x) => x.name === "generic")!;
    await renderEvidenceGraph(await sealed(c), root, undefined, {
      trust: FIXED_TRUST,
      layoutRegistry: registryOf(r),
      wording: inlinePack({
        "layout.id": "test.renamed/v1",
        "layout.sha256": r.sha256,
      }),
    });
    expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
    expect(root.textContent).not.toContain("test.renamed/v1");
  });
  it("a pack cannot reword the layout statement", async () => {
    const root = await page("generic", {
      "layout.grouping": "generic",
      "technical.about.layout.value": "Rejected {id} · {sha256}",
    });
    expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
    expect(root.textContent).not.toContain("Rejected");
  });
  it("generic draws what ran for a judged Result: the whole pin digest, not the shortened one", async () => {
    // the pinned outcome fixture, drawn by the generic layout
    const root = await page("outcome-pinned-witnessed", {
      "layout.grouping": "generic",
    });
    const ran = root.querySelector('[data-section="what-ran"]');
    expect(ran).not.toBeNull();
    expect(ran!.textContent).toMatch(/pin [0-9a-f]{64}/u);
  });
  it("a renamed generic layout draws the same what ran", async () => {
    const r = renamed(2, "test.renamed/v1");
    const root = await page(
      "generic",
      { "layout.id": "test.renamed/v1", "layout.sha256": r.sha256 },
      registryOf(r),
    );
    expect(root.querySelector('[data-section="what-ran"]')).not.toBeNull();
  });
  it("a judged claim not yet in force still triggers the judge obligations", () => {
    const base = { claims: [{ tier: "judged", later: true }] } as never;
    expect(triggeredObligations(base)).toEqual(
      expect.arrayContaining(["judge.named", "checks.human", "run.what-ran"]),
    );
  });
  /** The generic fixture whose judged claims state a pin themselves (the Result's producer's own statement). */
  async function statedPinPage(mismatch: boolean): Promise<HTMLElement> {
    const base = CASES.find((x) => x.name === "generic")!;
    const c = {
      ...base,
      mutate: async (source: Record<string, unknown>) => {
        await base.mutate?.(source);
        const doc = (
          (source.disclosures as Record<string, unknown>).result as Record<
            string,
            unknown
          >
        ).agent_input as { claims: Record<string, unknown>[] };
        const pin = {
          model_id: "judge-model-1.2.3",
          prompt_digest: "aa".repeat(32),
          axes_digest: "bb".repeat(32),
        };
        const digest = await jsonDigest({
          model_id: pin.model_id,
          model_version: null,
          sampling_params: null,
          prompt_digest: pin.prompt_digest,
          axes_digest: pin.axes_digest,
        });
        for (const claim of doc.claims)
          if (claim.tier === "judged")
            claim["x-judge-pin"] = {
              pin_digest: mismatch ? "cc".repeat(32) : digest,
              pin,
            };
      },
    };
    const root = document.createElement("main");
    await renderEvidenceGraph(await sealed(c), root, undefined, {
      trust: FIXED_TRUST,
      wording: inlinePack({ "layout.grouping": "generic" }),
    });
    return root;
  }
  it("what ran says a pin is the producer's own statement, as the trust line does", async () => {
    const root = await statedPinPage(false);
    const ran = root.querySelector('[data-section="what-ran"]')!.textContent!;
    expect(ran).toContain("judge-model-1.2.3");
    expect(ran).toMatch(/the Result's producer states/u);
  });
  it("what ran says why no model is shown when the stated pin does not recompute", async () => {
    const root = await statedPinPage(true);
    const ran = root.querySelector('[data-section="what-ran"]')!.textContent!;
    expect(ran).not.toContain("judge-model-1.2.3");
    expect(ran).toContain("does not recompute to the pin");
    expect(ran).not.toContain("model not stated");
  });
});
