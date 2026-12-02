// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// #841: a History row takes the raw amount ({value, assetCode, assetScale}) and the view says it with `amountText`, the one
// formatter; a host-formatted `money` string is refused. Both places a row's amount is drawn are covered: the owner's deal
// list and the node page's row line.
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
const rowsOf = (input: Json): Json[] => input["rows"] as Json[];

const owner = (): Json => clone(cases["owner-deals-counterparty"] as Json);
const node = (): Json => clone(cases["mesh-witnessed"] as Json);

/** The text of the first row's amount, where each page draws it. */
function amountOf(input: Json, page: "owner" | "node"): string {
  const div = document.createElement("div");
  div.innerHTML = unmarkHtml(historyViewHtml(input));
  const row = div.querySelector(
    page === "owner" ? "li.cvh-deal" : "li.cvh-row",
  )!;
  return page === "owner"
    ? (row.querySelector(".cvh-deal-amount")?.textContent ?? "")
        .replace(/^\s*·\s*/u, "")
        .trim()
    : (row.textContent ?? "");
}
const withAmount = (
  input: Json,
  value: string,
  assetCode: string,
  assetScale: number,
  floor?: true,
): Json => {
  const row = rowsOf(input)[0]!;
  row["amount"] = { value, assetCode, assetScale };
  if (floor) row["amount_is_floor"] = true;
  else delete row["amount_is_floor"];
  return input;
};

const PAGES = [
  ["owner", owner],
  ["node", node],
] as const;

describe("a row's raw amount is drawn with amountText (#841)", () => {
  for (const [page, make] of PAGES) {
    describe(`on the ${page} page`, () => {
      const say = (
        value: string,
        code: string,
        scale: number,
        floor?: true,
      ): string =>
        amountOf(withAmount(make(), value, code, scale, floor), page);
      it("says a whole sat as sat", () => {
        const t = say("100", "BTC", 8);
        expect(t).toContain("100 sat");
        expect(t).not.toContain("or more");
      });
      it("says a part of a sat as msat", () => {
        expect(say("1500", "BTC", 11)).toContain("1,500 msat");
        expect(say("1500", "BTC", 11)).not.toContain("1.5");
      });
      it("says another asset as its decimal value and code", () => {
        expect(say("190", "USD", 2)).toContain("1.90 USD");
        expect(say("7", "EUR", 0)).toContain("7 EUR");
      });
      it("adds the bound to a floor, never to an exact amount", () => {
        expect(say("100", "BTC", 8, true)).toContain("100 sat or more");
        expect(say("1500", "BTC", 11, true)).toContain("1,500 msat or more");
        expect(say("190", "USD", 2, true)).toContain("1.90 USD or more");
        expect(say("1500", "BTC", 11)).not.toContain("or more");
      });
    });
  }
});

describe("a row's amount members are refused where the view cannot say them (#841)", () => {
  const refused = (input: Json): readonly string[] => {
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
    return built.ok ? [] : built.reasons;
  };
  for (const [page, make] of PAGES) {
    describe(`on the ${page} page`, () => {
      it("refuses the retired host string `money`, by name", () => {
        const x = make();
        rowsOf(x)[0]!["money"] = "2,000 msat";
        expect(refused(x)).toEqual([
          "input.rows[0].money: is retired: send amount ({value, assetCode, assetScale}), which the view says itself",
        ]);
      });
      it("refuses a malformed amount", () => {
        const x = make();
        rowsOf(x)[0]!["amount"] = {
          value: "1.5",
          assetCode: "BTC",
          assetScale: 8,
        };
        expect(refused(x).join("\n")).toMatch(
          /input\.rows\[0\]\.amount: is not an amount/u,
        );
        const y = make();
        rowsOf(y)[0]!["amount"] = "2,000 msat";
        expect(refused(y).join("\n")).toMatch(/input\.rows\[0\]\.amount/u);
      });
      it("refuses amount_is_floor that is false, not a boolean, or has no amount", () => {
        const f = withAmount(make(), "100", "BTC", 8);
        rowsOf(f)[0]!["amount_is_floor"] = false;
        expect(refused(f)).toEqual([
          "input.rows[0].amount_is_floor: is only true, or left out for an exact amount",
        ]);
        const s = withAmount(make(), "100", "BTC", 8);
        rowsOf(s)[0]!["amount_is_floor"] = "yes";
        expect(refused(s)).toEqual([
          "input.rows[0].amount_is_floor: is only true, or left out for an exact amount",
        ]);
        const n = make();
        delete rowsOf(n)[0]!["amount"];
        rowsOf(n)[0]!["amount_is_floor"] = true;
        expect(refused(n)).toEqual([
          "input.rows[0].amount_is_floor: is given with no amount",
        ]);
      });
    });
  }
  it("refuses a value band beside an amount, as it did beside money", () => {
    const x = withAmount(owner(), "100", "BTC", 8);
    rowsOf(x)[0]!["value_band"] = { currency: "BTC", decade: -8 };
    expect(refused(x).join("\n")).toContain(
      "input.rows[0].value_band: is given beside amount; send one",
    );
  });
});
