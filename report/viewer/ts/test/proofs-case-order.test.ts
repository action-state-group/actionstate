// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * capsule-viewer#1223: both week reports' Proofs blocks list their cases by
 * case number, across days.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { byCaseNumber } from "../src/report-levels.js";

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

describe("byCaseNumber", () => {
  const ordered = [
    "tau2:airline:z:task-8:trial-0",
    "tau2:airline:z:task-8:trial-2",
    "tau2:airline:z:task-8:trial-10",
    "tau2:airline:a:task-13:trial-0",
    // Larger than Number holds exactly; the model name would invert them.
    "tau2:airline:z:task-9007199254740992:trial-0",
    "tau2:airline:a:task-9007199254740993:trial-0",
    "tau2:airline:case-2",
    "tau2:airline:case-10",
  ];

  it("orders by task, then trial, as numbers, with unnumbered ids last, from any start", () => {
    for (let turn = 0; turn < ordered.length; turn++) {
      const turned = [...ordered.slice(turn), ...ordered.slice(0, turn)];
      expect([...turned].sort(byCaseNumber)).toEqual(ordered);
      expect(turned.reverse().sort(byCaseNumber)).toEqual(ordered);
    }
  });
});

describe.each([
  ["airline-case-set-week", "conversation-proofs"],
  ["eu-case-set-week", "session-proofs"],
])("the %s Proofs block", (name, section) => {
  it("lists its cases by case number", async () => {
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(
      testdata(`${name}.bundle.json`),
      root,
      undefined,
      testdata(`${name}.options.json`) as Parameters<
        typeof renderEvidenceGraph
      >[3],
    );
    const toggle = root.querySelector<HTMLDetailsElement>(
      '[data-section="report-proofs"] details[data-level="2"]',
    )!;
    toggle.open = true;
    toggle.dispatchEvent(new Event("toggle"));
    const titles = [
      ...toggle.querySelectorAll(`[data-section="${section}"] > div > h5`),
    ].map((h) => h.textContent);
    expect(titles.map((t) => /Conversation (\d+)/u.exec(t!)?.[1])).toEqual([
      "6",
      "7",
      "8",
      "9",
      "10",
      "11",
      "13",
      "14",
      "15",
      "16",
    ]);
    root.remove();
  });
});
