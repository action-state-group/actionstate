// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The deal receipt says what every date and word means (capsule-viewer#543):
 * the Status card's time says whose it is and that it is not the steps' time,
 * no pointer names a History card the file cannot link to as if it were
 * there (#639: the note says none is attached and what a History card and a
 * checkpoint are), and each technical word (checkpoint, capsulectl verify, fingerprint,
 * seq, leaf) carries a plain gloss beside its first use.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  CARRIERS,
  type Carrier,
  FIXTURES,
  drawPage,
  moduleRegions,
} from "./helpers/receipt-deal-v1-pages.js";
import { renderReceipt } from "../src/receipt.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";

const PACK = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "..", "go", "receipt", "wording-en.json"),
    "utf8",
  ),
) as Record<string, string>;
const entries = (PACK as { entries?: Record<string, string> }).entries ?? PACK;

describe("the x-deal-v1 receipt explains its dates and terms", () => {
  it("labels the as-of bar's time as the copy's own, in the holder's zone on a private page and UTC on one made to send", async () => {
    let seen = 0;
    for (const fixture of FIXTURES) {
      for (const carrier of CARRIERS) {
        const root = await drawPage(fixture, carrier);
        const bar = root.querySelector<HTMLElement>('[data-surface="asof"]');
        if (!bar) continue;
        const text = bar.textContent ?? "";
        const where = `${fixture.name} / ${carrier}`;
        expect(text, where).not.toMatch(/\bAs of\b/);
        // Every time the bar shows says whose copy it is and that a newer one may show more.
        if (bar.querySelector("[data-time]") === null) continue;
        seen += 1;
        expect(text, where).toMatch(/^(Your|This) copy as of /);
        expect(text, where).toContain("A newer copy may show more.");
      }
    }
    expect(seen).toBeGreaterThan(0);
  });

  it("says where a witness time stamp would be found, not that a History card on this page has it", async () => {
    let seen = 0;
    for (const fixture of FIXTURES.filter(
      (f) => !f.name.startsWith("audit/"),
    )) {
      const host = document.createElement("div");
      document.body.append(host);
      const result = await renderReceipt(fixture.bundle(), host, {
        verifierReport: fixture.report(),
        depth: "L2",
      });
      expect(result.kind, fixture.name).toBe("checked");
      // The witness note's claim is the one under test; the seller line's closed sentence on a copy with no seller name
      // also says what a History card shows (#741), which is not about a witness time stamp.
      const rest = host.cloneNode(true) as HTMLElement;
      rest.querySelectorAll("[data-party-more]").forEach((e) => e.remove());
      const text = rest.textContent ?? "";
      expect(text, fixture.name).not.toMatch(
        /History card's checkpoint may carry it/,
      );
      if (/History card/.test(text)) {
        seen += 1;
        // It says plainly that none is attached (one sentence, #699).
        expect(text, fixture.name).toMatch(
          /No History card (of yours|from the (holder|buyer|seller)) is attached to this copy, so no witness time stamp from one is shown\./,
        );
        expect(text, fixture.name).not.toContain("does not link to");
      }
    }
    expect(seen).toBeGreaterThan(0);
  });

  it("glosses each technical word where the page uses it", async () => {
    let checkpointed = 0;
    let ledes = 0;
    for (const fixture of FIXTURES) {
      for (const carrier of CARRIERS) {
        const root = await drawPage(fixture, carrier);
        const text = moduleRegions(root)
          .map((r) => r.textContent ?? "")
          .join("\n");
        const where = `${fixture.name} / ${carrier}`;
        expect(text, where).not.toMatch(/\bseq \d/);
        expect(text, where).not.toMatch(/\bleaf \d/);
        for (const m of text.matchAll(/Checkpointed/g)) {
          checkpointed += 1;
          // The row's own gloss ("Checkpointed: the log's signed summary covers every step", or through step k of n).
          expect(text.slice(m.index!, m.index! + 60), where).toMatch(
            /^Checkpointed(: (the log's signed summary|logged, so a later change would show)| through step \d+ of \d+: the log's signed summary)/,
          );
        }
        for (const lede of Array.from(
          root.querySelectorAll<HTMLElement>("[data-proof]"),
        )) {
          ledes += 1;
          // The lede says "the verifier" (or "your verifier" on the holder's own copy); the one line under "For checkers" glosses it (#549, Sherlock2).
          expect(lede.textContent, `${where}: proof lede`).toMatch(
            /\b(the|your) verifier\b/i,
          );
        }
      }
    }
    // The check list no longer carries the "Sealed / Checkpointed" gloss line (#682, the v14 mock's list has none), so no page
    // says the word without a gloss: where one does, it is glossed above, and none does today.
    expect(checkpointed).toBe(0);
    expect(ledes).toBeGreaterThan(0);
  });

  it("keeps the glosses in the pack for the lines a fixture may not draw", () => {
    const e = entries;
    for (const k of [
      "deal.proof.lede.passed",
      "deal.proof.lede.partial",
      "deal.proof.lede.failed",
      "deal.proof.lede.none",
      "deal.proof.lede.answers.failed",
      "deal.proof.lede.answers.some",
    ]) {
      expect(e[k], k).toMatch(/\bthe verifier\b/i);
    }
    // The gloss of the verifier sits once, under "For checkers", before the command (#549).
    expect(e["deal.check.tool"]).toContain(
      "capsulectl verify, the command that checks this file",
    );
    expect(e["deal.check.expect"]).toContain(
      "a new report of the same deal is a new file with a new code; adding a countersignature does not change it",
    );
    // The claim sits once, in the Expect line; the table's row label stays short (#733).
    expect(e["deal.inventory.fingerprint"]).toBe("Proof fingerprint");
    expect(e["deal.drawer.seq"]).toBe("log entry {seq}");
    expect(e["deal.drawer.leaf"]).toBe("checkpoint position {leaf}");
    expect(e["deal.drawer.record"]).toBe("Record ID");
    // #639 gave the long gloss of a History card; Sherlock2 cut it to one sentence (#699, 2026-11-30): each form says only that none is attached,
    // so no witness time stamp from one is shown.
    const cut = (who: string): string =>
      `No History card ${who} is attached to this copy, so no witness time stamp from one is shown.`;
    expect(e["deal.proof.witness.note"]).toBe(cut("of yours"));
    expect(e["deal.proof.witness.note.report"]).toBe(cut("from the holder"));
    expect(e["deal.proof.witness.note.adjudicator.buyer"]).toBe(
      cut("from the buyer"),
    );
    expect(e["deal.proof.witness.note.adjudicator.seller"]).toBe(
      cut("from the seller"),
    );
  });
});

type Obj = Record<string, unknown>;
const ruledBundle = (): Obj =>
  JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "deal-v1",
        "ruled-dispute.bundle.json",
      ),
      "utf8",
    ),
  ) as Obj;

