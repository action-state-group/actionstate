// SPDX-License-Identifier: Apache-2.0
/**
 * The anti-hardcode test of the receipt view-model note's section 5
 * (docs/design/receipt-view-model.md) for the History view
 * (capsule-viewer#533; docs/design/one-viewer.md section 2.2, point 3): on
 * every History card and every row-view page the acceptance test lists, each
 * visible text node of the page's region is a wording-pack word or a value
 * read from its source, and each value resolves and says what its sources give
 * (helpers/history-adapter.ts). The traversal is receipt-anti-hardcode.ts's.
 *
 * The drawer builds its lines as strings, so it marks its words and values
 * with the noncharacters of src/history-marks.ts, which `el()` turns into the
 * `data` nodes this test reads.
 */
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { DEALING_WORDING } from "../src/dealing-wording.js";
import {
  HISTORY_VIEW_WORDING,
  historyViewHtml,
  renderHistoryView,
} from "../src/history-view.js";
import { check } from "./helpers/receipt-anti-hardcode.js";
import { HISTORY_WORDS, historyAdapter } from "./helpers/history-adapter.js";
import { allPages, type PageCase } from "./helpers/one-viewer-pages.js";

type Json = Record<string, unknown>;
const vectorCases = (
  JSON.parse(
    readFileSync(
      join(
        dirname(fileURLToPath(import.meta.url)),
        "../../vectors/history-view/cases.json",
      ),
      "utf8",
    ),
  ) as { cases: Record<string, Json> }
).cases;
const ENTRIES = new Set([
  "History card",
  "historyViewDocument",
  "historyViewHtml",
]);

type Drawn = { page: PageCase; region: Element };

const regionOf = (html: string, selector: string): Element => {
  return new JSDOM(html).window.document.querySelector(selector)!;
};

const problemsOf = (d: Drawn): string[] =>
  check(d.region, { input: d.page.input }, HISTORY_WORDS, historyAdapter()).map(
    (p) => `${p.what} @ ${p.at}`,
  );

const pages = (await allPages()).filter((p) => ENTRIES.has(p.entry));
const drawn = async (page: PageCase): Promise<Drawn> => ({
  page,
  region: regionOf(await page.html(), page.region),
});

describe("the History view's pages are in this test", () => {
  it("every entry point it names has pages", () => {
    for (const e of ENTRIES)
      expect(pages.filter((p) => p.entry === e).length, e).toBeGreaterThan(0);
  });

  it("the view's pack and the dealing pack share no key", () => {
    const dup = Object.keys(DEALING_WORDING.entries).filter((k) =>
      Object.hasOwn(HISTORY_VIEW_WORDING.entries, k),
    );
    expect(dup).toEqual([]);
  });
});

describe("every History page: each text node is a pack word or a value read from its source", () => {
  for (const page of pages)
    it(page.name, async () => {
      expect(problemsOf(await drawn(page))).toEqual([]);
    });
});

describe("every vector case, the card cases the acceptance pages leave out included", () => {
  for (const [name, input] of Object.entries(vectorCases))
    it(name, () => {
      let html: string;
      try {
        html = historyViewHtml(input);
      } catch {
        return; // a refused case draws no page
      }
      expect(
        check(bare(html), { input }, HISTORY_WORDS, historyAdapter()).map(
          (p) => `${p.what} @ ${p.at}`,
        ),
      ).toEqual([]);
    });
});

