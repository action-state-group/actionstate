// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#541: what the EU AI Act Results' sealed totals count that a
// reader would not expect, said beside the totals. Every assertion fails on
// main, where the page says none of it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { openToggle } from "../src/report-levels.js";
import { DEFAULT_PACKS } from "../src/contract-report-wording.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function page(mutate?: (source: Obj) => void): Promise<HTMLElement> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  mutate?.(source);
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

const caveat = (root: HTMLElement, name: string): string | undefined =>
  root.querySelector(`[data-totals-caveat="${name}"]`)?.textContent ??
  undefined;

it("says how many counted evaluations are for obligations the producer marks as applying later, and that the totals count them (#541.1)", async () => {
  const root = await page();
  expect(caveat(root, "later")).toBe(
    "3 of the 9 evaluations in the sealed totals (3 Met, 0 Not met, 0 Could not decide) are for obligations whose own applicability note says they apply from a later date. That note is the producer's, not checked here, and the sealed totals above count these evaluations.",
  );
  // The old line no longer calls every counted requirement "in force".
  expect(
    root.querySelector('[data-sealed-counts="all-terms"]')?.textContent,
  ).not.toMatch(/requirement in force/u);
});

it("draws no later note when no obligation is marked as applying later (#541.1)", async () => {
  const root = await page((source) => {
    const ext = source.extensions as Obj;
    const block = ext["eu-ai-act-compliance/v1"] as {
      obligations: { applicability: { status: string } }[];
    };
    for (const o of block.obligations) o.applicability.status = "in_force";
  });
  expect(caveat(root, "later")).toBeUndefined();
});

it("separates recomputed Met results from judged ones, in the singular for one, and says the same rule can read Met or did not apply (#541.3)", async () => {
  const root = await page();
  expect(caveat(root, "recomputed")).toBe(
    '1 of the 5 Met in the sealed totals is a recomputed rule result, not judged: it states in its own rationale what it checked. A requirement with no claim for a session reads "did not apply" there, and the Result gives no reason for it. So the same rule can read Met in one session and "did not apply" in another; which one is the producer\'s choice.',
  );
});

it("says beside the totals what the producer says about quality sampling, and that this page cannot check it ran (#541.4)", async () => {
  const root = await page();
  expect(caveat(root, "quality")).toBe(
    '6 of the evaluations in the sealed totals were judged by a model. The producer\'s note on its quality sampling: "Not run in this mock build.". This page cannot check that a sampling ran; the protocol is under "Quality of judged results" below.',
  );
});

it("falls back to a line without the note when the protocol carries none (#541.4)", async () => {
  const root = await page((source) => {
    delete (
      ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
        .quality_protocol as Obj
    ).note;
  });
  expect(caveat(root, "quality")).toMatch(
    /^6 of the evaluations in the sealed totals were judged by a model\. Whether any were quality-sampled/u,
  );
});

it("says the report declares no quality sampling when it has no protocol (#541.4)", async () => {
  const root = await page((source) => {
    delete ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
      .quality_protocol;
  });
  expect(caveat(root, "quality")).toBe(
    "6 of the evaluations in the sealed totals were judged by a model. This report declares no quality sampling of them.",
  );
});

it("explains an unknown result against Could not decide beside the coverage line (#541.2), and says no more than the zero when there is none", async () => {
  const none = await page();
  const line = none.querySelector("[data-unknown]")?.textContent;
  expect(line).toContain("0 evaluations with an unknown result");
  expect(line).not.toContain("the producer marked its evidence as unknown");
  // The explanation stays for a nonzero count, in each default pack.
  for (const grouping of ["lines", "groups", "generic"] as const) {
    const entries = DEFAULT_PACKS[grouping].entries;
    expect(entries["front.agg.unknown.other"]).toContain(
      "the producer marked its evidence as unknown; not the same as Could not decide",
    );
    expect(entries["front.agg.unknown.none"]).toBe(
      "{n} evaluations with an unknown result",
    );
  }
});

it("lists each requirement's exceptions with links to the sessions before the table, so a failing row is found without opening cards (#541.5)", async () => {
  const root = await page();
  const box = root.querySelector('[data-section="exceptions"]')!;
  expect(box).not.toBeNull();
  expect(box.querySelector("h3")?.textContent).toBe(
    "Where requirements were Not met",
  );
  const items = [...box.querySelectorAll("li")];
  expect(items.length).toBeGreaterThan(0);
  for (const li of items)
    expect(li.querySelector("a")?.getAttribute("href")).toMatch(/^#case-/u);
  // Before the requirements table.
  expect(
    box.compareDocumentPosition(root.querySelector("table.sum")!) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

it("draws a session's full card once; a later requirement that lists it gets one linking line (#541.5)", async () => {
  const root = await page();
  const toggles = [
    ...root.querySelectorAll<HTMLDetailsElement>('[data-records="sessions"]'),
  ];
  expect(toggles.length).toBeGreaterThan(1);
  for (const toggle of toggles) openToggle(toggle);
  const cards = new Map<string, number>();
  for (const card of root.querySelectorAll<HTMLElement>("details.session"))
    cards.set(
      card.dataset.session!,
      (cards.get(card.dataset.session!) ?? 0) + 1,
    );
  expect(cards.size).toBeGreaterThan(0);
  for (const n of cards.values()) expect(n).toBe(1);
  // The same session is listed under more than one requirement: the later
  // ones are lines that link to the card.
  const refs = [...root.querySelectorAll<HTMLElement>("[data-session-ref]")];
  expect(refs.length).toBeGreaterThan(0);
  for (const ref of refs)
    expect(ref.querySelector("a")?.getAttribute("href")).toBe(
      `#case-${encodeURIComponent(ref.dataset.sessionRef!)}`,
    );
});

it("a session link reveals its card again after the reader closed the requirement, with no hash change (#541.5)", async () => {
  const root = await page();
  document.body.append(root);
  const link = root.querySelector<HTMLAnchorElement>(
    '[data-section="exceptions"] a',
  )!;
  // The session's one card, in All obligations' conversation list
  // (capsule-viewer#801): the link opens it, again after it was closed.
  const card = root.querySelector<HTMLDetailsElement>(
    `[data-view-conversations] details[data-case="${link.dataset.case ?? decodeURIComponent(link.getAttribute("href")!.slice("#case-".length))}"]`,
  )!;
  expect(card.open).toBe(false);
  link.click();
  expect(card.open).toBe(true);
  card.open = false;
  link.click();
  expect(card.open).toBe(true);
  root.remove();
});
