// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// #2422 H5 (Sherlock's ruling, option 1): every number the card page draws is read from the signed card the page
// offers as its download, so a person and an agent reading that file reach the same numbers. The one number the file does
// not hold is the sample line's, which is drawn from the page's own input, labelled, and says the file does not mark which
// deals are samples. Nothing is computed with samples taken out.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { historyViewHtml } from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;

/** RFC 6901 pointer into the downloaded card. */
function at(doc: unknown, pointer: string): unknown {
  let v: unknown = doc;
  for (const raw of pointer.split("/").slice(1)) {
    const key = raw.replace(/~1/gu, "/").replace(/~0/gu, "~");
    if (v === null || typeof v !== "object") return undefined;
    v = (v as Record<string, unknown>)[key];
  }
  return v;
}
const grouped = (n: number): string => n.toLocaleString("en-US");

function parity(name: string): {
  fromFile: number;
  fromInput: Element[];
  dom: Element;
} {
  const input = cases[name]!;
  const dom = document.createElement("div");
  dom.innerHTML = historyViewHtml(input);
  // The bytes the Download link saves (a data: link), not the fixture's own field.
  const href = dom
    .querySelector('[data-history="download"]')!
    .getAttribute("href")!;
  const saved = decodeURIComponent(href.slice(href.indexOf(",") + 1));
  expect(saved, `${name}: the download is the card's exact bytes`).toBe(
    (input["machine"] as { text: string }).text,
  );
  const download = JSON.parse(saved) as unknown;
  let fromFile = 0;
  const fromInput: Element[] = [];
  for (const d of dom.querySelectorAll('data[data-derive="grouped"]')) {
    const ptr = d.getAttribute("data-ptr") ?? "";
    if (ptr.startsWith("input:")) {
      fromInput.push(d);
      continue;
    }
    expect(ptr, `${name}: a drawn count points into the card`).toMatch(
      /^card:\//u,
    );
    const value = at(download, ptr.slice("card:".length));
    expect(typeof value, `${name}: ${ptr} is in the download`).toBe("number");
    expect(d.textContent, `${name}: ${ptr}`).toBe(grouped(value as number));
    fromFile += 1;
  }
  return { fromFile, fromInput, dom };
}

describe("H5: every drawn number reproduces from the download", () => {
  for (const name of [
    "card-theirs",
    "card-theirs-sample-unsplit",
    "card-theirs-v1-unwitnessed",
    "card-theirs-v6",
    "card-theirs-listed",
    "card-yours",
    "card-yours-v1",
    "card-yours-sample",
  ]) {
    it(`${name}: each count is the downloaded card's own value, and the only number from the page is the labelled sample line`, () => {
      const { fromFile, fromInput, dom } = parity(name);
      expect(fromFile).toBeGreaterThanOrEqual(4);
      for (const d of fromInput)
        expect(
          d.closest('[data-history="sample"]'),
          `${name}: a page-input number outside the sample line`,
        ).not.toBeNull();
      // No digit is drawn in the headline or the tiles except through a marked value (the viewer's own "10" in the
      // limited-history words is a constant, not a count).
      for (const sel of [
        '[data-history="top-line"]',
        '[data-history="tiles"]',
      ]) {
        const el = dom.querySelector(sel)!;
        const clone = el.cloneNode(true) as Element;
        // Only the marked values are removed: a digit in the viewer's own words is a defect too.
        for (const d of clone.querySelectorAll("data[data-derive]")) d.remove();
        expect(
          (clone.textContent ?? "").replace(/fewer than 10 counted deals/u, ""),
          `${name}: ${sel}`,
        ).not.toMatch(/\d/u);
      }
    });
  }

  it("card-theirs: the headline and tiles are the file's 11 / 1 / 5 / 5 whether or not the page marks sample deals", () => {
    const base = cases["card-theirs"]!;
    const numbers = (input: Json): string[] => {
      const dom = document.createElement("div");
      dom.innerHTML = historyViewHtml(input);
      return [...dom.querySelectorAll("[data-tile] .cvh-tile-n")].map(
        (e) => e.textContent ?? "",
      );
    };
    const without = { ...base } as Json;
    delete without["sample"];
    delete without["sample_outcomes"];
    expect(numbers(base)).toEqual(["11", "1", "5", "5"]);
    expect(numbers(without)).toEqual(["11", "1", "5", "5"]);
    expect(numbers(cases["card-theirs-sample-unsplit"]!)).toEqual(
      numbers(base),
    );
  });

  it("the sample line's number is the page's own input, marked so, and the line says the file does not mark which deals", () => {
    const { fromInput } = parity("card-theirs");
    expect(fromInput).toHaveLength(1);
    expect(fromInput[0]!.getAttribute("data-ptr")).toBe("input:/sample");
    const line = fromInput[0]!.closest('[data-history="sample"]')!;
    expect(line.textContent).toContain("The signed file does not mark which.");
  });
});

describe("the card's headline and tile wording carries no digit of its own (#2422)", () => {
  it("every count in a template is a {placeholder}, so a one-deal card is checked like the rest", () => {
    const pack = JSON.parse(
      readFileSync(join(here, "../src/wording/history-view.en.json"), "utf8"),
    ) as { strings?: Record<string, string> } & Record<string, unknown>;
    const strings = (pack.strings ?? pack) as Record<string, string>;
    for (const [k, v] of Object.entries(strings)) {
      // The limited-history words name the viewer's own threshold, a constant and not a count.
      if (
        !/^card\.(headline|counts)\./u.test(k) ||
        k === "card.headline.limited" ||
        typeof v !== "string"
      )
        continue;
      expect(v.replace(/\{[a-z0-9_]+\}/gu, ""), k).not.toMatch(/\d/u);
    }
  });
});
