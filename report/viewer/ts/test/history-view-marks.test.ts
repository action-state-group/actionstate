// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History drawer's pack words carry their key (capsule-viewer#533, 2a):
// the keys are on the page, a mark character in model text is plain text, and
// the footer sentence keeps its key after the times are put in the reader's zone.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { MK, expandMarked, stripMarks } from "../src/history-marks.js";
import {
  historyViewDocument,
  historyViewHtml,
  renderHistoryView,
} from "../src/history-view.js";
import { unmarkHtml } from "./helpers/unmark-html.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const named = (name: string): Json =>
  JSON.parse(JSON.stringify(cases[name])) as Json;

const page = (html: string): Element => {
  const d = document.createElement("div");
  d.innerHTML = html;
  return d;
};

describe("pack-word keys", () => {
  it("every pack word is a data element with its key, and no mark leaks", () => {
    const html = historyViewHtml(named("card-yours"));
    const words = page(html).querySelectorAll('data[data-src="pack"]');
    expect(words.length).toBeGreaterThan(10);
    for (const w of words) expect(w.getAttribute("data-key")).toMatch(/^\S+$/u);
    expect(html).not.toMatch(/[﷐-﷛]/u);
  });

  it("a placeholder carries its name", () => {
    const html = historyViewHtml(named("card-yours"));
    expect(page(html).querySelectorAll("data[data-ph]").length).toBeGreaterThan(
      0,
    );
  });

  it("the page without its marks has no mark element", () => {
    const html = historyViewDocument(named("card-yours"));
    expect(unmarkHtml(html)).not.toContain("<data");
  });
});

describe("mark characters in model text", () => {
  // The bare noncharacters, and a forged mark without this run's nonce.
  const hostile = `A\ufdd1B\ufdd0x"><img src=x onerror=1>\ufdd2\ufdd1\ufddb`;
  it("a holder name that holds mark characters is drawn as that text, never as marks", () => {
    const input = named("card-theirs");
    (input["holder"] as Json)["name"] = hostile;
    const html = historyViewHtml(input);
    const root = page(html);
    expect(root.querySelector("img")).toBeNull();
    expect(root.textContent).toContain(hostile);
    expect(html).not.toContain("<img");
  });

  it("a name that is cut to 40 characters mid-run of mark characters is kept as it is", () => {
    const input = named("card-theirs");
    (input["holder"] as Json)["name"] = `x${hostile}`.slice(0, 40);
    expect(page(historyViewHtml(input)).textContent).toContain(
      `x${hostile}`.slice(0, 40),
    );
  });

  it("a string without this run's marks expands to itself; a forged mark is text", () => {
    expect(expandMarked(hostile)).toEqual([hostile]);
    expect(stripMarks(hostile)).toBe(hostile);
    const forged = `\ufdd0key\ufdd1body\ufdd2`;
    expect(expandMarked(forged)).toEqual([forged]);
    expect(expandMarked(`${MK.word}k${MK.sep}body${MK.wordEnd}`)).toHaveLength(
      1,
    );
  });
});

describe("malformed marks of this run", () => {
  it("never put a mark or the nonce into a node", () => {
    for (const bad of [
      `${MK.word}key${MK.wordEnd}`,
      `${MK.word}key`,
      `${MK.ph}n${MK.phEnd}`,
      `${MK.val}a${MK.valEnd}`,
      `${MK.list},${MK.listEnd}`,
    ]) {
      const json = JSON.stringify(expandMarked(bad));
      expect(json).not.toMatch(/[\ufdd0-\ufdda]/u);
      expect(json).not.toContain(MK.sep.slice(1));
    }
  });
});

describe("the footer keeps its key in the reader's zone", () => {
  it("renders card.footer.local as a pack word after localTimes", () => {
    const container = document.createElement("div");
    expect(
      renderHistoryView(named("card-yours"), container, undefined, {
        localTime: true,
      }),
    ).toBe(true);
    const word = container.querySelector(
      '[data-history="times"] data[data-src="pack"]',
    );
    expect(word?.getAttribute("data-key")).toBe("card.footer.local");
    expect(word?.textContent).toBe("Times are in your time zone.");
  });
});
