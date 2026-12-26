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

import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { createPresentationRegistry } from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";
import {
  verifierReportReading,
  withVerifierReport,
} from "../src/verifier-report.js";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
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
    // The page's L2 is the module's content, then the core with Technical details.
    const L2 = root.querySelector<HTMLElement>('[data-region="L2"]')!;
    expect(
      [...L2.children].map((c) => (c as HTMLElement).dataset.region),
    ).toEqual(["L2-module", "L2-core"]);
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
      "3About this file",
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

const run = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "ard-run", name),
      "utf8",
    ),
  ) as Obj;

/** The two ways a deal receipt is drawn: the full page, and `renderReceipt` on its own. */
const ENTRIES: readonly (readonly [
  string,
  (
    bundle: Obj,
    report: Obj,
    host: HTMLElement,
    extra?: Obj,
  ) => Promise<unknown>,
])[] = [
  [
    "the full page",
    (bundle, report, host, extra) => {
      const registry = createPresentationRegistry();
      for (const module of receiptModules()) registry.register(module);
      return renderEvidenceGraph(bundle, host, undefined, {
        depth: "L2",
        registry,
        verifierReport: report,
        ...extra,
      });
    },
  ],
  [
    "renderReceipt",
    (bundle, report, host, extra) =>
      renderReceipt(bundle, host, {
        depth: "L2",
        verifierReport: report,
        ...extra,
      }),
  ],
];

const HEADINGS = [
  "1How it was checked",
  "2Every sealed record",
  "3Terms",
  "4About this file",
];

