// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// #2449: H9 (the card's all-deal tallies of how deals were recorded, remedied and sized), the page-side labels
// (Sherlock 1), the "Limited history" label for a page that marks sample deals (Sherlock 2) and H7 (the status line).
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { STATUS_LINE_CLASSES, STATUS_LINE_TITLE } from "../src/core-strip.js";
import { bandRange, historyViewHtml } from "../src/history-view.js";
import { deriveHistory } from "./helpers/history-adapter.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(x: T): T => JSON.parse(JSON.stringify(x)) as T;

function at(doc: unknown, pointer: string): unknown {
  let v: unknown = doc;
  for (const raw of pointer.split("/").slice(1)) {
    if (v === null || typeof v !== "object") return undefined;
    v = (v as Record<string, unknown>)[
      raw.replace(/~1/gu, "/").replace(/~0/gu, "~")
    ];
  }
  return v;
}

const render = (input: Json): HTMLElement => {
  const dom = document.createElement("div");
  dom.innerHTML = historyViewHtml(input);
  return dom;
};
/** The case with its card edited by `edit`. */
function withCard(name: string, edit: (card: Json) => void): Json {
  const input = clone(cases[name]!);
  const machine = input["machine"] as { text: string };
  const doc = JSON.parse(machine.text) as Json;
  const records = doc["records"] as Json[];
  const cid = records[0]!["capsule_id"] as string;
  const card = ((doc["disclosures"] as Json)[cid] as Json)[
    "agent_input"
  ] as Json;
  edit(card);
  machine.text = JSON.stringify(doc);
  (input["machine"] as { verify: Json }).verify["bundle_digest"] = createHash(
    "sha256",
  )
    .update(machine.text, "utf8")
    .digest("hex");
  return input;
}

