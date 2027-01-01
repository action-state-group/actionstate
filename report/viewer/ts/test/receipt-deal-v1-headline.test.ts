// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The receipt headline agrees with the rows below it (capsule-viewer#680, from Steven's ARD run of 2026-11-29): one
 * plain sentence built from who has spoken per term and whether the payment is recorded settled, never a tally, and no
 * "Due" or "not due" for a payment recorded as settled. The three receipts are the run's own pages (bundle and capsulectl
 * report, tests/testdata/ard-run); the variants edit the model the way the callout tests do.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { ARD_RUN, drawPage } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): void;
  };
};
const run = (name: string) => {
  const f = ARD_RUN.find((x) => x.name === `ard-run/${name}`);
  if (f === undefined) throw new Error(`no fixture ${name}`);
  return f;
};
const FAILED =
  "The payment is recorded as failed. No completed payment for the purchase is recorded.";
const text = (e: Element | null): string =>
  (e?.textContent ?? "").replace(/\s+/gu, " ").trim();
const headline = (root: ParentNode): string =>
  text(root.querySelector("h2[data-headline]"));
const rowWords = (root: ParentNode): string[] =>
  [...root.querySelectorAll("[data-row-status]")].map((e) => text(e));
const tiles = (root: ParentNode): string[] =>
  [...root.querySelectorAll("[data-tile]")].map((e) => text(e));

