// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The owner's History page against Steven's v5 mock (capsule-viewer#692): the seller card, the Disputes open tile, the
// other side's statement on a row, the link to a card to share, and the trust counts of a check the builder ran and
// named. Each member is optional: without it the page draws exactly what it drew before.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { buildHistoryView, historyViewHtml } from "../src/history-view.js";
import { unmarkHtml } from "./helpers/unmark-html.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
const v5 = (): Json => clone(cases["owner-deals-v5"] as Json);
const old = (): Json => clone(cases["owner-deals-run"] as Json);
const rowsOf = (input: Json): Json[] => input["rows"] as Json[];
const checksOf = (input: Json): Json[] => input["checks"] as Json[];

const pageOf = (input: Json): HTMLElement => {
  const div = document.createElement("div");
  div.innerHTML = unmarkHtml(historyViewHtml(input));
  return div;
};
// Tags count as a space, so blocks read as a person sees them.
const textOf = (el: Element | null | undefined): string =>
  (el?.innerHTML ?? "")
    .replace(/<[^>]*>/gu, " ")
    .replace(/\s+/gu, " ")
    .trim();
const trustText = (page: HTMLElement): string =>
  textOf(page.querySelector('[data-section="trust"]'));

describe("the owner page against the v5 mock (#692)", () => {
  it("draws the seller card, the Disputes open tile, the other side's line and the share button", () => {
    const page = pageOf(v5());
    expect(textOf(page.querySelector('[data-history="seller"]'))).toBe(
      "Kestrel Print (you) kestrel.ard-demo.test · demo site, nothing proves who runs it",
    );
    const tiles = [...page.querySelectorAll("[data-tile]")].map((t) =>
      t.getAttribute("data-tile"),
    );
    expect(tiles).toEqual(["deals", "ruled", "disputes"]);
    expect(textOf(page.querySelector('[data-tile="disputes"]'))).toBe(
      "Disputes open 0 1 decided",
    );
    const side = page.querySelector("[data-other-side]");
    expect(textOf(side)).toBe("Buyer's side: not met");
    // the deal's tier, from its value band alone, with the band in the tip
    const tier = page.querySelector(".cvh-tier");
    expect(textOf(tier)).toBe("1 sat tier");
    expect(tier?.getAttribute("title")).toBe(
      "The price was at least 1 sat and under 10 sat. The card shows the tier, not the price.",
    );
    expect(side?.getAttribute("data-other-side")).toBe("not_met");
    const share = page.querySelector('[data-history="share"] a');
    expect(textOf(share)).toBe("Make a card you can share");
    expect(share?.getAttribute("href")).toBe("kestrel-card.html");
    expect(textOf(page.querySelector('[data-history="share"] p'))).toBe(
      "A separate copy with no names, items or prices. Don't send this page.",
    );
    // the seller line sits just above the outcome card, small (the v3 target has no such block; #692 keeps it)
    expect(
      page
        .querySelector('[data-history="hero"]')
        ?.previousElementSibling?.getAttribute("data-history"),
    ).toBe("seller");
  });

  it("says Seller's side when the holder bought, and names no side without the member", () => {
    const input = v5();
    rowsOf(input)[0]!["other_side"] = {
      side: "seller",
      result: "met",
      record: rowsOf(input)[0]!["record"],
    };
    expect(textOf(pageOf(input).querySelector("[data-other-side]"))).toBe(
      "Seller's side: met",
    );
    delete rowsOf(input)[0]!["other_side"];
    const page = pageOf(input);
    expect(page.querySelector("[data-other-side]")).toBeNull();
    expect(page.textContent).not.toContain("Buyer's side");
    expect(page.textContent).not.toContain("Seller's side");
  });

  it("draws the tier of each currency from its value band, and no tier without one", () => {
    const words = (currency: string, decade: number): string => {
      const input = v5();
      rowsOf(input)[0]!["value_band"] = { currency, decade };
      return textOf(pageOf(input).querySelector(".cvh-tier"));
    };
    expect(words("BTC", -8)).toBe("1 sat tier");
    expect(words("BTC", -5)).toBe("1,000 sat tier");
    expect(words("BTC", -9)).toBe("100 msat tier");
    expect(words("USD", 1)).toBe("$10 tier");
    expect(words("USD", -2)).toBe("$0.01 tier");
    expect(words("EUR", 3)).toBe("1,000 EUR tier");
    const input = v5();
    delete rowsOf(input)[0]!["value_band"];
    expect(pageOf(input).querySelector(".cvh-tier")).toBeNull();
  });

  it("draws the other side's line only for a record this book holds", () => {
    const input = v5();
    (rowsOf(input)[0]!["other_side"] as Json)["record"] = "not-a-record";
    expect(pageOf(input).querySelector("[data-other-side]")).toBeNull();
  });

  it("draws a site without a demo flag as the site and the nothing-proves line", () => {
    const input = v5();
    delete (input["holder"] as Json)["demo"];
    expect(textOf(pageOf(input).querySelector('[data-history="seller"]'))).toBe(
      "Kestrel Print (you) kestrel.ard-demo.test · nothing proves who runs it",
    );
  });

  it("draws an explicit zero as a tile and no members as no seller card, tile, button or line", () => {
    const input = v5();
    input["disputes"] = { open: 0, decided: 0 };
    expect(
      textOf(
        pageOf(input).querySelector('[data-history="disputes-taken-in-only"]'),
      ),
    ).toBe(
      "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show.",
    );
    expect(textOf(pageOf(input).querySelector('[data-tile="disputes"]'))).toBe(
      "Disputes open 0 0 decided",
    );
    const plain = pageOf(old());
    for (const sel of [
      '[data-history="seller"]',
      '[data-tile="disputes"]',
      '[data-history="share"]',
      "[data-other-side]",
    ])
      expect(plain.querySelector(sel), sel).toBeNull();
  });

  it("refuses a script or data link, and draws an http(s) link", () => {
    for (const href of ["javascript:alert(1)", "data:text/html,x", "a b"]) {
      const input = v5();
      input["share"] = { href };
      expect(buildHistoryView(input).ok, href).toBe(false);
    }
    const input = v5();
    input["share"] = { href: "https://example.test/card.html" };
    expect(
      pageOf(input)
        .querySelector('[data-history="share"] a')
        ?.getAttribute("href"),
    ).toBe("https://example.test/card.html");
  });

  it("refuses every new member off the owner's own page", () => {
    const input = v5();
    input["reader"] = "recipient";
    input["audience"] = { kind: "shared", for: "Ada" };
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
    if (!built.ok)
      for (const m of [
        "holder.site",
        "disputes",
        "share",
        "rows[0].other_side",
        "checks[0].by",
      ])
        expect(built.reasons.join("\n"), m).toContain(`input.${m}:`);
  });
});

