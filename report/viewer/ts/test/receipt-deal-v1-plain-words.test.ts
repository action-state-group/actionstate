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
  FIXTURES,
  drawPage,
  moduleRegions,
} from "./helpers/receipt-deal-v1-pages.js";
import { renderReceipt } from "../src/receipt.js";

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
      const text = host.textContent ?? "";
      expect(text, fixture.name).not.toMatch(
        /History card's checkpoint may carry it/,
      );
      if (/History card/.test(text)) {
        seen += 1;
        // #639: it says plainly that none is attached and what a History card and its checkpoint are.
        expect(text, fixture.name).toMatch(
          /No History card (of yours|from the (holder|buyer|seller)) is attached to this copy\. A History card is a signed summary that a person or business makes of its own past deals and how they ended\./,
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
          // The lede says "the verifier"; the one line under "For checkers" glosses it (#549, Sherlock2).
          expect(lede.textContent, `${where}: proof lede`).toMatch(
            /\bthe verifier\b/i,
          );
        }
      }
    }
    expect(checkpointed).toBeGreaterThan(0);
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
      "a code that changes if anything in the proof changes except its countersignatures",
    );
    expect(e["deal.inventory.fingerprint"]).toContain(
      "changes if anything in the proof changes except its countersignatures",
    );
    expect(e["deal.drawer.seq"]).toBe("log entry {seq}");
    expect(e["deal.drawer.leaf"]).toBe("checkpoint position {leaf}");
    expect(e["deal.drawer.record"]).toBe("Record ID");
    // #639 (Sherlock2's text): each form says none is attached, what a History card is, and whose
    // card's checkpoint may hold the witness time stamp, with the checkpoint glossed.
    const gloss =
      " is attached to this copy. A History card is a signed summary that a person or business makes of its own past deals and how they ended. ";
    const tail =
      " its checkpoint (a signed summary of the log its deals are kept in) may hold a witness's time stamp.";
    expect(e["deal.proof.witness.note"]).toBe(
      "No History card of yours" + gloss + "If you have one," + tail,
    );
    expect(e["deal.proof.witness.note.report"]).toBe(
      "No History card from the holder" +
        gloss +
        "If the holder has one," +
        tail,
    );
    expect(e["deal.proof.witness.note.adjudicator.buyer"]).toBe(
      "No History card from the buyer" + gloss + "If the buyer has one," + tail,
    );
    expect(e["deal.proof.witness.note.adjudicator.seller"]).toBe(
      "No History card from the seller" +
        gloss +
        "If the seller has one," +
        tail,
    );
  });
});
