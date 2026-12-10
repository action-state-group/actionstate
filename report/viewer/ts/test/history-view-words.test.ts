// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History pages' plain words for a reader who is not a developer (capsule-viewer#506, #601, #753; #713 step 9):
// "not checked here" said once per page, what one log entry is, and why a copy shows no signed agreement.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  HISTORY_VIEW_WORDING,
  renderHistoryView,
} from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const read = (path: string): Json =>
  JSON.parse(readFileSync(join(here, path), "utf8")) as Json;
const cases = (
  read("../../vectors/history-view/cases.json") as {
    cases: Record<string, Json>;
  }
).cases;
const overlay = read("../../vectors/history-view/overlay.json");
const words = HISTORY_VIEW_WORDING.entries as Record<string, string>;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

function page(
  name: string,
  input: Json = clone(cases[name] as Json),
): HTMLElement {
  const div = document.createElement("div");
  expect(
    renderHistoryView(
      input,
      div,
      name.startsWith("muse-") ? overlay : undefined,
    ),
  ).toBe(true);
  return div;
}

/** The words a sighted reader sees: the text with screen-reader-only spans left out. */
function visible(el: Element): string {
  const c = el.cloneNode(true) as Element;
  for (const sr of c.querySelectorAll(".cvh-sr")) sr.remove();
  return c.textContent ?? "";
}

describe("'Not checked here' is explained once per page (#601)", () => {
  const PAGES = [
    "card-yours",
    "card-theirs",
    "owner-deals-v5",
    "goose-advertised-policy",
  ];

  it("each page with a not-checked stamp or check says what it means exactly once", () => {
    for (const name of PAGES) {
      const p = page(name);
      const notes = p.querySelectorAll('[data-history="unchecked-note"]');
      expect(notes.length, name).toBe(1);
      expect(notes[0]?.textContent, name).toBe(words["unchecked.note"]);
    }
  });

  it("a page with no stamp in the not-checked state carries the note only where its strip says so", () => {
    const p = page("card-yours-partial-stamps");
    expect(p.querySelector('.cvh-stamp[data-state="not_checked"]')).toBeNull();
    expect(
      p.querySelector('.cvh-trust-rows > li[data-state="not-checked"]'),
    ).toBeNull();
    // The strip counts a reported row as "not checked here" (Sherlock2, #872).
    const strip = p.querySelector('[data-history="ran"]')!.textContent!;
    expect(p.querySelectorAll('[data-history="unchecked-note"]').length).toBe(
      strip.includes("not checked here") ? 1 : 0,
    );
  });

  it("a deal row's not-checked stamp keeps its ring and name and says its state to a screen reader only", () => {
    for (const name of ["card-yours", "goose-advertised-policy"]) {
      const p = page(name);
      const stamps = [
        ...p.querySelectorAll(
          '.cvh-stamps .cvh-stamp[data-state="not_checked"]',
        ),
      ];
      expect(stamps.length, name).toBeGreaterThan(0);
      for (const s of stamps) {
        expect(s.querySelector(".cvh-stamp-name")?.textContent).not.toBe("");
        const line = s.querySelector(".cvh-stamp-line")!;
        expect(visible(line), name).toBe("");
        expect(line.querySelector(".cvh-sr")?.textContent, name).toMatch(
          /^Not checked here$/u,
        );
      }
      // Other states keep their visible caption.
      for (const s of p.querySelectorAll(
        '.cvh-stamps .cvh-stamp:not([data-state="not_checked"])',
      ))
        expect(visible(s.querySelector(".cvh-stamp-line")!), name).not.toBe("");
    }
  });

  it("the node page's rows say 'not checked here' nowhere but the note and the summary count", () => {
    const p = page("goose-advertised-policy");
    const rows = p.querySelector('[data-history="rows"]')!;
    expect(visible(rows)).not.toMatch(/not checked here/iu);
    for (const r of p.querySelectorAll(
      '.cvh-trust-rows > li[data-state="not-checked"]',
    )) {
      expect(r.textContent?.startsWith("○ ")).toBe(true);
      expect(r.textContent).not.toMatch(/not checked here/iu);
    }
  });
});

describe("the trust row says why no signed agreement is there (#753)", () => {
  const signedRow = (p: HTMLElement): string =>
    p.querySelector('[data-trust-row="signed"]')?.textContent ?? "";

  it("a copy whose deals carry no signed agreement says the copy lists records, not agreements", () => {
    const t = signedRow(page("goose-advertised-policy"));
    expect(t).toContain(words["trust.badge.signed"]);
    expect(t).not.toContain("holds no agreement");
  });

  it("a row that says it carries the agreement is counted as carried whatever the check found, never as absent", () => {
    const variants: [string, Json | undefined][] = [
      ["no check", undefined],
      ["not run", { id: "both_sides_signed", status: "not_run" }],
      ["failed", { id: "both_sides_signed", status: "fail" }],
    ];
    for (const [label, check] of variants) {
      const input = clone(cases["goose-advertised-policy"] as Json);
      const rows = input["rows"] as Json[];
      rows[0]!["both_sides_signed"] = {
        state: "passed",
        at: "2026-11-03T11:59:03Z",
      };
      if (check !== undefined) (input["checks"] as Json[]).push(check);
      const t = signedRow(page("goose-advertised-policy", input));
      expect(t, label).not.toContain(words["trust.badge.signed"]);
      expect(t, label).toContain("1 of 2 rows carry it");
    }
  });
});

describe("the chain row says what one entry is (#506)", () => {
  it("names the entries as the log's running total, not deals", () => {
    const t =
      page("goose-advertised-policy").querySelector('[data-trust-row="chain"]')
        ?.textContent ?? "";
    expect(t).toContain("127 entries in this node's log, last sealed");
    expect(t).toContain("not a number of deals");
  });
});