/** A run fixture's model, edited by *edit*, drawn on the holder's own page. */
async function edited(name: string, edit: (m: Obj) => void): Promise<Element> {
  const bundle = run(name).bundle() as Obj;
  const mod = core.createModule("deal", {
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
  const both = document.createElement("div");
  both.append(host.L0, host.L2);
  return both;
}

describe("the run's three receipts say what their rows say", () => {
  it("the ruled deal: the ruling is the headline, the paid term reads 'Payment recorded', no Due tile", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(headline(root)).toBe("Ruled: Delivery not met");
    expect(rowWords(root)).toEqual(["Payment recorded", "Ruled"]);
    expect(tiles(root).join("|")).not.toMatch(/Due/u);
  });

  it("paid, then the seller's 150-of-200 shipment: the seller's statement is the headline, the row says the seller said not met (Sherlock2, #845), no Due tile", async () => {
    const root = await drawPage(run("kestrel-paid-short"), null);
    expect(headline(root)).toMatch(
      /^The seller said delivery was not met\. You can dispute it until /u,
    );
    expect(rowWords(root)).toEqual([
      "Payment recorded",
      "Other side said not met",
    ]);
    expect(tiles(root).join("|")).not.toMatch(/Due/u);
    // The headline and the first screen carry no tally or prefix; "Where it stands" in Technical details keeps its form (#654)
    // but never says "not due" for the paid term.
    expect(text(root.querySelector('[data-surface="top"]'))).not.toMatch(
      /\(\d+ of \d+\)|Terms:/u,
    );
    expect(text(root)).not.toMatch(/not due/iu);
  });

  it("paid, the seller has said, the holder has not: the holder is the one to speak, not the seller", async () => {
    const root = await drawPage(run("alder-clean"), null);
    expect(headline(root)).toBe(
      "Payment recorded. The seller has said how it went; waiting for you to say.",
    );
    expect(headline(root)).not.toMatch(/waiting for the seller/iu);
    expect(rowWords(root)).toEqual(["Payment recorded", "Waiting for you"]);
    expect(tiles(root).join("|")).not.toMatch(/Due/u);
    expect(text(root.querySelector("[data-top-line]"))).not.toMatch(
      /\(\d+ of \d+\)|Terms:/u,
    );
  });
});

describe("settlement and agreement are read per term, not by count", () => {
  const owes = (amount: number) => ({ amount_minor: amount, currency: "BTC" });
  const payeeLegOfTheSamePayment = (m: Obj) => {
    const settle = m.sealed_steps.find((s: Obj) => s.leg !== null);
    m.sealed_steps.push({
      ...settle,
      record: "dd".repeat(32),
      leg: {
        ...settle.leg,
        value: { ...settle.leg.value, leg: "payee_observed" },
      },
    });
  };

  it("two terms owing the same amount and one payment: the copy does not say which it is for, so neither reads as paid, in any row order", async () => {
    const equal = (m: Obj) => {
      m.rows = m.rows.map((r: Obj) =>
        r.id === "delivered"
          ? { ...r, owed_by: "buyer", owed: owes(2000), status: "not_due" }
          : r,
      );
      payeeLegOfTheSamePayment(m);
    };
    const words = async (reverse: boolean) =>
      rowWords(
        await edited("alder-clean", (m) => {
          equal(m);
          if (reverse) m.rows.reverse();
        }),
      );
    // The payer's and the payee's legs of one payment are one payment; two owing terms of one amount leave it ambiguous.
    expect(await words(false)).toEqual(["Waiting for you", "Not due"]);
    expect(await words(true)).toEqual(["Not due", "Waiting for you"]);
  });

  it("a payer's reading in msat and a payee's in sats are one payment that still settles the term", async () => {
    const root = await edited("alder-clean", (m) => {
      const settle = m.sealed_steps.find((s: Obj) => s.leg !== null);
      m.sealed_steps.push({
        ...settle,
        record: "cc".repeat(32),
        leg: {
          ...settle.leg,
          value: { ...settle.leg.value, leg: "payee_observed" },
        },
        money: {
          received: {
            ...settle.money.amount,
            value: { assetCode: "BTC", assetScale: 8, value: "2" },
          },
        },
      });
    });
    expect(rowWords(root)[0]).toBe("Payment recorded");
  });

  it("a payment settles a term only in the unit and scale the term counts in", async () => {
    const withScale = async (value: string, scale: number) =>
      rowWords(
        await edited("alder-clean", (m) => {
          for (const s of m.sealed_steps)
            if (s.leg !== null)
              s.money.amount = {
                ...s.money.amount,
                value: { assetCode: "BTC", assetScale: scale, value },
              };
        }),
      );
    // 2,000 msat is scale 11 and value 2000; the same quantity at scale 8 or another quantity at scale 12 is not recognised.
    expect((await withScale("2000", 11))[0]).toBe("Payment recorded");
    expect((await withScale("2", 8))[0]).toBe("Waiting for you");
    expect((await withScale("2000", 12))[0]).toBe("Waiting for you");
  });

  it("a payment is never assumed for a term whose amount it is not", async () => {
    const root = await edited("alder-clean", (m) => {
      m.rows = m.rows.map((r: Obj) =>
        r.id === "delivered"
          ? { ...r, owed_by: "buyer", owed: owes(3000), status: "not_due" }
          : r,
      );
      // A second, distinct payment of the first term's amount: still nothing for the 3000 term.
      const settle = m.sealed_steps.find((s: Obj) => s.leg !== null);
      m.sealed_steps.push({
        ...settle,
        record: "ff".repeat(32),
        leg: {
          ...settle.leg,
          value: {
            ...settle.leg.value,
            payment_ref: { type: "ln.payment_hash", value: "00".repeat(32) },
          },
        },
      });
    });
    // Two distinct payments of the first term's amount: which one is for it is not said, and none fits the 3000 term.
    expect(rowWords(root)).toEqual(["Waiting for you", "Not due"]);
  });

  it("the payment is the only term and nobody has said: the headline says the payment, not 'nothing is due'", async () => {
    const root = await edited("alder-clean", (m) => {
      m.rows = m.rows
        .filter((r: Obj) => r.id === "paid_as_agreed")
        .map((r: Obj) => ({ ...r, status: "not_due" }));
      for (const s of m.sealed_steps)
        if (s.statements !== null)
          s.statements = { ...s.statements, value: [] };
    });
    expect(headline(root)).toBe("Payment recorded");
  });

  it("'Going as agreed so far' names only the terms both sides said: a payment only the buyer said is not one", async () => {
    const root = await edited("alder-clean", (m) => {
      m.rows = m.rows.map((r: Obj) =>
        r.id === "delivered"
          ? { ...r, status: "agreed_so_far", value: "met" }
          : r,
      );
    });
    expect(headline(root)).toBe("Going as agreed so far");
    const sub = text(root.querySelector("[data-going]"));
    expect(sub).toMatch(/^Both sides said delivery was met\./u);
    expect(sub).not.toMatch(/payment/iu);
    // The window's date is read from the row it belongs to (its own source), not from the list of rows.
    expect(
      root.querySelector('[data-going] [data-ptr$="/window_end"]'),
    ).not.toBeNull();
  });

  it.each([["charged_as_agreed", "charge"]])(
    "names delivery and %s in words, joined, by its short name (capsule-viewer#1346)",
    async (id, word) => {
      const root = await edited("alder-clean", (m) => {
        const said = m.rows.find((r: Obj) => r.id === "delivered");
        const done = { ...said, status: "agreed_so_far", value: "met" };
        // A second term both sides said, so the sentence has a list to join.
        m.rows = [
          ...m.rows.map((r: Obj) => (r.id === "delivered" ? done : r)),
          { ...done, id },
        ];
      });
      const sub = text(root.querySelector("[data-going]"));
      expect(sub).toContain(
        `Both sides said the delivery and ${word} terms were met.`,
      );
    },
  );

  it("both sides' statements in the copy while the report says waiting: the row says both have said", async () => {
    const root = await edited("alder-clean", (m) => {
      const theirs = m.sealed_steps.find(
        (s: Obj) => s.statements !== null && s.book.value === "other",
      );
      m.sealed_steps.push({
        ...theirs,
        record: "ee".repeat(32),
        book: { ...theirs.book, value: "holder" },
      });
    });
    expect(rowWords(root)).toEqual([
      "Payment recorded",
      "Both sides have said",
    ]);
    expect(headline(root)).toBe("Still open: each step is below");
  });
});

describe("the headline follows who has spoken", () => {
  // The seller's record (the other book) and the holder's, by the book each step is in.
  const flip = (book: string) => (m: Obj) => {
    for (const s of m.sealed_steps)
      if (s.statements !== null && s.book.value === "other")
        s.book = { ...s.book, value: book };
  };

  it("the holder has said and the seller has not: waiting for the seller to say", async () => {
    const root = await edited("alder-clean", flip("holder"));
    expect(headline(root)).toBe(
      "Payment recorded. You've said how it went; waiting for the seller to say.",
    );
    expect(rowWords(root)).toEqual([
      "Payment recorded",
      "Waiting for the other side",
    ]);
  });

  it("nobody has said and the payment is recorded: no one has said yet", async () => {
    const root = await edited("alder-clean", (m) => {
      for (const s of m.sealed_steps)
        if (s.statements !== null && s.book.value === "other")
          s.statements = { ...s.statements, value: [] };
    });
    expect(headline(root)).toBe(
      "Payment recorded. Neither side has said yet whether the other terms were met.",
    );
    expect(rowWords(root)).toEqual([
      "Payment recorded",
      "Waiting for the other side",
    ]);
  });

  it("a payment leg that is not settled leaves its term due: the Due tile and 'Not due' stay", async () => {
    const root = await edited("kestrel-paid-short", (m) => {
      for (const s of m.sealed_steps)
        if (s.leg !== null)
          s.leg = { ...s.leg, value: { ...s.leg.value, status: "pending" } };
    });
    expect(rowWords(root)).toContain("Not due");
    expect(tiles(root).join("|")).not.toMatch(/Payment recorded/u);
  });

  it("a payment recorded as failed: no 'Nothing is due yet' and no Due time; the page says the payment failed and nothing is paid", async () => {
    const root = await edited("kestrel-paid-short", (m) => {
      for (const s of m.sealed_steps)
        if (s.leg !== null)
          s.leg = { ...s.leg, value: { ...s.leg.value, status: "failed" } };
      // Nobody has said anything yet: the case that read 'Nothing is due yet'.
      for (const s of m.sealed_steps) s.statements = null;
      m.rows = m.rows
        .filter((r: Obj) => r.owed_by === "buyer")
        .map((r: Obj) => ({ ...r, status: "not_due" }));
    });
    expect(headline(root)).toBe(FAILED);
    expect(tiles(root).some((t) => /^Due/u.test(t))).toBe(false);
    expect(tiles(root).join("|")).toMatch(/Recorded as failed/u);
    // The payment's term says so in its own words, never 'Not due'; the report's status itself is not touched.
    expect(
      rowWords(root).some((w) => /^Payment recorded as failed\./u.test(w)),
    ).toBe(true);
    expect(rowWords(root)).not.toContain("Not due");
    expect(root.textContent ?? "").not.toMatch(/Nothing is due yet/u);
  });

  it("two payment legs: the failed-payment line only when none is recorded as paid", async () => {
    const twoLegs = (second: string) =>
      edited("kestrel-paid-short", (m) => {
        const step = m.sealed_steps.find((s: Obj) => s.leg !== null);
        step.leg = {
          ...step.leg,
          value: { ...step.leg.value, status: "failed" },
        };
        m.sealed_steps.push({
          ...step,

          leg: { ...step.leg, value: { ...step.leg.value, status: second } },
        });
        for (const s of m.sealed_steps) s.statements = null;
        m.rows = m.rows.map((r: Obj) => ({ ...r, status: "not_due" }));
      });
    const paid = await twoLegs("settled");
    expect(headline(paid)).not.toBe(FAILED);
    expect(headline(paid)).not.toBe(FAILED);
    expect(
      rowWords(paid).some((w) => /^Payment recorded as failed/u.test(w)),
    ).toBe(false);
    // A later attempt not yet known: not this line either (every attempt must have failed).
    const pending = await twoLegs("pending");
    expect(headline(pending)).not.toBe(FAILED);
    const bothFailed = await twoLegs("failed");
    expect(headline(bothFailed)).toBe(FAILED);
  });

  it("the other side's record of the same payment as settled: no 'no completed payment' line (Codex P1)", async () => {
    const root = await edited("kestrel-paid-short", (m) => {
      const step = m.sealed_steps.find((s: Obj) => s.leg !== null);
      step.leg = {
        ...step.leg,
        value: { ...step.leg.value, status: "failed" },
      };
      m.sealed_steps.push({
        ...step,
        // The seller's record sits in the other side's book.
        book: { ...step.book, value: "other" },
        leg: {
          ...step.leg,
          value: { ...step.leg.value, leg: "payee", status: "settled" },
        },
      });
      for (const s of m.sealed_steps) s.statements = null;
      m.rows = m.rows.map((r: Obj) => ({ ...r, status: "not_due" }));
    });
    expect(headline(root)).not.toBe(FAILED);
  });

  it("two failed attempts with their own payment references: the term still reads failed, no Due tile (Codex P1)", async () => {
    const root = await edited("kestrel-paid-short", (m) => {
      const step = m.sealed_steps.find((s: Obj) => s.leg !== null);
      const failed = (ref: string) => ({
        ...step.leg,
        value: {
          ...step.leg.value,
          status: "failed",
          payment_ref: { type: "ln.payment_hash", value: ref.repeat(32) },
        },
      });
      step.leg = failed("00");
      m.sealed_steps.push({ ...step, leg: failed("11") });
      for (const s of m.sealed_steps) s.statements = null;
      m.rows = m.rows
        .filter((r: Obj) => r.owed_by === "buyer")
        .map((r: Obj) => ({ ...r, status: "not_due" }));
    });
    expect(headline(root)).toBe(FAILED);
    expect(rowWords(root)).not.toContain("Not due");
    expect(tiles(root).some((t) => /^Due/u.test(t))).toBe(false);
  });

  it("a failed payment for one term and a settled one for another: the failed term keeps its words and loses its Due tile (Codex round 2)", async () => {
    const root = await edited("kestrel-paid-short", (m) => {
      const step = m.sealed_steps.find((s: Obj) => s.leg !== null);
      const base = step.leg.value;
      step.leg = { ...step.leg, value: { ...base, status: "failed" } };
      // A second payment of another amount, settled.
      const other = JSON.parse(JSON.stringify(step));
      other.record = `${String(step.record)}-other`;
      other.leg.value = {
        ...base,
        status: "settled",
        payment_ref: { type: "ln.payment_hash", value: "22".repeat(32) },
      };
      for (const key of Object.keys(other.money ?? {}))
        if (other.money[key]?.value?.value !== undefined)
          other.money[key].value = {
            ...other.money[key].value,
            value: "999999",
          };
      m.sealed_steps.push(other);
      for (const s of m.sealed_steps) s.statements = null;
    });
    expect(headline(root)).not.toBe(FAILED);
    expect(
      rowWords(root).some((w) => /^Payment recorded as failed/u.test(w)),
    ).toBe(true);
  });

  it("every term agreed so far and met: 'Going as agreed so far', who said what under it, no tally", async () => {
    const root = await edited("alder-clean", (m) => {
      m.rows = m.rows.map((r: Obj) => ({
        ...r,
        status: "agreed_so_far",
        value: "met",
      }));
      for (const s of m.sealed_steps) if (s.leg !== null) s.leg = null;
    });
    expect(headline(root)).toBe("Going as agreed so far");
    expect(text(root.querySelector("[data-going]"))).toMatch(
      /^Both sides said .+ were met\. Either side can dispute a term until /u,
    );
  });
});

/** The fixtures hold what the run's pages held (so the tests above read the run, not a stand-in). */
describe("the fixtures are the run's records", () => {
  it("each has its bundle and capsulectl's report, and the Alder deal's rows still read 'waiting' in the report", () => {
    const rows = (run("alder-clean").bundle()["extensions"] as Obj)[
      "x-deal-report/v0"
    ]["agent_input"]["rows"] as Obj[];
    expect(rows.map((r) => r["status"])).toEqual(["waiting", "waiting"]);
    expect(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "ard-run",
          "alder-clean.verify.json",
        ),
        "utf8",
      ),
    ).toContain("VALID");
  });
});

