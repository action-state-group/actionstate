// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The sent-History page (capsule-viewer#524 row 8): what the module draws from
// a view model, the model's JSON, the manifest and its stylesheet pin,
// resolution beside the x-standard-history module, and the wording held to the
// History words list. The reader rule is history-selection-module.test.ts.
import { wordingNotes } from "./helpers/wording-notes.js";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  HISTORY_SELECTION_MANIFEST,
  HISTORY_SELECTION_WORDING,
  historySelectionModelJson,
  historySelectionModule,
  historySelectionStyles,
  renderHistorySelectionModel,
  type HistorySelectionModel,
} from "../src/history-selection-module.js";
import { HISTORY_VIEW_MANIFEST } from "../src/history-view-module.js";
import {
  manifestProblems,
  PresentationRegistry,
} from "../src/presentation-registry.js";

const row = (
  at: string | undefined,
  failed: boolean,
  later: boolean,
  n: number,
) => ({
  deal_digest: {
    value: `${n}`.repeat(64),
    src: { record: "root", path: `/agent_input/selection/${n}/bundle_digest` },
  },
  ...(at === undefined
    ? {}
    : {
        at: { value: at, src: { bundle: `/extensions/x/deals/d${n}/records` } },
      }),
  recorded: at !== undefined,
  failed,
  later,
});
const MODEL: HistorySelectionModel = {
  state: "pick",
  recipient: {
    value: "Sam, who is buying my bike",
    src: { record: "root", path: "/agent_input/recipient" },
  },
  rows: [
    row("2026-08-30T10:00:00Z", false, false, 1),
    row("2026-09-02T09:00:00Z", true, true, 2),
    row(undefined, false, false, 3),
  ],
};

function draw(m: HistorySelectionModel): HTMLElement {
  document.head.innerHTML = "";
  const L0 = document.createElement("div");
  renderHistorySelectionModel(m, { L0 });
  return L0;
}

