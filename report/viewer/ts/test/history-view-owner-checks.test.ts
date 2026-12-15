// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#790 (Steven, 2026-12-01): on the holder's own History page a check the holder's own capsulectl ran
// counts as passed and names who ran it; "none" is a fact beside the count, not a check; the one count above the rows
// is the tally's, so "This page ran 0 of 4 checks" is gone. A card someone else sent keeps counts only.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { historyViewHtml } from "../src/history-view.js";
import { unmarkHtml } from "./helpers/unmark-html.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
const checksOf = (input: Json): Json[] => input["checks"] as Json[];
const rowsOf = (input: Json): Json[] => input["rows"] as Json[];
const pageOf = (input: Json): HTMLElement => {
  const div = document.createElement("div");
  div.innerHTML = unmarkHtml(historyViewHtml(input));
  return div;
};
const textOf = (el: Element | null | undefined): string =>
  (el?.innerHTML ?? "")
    .replace(/<[^>]*>/gu, " ")
    .replace(/\s+/gu, " ")
    .trim();

/** Steven's 14:51 run once the builder names who ran every check (evidencebook-skills#713): 3 checks passed, not countersigned. */
const stevens = (): Json => {
  const input = clone(cases["owner-deals-v5"] as Json);
  const at = "2026-11-30T02:30:05Z";
  for (const c of checksOf(input)) {
    if (c["id"] === "deal_report")
      Object.assign(c, { status: "pass", by: "capsulectl", at });
  }
  return input;
};

describe("an owner page counts what its own capsulectl checked (#790)", () => {
  it("reads one tally, 3 of 3 passed, with No countersignature beside it as a fact, and says who checked and when once, not on each row (Sherlock2, #713 step 8b, #825)", () => {
    const page = pageOf(stevens());
    expect(textOf(page.querySelector('[data-history="tally"]'))).toBe(
      "✓ 3 passed, by your verifier · 0 failed",
    );
    // Said once, on the countersigned row, titled "Countersigned" (Sherlock2, #877 item 3, ops u388); no bare fact line.
    expect(page.querySelector('[data-history="count-fact"]')).toBeNull();
    const none = page.querySelector('[data-trust-row="countersigned"]')!;
    expect(textOf(none.querySelector(".cvh-trust-title"))).toBe(
      "Countersigned",
    );
    expect(textOf(none.querySelector(".cvh-trust-sub"))).toBe(
      "No countersignature",
    );
    expect(
      (page.textContent ?? "").match(/No countersignature/gu),
    ).toHaveLength(1);
    expect(page.querySelector('[data-history="count"]')).toBeNull();
    expect(page.textContent).not.toContain("This page ran");
    const rows = [...page.querySelectorAll(".cvh-trust-rows > li")].map((r) => [
      r.getAttribute("data-trust-row"),
      r.getAttribute("data-state"),
    ]);
    expect(rows).toContainEqual(["signed", "passed"]);
    expect(rows).toContainEqual(["witnessed", "passed"]);
    expect(rows).toContainEqual(["deal_report", "passed"]);
    expect(rows).toContainEqual(["countersigned", "not-checked"]);
    for (const row of page.querySelectorAll(".cvh-trust-rows > li"))
      expect(textOf(row)).not.toContain("checked by");
    expect(textOf(page.querySelector('[data-history="legend"]'))).toContain(
      "checked by this page or your verifier",
    );
    expect(
      textOf(page.querySelector('[data-history="checked-where"], .cvh-note')),
    ).toBeTruthy();
  });

  it("the Countersigned stamp says none, with no count and no not-checked", () => {
    const page = pageOf(stevens());
    expect(
      textOf(
        page.querySelector('[data-badge="countersigned"] .cvh-stamp-state'),
      ),
    ).toBe("none");
  });

  it("says none as a fact: no mark state, not counted, not in the tally's not-checked group", () => {
    const page = pageOf(stevens());
    const row = page.querySelector('[data-trust-row="countersigned"]')!;
    expect(textOf(row)).toBe("Countersigned No countersignature");
    const tally = [...page.querySelectorAll(".cvh-tally li")].map(
      (li) => li.textContent,
    );
    expect(tally).toEqual(["✓ 3 passed, by your verifier", " · 0 failed"]);
  });

  it("the legend names who checked: this page or your verifier, someone else's report, not checked", () => {
    const input = stevens();
    // one pass that names nobody stays a report, so the legend has all three marks
    delete checksOf(input)[1]!["by"];
    delete checksOf(input)[1]!["at"];
    const page = pageOf(input);
    expect(textOf(page.querySelector('[data-history="legend"]'))).toBe(
      "✓ checked by this page or your verifier · ◐ reported by someone else",
    );
  });

  it("names no tool on the face: the person layer says your verifier (u324)", () => {
    const page = pageOf(stevens());
    expect(
      page.querySelector('[data-section="trust"]')?.textContent,
    ).not.toContain("capsulectl");
  });

  it("a pass that names nobody is still reported, and counts against the 3", () => {
    const input = stevens();
    delete checksOf(input)[1]!["by"];
    delete checksOf(input)[1]!["at"];
    const page = pageOf(input);
    expect(textOf(page.querySelector('[data-history="tally"]'))).toBe(
      "✓ 2 passed, by your verifier · 1 not checked · 0 failed",
    );
    // Said once, on the countersigned row, titled "Countersigned" (Sherlock2, #877 item 3, ops u388); no bare fact line.
    expect(page.querySelector('[data-history="count-fact"]')).toBeNull();
    const none = page.querySelector('[data-trust-row="countersigned"]')!;
    expect(textOf(none.querySelector(".cvh-trust-title"))).toBe(
      "Countersigned",
    );
    expect(textOf(none.querySelector(".cvh-trust-sub"))).toBe(
      "No countersignature",
    );
    expect(
      (page.textContent ?? "").match(/No countersignature/gu),
    ).toHaveLength(1);
  });

  it("a countersignature check that failed is never hidden behind none", () => {
    const input = stevens();
    for (const c of checksOf(input))
      if (c["id"] === "second_signature") Object.assign(c, { status: "fail" });
    const page = pageOf(input);
    const row = page.querySelector('[data-trust-row="countersigned"]')!;
    expect(row.getAttribute("data-state")).toBe("failed");
    expect(textOf(row)).toContain("✗ failed");
    expect(textOf(row)).not.toContain("No countersignature");
    expect(page.querySelector('[data-history="count-fact"]')).toBeNull();
  });

  it("a book with some deals countersigned keeps its row and count", () => {
    const input = stevens();
    rowsOf(input)[0]!["second_signature"] = {
      state: "passed",
      by: "someone",
      at: "2026-11-30T02:20:00Z",
    };
    for (const c of checksOf(input))
      if (c["id"] === "second_signature")
        Object.assign(c, {
          status: "pass",
          by: "capsulectl",
          at: "2026-11-30T02:30:05Z",
        });
    const page = pageOf(input);
    expect(textOf(page.querySelector('[data-history="tally"]'))).toBe(
      "✓ 4 passed, by your verifier · 0 failed",
    );
    expect(page.querySelector('[data-history="count-fact"]')).toBeNull();
  });
});

describe("a card someone sent keeps counts only (#790, Steven's Q3 ruling)", () => {
  it("draws none of the owner page's count line, and its legend never names your capsulectl", () => {
    const page = pageOf(cases["card-theirs"] as Json);
    expect(page.querySelector('[data-history="count"]')).toBeNull();
    expect(page.textContent).not.toContain("your capsulectl");
  });
});
