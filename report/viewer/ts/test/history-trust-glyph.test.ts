// SPDX-License-Identifier: Apache-2.0
// The History page's trust glyph (capsule-viewer#1285): the ball by the Checks heading, on the same facts as its rows.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { historyViewHtml, renderHistoryView } from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;

const mesh = (status: "pass" | "fail"): Json => ({
  ...structuredClone(cases["mesh-peers"]!),
  checked: { where: "page", by: "the host" },
  rows: [],
  checks: [
    { id: "witness", status },
    { id: "readable", status },
  ],
});

const glyphs = (input: Json, entry: "static" | "dom"): string[] => {
  const doc = new JSDOM("<body><div id=r></div></body>").window.document;
  const host = doc.getElementById("r")!;
  if (entry === "static") host.innerHTML = historyViewHtml(input);
  else expect(renderHistoryView(input, host)).toBe(true);
  return [
    ...host.querySelectorAll<HTMLElement>(
      '[data-section="trust"] > .cvh-trust-line [data-trust-glyph]',
    ),
  ].map((n) => n.dataset.trustGlyph!);
};

// A page whose every row's witness receipt passed and that carries no failed or unchecked row.
const witnessed = (): Json => {
  const base = structuredClone(cases["mesh-witnessed"]!);
  const { chain: _chain, ...rest } = base;
  return { ...rest, rows: [(base["rows"] as Json[])[0]!] };
};

describe("a History page's trust glyph", () => {
  it("a page that checked every row's witness itself and has no failed check is sealed (no chain needed)", () => {
    expect(glyphs(witnessed(), "dom")).toEqual(["sealed"]);
  });
  it("the same rows only reported to a static page leave it incomplete, never green (#1299)", () => {
    expect(glyphs(witnessed(), "static")).toEqual(["incomplete"]);
  });
  it("a witness that covers only some of a row's steps keeps the page incomplete", () => {
    const input = witnessed();
    (input["rows"] as Json[])[0]!["witness"] = {
      state: "passed",
      at: "2026-11-03T12:00:09Z",
      through: { k: 1, n: 3 },
    };
    expect(glyphs(input, "static")).toEqual(["incomplete"]);
  });
  it("a chain whose witness passed is sealed on a page that ran the chain's checks, incomplete on one that only reports them", () => {
    const input = structuredClone(cases["mesh-witness-own"]!);
    expect(glyphs(input, "dom")).toEqual(["sealed"]);
    expect(glyphs(input, "static")).toEqual(["incomplete"]);
  });
  it("a chain whose witness is only reported, not checked by this page, is incomplete", () => {
    const input = structuredClone(cases["mesh-witness-own"]!);
    expect(glyphs(input, "static")).toEqual(["incomplete"]);
  });
  it("one row without a witness receipt keeps the page incomplete", () => {
    const input = witnessed();
    (input["rows"] as Json[])[0]!["witness"] = { state: "not_checked" };
    expect(glyphs(input, "static")).toEqual(["incomplete"]);
  });

  for (const entry of ["static", "dom"] as const) {
    it(`${entry}: a failed check is conflicting, never a fixed mark`, () => {
      expect(glyphs(mesh("fail"), entry)).toEqual(["conflicting"]);
    });
    it(`${entry}: checks that pass with no witness receipt on the chain are incomplete, not sealed`, () => {
      expect(glyphs(mesh("pass"), entry)).toEqual(["incomplete"]);
    });
  }
});

// capsule-viewer#1552: a page that has a chain and a row whose witness passed here said "No outside witness has
// vouched" (witnessedInPart needed chain === undefined). The vector's first row passed, its second row and the chain did not.
describe("a History page with a chain and one passed row witness", () => {
  const statement = (entry: "static" | "dom"): string[] => {
    const doc = new JSDOM("<body><div id=r></div></body>").window.document;
    const host = doc.getElementById("r")!;
    const input = structuredClone(cases["mesh-witnessed"]!);
    if (entry === "static") host.innerHTML = historyViewHtml(input);
    else expect(renderHistoryView(input, host)).toBe(true);
    return [...host.querySelectorAll("[data-trust-statement]")].map((e) =>
      (e.textContent ?? "").replace(/^\s*·\s*/u, ""),
    );
  };
  it("the scripted page says a witness vouched for only part of the log, never that none did", () => {
    expect(statement("dom")).toEqual([
      "An outside witness has vouched for only part of this log",
    ]);
  });
  it("the static page still says the witness is only reported", () => {
    expect(statement("static")).toEqual([
      "A witness is reported for this log, but this page did not check it",
    ]);
  });
});