describe("the page", () => {
  it("draws the rows, the scope and the seal, and claims no check or tool", () => {
    const page = draw(MODEL);
    expect(page.querySelectorAll('[data-hs="row"]')).toHaveLength(3);
    expect(page.querySelector('[data-hs="count"]')?.textContent).toBe("3");
    expect(page.querySelector('[data-hs="for"]')?.textContent).toContain(
      "Sam, who is buying my bike",
    );
    expect(page.querySelector('[data-hs="seal"]')).not.toBeNull();
    expect(
      page.querySelectorAll(
        "[data-check],[data-checked],[data-checked-here],[data-checks]",
      ),
    ).toHaveLength(0);
    expect(page.textContent).not.toMatch(
      /capsulectl|agent-action-capsule|verif/iu,
    );
    expect(
      page.querySelector('[data-hs="row"]:last-child')?.textContent,
    ).toContain("date not in this copy");
  });

  it("says a paid deal's amount and payment reference are in the file, and no prices otherwise", () => {
    const unpaid = draw(MODEL).textContent ?? "";
    expect(unpaid).toContain(
      "no items, names, addresses or prices in this copy",
    );
    expect(unpaid).toContain(
      "Items, categories, names, addresses and prices are not in this copy.",
    );
    expect(unpaid).not.toContain("payment");
    const paid = draw({
      ...MODEL,
      rows: [{ ...MODEL.rows![0]!, paid: true }, ...MODEL.rows!.slice(1)],
    });
    expect(paid.querySelector('[data-hs="scope"]')?.textContent).toBe(
      "Picked by the holder · no items, names or addresses in this copy; it carries each payment's amount and payment reference",
    );
    const text = paid.textContent ?? "";
    expect(text).toContain(
      "Items, categories, names and addresses are not in this copy. It does carry each payment's amount and payment reference.",
    );
    expect(text).not.toContain("prices");
  });

  it("says only that each copy is the one the signed pick sealed", () => {
    const text = draw(MODEL).textContent ?? "";
    expect(text).not.toMatch(/own sealed record|sealed in this file/u);
    expect(text).toContain("as the pick sealed it");
  });

  it("glosses Sealed once and puts UTC on each date", () => {
    const text = draw(MODEL).textContent ?? "";
    expect(text.split("Sealed: signed when it was made.")).toHaveLength(2);
    expect(text).toContain("Aug 30 UTC");
    expect(text).not.toMatch(/\b(Aug|Sep) \d+(?! UTC)\b/u);
  });

  it("gives an unverified file a reason and a next step, and does not say it does not match", () => {
    const text = draw({ state: "unverified" }).textContent ?? "";
    expect(text).toContain("did not check on this page");
    expect(text).toContain("says how to check it yourself");
    expect(text).not.toMatch(/does not match|changed/u);
  });

  it("names a period across an offset boundary by instant", () => {
    const page = draw({
      ...MODEL,
      rows: [
        row("2026-09-01T00:30:00+02:00", false, false, 1),
        row("2026-08-31T23:00:00Z", false, false, 2),
      ],
    });
    // Both are 31 Aug in UTC: one month, not "Sep-Aug".
    expect(page.querySelector('[data-hs="line"]')?.textContent).toContain(
      "Aug 2026",
    );
    expect(page.querySelector('[data-hs="line"]')?.textContent).not.toContain(
      "\u2013",
    );
  });

  it("reads a step status as the holder's record, never as a sale", () => {
    const text = draw(MODEL).textContent ?? "";
    expect(text).toContain("steps recorded");
    expect(text).toContain("a step failed");
    expect(text).toContain("later steps exist, per the holder");
    expect(text).toMatch(/does not say a sale went through/u);
    // The holder may have been the buyer or the seller (#2715).
    expect(text).toContain("Deliveries with no buyer's confirmation");
    expect(text).toContain(
      "this copy holds no buyer's confirmation of delivery",
    );
  });

  it("draws only the refusal for a refused or unverified file", () => {
    for (const state of ["refused", "unverified"] as const) {
      const page = draw({ state });
      // Each says its own reason: an unverified file was never compared with the pick.
      expect(page.querySelector("h2")?.textContent).toBe(
        state === "refused"
          ? "This file does not match what the holder picked"
          : "This page could not confirm this file",
      );
      expect(page.querySelector('[data-hs="refused"]')).not.toBeNull();
      expect(page.querySelector('[data-hs="row"]')).toBeNull();
      expect(page.querySelector('[data-hs="seal"]')).toBeNull();
      expect(page.textContent).not.toMatch(/capsulectl|verif/iu);
    }
  });

  it("puts a value from the bundle in as text, never as HTML", () => {
    const page = draw({
      ...MODEL,
      recipient: {
        value: "<img src=x onerror=alert(1)>",
        src: { record: "root", path: "/agent_input/recipient" },
      },
    });
    expect(page.querySelector("img")).toBeNull();
    expect(page.querySelector('[data-hs="for"]')?.textContent).toContain(
      "<img",
    );
  });

  it("draws from the saved JSON the same page", () => {
    const again = JSON.parse(
      historySelectionModelJson(MODEL),
    ) as HistorySelectionModel;
    expect(draw(again).innerHTML).toBe(draw(MODEL).innerHTML);
  });

  it("inserts its stylesheet once", () => {
    draw(MODEL);
    const L0 = document.createElement("div");
    renderHistorySelectionModel(MODEL, { L0 });
    expect(
      document.head.querySelectorAll("style#history-selection-css"),
    ).toHaveLength(1);
  });
});

describe("the module", () => {
  it("has a valid manifest whose style pin is its stylesheet's", () => {
    expect(manifestProblems(HISTORY_SELECTION_MANIFEST)).toEqual([]);
    expect(HISTORY_SELECTION_MANIFEST.executable?.style_sha256).toEqual([
      createHash("sha256").update(historySelectionStyles).digest("hex"),
    ]);
  });

  it("sits in one registry with the x-standard-history module", () => {
    const registry = new PresentationRegistry();
    registry.register(historySelectionModule);
    expect(() =>
      registry.register({
        ...historySelectionModule,
        manifest: HISTORY_VIEW_MANIFEST,
      } as never),
    ).not.toThrow();
  });

  it("keeps its words off the History words list", () => {
    const list = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "history",
          "t8-banned.json",
        ),
        "utf8",
      ),
    ) as {
      banned_deal_status: { phrases: string[] };
      similarity_claim: { patterns: string[] };
    };
    const res = [
      ...list.banned_deal_status.phrases.map(
        (p) => new RegExp(`\\b${p}\\b`, "iu"),
      ),
      ...list.similarity_claim.patterns.map((p) => new RegExp(p, "iu")),
    ];
    for (const [key, value] of Object.entries(
      HISTORY_SELECTION_WORDING.entries,
    ))
      for (const re of res)
        expect(re.test(value), `${key}: ${value}`).toBe(false);
  });
});

describe("the pack's notes", () => {
  it("are nowhere on the page", () => {
    const notes = wordingNotes("history-selection");
    expect(notes.length).toBeGreaterThan(0);
    const page = draw(MODEL).outerHTML;
    for (const note of notes) expect(page).not.toContain(note);
  });
});
