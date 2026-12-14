// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// #640: the Outcomes report says what its record count is, what it covers and
// leaves out, and its title bar keeps the producer's name apart from the title.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { transcriptsLeftOut } from "../src/outcome-report-view.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function drawn(mutate?: (source: Obj) => void): Promise<HTMLElement> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  mutate?.(source);
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

it("the scope line names the conversations and rules the report covers, and leaves out the transcripts the bundle lacks", async () => {
  const root = await drawn();
  const line = root.querySelector<HTMLElement>("[data-covers]")!;
  expect(line.textContent).toBe(
    "This report covers the 50 conversations listed here and the rules named above. Results rule by rule shows where a rule is not applicable, was not yet in force, or was not covered by this run. It does not include the conversations' transcripts.",
  );
});

const COUNT_SENTENCE =
  "451 records in this file: the report itself and the evidence records its claims cite. The conversations listed below are not counted separately.";

it("the Outcomes summary says what the records are, not 'top-level', in Technical details' records line (#640, #650, #693)", async () => {
  const root = await drawn();
  const heading = root.querySelector<HTMLElement>(
    "[data-technical-details] .td-lede",
  )!.textContent!;
  expect(heading).toContain(COUNT_SENTENCE);
  expect(heading).not.toContain("top-level");
});

it("the first screen's verify banner keeps the check counts and leaves the record count out; the scope line stays (#650)", async () => {
  const root = await drawn();
  // The counts are the first screen's counts line, once: the banner draws no copy (hand run 0.36.0, F5).
  expect(root.querySelector("[data-verify-summary]")).toBeNull();
  const banner = root.querySelector<HTMLElement>(".counts-line")!.textContent!;
  expect(banner).toContain("passed");
  expect(banner).not.toContain("records in this file");
  expect(banner).not.toContain("top-level");
  expect(banner).not.toMatch(/ · $/);
  // The scope line is the report's own, outside the Verify layer; the count
  // sentence is inside it, in Technical details' records line.
  const covers = root.querySelector("[data-covers]");
  expect(covers).not.toBeNull();
  expect(covers!.closest("[data-checked]")).toBeNull();
  expect(
    root
      .querySelector("[data-technical-details] .td-lede")!
      .textContent!.includes(COUNT_SENTENCE),
  ).toBe(true);
  expect(
    root.querySelector(".cv-shell-bar")!.textContent!.includes(COUNT_SENTENCE),
  ).toBe(false);
  // The count is said once on the page's own text outside the footnotes.
  expect(root.textContent!.split(COUNT_SENTENCE).length - 1).toBe(1);
});

it("a transcript clause is said only when no conversation shows its transcript", () => {
  const of = (...states: string[]) =>
    states.map((state) => ({ transcript: { state } }));
  expect(transcriptsLeftOut(of("absent", "not-shown"))).toBe(true);
  expect(transcriptsLeftOut(of("absent", "verified"))).toBe(false);
  expect(transcriptsLeftOut(of("cited"))).toBe(false);
});

it("a file with a record no claim cites keeps the generic count, so the page never describes a record it cannot place", async () => {
  const root = await drawn((source) => {
    const records = source.records as Obj[];
    // One more record, cited by no claim and not the report itself.
    records.push({
      ...records.find((r) => r.references === undefined)!,
      capsule_id: "f".repeat(64),
    });
  });
  const text = root.querySelector<HTMLElement>(
    "[data-technical-details] .td-lede",
  )!.textContent!;
  expect(text).toContain("452 records.");
  expect(text).not.toContain("the evidence records its claims cite");
  // The banner leaves the count out here too: the first screen carries none.
  expect(root.querySelector("[data-verify-summary]")).toBeNull();
  expect(
    root.querySelector<HTMLElement>(".counts-line")!.textContent,
  ).not.toContain("records");
});
