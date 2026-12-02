// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#769: on a verified or incomplete Result page, what comes
// before the banner is the strip (the mock-judge mark and the imported note
// with it), the check counts, and the one line the module states the Result
// in; the core's identity line and the rest of L0 come after the banner
// (agent-action-capsule spec/verification-display-v0.md 6.2).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

const resultDocOf = (source: Obj): Obj => {
  const seen: unknown[] = [source];
  while (seen.length > 0) {
    const at = seen.pop();
    if (typeof at !== "object" || at === null) continue;
    if ("aggregate" in at && "claims" in at) return at as Obj;
    seen.push(...Object.values(at));
  }
  throw new Error("no Result document");
};

async function render(source: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  return root;
}

// The root's children before the one that holds the banner pill.
const beforeBanner = (root: HTMLElement): Element[] => {
  const kids = [...root.children];
  const at = kids.findIndex((kid) => kid.querySelector("[data-verify]"));
  expect(at).toBeGreaterThanOrEqual(0);
  return kids.slice(0, at === 0 ? 0 : at);
};

// The generic grouping: a Result that opts into contract-report/v1 with the
// empty block and carries neither Outcomes nor EU data.
function genericSource(): Obj {
  const source = fixture("result-root-bundle.json");
  source.extensions = {
    ...((source.extensions as Obj | undefined) ?? {}),
    "contract-report/v1": {},
  };
  return source;
}

const PAGES = [
  ["generic", "", "front-card"],
  ["outcome card", "outcome-report-bundle.json", "headline"],
  ["EU card", "compliance-bundle.json", "headline"],
] as const;

function expectFirstScreen(root: HTMLElement, line: string): void {
  const before = beforeBanner(root);
  expect(before).toHaveLength(1);
  const L0 = before[0] as HTMLElement;
  expect(L0.dataset.region).toBe("L0");
  const nodes = [...L0.childNodes].filter(
    (node) => !(node.nodeType === 1 && (node as Element).tagName === "STYLE"),
  );
  // The strip, the counts, and the module's one line, nothing else.
  expect(nodes).toHaveLength(3);
  expect((nodes[0] as Element).hasAttribute("data-core-strip")).toBe(true);
  expect((nodes[1] as Element).hasAttribute("data-core-counts")).toBe(true);
  const opening = nodes[2] as HTMLElement;
  expect(opening.hasAttribute("data-opening")).toBe(true);
  expect(opening.children).toHaveLength(1);
  expect(opening.firstElementChild!.matches(line)).toBe(true);
  // The identity line is none of 6.2's three items.
  expect(L0.querySelector('[data-section="core-identity"]')).toBeNull();
  // After the banner: its parts, then the identity line first in the rest.
  const rest = root.querySelector<HTMLElement>('[data-region="L0-rest"]')!;
  expect(rest.firstElementChild!.getAttribute("data-section")).toBe(
    "core-identity",
  );
  expect(
    rest.previousElementSibling!.hasAttribute("data-witness-notice") ||
      rest.previousElementSibling!.hasAttribute("data-banner-detail") ||
      rest.previousElementSibling!.querySelector("[data-verify]") !== null,
  ).toBe(true);
  expect(rest.nextElementSibling!.getAttribute("data-region")).toBe("L1");
  expect(root.querySelector('[data-refusal="presentation-failed"]')).toBeNull();
}

describe("an ordinary Result page draws only section 6.2's items before the banner", () => {
  for (const [name, file] of PAGES)
    it(name, async () => {
      const root = await render(file === "" ? genericSource() : fixture(file));
      expectFirstScreen(root, name === "generic" ? "p.counts" : "p.headline");
      // The module's other L0 words are after the banner.
      const rest = root.querySelector<HTMLElement>('[data-region="L0-rest"]')!;
      expect(
        rest.querySelector("[data-page] [data-section], [data-page] h1"),
      ).not.toBeNull();
    });
});

describe("a mock-judge Result page keeps the mock mark with the aggregate", () => {
  const PIN = {
    model_id: "jev-1.13.0 (mock backend)",
    prompt_digest: "aa".repeat(32),
    axes_digest: "bb".repeat(32),
    sampling_params: { temperature: 0 },
  };
  for (const [name, file] of PAGES.slice(1))
    it(name, async () => {
      const source = fixture(file);
      const doc = (source.disclosures as Obj).result as Obj;
      const claims = (doc.agent_input as Obj).claims as Obj[];
      const digest = await jsonDigest({
        model_id: PIN.model_id,
        model_version: null,
        sampling_params: PIN.sampling_params,
        prompt_digest: PIN.prompt_digest,
        axes_digest: PIN.axes_digest,
      });
      for (const claim of claims) {
        const report = (source.disclosures as Obj)[
          (claim.evidence as Obj[])[0]!.digest as string
        ] as Obj | undefined;
        const input = report?.agent_input as Obj | undefined;
        if (input?.judge_pin_digest === undefined) continue;
        input.judge_pin = PIN;
        input.judge_pin_digest = digest;
      }
      const root = await render(source);
      expectFirstScreen(root, "p.headline");
      const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
      expect(strip.querySelector('[data-section="mock-judge"]')).not.toBeNull();
      expect(
        strip.querySelector('[data-section="mock-judge"]')!
          .previousElementSibling!.tagName,
      ).toBe("STYLE");
    });
});

describe("an imported Result page keeps the imported note with the aggregate", () => {
  it("generic", async () => {
    const source = genericSource();
    resultDocOf(source).coverage_report = {
      contract_ref: "ec:example:2026-09-21@1",
      requirements: [
        {
          requirement_ref: "req-0",
          claim_ids: [],
          gaps: [],
          sources: [
            {
              backfilled_count: 3,
              contemporaneous_count: 0,
              duplicates_collapsed: 0,
              record_count: 3,
            },
          ],
        },
      ],
    };
    const root = await render(source);
    expectFirstScreen(root, "p.counts");
    const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
    expect(strip.querySelector("[data-imported]")).not.toBeNull();
  });
});