describe("the check refuses text that is not the pack's or the copy's, on the History pages", () => {
  const card = pages.find((p) => p.name.startsWith("History card /"))!;
  const rows = pages.find((p) => p.name.startsWith("historyViewHtml /"))!;

  for (const [label, page] of [
    ["a card", card],
    ["a row view", rows],
  ] as const) {
    it(`${label}: a value hardcoded in place of the one its source holds`, async () => {
      const d = await drawn(page);
      const node = Array.from(
        d.region.querySelectorAll('[data-src="field"][data-derive]'),
      ).find((n) => (n.textContent ?? "").length > 2)!;
      node.textContent = `${node.textContent ?? ""}!`;
      expect(problemsOf(d).join("\n")).toMatch(/derived|gives/);
    });

    it(`${label}: a pack line replaced by its own text, unmarked`, async () => {
      const d = await drawn(page);
      const node = d.region.querySelector('[data-src="pack"]:not([data-ph])')!;
      const text = node.textContent ?? "";
      node.replaceWith(d.region.ownerDocument.createTextNode(text));
      expect(problemsOf(d).join("\n")).toContain(
        `unmarked text ${JSON.stringify(text)}`,
      );
    });

    it(`${label}: a pack literal copied into the page under a forged key`, async () => {
      const d = await drawn(page);
      const nodes = Array.from(
        d.region.querySelectorAll('[data-src="pack"]:not([data-ph])'),
      );
      const [a, b] = [
        nodes[0]!,
        nodes.find(
          (n) =>
            n.getAttribute("data-key") !== nodes[0]!.getAttribute("data-key") &&
            n.textContent !== nodes[0]!.textContent,
        )!,
      ];
      a.setAttribute("data-key", b.getAttribute("data-key")!);
      expect(problemsOf(d).length).toBeGreaterThan(0);
    });

    it(`${label}: a word the pack does not hold`, async () => {
      const d = await drawn(page);
      const node = d.region.querySelector('[data-src="pack"]')!;
      node.setAttribute("data-key", "no.such.key");
      expect(problemsOf(d).join("\n")).toContain("is not in the pack");
    });

    it(`${label}: a value whose source does not resolve`, async () => {
      const d = await drawn(page);
      const node = d.region.querySelector('[data-src="field"][data-ptr]')!;
      node.setAttribute("data-ptr", "input:/no/such/member");
      expect(problemsOf(d).join("\n")).toContain("unresolved");
    });
  }
});

const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
const bare = (html: string): Element => {
  const dom = new JSDOM(`<body><div id="r">${html}</div></body>`);
  return dom.window.document.getElementById("r")!;
};

describe("shapes the vectors do not hold, drawn and checked", () => {
  const rowsCase = (): Json =>
    clone(
      pages.find((p) => p.name === "historyViewHtml / mesh-witness-own")!
        .input as Json,
    );

  it("several witnesses, one of them ours, and unknown and known stranger tokens", () => {
    const input = rowsCase();
    const sharing = input["sharing"] as Json;
    sharing["witnesses"] = ["Beta Notary", "Gamma Notary", "Delta Notary"];
    sharing["own_witnesses"] = [1];
    sharing["stranger_safe"] = ["history_card/1", "odd/9", "history_card/1"];
    const region = bare(historyViewHtml(input));
    expect(
      check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
        (p) => `${p.what} @ ${p.at}`,
      ),
    ).toEqual([]);
  });

  it("an owner page of three real deals, one countersigned, and sample deals left out of every total (#871)", () => {
    const input = clone(vectorCases["owner-deals-run"] as Json);
    const rows = input["rows"] as Json[];
    rows[1]!["sample"] = false;
    rows[2]!["sample"] = false;
    rows[0]!["second_signature"] = {
      state: "passed",
      by: "the countersigner",
      at: "2026-11-30T02:20:00Z",
    };
    for (const r of rows.slice(1)) r["second_signature"] = { state: "none" };
    const c = (input["checks"] as Json[]).find(
      (x) => x["id"] === "second_signature",
    )!;
    c["status"] = "pass";
    c["by"] = "capsulectl";
    c["at"] = "2026-11-30T02:30:05Z";
    const region = bare(historyViewHtml(input));
    expect(region.textContent).toContain("1 of 3");
    expect(
      check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
        (p) => `${p.what} @ ${p.at}`,
      ),
    ).toEqual([]);
  });

  for (const zone of ["America/Chicago", "UTC"])
    it(`a scripted page, its times put in the reader's zone (${zone})`, () => {
      process.env["TZ"] = zone;
      const card = pages.find((p) => p.name.startsWith("History card /"))!;
      const dom = new JSDOM("<body><div id='r'></div></body>");
      const container = dom.window.document.getElementById("r")!;
      expect(
        renderHistoryView(card.input, container, undefined, {
          localTime: true,
        }),
      ).toBe(true);
      const times = Array.from(container.querySelectorAll("time[data-time]"));
      expect(times.length).toBeGreaterThan(0);
      if (zone !== "UTC")
        expect(times.some((t) => !(t.textContent ?? "").endsWith("UTC"))).toBe(
          true,
        );
      expect(
        check(
          container,
          { input: card.input },
          HISTORY_WORDS,
          historyAdapter(),
        ),
      ).toEqual([]);
      // A time that says another instant is refused.
      const t = times[0]!.querySelector("[data-derive]")!;
      t.textContent = `${t.textContent ?? ""}!`;
      expect(
        check(container, { input: card.input }, HISTORY_WORDS, historyAdapter())
          .length,
      ).toBeGreaterThan(0);
    });

  it("a check's name read from an unrelated object is refused", () => {
    for (const [name, input] of Object.entries(vectorCases)) {
      let html: string;
      try {
        html = historyViewHtml(input);
      } catch {
        continue;
      }
      const region = bare(html);
      const node = region.querySelector('[data-derive="checkcode"]');
      if (node === null) continue;
      node.setAttribute("data-ptr", "input:/holder");
      expect(
        check(region, { input }, HISTORY_WORDS, historyAdapter()).length,
        name,
      ).toBeGreaterThan(0);
      return;
    }
    throw new Error("no page draws a check's name");
  });

  for (const [what, selector] of [
    ["a numbered term label", '[data-derive="nth"]'],
    ["a trust pill's count", '[data-derive="pillrows"]'],
    ["a check's name", '[data-derive="checkcode"]'],
  ] as const)
    it(`${what}: a source that resolves but is not the one it needs is refused`, () => {
      for (const [name, input] of Object.entries(vectorCases)) {
        let html: string;
        try {
          html = historyViewHtml(input);
        } catch {
          continue;
        }
        const region = bare(html);
        const node = region.querySelector(selector);
        if (node === null) continue;
        node.setAttribute("data-ptr", "input:/view");
        expect(
          check(region, { input }, HISTORY_WORDS, historyAdapter()).length,
          name,
        ).toBeGreaterThan(0);
        return;
      }
      throw new Error(`no page draws ${what}`);
    });
});

