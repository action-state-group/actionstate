// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1282 (slice 1, presentation contract 9.1): on a verified or
// incomplete Result page the page's order is the header chrome, L0 (the one
// line the module states the Result in, the answer), the verification banner
// with its details line and witness notice, then the core strip and the check
// counts, then the core's identity line and the rest of L0. The strip is the
// Result's sealed aggregate, unaltered and core-owned; it no longer comes first.
// (Before: capsule-viewer#769, agent-action-capsule spec/verification-display-v0.md
// 6.2 put the strip and the counts before the banner.)

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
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
  // A rule report folds this page behind the first screen (actionstate#3307);
  // its order inside the fold is unchanged.
  const before = beforeBanner(
    root.querySelector<HTMLElement>(".cv-first-body") ?? root,
  );
  expect(before).toHaveLength(1);
  const L0 = before[0] as HTMLElement;
  expect(L0.dataset.region).toBe("L0");
  const nodes = [...L0.childNodes].filter(
    (node) => !(node.nodeType === 1 && (node as Element).tagName === "STYLE"),
  );
  // Before the banner: the module's one line (the answer), nothing else.
  expect(nodes).toHaveLength(1);
  const opening = nodes[0] as HTMLElement;
  expect(opening.hasAttribute("data-opening")).toBe(true);
  expect(opening.firstElementChild!.matches(line)).toBe(true);
  // Only who produced the report may follow the answer (#2995 D).
  expect([...opening.children].slice(1).map((kid) => kid.className)).toEqual(
    opening.querySelector(".produced-by") ? ["produced-by"] : [],
  );
  expect(L0.querySelector("[data-core-strip], [data-core-counts]")).toBeNull();
  expect(L0.querySelector('[data-section="core-identity"]')).toBeNull();
  // After the banner (its parts): the strip, then the counts, in one region.
  const strip = root.querySelector<HTMLElement>('[data-region="L0-strip"]')!;
  expect(strip).not.toBeNull();
  const held = [...strip.children].filter((kid) => kid.tagName !== "STYLE");
  expect(held).toHaveLength(2);
  expect(held[0]!.hasAttribute("data-core-strip")).toBe(true);
  expect(held[1]!.hasAttribute("data-core-counts")).toBe(true);
  expect(
    strip.previousElementSibling!.hasAttribute("data-witness-notice") ||
      strip.previousElementSibling!.hasAttribute("data-banner-detail") ||
      strip.previousElementSibling!.querySelector("[data-verify]") !== null,
  ).toBe(true);
  // Then the identity line first in the rest, then L1.
  const rest = root.querySelector<HTMLElement>('[data-region="L0-rest"]')!;
  expect(rest.previousElementSibling).toBe(strip);
  expect(rest.firstElementChild!.getAttribute("data-section")).toBe(
    "core-identity",
  );
  expect(rest.nextElementSibling!.getAttribute("data-region")).toBe("L1");
  expect(root.querySelector('[data-refusal="presentation-failed"]')).toBeNull();
}

describe("an ordinary Result page draws the answer before the banner and the strip after it", () => {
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
