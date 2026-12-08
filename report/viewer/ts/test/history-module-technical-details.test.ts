// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom

// capsule-viewer#693: the History card bundle module's page has one Technical details section, the shared one,
// holding the card's own checks.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import * as browser from "../src/browser.js";

const cases = resolve(process.cwd(), "..", "tests", "testdata");

it("draws one Technical details section, with the card's own checks in it", async () => {
  browser.registerPresentation(browser.historyViewModule);
  const bundle = JSON.parse(
    readFileSync(
      resolve(cases, "standard-history", "person-shared.bundle.json"),
      "utf8",
    ),
  ) as unknown;
  const root = document.createElement("main");
  document.body.append(root);
  await browser.renderEvidenceGraph(bundle, root);
  expect(root.querySelectorAll("[data-technical-details]")).toHaveLength(1);
  const titles = [...root.querySelectorAll("summary")].filter((s) =>
    s.textContent!.startsWith("Technical details"),
  );
  expect(titles).toHaveLength(1);
  expect(
    root.querySelector('[data-technical-details] [data-history="technical"]'),
  ).not.toBeNull();
  expect(root.querySelector('details[data-history="technical"]')).toBeNull();
  expect(root.querySelectorAll("[data-checked-by]")).toHaveLength(1);
  const rows = [...root.querySelectorAll("details.td-rec")];
  expect(rows.length).toBeGreaterThan(0);
  expect(new Set(rows.map((row) => row.getAttribute("name"))).size).toBe(1);
  expect(rows[0]!.getAttribute("name")).toBeTruthy();
});