describe("under a ruling the seller's own record is said, with its count (Sherlock2, #682)", () => {
  it("the ruled Kestrel deal: the count read from the seller's delivery record, and that the ruling moves no money", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const line = text(root.querySelector("[data-ruled-line]"));
    expect(line).toMatch(
      /^.+'s own record says it shipped 150 of 200\. The ruling records that\. It doesn't move money\.$/u,
    );
  });

  it("a record that states no count says the term was not met; a ruling that orders a remedy draws no line", async () => {
    const noCount = await edited("kestrel-ruled", (m) => {
      for (const s of m.sealed_steps)
        if (s.observed !== null)
          s.observed = { ...s.observed, value: "partial" };
    });
    expect(text(noCount.querySelector("[data-ruled-line]"))).toMatch(
      /own record says delivery was not met\. The ruling records that\./u,
    );
    const remedy = await edited("kestrel-ruled", (m) => {
      m.rows = m.rows.map((r: Obj) =>
        r.status === "ruled" ? { ...r, remedy: "due" } : r,
      );
    });
    expect(remedy.querySelector("[data-ruled-line]")).toBeNull();
  });

  it("a count only from a partial delivery of the delivery term, from the one statement the ruling can rest on", async () => {
    // Not a partial delivery ("missing:..."): the generic line, never "delivered 50 of 200".
    const missing = await edited("kestrel-ruled", (m) => {
      for (const s of m.sealed_steps)
        if (s.observed !== null)
          s.observed = { ...s.observed, value: "missing:badges_50_of_200" };
    });
    expect(text(missing.querySelector("[data-ruled-line]"))).toMatch(
      /own record says delivery was not met\./u,
    );
    // Two statements of the seller's that the term was not met: which one the ruling rests on is not said, so nothing is.
    const two = await edited("kestrel-ruled", (m) => {
      const theirs = m.sealed_steps.find(
        (s: Obj) =>
          s.statements !== null &&
          s.book.value === "other" &&
          s.observed !== null,
      );
      m.sealed_steps.push({ ...theirs, record: "ab".repeat(32) });
    });
    expect(two.querySelector("[data-ruled-line]")).toBeNull();
  });
});