describe("the trust counts of a check the builder ran and named (#692)", () => {
  it("counts the named checks as passed, says who ran them, and does not say it could not check", () => {
    const page = pageOf(v5());
    expect(textOf(page.querySelector(".cvh-tally"))).toBe(
      "✓ 2 passed, by your verifier · 1 not checked · 0 failed",
    );
    const trust = trustText(page);
    // Who checked and when is said once (the legend and the footer), not on each row (Sherlock2, #713 step 8b).
    expect(trust).not.toContain("checked by your");
    expect(trust).toContain("checked by this page or your verifier");
    expect(trust).toContain("These checks cover the records as of");
    const closing = textOf(page.querySelector('[data-history="closing"]'));
    expect(closing).toContain(
      "The page shows its answer; it did not re-check by itself.",
    );
    expect(closing).not.toContain("could not check");
    expect(trust).not.toContain("of this page's checks");
    const rows = [...page.querySelectorAll("[data-trust-row]")].map((r) => [
      r.getAttribute("data-trust-row"),
      r.getAttribute("data-state"),
      r.getAttribute("data-by"),
    ]);
    expect(rows).toContainEqual(["signed", "passed", "capsulectl"]);
    expect(rows).toContainEqual(["witnessed", "passed", "capsulectl"]);
    // the badges read the same state as the rows
    expect(
      [...page.querySelectorAll("[data-badge]")].map((b) => [
        b.getAttribute("data-badge"),
        b.getAttribute("data-state"),
      ]),
    ).toEqual([
      ["signed", "passed"],
      ["witnessed", "passed"],
      ["countersigned", "not-checked"],
    ]);
  });

  it("says who checked once and no row repeats it, a generic check included", () => {
    const input = v5();
    checksOf(input).push({
      id: "artifact_digest",
      status: "pass",
      by: "capsulectl",
      at: "2026-11-30T02:31:00Z",
    });
    const page = pageOf(input);
    const row = page.querySelector('[data-trust-row="artifact_digest"]');
    expect(textOf(row)).not.toContain("checked by");
    expect(row?.getAttribute("data-by")).toBe("capsulectl");
  });

  it("a failed page still says who ran each passed, named check, as a page with no failure does (#793)", () => {
    const input = v5();
    checksOf(input).push({ id: "artifact_digest", status: "fail" });
    const page = pageOf(input);
    const rowOf = (id: string) =>
      page.querySelector(`[data-trust-row="${id}"]`);
    // the failed verdict and the failed check stay
    expect(
      page.querySelector('[data-history="verdict"], [data-verdict]'),
    ).not.toBeNull();
    expect(page.querySelector('[data-verdict="failed"]')).not.toBeNull();
    expect(rowOf("artifact_digest")?.getAttribute("data-state")).toBe("failed");
    // each passed, named check keeps its program and time
    for (const id of ["both_sides_signed", "witness"]) {
      expect(rowOf(id)?.getAttribute("data-state")).toBe("passed");
      expect(rowOf(id)?.getAttribute("data-by")).toBe("capsulectl");
      expect(textOf(rowOf(id))).toContain(
        "checked by your capsulectl at Nov 30, 2026, 02:30 UTC",
      );
    }
    // the failed check names no runner of its own, so nothing is invented for it
    expect(textOf(rowOf("artifact_digest"))).not.toContain("checked by");
    // the page claims no browser check, and the named list is exactly the passed, named checks
    expect(page.querySelector('[data-checks="page"]')).toBeNull();
    expect(
      [...page.querySelectorAll('[data-checks="named"] [data-check]')].map(
        (e) => e.getAttribute("data-check"),
      ),
    ).toEqual(["both_sides_signed", "witness"]);
    // the failed page keeps its own layout: no deals count line, no closing line
    expect(page.querySelector(".cvh-tally")).toBeNull();
    expect(page.querySelector('[data-history="closing"]')).toBeNull();
  });

  it("a failed page keeps an unnamed pass reported and names a failed check's runner when it has one (#793)", () => {
    const input = v5();
    checksOf(input).push({ id: "artifact_digest", status: "fail" });
    checksOf(input).push({
      id: "consistency",
      status: "pass",
    });
    checksOf(input).push({
      id: "checkpoint_chain",
      status: "fail",
      by: "othertool",
      at: "2026-11-29T20:15:00Z",
    });
    const page = pageOf(input);
    const rowOf = (id: string) =>
      page.querySelector(`[data-trust-row="${id}"]`);
    expect(rowOf("consistency")?.getAttribute("data-state")).toBe("reported");
    expect(textOf(rowOf("consistency"))).not.toContain("checked by");
    expect(rowOf("checkpoint_chain")?.getAttribute("data-state")).toBe(
      "failed",
    );
    expect(textOf(rowOf("checkpoint_chain"))).toContain(
      "checked by your othertool at Nov 29, 2026, 20:15 UTC",
    );
  });

  it("refuses other_side on a sample deal, which would draw none", () => {
    const input = v5();
    const sample = rowsOf(input).find((r) => r["sample"] === true)!;
    sample["other_side"] = { side: "buyer", result: "met", record: "abc" };
    expect(buildHistoryView(input).ok).toBe(false);
  });

  it("refuses a value band alone on a page whose rows name no result and no sample", () => {
    const input = old();
    for (const r of rowsOf(input)) {
      delete r["result"];
      delete r["sample"];
    }
    const row = rowsOf(input)[0]!;
    delete row["amount"];
    delete row["amount_is_floor"];
    row["value_band"] = { currency: "BTC", decade: -8 };
    expect(buildHistoryView(input).ok).toBe(false);
  });

  it("refuses who ran a check that did not run, and accepts it beside a failed one", () => {
    const failed = v5();
    checksOf(failed).push({
      id: "artifact_digest",
      status: "fail",
      by: "capsulectl",
      at: "2026-11-30T02:31:00Z",
    });
    expect(buildHistoryView(failed).ok).toBe(true);
    for (const status of ["not_run"]) {
      const input = v5();
      checksOf(input).push({
        id: "artifact_digest",
        status,
        by: "capsulectl",
        at: "2026-11-30T02:31:00Z",
      });
      expect(buildHistoryView(input).ok, status).toBe(false);
    }
  });

  it("refuses the new members on a page that would not draw them", () => {
    const picked = v5();
    picked["picked"] = true;
    expect(buildHistoryView(picked).ok).toBe(false);
    const plain = v5();
    for (const r of rowsOf(plain)) {
      delete r["result"];
      delete r["sample"];
      delete r["other_side"];
    }
    const built = buildHistoryView(plain);
    expect(built.ok).toBe(false);
    for (const bad of ['a"b', "a<b", "a>b"]) {
      const input = v5();
      checksOf(input)[0]!["by"] = bad;
      expect(buildHistoryView(input).ok, bad).toBe(false);
    }
  });

  it("a pass that names nobody stays reported and counts as not checked, as before", () => {
    const input = v5();
    for (const c of checksOf(input)) {
      delete c["by"];
      delete c["at"];
    }
    const page = pageOf(input);
    expect(textOf(page.querySelector(".cvh-tally"))).toBe(
      "0 of this page's checks passed · 3 not checked here · 0 failed",
    );
    expect(trustText(page)).not.toContain("checked by your verifier");
  });

  it("counts only the checks that name who ran them", () => {
    const input = v5();
    delete checksOf(input)[1]!["by"];
    delete checksOf(input)[1]!["at"];
    const page = pageOf(input);
    expect(textOf(page.querySelector(".cvh-tally"))).toBe(
      "✓ 1 passed, by your verifier · 2 not checked · 0 failed",
    );
  });

  it("a check that failed is failed, never passed", () => {
    const input = v5();
    checksOf(input)[1]!["status"] = "fail";
    delete checksOf(input)[1]!["by"];
    delete checksOf(input)[1]!["at"];
    const page = pageOf(input);
    expect(
      page
        .querySelector(
          '[data-trust-row="witness"], [data-trust-row="witnessed"]',
        )
        ?.getAttribute("data-state"),
    ).toBe("failed");
  });

  it("names a check's runner and time together, or refuses", () => {
    for (const drop of ["by", "at"]) {
      const input = v5();
      delete checksOf(input)[0]![drop];
      expect(buildHistoryView(input).ok, drop).toBe(false);
    }
    const input = v5();
    checksOf(input)[0]!["by"] = "";
    expect(buildHistoryView(input).ok).toBe(false);
  });

  it("reads the same on the static page and the scripted page: neither ran the check", () => {
    const input = v5();
    const html = unmarkHtml(historyViewHtml(input));
    expect(html).toContain("2 passed");
    expect(html).not.toContain('data-checks="page"');
  });
});

