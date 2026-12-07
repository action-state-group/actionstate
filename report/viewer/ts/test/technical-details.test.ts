// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Technical details (capsule-viewer#693): the v15 section the Outcomes and EU
// report pages end on, drawn by the one shared renderer
// (src/technical-details.ts) that the receipt's ladder also goes through.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../src/technical-details.js", async (original) => {
  const real = await original<typeof import("../src/technical-details.js")>();
  return {
    ...real,
    renderTechnicalDetails: vi.fn(real.renderTechnicalDetails),
    renderLadderRows: vi.fn(real.renderLadderRows),
  };
});

import { renderEvidenceGraph } from "../src/browser.js";
import { createPresentationRegistry } from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import * as shared from "../src/technical-details.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

const dealFixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;

const WEEKS = ["airline-case-set-week", "eu-case-set-week"] as const;

async function drawWeek(name: (typeof WEEKS)[number]): Promise<HTMLElement> {
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(
    testdata(`${name}.bundle.json`),
    root,
    undefined,
    testdata(`${name}.options.json`) as never,
  );
  return root;
}

/** Open every toggle in a node, as a reader would, building the lazy bodies. */
function openAll(root: ParentNode): void {
  for (;;) {
    const closed = [
      ...root.querySelectorAll<HTMLDetailsElement>("details"),
    ].filter((d) => !d.open);
    if (closed.length === 0) return;
    for (const d of closed) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  }
}

const section = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>("[data-technical-details]")!;

beforeEach(() => {
  document.body.replaceChildren();
  vi.mocked(shared.renderTechnicalDetails).mockClear();
  vi.mocked(shared.renderLadderRows).mockClear();
});

describe.each(WEEKS)("%s: Technical details", (name) => {
  it("is drawn by the shared renderer, once, and is the last section of the page", async () => {
    const root = await drawWeek(name);
    expect(shared.renderTechnicalDetails).toHaveBeenCalledTimes(1);
    expect(section(root)).not.toBeNull();
    // The page's L2 is the module's content, then the core with Technical details, then the trust closing line.
    const L2 = root.querySelector<HTMLElement>('[data-region="L2"]')!;
    expect(
      [...L2.children].map((c) =>
        c.classList.contains("trust-close")
          ? "trust-close"
          : (c as HTMLElement).dataset.region,
      ),
    ).toEqual(["L2-module", "L2-core", "trust-close"]);
    expect(L2.children[1]!.contains(section(root))).toBe(true);
    // The old long tail is gone: no second list of checks and no per-record checkpoint listing.
    expect(root.querySelector('[data-checks="page"]')).toBeNull();
    expect(root.querySelector('[data-checks="capsulectl"]')).toBeNull();
    expect(
      root.querySelector('[data-section="verification-details"]'),
    ).toBeNull();
    const headings = [...section(root).querySelectorAll("h3.td-h")].map(
      (h) => h.textContent,
    );
    expect(headings).toEqual([
      "1How it was checked",
      "2Every sealed record",
      "4About this file",
    ]);
  });

  it("draws no record anatomy while every record row is closed, and only the opened row's after one opens", async () => {
    const root = await drawWeek(name);
    const tail = section(root);
    // The ladder and the About rows stand in the toggle's body; the record rows are closed and unbuilt.
    const rows = [
      ...tail.querySelectorAll<HTMLDetailsElement>("details.td-rec"),
    ];
    expect(rows.length).toBeGreaterThan(10);
    expect(tail.querySelectorAll("[data-record-page]")).toHaveLength(0);
    expect(
      tail.querySelectorAll("details.td-rec[data-body=built]"),
    ).toHaveLength(0);
    // One row opens: its body is built, no other row's is.
    const row = rows[3]!;
    row.open = true;
    row.dispatchEvent(new Event("toggle"));
    const built = [...tail.querySelectorAll("[data-record-page]")];
    expect(built.length).toBeGreaterThan(0);
    for (const page of built) expect(row.contains(page)).toBe(true);
    expect(
      tail.querySelectorAll("details.td-rec[data-body=built]"),
    ).toHaveLength(1);
  });

  it("says no record id and no sentence twice among the shown items", async () => {
    const root = await drawWeek(name);
    const tail = section(root);
    // Shown items: everything a reader sees with the record rows closed, the ladder rows and the About rows open.
    for (const d of tail.querySelectorAll<HTMLDetailsElement>(
      "details.td-rung",
    ))
      d.open = true;
    const shown = (e: Element): boolean => {
      for (let at: Element | null = e; at && at !== tail; at = at.parentElement)
        if (at.tagName === "DETAILS" && !(at as HTMLDetailsElement).open) {
          // A closed details shows its summary only.
          return (
            e.closest("summary") !== null &&
            e.closest("summary")!.parentElement === at
          );
        }
      return true;
    };
    const texts: string[] = [];
    const walker = document.createTreeWalker(tail, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const parent = n.parentElement!;
      if (parent.closest("style, script") !== null || !shown(parent)) continue;
      const t = (n.textContent ?? "").replace(/\s+/gu, " ").trim();
      if (t !== "") texts.push(t);
    }
    // Sentences: text nodes that end a sentence, long enough to be prose, not a rung's repeated status words.
    const sentences = texts
      .flatMap((t) => t.split(/(?<=[.!?])\s+/u))
      .filter((s) => s.length > 40 && /[.!?]$/u.test(s));
    expect(sentences.length).toBeGreaterThan(8);
    const repeated = sentences.filter((s, i) => sentences.indexOf(s) !== i);
    // The status legend's wording is one sentence per status by design; nothing else repeats.
    expect(repeated).toEqual([]);
    // A full record id (64 hex) appears at most once among the shown items.
    const ids: string[] = texts.join(" ").match(/\b[0-9a-f]{64}\b/gu) ?? [];
    expect(ids.filter((id, i) => ids.indexOf(id) !== i)).toEqual([]);
    // The page's own record rows carry one short id each, never twice.
    const shorts = [
      ...tail.querySelectorAll("details.td-rec > summary code"),
    ].map((c) => c.textContent);
    expect(shorts.filter((s, i) => shorts.indexOf(s) !== i)).toEqual([]);
  });

  it("draws the host's command once, as the one 'Re-check this file' line, when the host gives one", async () => {
    const root = await drawWeek(name);
    const hint = root.querySelectorAll("[data-verifier-hint]");
    expect(hint.length).toBeLessThanOrEqual(1);
    if (hint.length === 1)
      expect(root.textContent!.split(hint[0]!.textContent!).length - 1).toBe(1);
  });

  it("keeps what the old verification body said: the extensions' integrity in words, and each chart spec", async () => {
    const root = await drawWeek(name);
    const about = section(root).querySelector<HTMLElement>("[data-about]")!;
    for (const li of about.querySelectorAll<HTMLElement>(
      "[data-extensions] > li",
    ))
      expect(li.textContent!.toLowerCase(), li.dataset.extensionId).toContain(
        li.dataset.integrity!,
      );
    const charts = testdata(`${name}.options.json`).charts as
      | unknown[]
      | undefined;
    const specs = about.textContent!.match(/Chart spec \d+/gu) ?? [];
    expect(specs).toHaveLength(Array.isArray(charts) ? charts.length : 0);
    // Each row's value is the digest of the spec the page drew, in order (the figure carries the same digest).
    const figures = [
      ...root.querySelectorAll<HTMLElement>("figure[data-chart-sha256]"),
    ].map((f) => f.dataset.chartSha256);
    const values = [...about.querySelectorAll("dt")]
      .filter((d) => /^Chart spec \d+$/u.test(d.textContent ?? ""))
      .map((d) => d.nextElementSibling!.textContent);
    expect(values.length).toBeGreaterThan(0);
    expect(values).toEqual(figures);
  });

  it("the witness rung says its status once, with no per-record count or record ids", async () => {
    const root = await drawWeek(name);
    const rung = section(root).querySelector<HTMLElement>('[data-rung="7"]')!;
    const counts = [...rung.querySelectorAll(".td-count")];
    expect(counts.length).toBeGreaterThan(0);
    for (const count of counts)
      expect(count.textContent, count.textContent!).toBe(
        (count as HTMLElement).dataset.status,
      );
  });

  it("builds every record row's body when the whole page is opened, as the static export does", async () => {
    const root = await drawWeek(name);
    openAll(section(root));
    expect(
      section(root).querySelectorAll("details.td-rec[data-body=pending]"),
    ).toHaveLength(0);
  });
});