describe("the steps say what the records say", () => {
  it("the seller's delivery record that states partial and not met says so, with its count, not 'Recorded as done: delivered'", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const titles = [...root.querySelectorAll(".cv-rcpt-step__title")].map((e) =>
      text(e),
    );
    expect(titles).toContain("Shipped 150 of 200, said delivery was not met");
    expect(titles.join("|")).not.toContain("Recorded as done");
    // The book chips give a key's last four characters after an ellipsis, the mocks' form, not a hex run.
    for (const chip of root.querySelectorAll("[data-book-chip]"))
      expect(text(chip)).toMatch(/key …[0-9a-f]{4}$/u);
  });
});

describe("the check list says who checked (Sherlock2, polish bar 3)", () => {
  it("a test this page ran itself and the verifier passed is ✓ (the other side's half too, #701), the rest are reported, and 0 failed is grey", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const state = (key: string) =>
      root
        .querySelector(`[data-trust-row="${key}"]`)
        ?.getAttribute("data-check-state");
    expect(state("graph_closure")).toBe("passed");
    expect(state("interval_coverage")).toBe("passed");
    expect(state("per_record_membership")).toBe("passed");
    // The banner's "Unchanged since it was sealed" is the page's own check of every record's digest and signature: the list's
    // matching rows are ✓ too, and the banner carries no number the list does not show.
    expect(state("checkpoint")).toBe("passed");
    expect(state("producer_signatures")).toBe("passed");
    // The copy carries the other side's signed agreement and the page checked it itself (counterparty-half.ts).
    expect(state("counterparty_half")).toBe("passed");
    // The holder's own capsulectl checked the stamp on the holder's own book (#790 item 4).
    expect(state("witnesses")).toBe("passed");
    expect(root.querySelector("[data-verify-summary]")?.textContent ?? "").toBe(
      "",
    );
    // No tally pills (#713 step 5): the passed rows fold into one row that counts them; the rest stay rows.
    expect(root.querySelectorAll(".cv-rcpt-pill")).toHaveLength(0);
    expect(text(root.querySelector("[data-trust-fold] [data-pill]"))).toMatch(
      /^✓ Checks that passed$/u,
    );
    // The line says which is which and does not say the page re-checked nothing.
    const lede = text(root.querySelector("[data-proof]"));
    expect(lede).toMatch(/A ✓ is a test this page or your verifier checked/u);
    expect(lede).not.toMatch(/^Yes\.|did not re-check/u);
  });

  it("a ✓ says who ran the check, never just \"passed\" (#1623, Sherlock): this page's own, or the holder's own verifier on their own book; the badge and the row name the same checker", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const words = (key: string) => [
      text(root.querySelector(`[data-badge="${key}"] .cv-rcpt-sr`)),
      text(root.querySelector(`[data-trust-row="${key}"] .cv-rcpt-sr`)),
    ];
    expect(words("counterparty_half")).toEqual([
      "Checked here: both verify.",
      "✓ checked by this page",
    ]);
    expect(words("witnesses")).toEqual([
      "Your verifier checked: it verifies.",
      "✓ checked by your verifier",
    ]);
    // The marks stay ✓ and no passed row says the bare word any more.
    for (const row of root.querySelectorAll(
      '[data-trust-row][data-check-state="passed"] .cv-rcpt-sr',
    ))
      expect(text(row)).toMatch(/^✓ checked by (this page|your verifier)$/u);
    // Nothing a reader sees on a passed row says the bare word either: not its hidden state word, not its drawer.
    for (const row of root.querySelectorAll(
      '[data-trust-row][data-check-state="passed"]',
    ))
      expect(text(row)).not.toMatch(/✓ passed/u);
    // A row the verifier only reported keeps its words.
    for (const row of root.querySelectorAll(
      '[data-trust-row][data-check-state="reported"] .cv-rcpt-sr',
    ))
      expect(text(row)).toBe("◐ reported, not checked here");
  });

  it("a copy made to send keeps the passed words (#1623): only the holder's own page says who ran the check", async () => {
    for (const carrier of ["report", "page"] as const) {
      const root = await drawPage(run("kestrel-ruled"), carrier);
      const rows = [
        ...root.querySelectorAll(
          '[data-trust-row][data-check-state="passed"] .cv-rcpt-sr',
        ),
      ];
      for (const row of rows) expect(text(row)).toBe("✓ passed");
      for (const word of root.querySelectorAll(".cv-rcpt-sr"))
        expect(text(word)).not.toMatch(/^✓ checked by /u);
    }
  });

  it("the check list's titles are the mocks' plain words, and the witness row says who checked it and when", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const title = (key: string) =>
      text(
        root.querySelector(`[data-trust-row="${key}"] .cv-rcpt-proof__label`),
      );
    expect(title("counterparty_half")).toMatch(/^.+'s half matches yours$/u);
    expect(title("checkpoint")).toBe("Nothing was changed after sealing");
    expect(title("producer_signatures")).toBe(
      "Each record is signed by a key the deal names",
    );
    expect(title("witnesses")).toMatch(
      /^Public time-stamp · checked by your verifier at /u,
    );
  });

  it("statements read as sentences, the caption naming the speaker", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const titles = [...root.querySelectorAll(".cv-rcpt-step__title")].map((e) =>
      text(e),
    );
    expect(titles).toContain(
      "Your agent recorded that delivery was not met and payment as agreed was met",
    );
    expect(titles.join("|")).not.toMatch(/said: /u);
  });
});

