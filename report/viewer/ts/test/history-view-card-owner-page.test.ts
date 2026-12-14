// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The owner's deals page drawn from the signed card (capsule-viewer#843): `page: "deals"` on the holder's own card input
// draws section 13's page from the card's deals and the holder's own record; the card page itself is unchanged.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { JSDOM } from "jsdom";
import { check } from "./helpers/receipt-anti-hardcode.js";
import { HISTORY_WORDS, historyAdapter } from "./helpers/history-adapter.js";
import { jcs } from "@action-state-group/agent-action-capsule";
import {
  buildHistoryView,
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(
      join(here, "..", "..", "vectors/history-view/cases.json"),
      "utf8",
    ),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

const owner = (): Json => ({ ...clone(cases["card-yours"]!), page: "deals" });

function reasons(input: unknown): readonly string[] {
  const b = buildHistoryView(input);
  return b.ok ? [] : b.reasons;
}

describe("the owner's deals page from a card (#843)", () => {
  it("draws section 13's page, not the card page", () => {
    const div = document.createElement("div");
    expect(renderHistoryView(owner(), div)).toBe(true);
    expect(div.querySelector('[data-history="rows"]')).not.toBeNull();
  });

  it("without page the card page is drawn as before", () => {
    expect(reasons(cases["card-yours"])).toEqual([]);
  });

  it("page is refused on a card someone was sent", () => {
    const theirs = { ...clone(cases["card-theirs"]!), page: "deals" };
    expect(reasons(theirs).join("\n")).toContain("input.page");
  });

  it("the owner-only deal members are refused on a card someone was sent", () => {
    const theirs = clone(cases["card-theirs"]!) as Json;
    theirs["deals"] = { "deal-301": { counterparty: "Acme" } };
    expect(reasons(theirs).join("\n")).toContain("input.deals");
  });

  it("a counterparty reaches the page and never the card's download", () => {
    const input = owner();
    const deals = input["deals"] as Record<string, Json>;
    deals["deal-301"]!["counterparty"] = "Acme Print";
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(div.textContent).toContain("Acme Print");
    const machine = input["machine"] as { text: string };
    expect(machine.text).not.toContain("Acme Print");
  });

  it("an other-side statement must cite the deal's own record", () => {
    const input = owner();
    const deals = input["deals"] as Record<string, Json>;
    deals["deal-301"]!["other_side"] = {
      side: "seller",
      result: "met",
      record: "zzzz",
    };
    expect(reasons(input).join("\n")).toContain("other_side.record");
  });

  it("opened_at and last_at come together", () => {
    const input = owner();
    const deals = input["deals"] as Record<string, Json>;
    deals["deal-301"]!["opened_at"] = "2026-11-01T00:00:00Z";
    expect(reasons(input).join("\n")).toContain("opened_at and last_at");
  });

  it("the owner's own card: rows are drawn and the card's text names no counterparty", () => {
    const input = owner();
    const deals = input["deals"] as Record<string, Json>;
    deals["deal-301"]!["counterparty"] = "Acme Print";
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(div.textContent).toContain("Ruled: their side's term not met");
    expect(div.textContent).toContain(
      "11 deals: 2 met, 2 not met, 3 ruled against you, 1 ruled for you",
    );
    expect(div.querySelectorAll('[data-history="row"]').length).toBeGreaterThan(
      0,
    );
    expect((input["machine"] as { text: string }).text).not.toContain(
      "Acme Print",
    );
  });

  it("the page offers the card's download: byte for byte machine.text, no counterparty, and no link carries an owner-only member (Sherlock2, option A)", () => {
    const input = owner();
    const deals = input["deals"] as Record<string, Json>;
    deals["deal-301"]!["counterparty"] = "Acme Print";
    deals["deal-301"]!["other_side"] = {
      side: "seller",
      result: "met",
      record: "deal-301",
    };
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    const a = div.querySelector<HTMLAnchorElement>(
      'a[data-history="download"]',
    );
    expect(a).not.toBeNull();
    const text = (input["machine"] as { text: string }).text;
    expect(a!.textContent).toBe("Download your private card");
    expect(
      decodeURIComponent(
        a!.getAttribute("href")!.split(",").slice(1).join(","),
      ),
    ).toBe(text);
    expect(a!.getAttribute("download")).toBe(
      (input["machine"] as { file: string }).file,
    );
    expect(text).not.toContain("Acme Print");
    for (const l of div.querySelectorAll("a[href]"))
      expect(decodeURIComponent(l.getAttribute("href")!)).not.toContain(
        "Acme Print",
      );
  });

  /** The owner's card with one deal's term rows replaced, re-digested so the verify answer still binds it. */
  function withRows(id: string, rows: Json[], base: Json = owner()): Json {
    const input = base;
    const m = input["machine"] as {
      text: string;
      verify: { bundle_digest: string };
    };
    const doc = JSON.parse(m.text) as {
      extensions: Record<string, { deals: { deal: string; rows: Json[] }[] }>;
    };
    const d = doc.extensions["x-standard-history/v0"]!.deals.find(
      (x) => x.deal === id,
    )!;
    d.rows = rows;
    m.text = new TextDecoder().decode(jcs(doc));
    m.verify.bundle_digest = sha256Hex(m.text);
    return input;
  }
  const ownNotDue = (): Json =>
    withRows("deal-302", [
      { owed_by: "holder", status: "not_due" },
      { owed_by: "counterparty", status: "not_due" },
    ]);
  const draw = (input: Json): HTMLElement => {
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    return div;
  };

  it("a live status rides on its own line and changes no count", () => {
    const base = ownNotDue();
    const plain = document.createElement("div");
    expect(renderHistoryView(base, plain)).toBe(true);
    const input = clone(base);
    (input["deals"] as Record<string, Json>)["deal-302"] = { live: "waiting" };
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    const line = div.querySelector("[data-live]");
    expect(line?.textContent).toBe(
      "Since this card was signed, your records say: waiting for the other side. Not in a signed card yet.",
    );
    expect(plain.querySelector("[data-live]")).toBeNull();
    const head = (d: HTMLElement) =>
      d.querySelector("[data-headline]")?.textContent;
    expect(head(div)).toBe(head(plain));
  });

  it("a live status is refused where the card does not read the own term as not due", () => {
    const input = owner();
    (input["deals"] as Record<string, Json>)["deal-302"] = { live: "waiting" };
    expect(reasons(input).join("\n")).toContain("live");
  });

  it("their term ruled met leaves the deal open, keeps the holder's own line beneath and counts it open", () => {
    const input = withRows("deal-302", [
      { owed_by: "holder", status: "not_due" },
      { owed_by: "counterparty", status: "ruled", value: "met" },
    ]);
    const div = draw(input);
    const t = div.textContent ?? "";
    expect(t).toContain("Ruled: their side's term met");
    expect(div.querySelector("[data-term]")?.textContent).toBe(
      "Nothing is due yet",
    );
    // deal-310's own term is not_reached: nothing to judge yet, so it is not counted open (the demo's _OPEN), deal-302 is.
    expect(t).toContain("3 still open, 1 can't be judged");
  });

  it("their term ruled met with the holder's own term final takes the holder's result and keeps the ruled line (Sherlock2)", () => {
    const met = withRows("deal-302", [
      { owed_by: "holder", status: "agreed", value: "met" },
      { owed_by: "counterparty", status: "ruled", value: "met" },
    ]);
    const a = draw(met);
    expect(a.textContent).toContain("Ruled: their side's term met");
    expect(a.querySelector("[data-term]")).toBeNull();
    const base = draw(owner());
    // deal-302 was met before and still is: the count of open deals does not change.
    expect(a.querySelector("[data-headline]")?.textContent).toBe(
      base.querySelector("[data-headline]")?.textContent,
    );
    const notMet = withRows("deal-302", [
      { owed_by: "holder", status: "agreed", value: "not_met" },
      { owed_by: "counterparty", status: "ruled", value: "met" },
    ]);
    expect(
      draw(notMet).querySelector("[data-headline]")?.textContent,
    ).toContain("3 not met");
  });

  it("the order of a deal's own term rows does not change its count", () => {
    const a = { owed_by: "holder", status: "agreed", value: "met" };
    const b = { owed_by: "holder", status: "ruled", value: "not_met" };
    const head = (rows: Json[]) =>
      draw(withRows("deal-302", rows)).querySelector("[data-headline]")
        ?.textContent;
    expect(head([a, b])).toBe(head([b, a]));
    expect(head([a, b])).toContain("4 ruled against you");
  });

  it("a ruled deal keeps the card's words for whose term and the remedy", () => {
    const t = draw(owner()).textContent ?? "";
    expect(t).toContain(
      "Ruled: their side's term not met, remedy not made in time",
    );
  });

  it("a deal with several holder terms is counted by SH 11.3 whatever their order", () => {
    const rowsOf = (...r: [string, string | undefined][]): Json[] =>
      r.map(([status, value]) => ({
        owed_by: "holder",
        status,
        ...(value === undefined ? {} : { value }),
      }));
    const head = (rows: Json[]) =>
      draw(withRows("deal-302", rows)).querySelector("[data-headline]")
        ?.textContent;
    // an unmet row that is final beats an open one; two opposite rulings on the other side give one result either order
    expect(head(rowsOf(["agreed", "met"], ["waiting", "not_met"]))).toBe(
      head(rowsOf(["waiting", "not_met"], ["agreed", "met"])),
    );
    const two = (a: string, b: string) =>
      head([
        { owed_by: "holder", status: "not_due" },
        { owed_by: "counterparty", status: "ruled", value: a },
        { owed_by: "counterparty", status: "ruled", value: b },
      ]);
    expect(two("met", "not_met")).toBe(two("not_met", "met"));
  });

  it("a plain miss beside a ruled-met term is not ruled against the holder; two ruled-met sides still say their ruling", () => {
    const miss = draw(
      withRows("deal-302", [
        { owed_by: "holder", status: "ruled", value: "met" },
        { owed_by: "holder", status: "agreed", value: "not_met" },
      ]),
    );
    expect(miss.textContent).toContain(
      "3 not met, 3 ruled against you, 1 ruled for you",
    );
    const both = draw(
      withRows("deal-302", [
        { owed_by: "holder", status: "ruled", value: "met" },
        { owed_by: "counterparty", status: "ruled", value: "met" },
      ]),
    );
    expect(both.textContent).toContain("Ruled: their side's term met");
  });

  it.each([
    [
      "holder not due beside their ruled-met term",
      [
        { owed_by: "holder", status: "not_due" },
        { owed_by: "counterparty", status: "ruled", value: "met" },
      ],
    ],
    [
      "both sides ruled met",
      [
        { owed_by: "holder", status: "ruled", value: "met" },
        { owed_by: "counterparty", status: "ruled", value: "met" },
      ],
    ],
    [
      "a plain miss beside a ruled-met term",
      [
        { owed_by: "holder", status: "ruled", value: "met" },
        { owed_by: "holder", status: "agreed", value: "not_met" },
      ],
    ],
  ])("%s: the page's marks resolve", (_n, rows) => {
    const input = withRows("deal-302", rows as Json[]);
    const region = new JSDOM(historyViewHtml(input)).window.document.body;
    expect(
      check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
        (p) => `${p.what} @ ${p.at}`,
      ),
    ).toEqual([]);
  });

  it.each(["no_statement", "not_reached"])(
    "a holder term that is %s beside their ruled-met term cannot be judged, and the ruled line stays",
    (status) => {
      const a = draw(
        withRows("deal-302", [
          { owed_by: "holder", status },
          { owed_by: "counterparty", status: "ruled", value: "met" },
        ]),
      );
      expect(a.textContent).toContain("Ruled: their side's term met");
      expect(a.textContent).toContain("2 still open, 2 can't be judged");
    },
  );

  it("an adverse ruling on the holder's term keeps their ruled-met line beside it", () => {
    const a = draw(
      withRows("deal-302", [
        { owed_by: "holder", status: "ruled", value: "not_met" },
        { owed_by: "counterparty", status: "ruled", value: "met" },
      ]),
    );
    expect(a.textContent).toContain("Ruled: your side's term not met");
    expect(a.textContent).toContain("Ruled: their side's term met");
    expect(a.textContent).toContain("4 ruled against you");
  });

  it("a card page (no page member) with the holder's term met and theirs ruled met still resolves its marks", () => {
    const input = withRows(
      "deal-302",
      [
        { owed_by: "holder", status: "agreed", value: "met" },
        { owed_by: "counterparty", status: "ruled", value: "met" },
      ],
      (() => {
        const i = owner();
        delete i["page"];
        return i;
      })(),
    );
    const region = new JSDOM(historyViewHtml(input)).window.document.body;
    expect(
      check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
        (p) => `${p.what} @ ${p.at}`,
      ),
    ).toEqual([]);
  });

  it("a card with outcomes and no term rows says each outcome", () => {
    const input = {
      ...clone(cases["card-yours-v1"]!),
      page: "deals",
      reader: "owner",
    } as Json;
    expect(reasons(input)).toEqual([]);
    expect(draw(input).textContent).not.toContain("can't be judged");
  });

  it("an other-side statement draws only when it cites the deal's own record exactly", () => {
    const ok = owner();
    (ok["deals"] as Record<string, Json>)["deal-301"]!["other_side"] = {
      side: "seller",
      result: "met",
      record: "deal-301",
    };
    expect(draw(ok).querySelector("[data-other-side]")).not.toBeNull();
    const bad = owner();
    (bad["deals"] as Record<string, Json>)["deal-301"]!["other_side"] = {
      side: "seller",
      result: "met",
      record: "deal-30",
    };
    expect(reasons(bad).join("\n")).toContain("other_side.record");
  });

  it("a card that did not verify says so and shows no deals", () => {
    const input = owner();
    (input["machine"] as { verify: Json }).verify["verdict"] = "INVALID";
    const t = draw(input).textContent ?? "";
    expect(t).not.toContain("Your deals");
  });

  it("a counted deal carries the card's witness, and the holder's own record of it comes first", () => {
    const t = draw(owner()).textContent ?? "";
    expect(t).toContain("9 of 11 rows carry the witness");
  });

  it("deals come newest first", () => {
    const t = draw(owner()).textContent ?? "";
    expect(t.indexOf("Oct 20, 2026")).toBeLessThan(t.indexOf("Sep 2, 2026"));
  });

  it("the seller, disputes, share link and deal report ride on the deals page and are refused on the card page", () => {
    const input = owner();
    input["disputes"] = { open: 1, decided: 2 };
    input["deal_report"] = "pass";
    input["share"] = { href: "/share/card" };
    (input["holder"] as Json)["site"] = "kestrel.example";
    expect(reasons(input)).toEqual([]);
    const card = { ...clone(input), page: undefined } as Json;
    delete card["page"];
    expect(reasons(card).join("\n")).toContain("not a member of a card page");
  });

  it("a deal report that failed is the page's own check, as on the rows page", () => {
    const input = owner();
    input["deal_report"] = "fail";
    expect(draw(input).textContent).toContain("A check failed");
  });

  it("a static page keeps its links", () => {
    const html = historyViewHtml(owner());
    expect(html).toContain('href="#');
  });

  it.each(["card-yours", "card-yours-v1", "card-yours-final-terms"])(
    "%s: every text node is a pack word or a value read from the input (the anti-hardcode check, as for every vector case)",
    (name) => {
      const input = {
        ...clone(cases[name]!),
        page: "deals",
      } as Json;
      const deals = input["deals"] as Record<string, Json> | undefined;
      if (deals?.["deal-301"] !== undefined)
        deals["deal-301"]["counterparty"] = "Acme Print";
      const html = historyViewHtml(input);
      const region = new JSDOM(html).window.document.body;
      expect(
        check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
          (p) => `${p.what} @ ${p.at}`,
        ),
      ).toEqual([]);
    },
  );
});
