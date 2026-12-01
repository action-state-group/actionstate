// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The first screen's check counts (core-strip.ts `renderCoreCounts`,
// capsule-viewer#605, Steven's ruling u1629): on a page with a verified
// Result strip the core draws, right under the strip, how many of the page's
// checks passed, failed and were not checked, and a link to every
// requirement row the module marked as having Not met results; the banner
// follows L0 (presentation contract section 9.1). A refused or failed
// bundle draws no strip and keeps the banner first.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  checkCounts,
  renderUnableToVerify,
} from "../src/evidence-graph-view.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function render(bundle: unknown): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {});
  return root;
}

const counts = (root: HTMLElement): HTMLElement | null =>
  root.querySelector<HTMLElement>("[data-core-counts]");

describe("checkCounts", () => {
  const model = (
    statuses: readonly string[],
    failed: readonly string[] = [],
    notChecked: readonly string[] = [],
  ) => ({
    checks: statuses.map((status) => ({ status })),
    checkLists: { failed, notChecked },
  });

  it("counts passed, failed and not checked from the one check count the summary line reads", () => {
    expect(
      checkCounts(model(["pass", "pass", "fail", "unanchored", "skip"])),
    ).toEqual({ passed: 2, failed: 1, notChecked: 2 });
  });

  it("counts a failure outside the numbered checks once, and not the ground a numbered check already counts", () => {
    expect(
      checkCounts(model(["pass", "fail"], ["record-digests", "extra-failure"])),
    ).toEqual({ passed: 1, failed: 2, notChecked: 0 });
  });

  it("counts each check the page lists as not checked here", () => {
    expect(
      checkCounts(model(["pass"], [], ["checkpoint-signature", "other"])),
    ).toEqual({ passed: 1, failed: 0, notChecked: 2 });
  });
});

describe("the first screen's check counts", () => {
  for (const file of ["outcome-report-bundle.json", "compliance-bundle.json"])
    it(`${file}: the strip, then the counts, then the banner, with a link to each Not met row`, async () => {
      const { bundle } = await sealEvidenceBundle(fixture(file));
      const root = await render(bundle);
      const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
      const node = counts(root)!;
      expect(node).not.toBeNull();
      // Header chrome, L0 (strip, counts, the module), then the banner.
      const L0 = root.querySelector<HTMLElement>('[data-region="L0"]')!;
      expect(strip.nextElementSibling).toBe(node);
      expect(L0.nextElementSibling!.classList.contains("cv-shell-bar")).toBe(
        true,
      );
      expect(root.querySelectorAll("[data-core-counts]")).toHaveLength(1);
      // The three counts are the page's own, as data and as words.
      const { passed, failed, notChecked } = node.dataset;
      expect(node.querySelector(".counts-line")!.textContent).toBe(
        `Checks: ${passed} passed · ${failed} failed · ${notChecked} not checked`,
      );
      const summary = root.querySelector("[data-verify-summary]")!.textContent!;
      expect(summary).toContain(`${passed} of `);
      // One link for each row the module marked, to that row.
      const rows = [
        ...root.querySelectorAll<HTMLElement>("[data-not-met-row]"),
      ];
      expect(rows.length).toBeGreaterThan(0);
      const links = [
        ...node.querySelectorAll<HTMLAnchorElement>("[data-failed-rows] a"),
      ];
      expect(links.map((a) => a.textContent)).toEqual(
        rows.map((r) => r.dataset.rowName),
      );
      links.forEach((link, i) => {
        expect(link.getAttribute("href")).toBe(`#${rows[i]!.id}`);
        expect(root.querySelector(link.getAttribute("href")!)).toBe(rows[i]);
      });
    });

  it("a link opens every toggle around its row", async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("compliance-bundle.json"),
    );
    const root = await render(bundle);
    const link = counts(root)!.querySelector<HTMLAnchorElement>(
      "[data-failed-rows] a",
    )!;
    const row = root.querySelector<HTMLElement>(link.getAttribute("href")!)!;
    const closed = [...root.querySelectorAll("details")].filter(
      (d) => d.contains(row) && !d.open,
    );
    link.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    for (const d of closed) expect(d.open).toBe(true);
    if (row.tagName === "DETAILS")
      expect((row as HTMLDetailsElement).open).toBe(true);
  });

  it("a bundle that did not verify keeps the banner first and draws no counts", async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("outcome-report-bundle.json"),
    );
    // A record changed after sealing: its digest no longer matches.
    const records = (bundle as Obj).records as Obj[];
    records[0] = { ...records[0]!, content: { tampered: true } };
    const root = await render(bundle);
    expect(root.querySelector("[data-core-strip]")).toBeNull();
    expect(counts(root)).toBeNull();
    expect(
      root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify,
    ).toBe("failed");
    expect(
      (root.firstElementChild as HTMLElement).classList.contains(
        "cv-shell-bar",
      ),
    ).toBe(true);
  });

  it("two reports mounted in one document keep their own row ids, and a link opens its own report's row", async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("outcome-report-bundle.json"),
    );
    const first = await render(bundle);
    const second = await render(bundle);
    const ids = [...document.querySelectorAll("[data-not-met-row]")].map(
      (row) => row.id,
    );
    expect(new Set(ids).size).toBe(ids.length);
    const link = counts(second)!.querySelector<HTMLAnchorElement>(
      "[data-failed-rows] a",
    )!;
    const row = second.querySelector<HTMLElement>(link.getAttribute("href")!)!;
    expect(first.contains(row)).toBe(false);
    expect(document.getElementById(row.id)).toBe(row);
  });

  it("while the checks run, the page is the checking banner alone: no strip and no counts above it (presentation contract 9.1)", async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("outcome-report-bundle.json"),
    );
    const root = document.body.appendChild(document.createElement("main"));
    const done = renderEvidenceGraph(bundle, root, undefined, {});
    // Before the verification result is in hand.
    await Promise.resolve();
    expect(
      root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify,
    ).toBe("checking");
    expect(root.querySelector("[data-core-strip]")).toBeNull();
    expect(counts(root)).toBeNull();
    expect(
      (root.firstElementChild as HTMLElement).classList.contains(
        "cv-shell-bar",
      ),
    ).toBe(true);
    await done;
    // Once the checks finish the Result leads.
    expect(counts(root)).not.toBeNull();
  });

  it("a viewer unable to verify draws its banner first, with no strip and no counts", () => {
    const root = document.body.appendChild(document.createElement("main"));
    renderUnableToVerify(root);
    expect((root.firstElementChild as HTMLElement).dataset.verify).toBe(
      "unable",
    );
    expect(root.querySelector("[data-core-strip]")).toBeNull();
    expect(counts(root)).toBeNull();
  });
});