describe("a chart spec the page refuses", () => {
  it("is listed in About this file with its digest and the reason", async () => {
    const options = testdata("airline-case-set-week.options.json");
    const bad = structuredClone((options.charts as Obj[])[0]!);
    const lane = (bad.lanes as Obj[])[0]!;
    (((lane.chart as Obj).usermeta as Obj).capsule as Obj).population = {
      count: 1,
    };
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(
      testdata("airline-case-set-week.bundle.json"),
      root,
      undefined,
      { ...options, charts: [bad] } as never,
    );
    const dt = [...section(root).querySelectorAll("[data-about] dt")].find(
      (d) => d.textContent === "Chart spec 1",
    )!;
    expect(dt.nextElementSibling!.textContent).toMatch(
      /^[0-9a-f]{64} \(not drawn: chart-population-mismatch\)$/u,
    );
  });
});

describe("the receipt's ladder goes through the same renderer", () => {
  it("renderLadderRows draws the receipt's rungs inside its core slot, and the rows have the report's shape", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    await renderEvidenceGraph(
      dealFixture("keep-copy.bundle.json"),
      host,
      undefined,
      { depth: "L2", registry },
    );
    expect(shared.renderLadderRows).toHaveBeenCalled();
    const rungs = host.querySelectorAll(
      "[data-page-ladder] li[data-rung] > details.td-rung",
    );
    expect(rungs.length).toBe(11);
    // The report page draws the same rows, from the same call.
    const report = await drawWeek("airline-case-set-week");
    expect(
      report.querySelectorAll(
        "[data-page-ladder] li[data-rung] > details.td-rung",
      ),
    ).toHaveLength(11);
  });
});
