// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The two counts the trust section and Technical details share
// (actionstate#3612): each check is in exactly one, the Bundle digest is in
// neither, and both places say the same lines.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  countLines,
  countLineTexts,
  type CountLine,
} from "../src/technical-details-tree.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const rung = (number: number, status: string, title: string): HTMLElement => {
  const li = document.createElement("li");
  li.dataset.rung = String(number);
  li.dataset.rungStatus = status;
  li.innerHTML = `<span class="td-t">${title}</span>`;
  return li;
};

const RUNGS = [
  rung(1, "PASS", "Payload digest"),
  rung(2, "PASS", "Content digests"),
  rung(3, "PASS", "Producer envelope"),
  rung(4, "NOT_PRESENT", "Chain"),
  rung(5, "PASS", "Inclusion"),
  rung(6, "NOT_CHECKED", "Checkpoint consistency"),
  rung(7, "PASS", "Witness receipt"),
  rung(8, "NOT_CHECKED", "Controller binding"),
  rung(9, "NOT_PRESENT PASS", "References"),
  rung(10, "PASS", "Judgment"),
  rung(11, "NOT_PRESENT", "Countersign"),
];

const CHECKS = [
  "Required fields",
  "Capsule ID matches contents",
  "Effect consistency",
  "Verdict conflict",
  "Chain parent",
  "Assurance claims",
  "Bundle digest",
  "Graph closure",
  "Interval coverage",
  "Per-record membership",
].map((name) => ({
  name,
  status: name === "Bundle digest" ? "shown" : "pass",
}));

const size = (line: CountLine): number =>
  line.passed + line.partial.length + line.failed + line.notChecked.length;

const withStatus = (name: string, status: string) =>
  CHECKS.map((c) => (c.name === name ? { name, status } : c));

describe("countLines", () => {
  it("counts each check once, and neither the digest nor the witness and judge rungs", () => {
    const lines = countLines(RUNGS, CHECKS);
    // Rungs 1, 2, 3, 5, 6, 8, 9: 4 and 11 have nothing to compare, 7 and 10 are their own rows'.
    expect(size(lines.signatures)).toBe(7);
    // The ten less the digest and the three that are a rung's own check.
    expect(size(lines.structure)).toBe(6);
    expect(countLineTexts(lines).map((l) => l.text)).toEqual([
      "Signatures, digests and references: 5 passed, 2 not checked: checkpoint consistency, who controls the key",
      "How the records are built and fit together: 6 passed",
    ]);
  });

  it("takes the worse outcome of a check and its rung", () => {
    const unanchored = countLines(
      RUNGS,
      withStatus("Per-record membership", "unanchored"),
    );
    expect(unanchored.signatures.notChecked).toContain("inclusion");
    expect(unanchored.signatures.passed).toBe(4);
    const parent = countLines(RUNGS, withStatus("Chain parent", "fail"));
    expect(parent.signatures.failed).toBe(1);
    expect(parent.structure.failed).toBe(0);
  });

  it("keeps a digest that cannot be computed as a failure", () => {
    expect(
      countLines(RUNGS, withStatus("Bundle digest", "fail")).signatures.failed,
    ).toBe(1);
  });

  it("counts each listed failure once by what it checks, whatever else failed", () => {
    const rungs = [
      ...RUNGS.filter((li) => li.dataset.rung !== "11"),
      rung(11, "FAIL", "Countersign"),
    ];
    // The countersignature is rung 11's own; the tampered nested case is no rung's.
    const lines = countLines(rungs, CHECKS, {
      pageFailed: ["countersignatures", "deal-report-payloads"],
    });
    expect(lines.signatures.failed).toBe(2);
    expect(
      countLines(RUNGS, withStatus("Required fields", "fail"), {
        pageFailed: ["deal-report-payloads"],
      }),
    ).toMatchObject({ signatures: { failed: 1 }, structure: { failed: 1 } });
  });

  it("names what passed only in part, and tells a check that ran unanchored from one that did not run", () => {
    const partly = countLines(
      [rung(3, "NOT_PRESENT PASS NOT_CHECKED", "Producer envelope")],
      [],
    );
    expect(countLineTexts(partly)[0]!.text).toBe(
      "Signatures, digests and references: 1 passed in part: producer envelope",
    );
    const unanchored = countLines(
      [rung(5, "NOT_CHECKED", "Inclusion"), rung(8, "NOT_CHECKED", "Binding")],
      [
        { name: "Per-record membership", status: "unanchored" },
        { name: "Interval coverage", status: "unanchored" },
        { name: "Graph closure", status: "withheld" },
      ],
    );
    expect(unanchored.signatures.unanchored).toEqual(["inclusion"]);
    expect(unanchored.structure.unanchored).toEqual(["interval coverage"]);
    expect(unanchored.structure.notChecked).toHaveLength(2);
  });

  it("names the closure walk by what only it checks, and leaves out a state with no cases", () => {
    const lines = countLines(RUNGS, withStatus("Graph closure", "withheld"));
    expect(lines.structure.notChecked).toEqual([
      "graph closure (walked from the root to the stated depth)",
    ]);
    expect(countLineTexts(lines)[1]!.text).not.toContain("failed");
  });
});

describe("a report page's two counts", () => {
  for (const file of ["outcome-report-bundle.json", "compliance-bundle.json"])
    it(`${file}: the trust section and Technical details say the same, and the first screen adds them up`, async () => {
      const source = JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", file), "utf8"),
      ) as Record<string, unknown>;
      const { bundle } = await sealEvidenceBundle(source);
      document.body.replaceChildren();
      const root = document.body.appendChild(document.createElement("main"));
      await renderEvidenceGraph(bundle, root, undefined, {});
      const lines = (scope: string): string[] =>
        [...root.querySelectorAll(`${scope} [data-count-line]`)].map(
          (node) => node.textContent!,
        );
      const trust = lines('[data-section="trust"]');
      expect(trust).toHaveLength(2);
      expect(lines("[data-technical-details]")).toEqual(trust);
      const said = (text: string): number =>
        [...text.matchAll(/(\d+) (?:passed|failed|not checked)/gu)].reduce(
          (n, m) => n + Number(m[1]),
          0,
        );
      const rows = [
        ...root.querySelectorAll<HTMLElement>(
          '[data-section="trust"] .trust-counts',
        ),
      ];
      // The witness and judge rows: one check each.
      for (const row of rows)
        expect(
          Number(row.dataset.passed) +
            Number(row.dataset.failed) +
            Number(row.dataset.notChecked),
        ).toBe(1);
      const screen =
        root.querySelector<HTMLElement>("[data-core-counts]")!.dataset;
      expect(
        Number(screen.passed) +
          Number(screen.failed) +
          Number(screen.notChecked),
      ).toBe(said(trust[0]!) + said(trust[1]!) + rows.length);
      expect(
        root.querySelector("[data-technical-details] .cv-over-note")!
          .textContent,
      ).toBe("computed here; nothing to compare it with");
    });
});