describe("without the strict (Ed25519) result the seal rows are only reported (Sherlock2's rerun check)", () => {
  // The module built from the run's ruled copy, given capsulectl's passing answers and a page verification with or without the
  // strict result (`here`: the runtime has Ed25519). A runtime with no crypto at all draws no receipt (the "unable to verify"
  // page), so the state this checks is the one with SHA-256 but no Ed25519, which the core hands the module as `here: false`.
  let lastClosing: string | null = null;
  let lastSigRow = "";
  async function seals(
    signatures: boolean,
    checkpoint: boolean,
  ): Promise<Record<string, string | null>> {
    const bundle = run("kestrel-ruled").bundle() as Obj;
    const pass = { status: "pass", findings: [] };
    const mod = core.createModule("deal", {
      verification: () => ({
        verifier: "test",
        outcome: "verified",
        here: true,
        strict_pass: { signatures, checkpoint },
        checks: [
          { name: "graph closure", outcome: "verified", detail: "" },
          { name: "interval coverage", outcome: "verified", detail: "" },
          { name: "per record membership", outcome: "verified", detail: "" },
        ],
      }),
      assurance: () => ({
        bundle_digest: "ab".repeat(32),
        witnesses: "withheld",
        countersignatures: [],
        report_checked: "pass",
        checks: {
          producer_signatures: pass,
          interval_coverage: pass,
          graph_closure: pass,
          per_record_membership: pass,
          checkpoint: pass,
        },
        counterparty_half: "verified",
      }),
    });
    const m = await mod.buildModel({
      bundle,
      records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
    const host = {
      L0: document.createElement("div"),
      L1: document.createElement("div"),
      L2: document.createElement("div"),
      depth: "L0",
    };
    mod.render(m, host);
    lastSigRow =
      host.L0.querySelector('[data-trust-row="producer_signatures"]')
        ?.textContent ?? "";
    const state = (key: string) =>
      host.L0.querySelector(`[data-trust-row="${key}"]`)?.getAttribute(
        "data-check-state",
      ) ?? null;
    lastClosing =
      host.L0.querySelector('[data-surface="closing"]')?.firstChild
        ?.textContent ?? null;
    return {
      checkpoint: state("checkpoint"),
      producer_signatures: state("producer_signatures"),
      graph_closure: state("graph_closure"),
    };
  }

  it("the keep copy's un-named footer is for a page that ran the signatures check itself; a verifier's result alone says 'The verifier reported' (Sherlock2 on 4d2302e33)", async () => {
    await seals(true, true);
    expect(lastClosing).toBe(
      "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key.",
    );
    // A page-ran ✓ row says "signed by a key the deal names" once, in its title (hand re-check of c76a0cdb5).
    await seals(true, true);
    expect(lastSigRow.split("signed by a key the deal names").length - 1).toBe(
      1,
    );
    await seals(false, true);
    expect(lastClosing).toMatch(
      /^The verifier reported these records unchanged since sealed and each signed by a key the deal names\. It does not cover whether the other side signed its other records,/u,
    );
  });

  it("a seal row is ✓ only where the strict claim for it passed: with both, one, or none (and the page's own graph check stays ✓)", async () => {
    expect(await seals(true, true)).toEqual({
      checkpoint: "passed",
      producer_signatures: "passed",
      graph_closure: "passed",
    });
    // Plain checks pass and a strict claim does not (a failed or withheld signature or checkpoint): never a ✓ for it.
    expect(await seals(false, true)).toEqual({
      checkpoint: "passed",
      producer_signatures: "reported",
      graph_closure: "passed",
    });
    expect(await seals(true, false)).toEqual({
      checkpoint: "reported",
      producer_signatures: "passed",
      graph_closure: "passed",
    });
    expect(await seals(false, false)).toEqual({
      checkpoint: "reported",
      producer_signatures: "reported",
      graph_closure: "passed",
    });
  });
});

describe("the seal rows read the strict result's own claims, through the module's own page verification", () => {
  // No `verification` in the environment: the module reads the context's page claims and strict result itself (pageVerification), the
  // path where the defect arose. Plain checks pass in every case; only the strict claims vary.
  async function seals(
    strict: unknown,
  ): Promise<Record<string, string | null>> {
    const bundle = run("kestrel-ruled").bundle() as Obj;
    const pass = { status: "pass", findings: [] };
    const mod = core.createModule("deal", {
      assurance: () => ({
        bundle_digest: "ab".repeat(32),
        witnesses: "withheld",
        countersignatures: [],
        report_checked: "pass",
        checks: {
          producer_signatures: pass,
          interval_coverage: pass,
          graph_closure: pass,
          per_record_membership: pass,
          checkpoint: pass,
        },
        counterparty_half: "verified",
      }),
    });
    const m = await mod.buildModel({
      bundle,
      records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
      verification: {
        graphClosure: pass,
        intervalCoverage: pass,
        perRecordMembership: pass,
        capsuleResults: {},
        disclosures: [],
      },
      ...(strict === undefined ? {} : { strict }),
    });
    const host = {
      L0: document.createElement("div"),
      L1: document.createElement("div"),
      L2: document.createElement("div"),
      depth: "L0",
    };
    mod.render(m, host);
    const state = (key: string) =>
      host.L0.querySelector(`[data-trust-row="${key}"]`)?.getAttribute(
        "data-check-state",
      ) ?? null;
    return {
      checkpoint: state("checkpoint"),
      producer_signatures: state("producer_signatures"),
      graph_closure: state("graph_closure"),
    };
  }
  const claims = (signatures: string, checkpoint: string) => ({
    kindOk: true,
    claims: [
      { name: "signatures", status: signatures, findings: [] },
      { name: "checkpoint", status: checkpoint, findings: [] },
    ],
  });

  it("✓ only for a claim that passed: pass, fail, withheld, an unknown kind, and no strict result", async () => {
    expect(await seals(claims("pass", "pass"))).toEqual({
      checkpoint: "passed",
      producer_signatures: "passed",
      graph_closure: "passed",
    });
    expect(await seals(claims("fail", "pass"))).toMatchObject({
      checkpoint: "passed",
      producer_signatures: "reported",
    });
    expect(await seals(claims("pass", "withheld"))).toMatchObject({
      checkpoint: "reported",
      producer_signatures: "passed",
    });
    expect(await seals(claims("withheld", "fail"))).toMatchObject({
      checkpoint: "reported",
      producer_signatures: "reported",
    });
    // A strict result of a kind the page does not read, or none at all (no Ed25519): nothing is ticked.
    expect(
      await seals({ ...claims("pass", "pass"), kindOk: false }),
    ).toMatchObject({
      checkpoint: "reported",
      producer_signatures: "reported",
    });
    // No strict result at all (no Ed25519): the module draws no check list from the page's reading, so there is no row to tick.
    const none = await seals(undefined);
    expect(none["checkpoint"]).not.toBe("passed");
    expect(none["producer_signatures"]).not.toBe("passed");
  });
});
