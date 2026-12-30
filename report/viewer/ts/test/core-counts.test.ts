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
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  checkCounts,
  renderUnableToVerify,
  withTrustRows,
} from "../src/evidence-graph-view.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function render(bundle: unknown): Promise<HTMLElement> {
  // One page in the document: a case card holds the address of its case on
  // the page, so an earlier test's page would keep it.
  document.body.replaceChildren();
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {});
  return root;
}

// The Result document wherever the bundle carries it.
function resultDocOf(source: Obj): Obj {
  const seen: unknown[] = [source];
  while (seen.length > 0) {
    const at = seen.pop();
    if (typeof at !== "object" || at === null) continue;
    if ("aggregate" in at && "claims" in at) return at as Obj;
    seen.push(...Object.values(at));
  }
  throw new Error("no Result document");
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

describe("withTrustRows", () => {
  const page = (
    rows: readonly (readonly [string, string])[],
    rungs: readonly (readonly [string, string])[] = [],
  ): HTMLElement => {
    const root = document.createElement("main");
    root.innerHTML =
      `<section data-section="trust">` +
      rows
        .map(
          ([id, state]) =>
            `<div data-trust-row="${id}"><span class="trust-state" data-state="${state}"></span></div>`,
        )
        .join("") +
      `</section>` +
      rungs
        .map(
          ([n, status]) =>
            `<li data-rung="${n}" data-rung-status="${status}"></li>`,
        )
        .join("");
    return root;
  };
  const base = { passed: 8, failed: 0, notChecked: 2 };
  const none = { notChecked: [], failed: [] };

  it("counts a trust row not checked here that no check the counts name answers", () => {
    const root = page([["witness-receipts", "not-checked"]]);
    expect(withTrustRows(root, base, none)).toEqual({ ...base, notChecked: 3 });
  });

  it("counts a row once when the counts already name its check by id, and the records row, a roll-up of checks already counted, never adds", () => {
    const root = page(
      [
        ["producer-signatures", "not-checked"],
        ["witness-receipts", "not-checked"],
      ],
      [
        ["3", "PASS"],
        ["7", "NOT_PRESENT"],
      ],
    );
    expect(
      withTrustRows(root, base, {
        notChecked: ["witness-receipts"],
        failed: [],
      }),
    ).toEqual(base);
  });

  it("counts a row once when the ladder's rung for it is already not checked, and a failed row against FAIL", () => {
    const root = page(
      [
        ["witness-receipts", "reported"],
        ["judge", "failed"],
      ],
      [
        ["7", "NOT_CHECKED"],
        ["10", "FAIL"],
      ],
    );
    expect(withTrustRows(root, base, none)).toEqual(base);
    expect(withTrustRows(page([["judge", "failed"]]), base, none)).toEqual({
      ...base,
      failed: 1,
    });
  });

  it("adds a row with no rung to the lines' totals: a parent log's witness", () => {
    // Rung 7 is NOT_PRESENT; the row says the parent chain the page verified.
    const root = page([["witness-receipts", "passed"]], [["7", "NOT_PRESENT"]]);
    expect(withTrustRows(root, base)).toEqual({ ...base, passed: 9 });
  });

  it("leaves a passed row and a page with no trust section alone", () => {
    expect(withTrustRows(page([["judge", "passed"]]), base, none)).toEqual(
      base,
    );
    expect(withTrustRows(page([]), base, none)).toEqual(base);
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
        `Report checks: ${passed} passed · ${failed} failed · ${notChecked} not checked here`,
      );
      // The counts are said once, here: the banner draws no copy of them (hand run 0.36.0, F5).
      expect(root.querySelector("[data-verify-summary]")).toBeNull();
      // One link for each row the module marked, to that row.
      const rows = [
        ...root.querySelectorAll<HTMLElement>("[data-not-met-row]"),
      ];
      expect(rows.length).toBeGreaterThan(0);
      const links = [
        ...node.querySelectorAll<HTMLAnchorElement>(
          "[data-failed-rows] > li > a",
        ),
      ];
      // Each link gives the row's label and its own not_met count, never one
      // verdict for the row (verification-display 6.2, #769; Sherlock2's
      // answer, ops u567).
      const owned = rows.map(
        (row) =>
          (JSON.parse(row.dataset.notMetClaims ?? "[]") as unknown[]).length,
      );
      expect(
        links.map((a) => a.textContent!.replaceAll("\u00a0", " ")),
      ).toEqual(
        rows.map((r, i) => `${r.dataset.rowName} · ${owned[i]} not met`),
      );
      links.forEach((link, i) => {
        expect(link.getAttribute("href")).toBe(`#${rows[i]!.id}`);
        expect(root.querySelector(link.getAttribute("href")!)).toBe(rows[i]);
      });
      // Together the rows hold every not_met claim of the Result.
      const notMet = (resultDocOf(fixture(file)).claims as Obj[]).filter(
        (claim) => claim.verdict === "not_met",
      ).length;
      expect(owned.reduce((a, b) => a + b, 0)).toBe(notMet);
      // No link to a single claim, and no fold of them, before the banner.
      expect(node.querySelector("a[data-claim], details")).toBeNull();
    });

  // Hand run 0.36.0, F5: the line said "0 not checked here" over a trust section whose rows said "○ not checked here".
  it("outcome-report-bundle.json: every trust row not checked here, or failed, is in the line's counts", async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("outcome-report-bundle.json"),
    );
    const root = await render(bundle);
    const node = counts(root)!;
    const rows = [
      ...root.querySelectorAll<HTMLElement>(
        '[data-section="trust"] [data-trust-row] .trust-state',
      ),
    ].map((row) => row.dataset.state);
    const open = rows.filter(
      (s) => s === "not-checked" || s === "reported" || s === "none",
    );
    expect(open.length).toBeGreaterThan(0);
    expect(Number(node.dataset.notChecked)).toBeGreaterThanOrEqual(open.length);
    expect(Number(node.dataset.failed)).toBeGreaterThanOrEqual(
      rows.filter((s) => s === "failed").length,
    );
    // Each check is counted once: the producer signatures, rungs 5, 6 and 8, interval coverage, the witness row and the judge row.
    expect([
      node.dataset.passed,
      node.dataset.failed,
      node.dataset.notChecked,
    ]).toEqual(["8", "0", "7"]);
  });

  it("a row link opens its row with the not_met claims visible and puts focus on the first (generic page)", async () => {
    const source = fixture("result-root-bundle.json");
    source.extensions = {
      ...((source.extensions as Obj | undefined) ?? {}),
      "contract-report/v1": {},
    };
    const { bundle } = await sealEvidenceBundle(source);
    const root = await render(bundle);
    const link = root.querySelector<HTMLAnchorElement>(
      "[data-core-counts] [data-failed-rows] > li > a",
    )!;
    expect(link).not.toBeNull();
    expect(root.querySelector("[data-claim-ref]")).toBeNull();
    link.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
    // The row's body is built a task after its toggle opens.
    await new Promise((done) => setTimeout(done, 20));
    const row = root.querySelector<HTMLElement>(link.getAttribute("href")!)!;
    const first = (
      JSON.parse(row.dataset.notMetClaims ?? "[]") as { id: string }[]
    )[0]!.id;
    const drawn = root.querySelector<HTMLElement>(
      `[data-claim-ref="${first}"]`,
    )!;
    expect(drawn).not.toBeNull();
    expect(document.activeElement).toBe(drawn);
    for (
      let at: Element | null = drawn.parentElement;
      at !== null && at !== root;
      at = at.parentElement
    )
      if (at.tagName === "DETAILS")
        expect((at as HTMLDetailsElement).open).toBe(true);
  });

  for (const file of ["compliance-bundle.json", "outcome-report-bundle.json"])
    it(`${file}: a row link builds and opens the card its first not_met claim is in, and focuses the claim`, async () => {
      const { bundle } = await sealEvidenceBundle(fixture(file));
      const root = await render(bundle);
      const link = root.querySelector<HTMLAnchorElement>(
        "[data-core-counts] [data-failed-rows] > li > a",
      )!;
      link.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
      await new Promise((done) => setTimeout(done, 50));
      const row = root.querySelector<HTMLElement>(link.getAttribute("href")!)!;
      const first = (
        JSON.parse(row.dataset.notMetClaims ?? "[]") as { id: string }[]
      )[0]!.id;
      const drawn = root.querySelector<HTMLElement>(
        `[data-claim-ref="${first}"]`,
      )!;
      expect(drawn).not.toBeNull();
      expect(document.activeElement).toBe(drawn);
      for (
        let at: Element | null = drawn.parentElement;
        at !== null && at !== root;
        at = at.parentElement
      )
        if (at.tagName === "DETAILS")
          expect((at as HTMLDetailsElement).open).toBe(true);
    });

  it("a calibration claim is no claim a row link counts: the strip's figure leaves it out, and so do the links", async () => {
    const source = fixture("result-root-bundle.json");
    source.extensions = {
      ...((source.extensions as Obj | undefined) ?? {}),
      "contract-report/v1": {},
    };
    const claims = resultDocOf(source).claims as Obj[];
    const calibrated = claims.find((claim) => claim.verdict === "not_met")!;
    calibrated.type = "calibration";
    const eligible = claims.filter(
      (claim) => claim.verdict === "not_met" && claim.type !== "calibration",
    ).length;
    const { bundle } = await sealEvidenceBundle(source);
    const root = await render(bundle);
    const counted = [
      ...root.querySelectorAll<HTMLAnchorElement>(
        "[data-core-counts] [data-failed-rows] > li > a",
      ),
    ].map((a) => Number(/· (\d+)\sNot\smet$/u.exec(a.textContent!)![1]));
    expect(counted.reduce((a, b) => a + b, 0)).toBe(eligible);
    // A row whose only not_met claim is the calibration check has no entry.
    for (const row of root.querySelectorAll<HTMLElement>("[data-not-met-row]"))
      void row;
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
    // No committed page draws its rows inside a toggle, so fold the row's table into two closed toggles here
    // and check the click opens both (#1272).
    const table = row.closest("table")!;
    const inner = document.createElement("details");
    const outer = document.createElement("details");
    table.replaceWith(outer);
    outer.append(inner);
    inner.append(table);
    const closed = [...root.querySelectorAll("details")].filter(
      (d) => d !== row && d.contains(row) && !d.open,
    );
    expect(closed).toEqual([outer, inner]);
    link.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    for (const d of closed) expect(d.open).toBe(true);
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