describe("H9: the card's own tallies, each beside its own total", () => {
  it("card-theirs draws corroboration, remedy and the size bands, every number reproduced from the download", () => {
    const input = cases["card-theirs"]!;
    const dom = render(input);
    const download = JSON.parse(
      (input["machine"] as { text: string }).text,
    ) as unknown;
    for (const key of ["happened", "remedy", "bands", "bands-head"])
      expect(dom.querySelector(`[data-history="${key}"]`), key).not.toBeNull();
    // Every marked value in the three blocks recomputes from the saved file.
    const marks = [
      ...dom.querySelectorAll(
        '[data-history="happened"] data[data-ptr], [data-history="remedy"] data[data-ptr], [data-history="bands"] data[data-ptr], [data-history="band-unpriced"] data[data-ptr]',
      ),
    ];
    expect(marks.length).toBeGreaterThan(20);
    for (const d of marks) {
      const ptr = d.getAttribute("data-ptr") ?? "";
      expect(ptr, d.outerHTML).toMatch(/^card:\//u);
      // A dollar band's range is written from its decade and its currency.
      const values = ptr
        .split(" ")
        .map((one) => at(download, one.slice("card:".length)));
      const how = d.getAttribute("data-derive") ?? "";
      const said =
        how === "grouped" || how === "decade" || how === "text"
          ? deriveHistory(how, values)
          : undefined;
      expect(said, `${ptr} via ${how}`).toBe(d.textContent);
    }
    // Each denominator points at its own tally, and the unpriced row is beside the card's counted total.
    const ptrs = (sel: string): string[] =>
      [...dom.querySelectorAll(`${sel} data[data-ptr]`)].map((d) =>
        (d.getAttribute("data-ptr") ?? "").replace(/^.*agent_input/u, ""),
      );
    expect(ptrs('[data-history="remedy"]')).toEqual([
      "/remedied/of",
      "/remedied/count",
      "/remedied/of",
      "/not_honoured/count",
      "/not_honoured/of",
    ]);
    expect(ptrs('[data-history="band-unpriced"]')).toContain("/unpriced/of");
    expect(ptrs('[data-history="band-unpriced"]')).toContain("/outcomes/of");
    expect(dom.querySelector('[data-history="happened"]')!.textContent).toBe(
      "How the counted deals were recorded in the signed file: stamped by both sides 4 of 11, receipt only 4 of 11, neither stamped nor receipted 3 of 11.",
    );
    expect(dom.querySelector('[data-history="remedy"]')!.textContent).toBe(
      "Of the 5 deals that didn't go as agreed: remedied 1 of 5, remedy ruled and not honoured 1 of 5.",
    );
    // Each currency on its own row, the unpriced deals apart from the bands, no merged total.
    const rows = [...dom.querySelectorAll('[data-history="bands"] li')];
    expect(rows).toHaveLength(7);
    expect(rows[0]!.textContent).toContain(
      "BTC, 0.0000001 to under 0.000001 units.",
    );
    expect(rows.at(-1)!.getAttribute("data-history")).toBe("band-unpriced");
    // Dollar bands carry the sign and name no currency apart (#1783).
    const usd = rows.map((r) => r.textContent!).filter((t) => t.includes("$"));
    expect(usd.length).toBeGreaterThan(0);
    for (const t of usd)
      expect(t).toMatch(/^\$[\d,.]+ to under \$[\d,.]+\. Deals: /);
    expect(rows.at(-1)!.textContent).toContain("No recorded amount");
  });

  it("a sample marked page draws the same tallies: they are the whole card's", () => {
    const a = render(cases["card-theirs"]!);
    const noSample = clone(cases["card-theirs"]!);
    delete noSample["sample"];
    delete noSample["sample_outcomes"];
    const b = render(noSample);
    const text = (d: HTMLElement): string =>
      d.querySelector('[data-history="bands"]')!.textContent ?? "";
    expect(text(a)).toBe(text(b));
  });

  it("a tally that is absent, or does not agree with the card's outcomes, is not drawn", () => {
    const base = (name: string, edit: (c: Json) => void): HTMLElement =>
      render(withCard(name, edit));
    // absent
    const gone = base("card-theirs", (c) => {
      delete c["happened"];
      delete c["remedied"];
      delete c["not_honoured"];
      delete c["bands"];
    });
    for (const key of ["happened", "remedy", "bands"])
      expect(gone.querySelector(`[data-history="${key}"]`), key).toBeNull();
    // the happened total is not the outcomes total
    const bad = base("card-theirs", (c) => {
      (c["happened"] as Json)["of"] = 12;
    });
    expect(bad.querySelector('[data-history="happened"]')).toBeNull();
    // the remedy's denominator is the did_not_hold count, not the deal total
    const bad2 = base("card-theirs", (c) => {
      (c["remedied"] as Json)["of"] = 11;
      (c["not_honoured"] as Json)["of"] = 11;
    });
    expect(bad2.querySelector('[data-history="remedy"]')).toBeNull();
    // bands that do not sum to the counted deals draw no band rows at all
    const bad3 = base("card-theirs", (c) => {
      ((c["bands"] as Json[])[0] as Json)["of"] = 2;
      ((c["bands"] as Json[])[0] as Json)["did_not_hold"] = 2;
    });
    expect(bad3.querySelector('[data-history="bands"]')).toBeNull();
    // #2449 review: remedied and not honoured together cannot exceed the deals that did not hold
    const bad5 = base("card-theirs", (c) => {
      (c["remedied"] as Json)["count"] = 4;
      (c["not_honoured"] as Json)["count"] = 4;
    });
    expect(bad5.querySelector('[data-history="remedy"]')).toBeNull();
    // a band whose outcomes contradict the card's, with the combined total unchanged
    const bad6 = base("card-theirs", (c) => {
      const b = (c["bands"] as Json[])[0] as Json;
      b["did_not_hold"] = 0;
      b["held"] = 1;
    });
    expect(bad6.querySelector('[data-history="bands"]')).toBeNull();
    expect(bad6.querySelector('[data-history="band-unpriced"]')).toBeNull();
    // a currency that is not an asset code is never drawn
    const bad4 = base("card-theirs", (c) => {
      ((c["bands"] as Json[])[0] as Json)["currency"] = "<b>x</b>";
    });
    expect(bad4.querySelector('[data-history="bands"]')).toBeNull();
    expect(bad4.innerHTML).not.toContain("<b>x</b>");
  });
});

describe("Sherlock 1: page-side values say they are the page's own record", () => {
  it("the partial stamp steps and the Checks summary carry the label", () => {
    const dom = render(cases["card-yours-partial-stamps"]!);
    expect(dom.textContent).toContain(
      "Time-stamped through step 2 of 4 (from this page's own record)",
    );
    expect(dom.querySelector('[data-history="ran"]')!.textContent).toMatch(
      /not checked here \(from this page's own record\)$/u,
    );
  });
});

describe("Sherlock 2: a page that marks sample deals says Limited history, with no new number", () => {
  it("the label shows with a split, with a bare count, and not without a sample", () => {
    const stamp = (input: Json): string | undefined =>
      render(input).querySelector('[data-stamp="sample"]')?.textContent ??
      undefined;
    expect(stamp(cases["card-theirs"]!)).toBe(
      "Includes sample data · Limited history",
    );
    expect(stamp(cases["card-theirs-sample-unsplit"]!)).toBe(
      "Includes sample data · Limited history",
    );
    const none = clone(cases["card-theirs"]!);
    delete none["sample"];
    delete none["sample_outcomes"];
    expect(stamp(none)).toBeUndefined();
  });
});

describe("H7: signature, witness and countersignature are the compact evidence-status line's rows", () => {
  it("the card page draws them under the line's title and classes, one state word each", () => {
    const dom = render(cases["card-theirs"]!);
    const line = dom.querySelector('[data-history="status-line"]')!;
    // One line, not two: the card uses core-strip's title and class names, so a change there fails here.
    expect(line.className).toContain(STATUS_LINE_CLASSES.line);
    expect(line.querySelector(".cv-pill")!.textContent).toBe(STATUS_LINE_TITLE);
    expect(line.querySelector(`.${STATUS_LINE_CLASSES.items}`)).not.toBeNull();
    expect(line.querySelector(".cv-status-items")).not.toBeNull();
    const items = [...line.querySelectorAll("[data-badge]")];
    expect(items.map((i) => i.getAttribute("data-badge"))).toEqual([
      "signed",
      "witnessed",
      "countersigned",
    ]);
  });

  it("each row says what is missing in words, and a failed card draws no rows", () => {
    const words = (name: string): string[] =>
      [...render(cases[name]!).querySelectorAll("[data-badge]")].map(
        (i) => i.textContent ?? "",
      );
    expect(words("card-theirs")).toEqual([
      "Both sides signed ○ Not checked here",
      "Witnessed ◐ Reported",
      "Countersigned ○ No countersignature in this card",
    ]);
    expect(words("card-theirs-v1-unwitnessed")[1]).toBe(
      "Witnessed ○ Not checked here",
    );
    expect(words("card-theirs-failed")).toEqual([]);
    expect(
      render(cases["card-theirs-failed"]!).querySelector(
        '[data-history="status-line"]',
      ),
    ).toBeNull();
  });
});

describe("a band's range in words (#1783)", () => {
  it("writes dollars with the sign, cents below a dollar, and another currency in units", () => {
    expect(bandRange(1, "USD")).toBe("$10 to under $100");
    expect(bandRange(3, "USD")).toBe("$1,000 to under $10,000");
    expect(bandRange(-1, "USD")).toBe("$0.10 to under $1");
    expect(bandRange(-2, "USD")).toBe("$0.01 to under $0.10");
    expect(bandRange(1, "EUR")).toBe("10 to under 100 units");
    expect(bandRange(null, "USD")).toBe("a zero amount");
  });
});