// The class of defect rounds 1, 2, 4 and 5 of the review kept finding one member at a time: a member accepted and then
// not drawn. Each new member is tried alone, in each place the page would not draw it, and must be refused there.
describe("no new member is accepted where the page would not draw it (#692)", () => {
  const MEMBERS: readonly [string, (x: Json) => void][] = [
    ["holder.site", (x) => ((x["holder"] as Json)["site"] = "a.test")],
    ["disputes", (x) => (x["disputes"] = { open: 0, decided: 1 })],
    ["share", (x) => (x["share"] = { href: "card.html" })],
    [
      "rows[].value_band",
      (x) => {
        const row = rowsOf(x)[0]!;
        delete row["amount"];
        delete row["amount_is_floor"];
        row["value_band"] = { currency: "BTC", decade: -8 };
      },
    ],
    [
      "rows[].other_side",
      (x) =>
        (rowsOf(x)[0]!["other_side"] = {
          side: "buyer",
          result: "not_met",
          record: rowsOf(x)[0]!["record"],
        }),
    ],
    [
      "checks[].by",
      (x) => {
        checksOf(x)[0]!["by"] = "capsulectl";
        checksOf(x)[0]!["at"] = "2026-11-30T02:30:05Z";
      },
    ],
  ];
  const PLACES: readonly [string, (x: Json) => void][] = [
    [
      "rows that name no result and no sample",
      (x) => {
        for (const r of rowsOf(x)) {
          delete r["result"];
          delete r["sample"];
        }
      },
    ],
    [
      "a picked selection",
      (x) => {
        for (const r of rowsOf(x)) {
          delete r["result"];
          delete r["sample"];
        }
        x["picked"] = true;
      },
    ],
    [
      "a page for someone else",
      (x) => {
        x["reader"] = "recipient";
        x["audience"] = { kind: "shared", for: "Ada" };
      },
    ],
  ];
  for (const [member, add] of MEMBERS)
    for (const [place, move] of PLACES)
      it(`${member} is refused on ${place}`, () => {
        const input = old();
        move(input);
        add(input);
        expect(buildHistoryView(input).ok).toBe(false);
      });
  for (const [member, add] of MEMBERS)
    it(`${member} alone is drawn on the owner's page`, () => {
      const input = old();
      add(input);
      expect(buildHistoryView(input).ok).toBe(true);
    });
});

