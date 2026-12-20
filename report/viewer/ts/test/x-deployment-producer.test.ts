// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1464: the producer's own synthetic compliance month (evidencebook
// capsulectl/testdata/presentation/5-monthly-compliance at PR 1690) seals
// `x-deployment`; the EU header reads both lines from it, as the producer's
// statements.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { fillPanels } from "../src/report-levels.js";

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

afterEach(() => {
  document.body.replaceChildren();
});

it("the Deployer and Agent under test lines read the producer's sealed x-deployment", async () => {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    testdata("eu-producer-month.bundle.json"),
    root,
    undefined,
    testdata("eu-producer-month.options.json"),
  );
  fillPanels(root);
  const text = (selector: string): string =>
    root.querySelector(selector)?.textContent?.replace(/\s+/gu, " ").trim() ??
    "";
  expect(text('[data-deployer="producer-stated"] .pv')).toBe(
    "Example Deployer (synthetic), as the producer states",
  );
  expect(text('[data-pin="agent"] .pv')).toBe(
    "example-agent (synthetic), as the producer states",
  );
  // The checked judge model is a plain value, no quote marks, and the rubric is the producer's version as given, with no
  // "v" added (Sherlock2, #1454).
  expect(text('[data-pin="judge"] .pv')).toBe(
    "example-judge-model (synthetic)",
  );
  expect(text('[data-pin="rubric"] .pv')).toBe(
    "1 (synthetic), one for the whole pack",
  );
  expect(text('[data-pin="rubric"] .pk')).toBe("Rubric version");
});