describe("the check refuses a picked phrase the state does not give", () => {
  const swapped = (key: string, other: string, text: string) => {
    for (const [name, input] of Object.entries(vectorCases)) {
      let html: string;
      try {
        html = historyViewHtml(input);
      } catch {
        continue;
      }
      const region = bare(html);
      const node = region.querySelector(`[data-key="${key}"][data-when]`);
      if (node === null) continue;
      // Both the words and the key are replaced by another valid phrase of the same family.
      node.setAttribute("data-key", other);
      node.textContent = text;
      return { name, region, input };
    }
    throw new Error(`no page draws ${key}`);
  };

  it("a sold row said as a bought one, text and key both", () => {
    const d = swapped(
      "card.row.sold",
      "card.row.bought",
      HISTORY_VIEW_WORDING.entries["card.row.bought"]!,
    );
    expect(
      check(d.region, { input: d.input }, HISTORY_WORDS, historyAdapter()).map(
        (p) => p.what,
      ),
    ).toContainEqual(expect.stringContaining("is not what the state"));
  });

  it("a stamp whose state pointer is missing is not 'not checked'", () => {
    const d = swapped(
      "card.stamp.time_stamped.failed",
      "card.stamp.time_stamped.not_checked",
      HISTORY_VIEW_WORDING.entries["card.stamp.time_stamped.not_checked"]!,
    );
    d.region
      .querySelector('[data-key="card.stamp.time_stamped.not_checked"]')!
      .setAttribute("data-when", "input:/missing");
    expect(
      check(d.region, { input: d.input }, HISTORY_WORDS, historyAdapter())
        .length,
    ).toBeGreaterThan(0);
  });

  it("a stamp that failed said as not checked, text and key both", () => {
    const d = swapped(
      "card.stamp.time_stamped.failed",
      "card.stamp.time_stamped.not_checked",
      HISTORY_VIEW_WORDING.entries["card.stamp.time_stamped.not_checked"]!,
    );
    expect(
      check(d.region, { input: d.input }, HISTORY_WORDS, historyAdapter())
        .length,
    ).toBeGreaterThan(0);
  });
});