describe("the Checks strip is one tally with no tick on a zero (#825 item 1)", () => {
  const owner = Object.keys(cases).filter((n) => n.startsWith("owner-deals"));
  it("covers the owner pages", () => expect(owner.length).toBeGreaterThan(0));
  for (const name of owner)
    it(`${name}: one tally, no ✓ on a zero, "No countersignature" outside the count`, () => {
      const page = pageOf(clone(cases[name] as Json));
      expect(textOf(page)).not.toMatch(/✓\s*0\b/u);
      const tallies = page.querySelectorAll('[data-history="tally"]');
      // A page the builder gave no checks draws no strip at all.
      if (tallies.length === 0) return;
      expect(tallies).toHaveLength(1);
      const tally = textOf(tallies[0]);
      expect(tally).not.toMatch(/✓\s*0\b/u);
      expect(tally).not.toMatch(/countersign/iu);
      // The strip is drawn, not hidden, and no second "passed" count stands beside it.
      expect(tallies[0]?.className).toContain("cvh-ran");
      expect(
        trustText(page).match(/\d+ (of this page's checks )?passed\b/gu),
      ).toHaveLength(1);
      const facts = page.querySelectorAll('[data-history="count-fact"]');
      expect(facts).toHaveLength(0);
    });
  it("says the zero as the ruling words it", () => {
    const input = v5();
    for (const c of checksOf(input)) {
      delete c["by"];
      delete c["at"];
    }
    const page = pageOf(input);
    expect(textOf(page.querySelector(".cvh-tally"))).toBe(
      "0 of this page's checks passed · 3 not checked here · 0 failed",
    );
  });
});

describe("About this file states coverage and producer when the input gives them (#1350)", () => {
  const about = (page: HTMLElement): string =>
    textOf(page.querySelector("[data-technical-details]"));
  it("draws both, and says they are not stated otherwise", () => {
    const given = v5();
    given["coverage"] = "holder_selected";
    given["producer"] = "capsulectl 0.1.7";
    const text = about(pageOf(given));
    expect(text).toContain("Records the holder selected");
    expect(text).toContain("capsulectl 0.1.7");
    expect(about(pageOf(v5()))).toContain("Not stated by this file");
    expect(about(pageOf(v5()))).not.toContain("Records the holder selected");
  });
});

describe("a deal row opens its receipt only when the input names one (#685)", () => {
  it("links the named file and leaves other rows plain", () => {
    const input = v5();
    rowsOf(input)[0]!["receipt"] = "receipt-1.html";
    const links = pageOf(input).querySelectorAll(
      '.cvh-deal a[data-history="receipt"]',
    );
    expect([...links].map((a) => a.getAttribute("href"))).toEqual([
      "receipt-1.html",
    ]);
  });
  it("refuses anything but a plain .html file name", () => {
    const input = v5();
    rowsOf(input)[0]!["receipt"] = "javascript:alert(1)";
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
  });
});

// A narrow stamp wraps its state and count. The dot stays with the state, so the second line never starts with it
// (actionstate#2816).
describe("a stamp's state and count never break before the dot", () => {
  it("holds the dot with the state word", () => {
    const lines = [...pageOf(v5()).querySelectorAll(".cvh-stamp-state")]
      .map((e) => e.textContent ?? "")
      .filter((t) => t.includes("·"));
    expect(lines.length).toBeGreaterThan(0);
    for (const line of lines) expect(line).not.toMatch(/[ \n]·/u);
  });
});
