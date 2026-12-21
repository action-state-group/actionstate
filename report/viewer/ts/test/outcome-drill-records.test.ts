// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// A rule cell's supporting records are mounted with the closed drill, so a
// record's "Cited by" list counts them before any drill is opened (#2424).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

it("Outcomes week: each rule cell's records sit in its closed drill, and 'Cited by' counts them at the default depth", async () => {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    testdata("airline-case-set-week.bundle.json"),
    root,
    undefined,
    { trust: FIXED_TRUST, ...testdata("airline-case-set-week.options.json") },
  );
  const drills = [
    ...root.querySelectorAll<HTMLDetailsElement>(
      "details[data-drill^='rule:']",
    ),
  ];
  expect(drills.length).toBeGreaterThan(0);
  // Nothing opened: every drill's conversation rows are still to build.
  for (const drill of drills) {
    expect(drill.open).toBe(false);
    expect(drill.dataset.body).toBe("pending");
  }
  const actions = drills.flatMap((d) => [
    ...d.querySelectorAll<HTMLElement>(":scope > details.cv-ev"),
  ]);
  expect(actions.length).toBeGreaterThan(0);
  const cited = new Set(
    [...root.querySelectorAll<HTMLElement>("p.cv-cited-by")].flatMap((p) =>
      (p.dataset.citedBy ?? "").split(" "),
    ),
  );
  for (const action of actions)
    expect(cited.has(action.id), action.id).toBe(true);
  // Opening a drill builds its rows ahead of the records.
  const drill = drills.find((d) => d.querySelector(":scope > details.cv-ev"))!;
  drill.open = true;
  drill.dispatchEvent(new Event("toggle"));
  const kids = [...drill.children].map((c) => c.localName + "." + c.className);
  expect(kids[0]).toBe("summary.");
  expect(kids.at(-1)).toMatch(/^details\..*cv-ev/u);
  expect(drill.dataset.body).toBe("built");
  expect(kids.length).toBeGreaterThan(2);
  root.remove();
}, 120_000);