/** The ruled deal drawn by the deal module after *edit* changed its model: the Status card and the Problems row. */
async function ruledLines(edit: (m: Obj) => void) {
  const core = RECEIPT_CORE as unknown as {
    createModule(
      kind: string,
      env: object,
    ): {
      buildModel(context: unknown): Promise<Obj>;
      render(model: Obj, host: object): void;
    };
  };
  const bundle = ruledBundle();
  const mod = core.createModule("deal", {
    localTime: true,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const m = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  edit(m);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  const text = (root: HTMLElement, sel: string) =>
    root.querySelector(sel)?.textContent ?? null;
  return {
    status: [
      text(host.L0, '[data-tile="state"] .cv-rcpt-card__label'),
      text(host.L0, '[data-tile="state"] .cv-rcpt-card__value'),
    ].join(" "),
    // Problems spotted is one chevron row in Checks (#814 item 6); its detail is the text.
    problems: text(host.L0, '[data-problems-row] [data-else="problems"]'),
    // Technical details have no "Where it stands" row (#693 step 5).
    stands: host.L2.querySelector("[data-where-it-stands]"),
  };
}

describe("a ruled deal's page says the outcome on the two lines under its headline (#621, #622)", () => {
  it("reads 'Ruled Not met' on the Status card and names the outcome and side in Problems spotted", async () => {
    const { status, problems } = await ruledLines(() => {});
    expect(status).toBe("Ruled Not met");
    expect(status).not.toMatch(/started/i);
    expect(problems).toBe("Delivery: ruled not met, against the seller");
  });

  it("says no side when the ruling names none, and never a bare 'Ruled'", async () => {
    const { problems } = await ruledLines((m) => {
      for (const r of m["rows"] as { ruling: { against: unknown } | null }[])
        if (r.ruling !== null) r.ruling.against = null;
    });
    expect(problems).toBe("Delivery: ruled not met");
  });

  it("does not list a term ruled met as a problem", async () => {
    const { problems } = await ruledLines((m) => {
      for (const r of m["rows"] as { ruling: { value: unknown } | null }[])
        if (r.ruling !== null) r.ruling.value = "met";
    });
    expect(problems).toBe("None reported.");
  });
});

describe("Technical details carry no 'Where it stands' row (#693 step 5)", () => {
  it.each([
    ["a ruled deal", (): void => {}],
    [
      "an open deal",
      (m: Obj): void => {
        m["settled"] = false;
        m["rows"] = (m["rows"] as Obj[]).map((r) => ({
          ...r,
          status: "agreed_so_far",
          ruling: null,
        }));
      },
    ],
    [
      "an agreement awaiting agreement",
      (m: Obj): void => {
        (m["agreement"] as { value: { state: string } }).value.state =
          "awaiting_agreement";
      },
    ],
  ])("%s: the headline says it once", async (_name, edit) => {
    const { stands } = await ruledLines(edit);
    expect(stands).toBeNull();
  });
});

describe("the offer's pack digest is named for what it is (#1276)", () => {
  const WORDS = "The pack the offer cites, by digest:";
  const labels = async (name: string, carrier: Carrier): Promise<string[]> => {
    const fixture = FIXTURES.find((f) => f.name === name);
    expect(fixture, name).toBeDefined();
    const root = await drawPage(fixture!, carrier);
    const found = [
      ...root.querySelectorAll<HTMLElement>('[data-pack="true"]'),
    ].map((n) => n.textContent ?? "");
    root.parentElement!.remove();
    return found;
  };
  it.each([
    ["keep-copy", "a plain x-deal-v1 copy"],
    ["audit/ard-ruled", "the ARD demo's ruled deal"],
  ])("%s (%s): the note says the pack the offer cites, once", async (name) => {
    expect(await labels(name, null)).toEqual([WORDS]);
  });
  it("never says 'terms pack' on any fixture or carrier", async () => {
    for (const fixture of FIXTURES) {
      for (const carrier of CARRIERS) {
        for (const text of await labels(fixture.name, carrier)) {
          expect(text, `${fixture.name} / ${carrier}`).toBe(WORDS);
        }
      }
    }
  });
});