describe.each(ENTRIES)(
  "the deal receipt's Technical details, %s",
  (entry, draw) => {
    async function drawn(): Promise<HTMLElement> {
      const host = document.createElement("main");
      document.body.append(host);
      await draw(
        run("kestrel-ruled.bundle.json"),
        run("kestrel-ruled.verify.json"),
        host,
      );
      return host;
    }

    it("is the shared renderer's v15 section, once, with Terms as section 3", async () => {
      const host = await drawn();
      expect(shared.renderTechnicalDetails).toHaveBeenCalledTimes(1);
      expect(
        [...section(host).querySelectorAll("h3.td-h")].map(
          (h) => h.textContent,
        ),
      ).toEqual(HEADINGS);
      // The module's parts were moved into the section, and the old blocks are gone.
      expect(host.querySelectorAll("[data-td-part]")).toHaveLength(0);
      expect(host.querySelector('[data-surface="every-record"]')).toBeNull();
      expect(host.querySelector('[data-surface="else"]')).toBeNull();
      expect(host.querySelector('[data-checks="page"]')).toBeNull();
      expect(host.textContent).not.toContain("For checkers");
      expect(host.textContent).not.toContain("Other records in this file");
    });

    it("lists every sealed record once, with a coverage column, and no anatomy while the rows are closed", async () => {
      const host = await drawn();
      const rows = [
        ...section(host).querySelectorAll<HTMLElement>(
          ".td-deal [data-records=coverage] > li",
        ),
      ];
      const ids = rows.map((li) => li.dataset.capsuleId);
      expect(new Set(ids).size).toBe(ids.length);
      const deal = (
        run("kestrel-ruled.bundle.json").records as { capsule_id: string }[]
      ).map((r) => r.capsule_id);
      for (const id of deal) expect(ids).toContain(id);
      expect(section(host).querySelector(".td-head")!.textContent).toContain(
        "Checkpoint coverage",
      );
      for (const li of rows) expect(li.querySelector(".td-cov")).not.toBeNull();
      expect(section(host).querySelector("[data-record-page]")).toBeNull();
      const names = new Set(
        rows.map((li) => li.querySelector("details")!.getAttribute("name")),
      );
      expect(names.size).toBe(1);
    });

    it("gives each term a toggle holding the records its status rests on", async () => {
      const host = await drawn();
      const terms = [
        ...section(host).querySelectorAll<HTMLElement>("details[data-td-term]"),
      ];
      expect(terms.length).toBeGreaterThan(0);
      expect(terms.some((t) => t.querySelector("[data-basis]") !== null)).toBe(
        true,
      );
    });

    async function drawnFrom(
      bundle: Obj,
      report: Obj,
      extra?: Obj,
    ): Promise<HTMLElement> {
      const host = document.createElement("main");
      document.body.append(host);
      // The report is the verifier's answer for these bytes.
      const digest = (await buildVerifiedBundleContext(bundle)).verification
        .bundleDigest;
      await draw(bundle, { ...report, bundle_digest: digest }, host, extra);
      return host;
    }
    const rung = (host: HTMLElement, n: number): HTMLElement =>
      section(host).querySelector<HTMLElement>(`li[data-rung="${n}"]`)!;
    const halfLines = (host: HTMLElement): string[] =>
      [...rung(host, 9).querySelectorAll("[data-half-lines] > li")].map(
        (li) => li.getAttribute("data-check-state")!,
      );
    const HALF = "x-deal-v1-counterparty-half";

    // Only the full page runs its own check on the half; `renderReceipt` says what the verifier reported.
    it.skipIf(entry === "renderReceipt")(
      "says the other side's half under rung 9: passed where the page ran it, refused where a signature is wrong",
      async () => {
        const report = run("kestrel-ruled.verify.json");
        const good = await drawnFrom(run("kestrel-ruled.bundle.json"), report);
        expect(halfLines(good)).toEqual(["passed", "passed", "passed"]);
        const bundle = run("kestrel-ruled.bundle.json");
        const record = (
          (bundle["extensions"] as Obj)[HALF] as { bundle: { records: Obj[] } }
        ).bundle.records[0]!;
        const sig = record["signature"] as string;
        record["signature"] = (sig[0] === "0" ? "1" : "0") + sig.slice(1);
        const bad = await drawnFrom(bundle, report);
        // A failed signature of the other side refuses the page: no receipt, so no rungs (#3079).
        expect(
          bad.querySelector("[data-verify]")?.getAttribute("data-verdict"),
        ).toBe("invalid");
        expect(bad.querySelector("li[data-rung]")).toBeNull();
      },
    );

    it.skipIf(entry !== "renderReceipt")(
      "says the half under rung 9 in the state the verifier reported it",
      async () => {
        const host = await drawnFrom(
          run("kestrel-ruled.bundle.json"),
          run("kestrel-ruled.verify.json"),
        );
        expect(halfLines(host)).toEqual(["reported", "reported", "reported"]);
      },
    );

    it("says a half only the verifier answered as reported, never passed", async () => {
      const bundle = run("kestrel-ruled.bundle.json");
      delete (bundle["extensions"] as Obj)[HALF];
      const host = await drawnFrom(bundle, run("kestrel-ruled.verify.json"));
      expect(halfLines(host).length).toBeGreaterThan(0);
      expect(halfLines(host)).not.toContain("passed");
      const drawer = [
        ...host.querySelectorAll('[data-surface="halves"] [data-half-check]'),
      ].map((li) => li.getAttribute("data-check-state"));
      expect(halfLines(host)).toEqual(drawer);
    });

    // `renderReceipt` takes no countersigned copy, so only the full page can fill the stamp from one.
    it.skipIf(entry === "renderReceipt")(
      "names a checked copy's countersigner and time under rung 11",
      async () => {
        const cs = (name: string) => dealFixture(`countersigned/${name}`);
        const host = await drawnFrom(
          cs("same-checkpoint.bundle.json"),
          cs("same-checkpoint.verify.json"),
          {
            countersignedCopy: {
              bundle: cs("countersigned-copy.bundle.json"),
              countersigners: cs("countersigners.json"),
            },
          },
        );
        const line = rung(host, 11).querySelector("[data-countersignatures]")!;
        expect(line.textContent).toMatch(/\d{4}/u);
        expect(line.textContent).not.toContain("none");
      },
    );

    it("says the rungs with the report pages' status words", async () => {
      const week = await drawWeek("airline-case-set-week");
      const words = (root: HTMLElement) =>
        new Map(
          [...section(root).querySelectorAll("li[data-rung]")].map((li) => [
            li.getAttribute("data-rung-status")!,
            // A deal's rung also counts the records where they differ.
            li
              .querySelector("summary .td-pill[data-status]")
              ?.textContent?.replace(/ \d+$/u, ""),
          ]),
        );
      const report = words(week);
      const shared = [...words(await drawn())].filter(([s]) => report.has(s));
      expect(shared.length).toBeGreaterThan(1);
      for (const [status, word] of shared) {
        expect(word, status).toBeTruthy();
        expect(word, status).toBe(report.get(status));
      }
    });

    it("lists the payment record on its term's row, leaves the receipt's caveat to its closing line, and repeats nothing", async () => {
      const host = await drawn();
      const paid = section(host).querySelector(
        'details[data-td-term="paid_as_agreed"] [data-basis-payment]',
      )!;
      expect(paid.getAttribute("data-basis")).toMatch(/^1640dbc0/u);
      // Every record of this log is covered: the column says it, and no line under the table repeats it.
      expect(section(host).querySelector("p[data-coverage]")).toBeNull();
      // The receipt's caveat is its closing line, said once (#1299).
      expect(
        host.querySelector('[data-surface="closing"]')!.textContent,
      ).toContain("whether the goods arrived");
      expect(section(host).textContent).not.toContain(
        "whether the goods arrived",
      );
      const text = section(host).textContent!;
      expect(text.split("covers their agreement only").length).toBeLessThan(3);
      // The table lists the other side's records, so nothing says only this side's are here, and its card counts them all.
      expect(text).not.toContain("records are here");
      expect(text).toContain("keeps its own record of this deal");
      expect(
        section(host).querySelector('[data-book-chip="other"]')!.textContent,
      ).toContain("2 of its 4 records are in your copy");
      // A rung whose records differ says how many have each status.
      expect(
        [...section(host).querySelectorAll('li[data-rung="9"] .td-pill')].map(
          (pill) => pill.textContent,
        ),
      ).toEqual([
        expect.stringMatching(/^NOT_PRESENT \d+$/u),
        expect.stringMatching(/^PASS \d+$/u),
      ]);
    });

    it("About this file carries v15's Your book and Words as rows, with no Log row and no provenance sentence (#1293)", async () => {
      const host = await drawn();
      const dts = [...section(host).querySelectorAll("dl[data-about] > dt")];
      const rows = new Map(
        dts.map((dt) => [dt.textContent!, dt.nextElementSibling!.textContent!]),
      );
      expect(dts.filter((dt) => dt.textContent === "Words")).toHaveLength(1);
      expect(dts.filter((dt) => dt.textContent === "Your book")).toHaveLength(
        1,
      );
      // The holder's own book first, carrying the log it names; the other side's book beside it.
      const labels = [...rows.keys()];
      expect(labels[0]).toBe("Your book");
      expect(rows.get("Your book")).toMatch(
        /^deal\/ca679a6f8b8bb9d512ed04fd758ca1c8 · 5 records · your key …[0-9a-f]{4}$/u,
      );
      expect(rows.has("Log")).toBe(false);
      // Both wording packs, by id and sha256, in one row.
      expect(rows.get("Words")).toContain(
        "capsuleviewer.receipt.wording.en/v1",
      );
      expect(rows.get("Words")).toContain("capsuleviewer.dealing.wording/v0");
      expect(section(host).textContent).not.toContain("This page's words:");
      // The sha is shown as v15 does (first eight characters), the whole digest kept in the node's title for a checker.
      const words = dts.find(
        (dt) => dt.textContent === "Words",
      )!.nextElementSibling!;
      for (const sha of words.querySelectorAll("[title]"))
        expect(sha.textContent).toBe(
          `${sha.getAttribute("title")!.slice(0, 8)}…`,
        );
      expect(words.querySelectorAll("[title]")).toHaveLength(2);
      // The log sizes the book rows already say are not said again under the block.
      expect(section(host).textContent).not.toContain(
        "The holder's own log held",
      );
      expect(section(host).textContent).not.toContain(
        "The other side's log was counted",
      );
      expect(labels.indexOf("Words")).toBeLessThan(
        labels.indexOf("Producer version"),
      );
    });

    it("lists a half carried only in its own bundle, whether or not it is checked here", async () => {
      const bundle = dealFixture("countersigned/same-checkpoint.bundle.json");
      const half = (
        (bundle["extensions"] as Obj)[HALF] as { bundle: { records: Obj[] } }
      ).bundle.records[0]!["capsule_id"] as string;
      const host = await drawnFrom(
        bundle,
        dealFixture("countersigned/same-checkpoint.verify.json"),
      );
      expect(
        section(host).querySelectorAll(`li[data-capsule-id="${half}"]`),
      ).toHaveLength(1);
    });

    it.each(["page", "report"])(
      "shows no record time on a keep copy carried as a %s",
      async (carrier) => {
        const host = document.createElement("main");
        const outer = document.createElement("div");
        outer.setAttribute("data-receipt-carrier", carrier);
        outer.append(host);
        document.body.append(outer);
        await draw(
          run("kestrel-ruled.bundle.json"),
          run("kestrel-ruled.verify.json"),
          host,
          entry === "renderReceipt" ? { carrier } : {},
        );
        openAll(host);
        const times = (
          run("kestrel-ruled.bundle.json").records as { timestamp: string }[]
        ).map((r) => r.timestamp);
        for (const time of times)
          expect(section(host).textContent).not.toContain(time);
        expect(host.querySelector("[data-times=withheld]")).not.toBeNull();
        expect(
          section(host).querySelectorAll("[data-record-page]").length,
        ).toBeGreaterThan(0);
      },
    );

    it("gives two receipts on one document record groups of their own", async () => {
      const [a, b] = [await drawn(), await drawn()];
      const name = (host: HTMLElement) =>
        section(host).querySelector("details.td-rec")!.getAttribute("name");
      expect(name(a)).not.toBe(name(b));
    });

    it("links each trust row to its rung", async () => {
      const host = await drawn();
      const rows = [...host.querySelectorAll<HTMLElement>("[data-trust-row]")];
      expect(rows.length).toBeGreaterThan(3);
      for (const row of rows) {
        const link = row.querySelector<HTMLAnchorElement>("a[data-opens-rung]");
        expect(link, row.dataset.trustRow).not.toBeNull();
        const target = host.querySelector(
          `[id="${link!.getAttribute("href")!.slice(1)}"]`,
        )!;
        expect(target.closest<HTMLElement>("li[data-rung]")!.dataset.rung).toBe(
          link!.dataset.opensRung,
        );
      }
    });
  },
);

describe("a deal module drawn with no host to arrange it", () => {
  it("still shows every part of Technical details", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const deal = receiptModules().find(
      (m) => m.manifest.id === "capsuleviewer.receipt.deal/v1",
    )!;
    const context = await buildVerifiedBundleContext(
      run("kestrel-ruled.bundle.json"),
    );
    const regions = {
      L0: document.createElement("div"),
      L1: document.createElement("div"),
      L2: document.createElement("div"),
    };
    host.append(regions.L0, regions.L1, regions.L2);
    const reading = await verifierReportReading(
      context,
      run("kestrel-ruled.verify.json"),
    );
    expect(reading?.kind).toBe("pass");
    const read = withVerifierReport(
      context,
      reading as Extract<typeof reading, { kind: "pass" }>,
    );
    await (deal.render as unknown as (m: unknown, h: object) => unknown)(
      await deal.buildModel(read),
      { ...regions, depth: "L2", setChromeClass: () => undefined },
    );
    for (const part of ["records", "terms", "about", "recheck"])
      expect(
        regions.L2.querySelector(`[data-td-part="${part}"]`),
        part,
      ).not.toBeNull();
  });
});
