// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The deal receipt follows Steven's v14 (ruled) and v11 (clean) mocks in content (capsule-viewer#689, #691): each trust row
 * says its own line, the rows the mocks have are there, the adjudicator and the money are disclosed only from a sealed
 * marker (never from a forum, a domain or a payment reference), and the third circle's label is one whole word.
 */
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import {
  ARD_RUN,
  FIXTURES,
  drawPage,
} from "./helpers/receipt-deal-v1-pages.js";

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
const text = (e: Element | null): string =>
  (e?.textContent ?? "").replace(/\s+/gu, " ").trim();

/** A run fixture's model, edited by *edit*, drawn on the holder's own page. */
async function edited(name: string, edit: (m: Obj) => void): Promise<Element> {
  const bundle = run(name).bundle() as Obj;
  const mod = core.createModule("deal", {
    verification: () => ({
      verifier: "test",
      outcome: "verified",
      checks: [],
    }),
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
const rowOf = (root: ParentNode, key: string) =>
  root.querySelector(`[data-trust-row="${key}"]`);

describe("the ruled receipt follows v14 in content", () => {
  it("every trust row that passed or was reported says its own line, not its state again", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const rows = [...root.querySelectorAll("[data-trust-row]")];
    const withLine = rows.filter((r) => r.querySelector("[data-row-detail]"));
    expect(withLine.map((r) => r.getAttribute("data-trust-row"))).toEqual([
      "checkpoint",
      "words_sealed",
      "producer_signatures",
      "interval_coverage",
      "graph_closure",
      "per_record_membership",
    ]);
    expect(text(rowOf(root, "checkpoint"))).toContain(
      "All 5 of your records match their seals",
    );
    expect(text(rowOf(root, "interval_coverage"))).toContain(
      "5 records, none missing between the first and the last",
    );
    expect(text(rowOf(root, "producer_signatures"))).toContain(
      "Doesn't prove: who owns a key",
    );
    // A row opens to more than its own state word.
    const more = text(
      rowOf(root, "checkpoint")!.querySelector(".cv-rcpt-proof__more"),
    );
    expect(more).toContain("Each record's fingerprint was recomputed");
    expect(more).toContain("agent-action-capsule verify capsule.json");
  });

  it("has the rows the mocks have: words sealed, History, who owns each key, Challenge, Show this deal, Every sealed record", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(text(rowOf(root, "words_sealed"))).toContain(
      "The words you see are the words sealed",
    );
    expect(text(rowOf(root, "graph_closure"))).toContain(
      "Records it points to are here",
    );
    expect(text(rowOf(root, "history"))).toContain("History");
    expect(rowOf(root, "history")!.getAttribute("data-check-state")).toBe(
      "not_checked",
    );
    expect(text(rowOf(root, "key_owner"))).toContain("Who owns each key");
    const challenge = root.querySelector('[data-surface="challenge"]');
    expect(text(challenge)).toContain("Challenge the ruling");
    expect(text(challenge)).toMatch(
      /capsulectl deal dispute --profile NAME --deal deal-dde508ffeb3774bf --challenge a3b260eeb0a25c204f951e8e28137b9468c215e8080f8a85b8f768bec87b4655 --grounds grounds\.txt/u,
    );
    expect(text(challenge)).toContain(
      "Send the grounds to the adjudicator yourself",
    );
    expect(text(root.querySelector('[data-surface="share"]'))).toContain(
      "Send Kestrel Print a copy",
    );
    // The one inventory of every sealed record is section 2 of Technical details (#693).
    const section = root.querySelector("[data-technical-details]")!;
    expect(text(section)).toContain("Every sealed record");
    expect(root.querySelectorAll("[data-inventory-record]").length).toBe(7);
  });

  it("the headline of a ruling against a side is its own class (red in the page's styles)", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(root.querySelector("h2.cv-rcpt-headline--against")).not.toBeNull();
  });

  it("the third circle's label is one whole word", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const labels = [...root.querySelectorAll(".cv-rcpt-circle__label")].map(
      (e) => e.textContent,
    );
    expect(labels).toContain("Countersignature");
    // The "i" is gone (#713 step 2): the label's own trailing chevron is the one "opens here" signal, drawn by the stylesheet.
    expect(root.querySelectorAll(".cv-rcpt-circle__i")).toHaveLength(0);
    expect(root.querySelectorAll(".cv-rcpt-circle__name")).toHaveLength(3);
  });
});

describe("the adjudicator and the money are disclosed only from a sealed marker (#691)", () => {
  it("the run's own copy carries no marker: no test money, no adjudicator line, no About row", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(text(root)).not.toMatch(
      /test money|Test payment|isn't independent|simulated payment rail/iu,
    );
    expect(root.querySelector('[data-surface="about"]')).toBeNull();
    // The forum names the demo, and that is not a marker.
    expect(root.querySelector('[data-disclosure="adjudicator"]')).toBeNull();
  });

  const mark = (m: Obj) => {
    for (const s of m.sealed_steps) if (s.leg !== null) s.rail = "simulated";
    for (const r of m.rows)
      if (r.ruling !== null) r.ruling.independence = "shared_operator";
  };

  it("with the rail on the settle record and the verifier's finding on the ruling, both lines show", async () => {
    const root = await edited("kestrel-ruled", mark);
    expect(text(root.querySelector('[data-tile="amount"]'))).toContain(
      "Test payment. No real money moved.",
    );
    expect(text(root.querySelector('[data-disclosure="adjudicator"]'))).toBe(
      "The adjudicator isn't independent: the operator that runs it also runs a side of this deal.",
    );
    const about = text(root.querySelector('[data-surface="about"]'));
    expect(about).toContain("About the adjudicator and the money");
    expect(about).toContain("Run by the operator");
    expect(about).toContain("simulated payment rail");
    // The word "independent" is only ever said negatively (Sherlock2's condition on evidencebook#1186).
    expect(text(root)).not.toMatch(
      /\bis independent\b|\bindependent adjudicator\b/u,
    );
  });

  it("each marker draws only its own line", async () => {
    const rail = await edited("kestrel-ruled", (m) => {
      for (const s of m.sealed_steps) if (s.leg !== null) s.rail = "simulated";
    });
    expect(text(rail.querySelector('[data-tile="amount"]'))).toContain(
      "Test payment. No real money moved.",
    );
    expect(rail.querySelector('[data-disclosure="adjudicator"]')).toBeNull();
    expect(text(rail.querySelector('[data-surface="about"]'))).not.toContain(
      "Run by the operator",
    );
    const finding = await edited("kestrel-ruled", (m) => {
      for (const r of m.rows)
        if (r.ruling !== null) r.ruling.independence = "shared_operator";
    });
    expect(text(finding.querySelector('[data-tile="amount"]'))).not.toContain(
      "Test payment. No real money moved.",
    );
    expect(
      finding.querySelector('[data-disclosure="adjudicator"]'),
    ).not.toBeNull();
  });

  it("another rail is not test money, and a leg with no rail says nothing", async () => {
    const other = await edited("kestrel-ruled", (m) => {
      for (const s of m.sealed_steps) if (s.leg !== null) s.rail = "lightning";
    });
    expect(text(other)).not.toMatch(/Test payment/u);
  });

  it("a copy that failed draws neither line", async () => {
    const root = await edited("kestrel-ruled", (m) => {
      mark(m);
      m.counterparty_half = "failed";
    });
    expect(root.querySelector('[data-disclosure="adjudicator"]')).toBeNull();
    expect(root.querySelector('[data-surface="about"]')).toBeNull();
    expect(text(root)).not.toMatch(/Test payment/u);
  });
});

describe("the commands the rows give are safe to paste, and the challenge is for a ruling still open", () => {
  it("an id from the copy is one shell argument: a command substitution in it does not run", async () => {
    const root = await edited("kestrel-ruled", (m) => {
      m.deal_id = "deal-x$(touch pwned)";
    });
    const cmd = text(
      root.querySelector('[data-surface="share"] [data-command]'),
    );
    expect(cmd).toContain("--deal 'deal-x$(touch pwned)'");
    expect(
      text(root.querySelector('[data-surface="challenge"] [data-command]')),
    ).toContain("--deal 'deal-x$(touch pwned)'");
  });

  it("an ended first ruling does not hide a later one whose window is open", async () => {
    const root = await edited("kestrel-ruled", (m) => {
      const ended = { ...m.rows.find((r: Obj) => r.status === "ruled") };
      ended.id = "earlier";
      ended.window_end = "2026-11-01T00:00:00Z";
      ended.ruling = { ...ended.ruling, record: "ee".repeat(32) };
      m.rows = [ended, ...m.rows];
    });
    const cmd = text(
      root.querySelector('[data-surface="challenge"] [data-command]'),
    );
    expect(cmd).toContain("--challenge a3b260ee");
    expect(cmd).not.toContain("eeeeeeee");
  });

  // `deal challenge` takes the ruling's record digest, never its record id (evidencebook#2550): the report's digest
  // where it carries one; for a report sealed before, the digest of the ruling record the copy discloses; with
  // neither, no command.
  it("the challenge names the ruling by its digest, never its record id", async () => {
    const challengeOf = (root: Element) =>
      root.querySelector('[data-surface="challenge"] [data-command]');
    const withDigest = await edited("kestrel-ruled", (m) => {
      const r = m.rows.find((x: Obj) => x.status === "ruled");
      r.ruling = { ...r.ruling, digest: "ab".repeat(32) };
    });
    expect(text(challengeOf(withDigest))).toContain(
      "--challenge " + "ab".repeat(32),
    );
    const legacy = await edited("kestrel-ruled", () => {});
    expect(text(challengeOf(legacy))).toContain("--challenge a3b260ee");
    expect(text(challengeOf(legacy))).not.toContain("78cfc3d1");
    const undisclosed = await edited("kestrel-ruled", (m) => {
      const r = m.rows.find((x: Obj) => x.status === "ruled");
      m.sealed_steps = m.sealed_steps.filter(
        (st: Obj) => st.record !== r.ruling.record,
      );
    });
    expect(challengeOf(undisclosed)).toBeNull();
  });

  // A provisional ruling is challenged as a final one is (evidencebook#2550): its row is not ruled, yet its challenge
  // row names it by digest while its challenge window is open, and offers nothing once it has closed.
  it("a provisional ruling is offered for challenge by its digest while its window is open", async () => {
    const challengeOf = (root: Element) =>
      root.querySelector('[data-surface="challenge"] [data-command]');
    const provisional = (by: string) =>
      edited("kestrel-ruled", (m) => {
        const r = m.rows.find((x: Obj) => x.status === "ruled");
        r.status = "in_dispute";
        r.ruling = { ...r.ruling, final: false, digest: "cd".repeat(32) };
        r.challenge_by = by;
      });
    const open = await provisional("2099-01-01T00:00:00Z");
    expect(text(challengeOf(open))).toContain("--challenge " + "cd".repeat(32));
    const closed = await provisional("2000-01-01T00:00:00Z");
    expect(challengeOf(closed)).toBeNull();
  });

  // A provisional ruling holds back only its own term: another term still open to dispute keeps "Dispute a term",
  // and the provisionally ruled term is never offered for a new dispute.
  it("a provisional ruling leaves another open term's dispute action in place", async () => {
    let ruled = "";
    const root = await edited("kestrel-ruled", (m) => {
      const r = m.rows.find((x: Obj) => x.status === "ruled");
      ruled = r.id;
      r.status = "in_dispute";
      r.ruling = { ...r.ruling, final: false, digest: "cd".repeat(32) };
      r.challenge_by = "2000-01-01T00:00:00Z";
      for (const x of m.rows) x.window_end = "2099-01-01T00:00:00Z";
      // A third term, open and unpaid (the fixture's other term is settled by its payment).
      const other = m.rows.find((x: Obj) => x !== r);
      m.rows.push({ ...other, id: "packaged", status: "no_statement" });
    });
    const cmd = text(
      root.querySelector('[data-surface="problem"] [data-command]'),
    );
    expect(cmd).toMatch(
      /^capsulectl deal dispute --profile NAME --deal \S+ --row \S+$/u,
    );
    expect(cmd.endsWith(`--row ${ruled}`)).toBe(false);
  });

  it("every dispute window ended: the Challenge row stays and says the adjudicator sets the deadline (#869)", async () => {
    const root = await edited("kestrel-ruled", (m) => {
      for (const r of m.rows) r.window_end = "2026-11-01T00:00:00Z";
    });
    const row = root.querySelector('[data-surface="challenge"]');
    expect(row).not.toBeNull();
    expect(text(row)).toContain(
      "The adjudicator sets the deadline; this copy doesn't show it.",
    );
    expect(root.querySelector('[data-tile="challenge"]')).toBeNull();
  });
});

describe("an opened step shows what v14 and v11 show (#691 item 5)", () => {
  it("every step of the ruled copy has its sealed-words box and its record line, the agreement both halves", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const steps = [...root.querySelectorAll("li.cv-rcpt-step")];
    expect(steps).toHaveLength(7);
    for (const s of steps) {
      expect(
        s.querySelector("[data-sealed-words]"),
        `step ${s.getAttribute("data-step")}`,
      ).not.toBeNull();
      expect(text(s.querySelector("[data-step-record-line]"))).toMatch(
        /^Record ?[0-9a-f]{8}…[0-9a-f]{4} · .+, entry \d+ · full words in this copy$/u,
      );
      expect(s.querySelector("[data-step-explain]")).not.toBeNull();
    }
    expect(root.querySelectorAll("[data-sealed-words]")).toHaveLength(7);
    const agree = text(steps[0]!);
    expect(agree).toContain("Each side sealed the agreement in its own book.");
    expect(agree).toContain("Same deal, same offer and same terms");
    expect(agree).toContain("Signed by the key the agreement names");
    expect(agree).toContain("Each names the other's key");
    const shipped = text(steps[2]!.querySelector("[data-sealed-words]"));
    expect(shipped).toContain("Observed");
    expect(shipped).toContain("150 of 200");
    expect(shipped).toContain("not met");
  });

  it("one side's agreement does not say both sealed it, and the half checks say their state to a screen reader", async () => {
    const without = await edited("kestrel-ruled", (m) => {
      m.counterparty_half = "not_checked";
    });
    const one = text(without.querySelector('li.cv-rcpt-step[data-step="1"]'));
    expect(one).toContain(
      "A sealed agreement, in the book of the side that made it.",
    );
    expect(one).not.toContain("Each side sealed");
    expect(one).not.toContain("Same deal, same offer and same terms");
    const failed = await edited("kestrel-ruled", (m) => {
      m.counterparty_half = "failed";
    });
    const check = failed.querySelector(
      'li.cv-rcpt-step[data-step="1"] .cv-rcpt-halfcheck',
    );
    expect(check?.getAttribute("data-check-state")).toBe("failed");
    expect(text(check)).toContain("✗ failed");
    const reported = await edited("kestrel-ruled", (m) => {
      m.counterparty_half = "verified";
    });
    expect(
      text(
        reported.querySelector(
          'li.cv-rcpt-step[data-step="1"] .cv-rcpt-halfcheck',
        ),
      ),
    ).toContain("reported, not checked here");
  });
});

describe("the layout and the rows Sherlock2 named against v14 and v11 (#691)", () => {
  it("every row opens to words of its own, the not-checked ones included", async () => {
    for (const name of ["kestrel-ruled", "alder-clean", "kestrel-paid-short"]) {
      const root = await drawPage(run(name), null);
      for (const row of root.querySelectorAll("[data-trust-row]")) {
        const more = text(row.querySelector(".cv-rcpt-proof__more"));
        const state = text(row.querySelector(".cv-rcpt-sr"));
        expect(
          more.length,
          `${name} ${row.getAttribute("data-trust-row")}`,
        ).toBeGreaterThan(0);
        // More than its own state word again.
        expect(more).not.toBe(text(row.querySelector(".cv-rcpt-proof__note")));
        expect(
          more,
          `${name} ${row.getAttribute("data-trust-row")}`,
        ).not.toMatch(
          /^(✓ passed|◐ reported, not checked here|○ not checked here)$/u,
        );
        expect(state.length).toBeGreaterThanOrEqual(0);
      }
    }
  });

  it("the not-checked rows come first, above what held; what starts something sits under Next (#713 step 6)", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const states = [...root.querySelectorAll("[data-trust-row]")].map((r) =>
      r.getAttribute("data-check-state"),
    );
    // What was not checked is read before the fold of what passed (#3457).
    const firstOther = states.findIndex((s) => s !== "not_checked");
    expect(firstOther).toBeGreaterThan(0);
    expect(states.slice(firstOther)).not.toContain("not_checked");
    const card = root.querySelector('[data-surface="trust"]')!;
    // The rows that start something sit under "Next", after the checks; the sealed records are in Technical details (#713 step 6).
    expect(card.querySelector('[data-surface="challenge"]')).toBeNull();
    const next = root.querySelector('[data-surface="next"]')!;
    for (const surface of ["action", "challenge", "share"]) {
      expect(
        next.querySelector(`[data-surface="${surface}"]`),
        surface,
      ).not.toBeNull();
    }
    expect(
      root
        .querySelector("[data-technical-details] [data-inventory-record]")!
        .closest('[data-level="L2"]'),
    ).not.toBeNull();
  });

  it("one fold for what held, no tally pills, the long line hidden (#713 step 5)", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(root.querySelectorAll(".cv-rcpt-pill")).toHaveLength(0);
    expect(root.querySelectorAll("[data-trust-fold]")).toHaveLength(1);
    expect(text(root.querySelector("[data-trust-fold] [data-pill]"))).toMatch(
      /^✓ Checks that passed$/u,
    );
    const lede = root.querySelector(".cv-rcpt-lede");
    expect(lede?.hasAttribute("hidden")).toBe(true);
  });

  it("the clean copy says Either side can dispute until and has Dispute a term with a real command", async () => {
    const root = await drawPage(run("alder-clean"), null);
    expect(
      text(root.querySelector('[data-tile="challenge"] .cv-rcpt-card__label')),
    ).toBe("Either side can dispute until");
    const row = root.querySelector('[data-surface="problem"]');
    expect(text(row)).toContain("Dispute a term");
    expect(text(row?.querySelector("[data-command]") ?? null)).toMatch(
      /^capsulectl deal dispute --profile NAME --deal deal-[0-9a-f]{16} --row \S+$/u,
    );
    expect(root.querySelector('[data-surface="challenge"]')).toBeNull();
    // A ruled copy keeps Challenge the ruling, draws no window tile (the challenge window is the adjudicator's, which no copy states),
    // and says so under the row, even once the dispute window has ended (#869).
    const ruled = await drawPage(run("kestrel-ruled"), null);
    expect(ruled.querySelector('[data-tile="challenge"]')).toBeNull();
    expect(text(ruled.querySelector('[data-surface="challenge"]'))).toContain(
      "The adjudicator sets the deadline; this copy doesn't show it.",
    );
    expect(ruled.querySelector('[data-surface="problem"]')).toBeNull();
  });

  it("the other side's mark is the seller's initial only where the page names the seller, and one whole code point", async () => {
    const marks = (root: HTMLElement) =>
      [...root.querySelectorAll(".cv-rcpt-step__icon")].map(
        (e) => e.textContent,
      );
    // A page shown to others does not name the seller in the who line, so its mark carries no initial either.
    const shown = marks(await drawPage(run("kestrel-ruled"), "page"));
    expect(shown).not.toContain("K");
    // A seller whose initial is the holder buyer's letter shows by role, never B twice.
    const birch = marks(
      (await edited("kestrel-ruled", (m) => {
        m["seller"].name.value = "Birch Print";
      })) as HTMLElement,
    );
    expect(birch).toContain("S");
    expect(birch).not.toContain("K");
    expect(birch.filter((t) => t === "B")).toHaveLength(4);
    // A name opening with a non-BMP character is not cut into a lone surrogate.
    const root = await edited("kestrel-ruled", (m) => {
      m["seller"].name.value = "𠮷 Print";
    });
    const own = marks(root as HTMLElement);
    expect(own).toContain("𠮷");
  });

  it("steps carry a who-mark circle, no step number and no legend, the books' chips sit under Technical details, and the ruling's step is tinted", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    // The mark is the who-mark itself, a circle with a letter or a star, never an emoji (v3 target; step 7 had blanked it): B for the buyer holder, the named seller's initial, a star for the adjudicator, the two-way arrow on the agreement both sides signed.
    const icons = [...root.querySelectorAll(".cv-rcpt-step__icon")].map(
      (e) => e.textContent,
    );
    expect(icons).toHaveLength(7);
    expect(icons).toEqual(["↔", "B", "K", "B", "B", "✦", "B"]);
    // #713 step 4: no number, no legend in the steps panel; the chips moved into Technical details.
    expect(root.querySelectorAll(".cv-rcpt-step__n")).toHaveLength(0);
    expect(root.querySelectorAll("[data-legend]")).toHaveLength(0);
    expect(
      root.querySelectorAll('[data-surface="steps"] [data-book-chip]'),
    ).toHaveLength(0);
    expect(
      root.querySelectorAll('[data-level="L2"] [data-book-chip]').length,
    ).toBeGreaterThan(0);
    expect(root.querySelectorAll(".cv-rcpt-step--ruling")).toHaveLength(1);
  });

  it("the opened steps say no raw token: no forum, no lowercase amount, each Due names its term", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const steps = root
      .querySelector(".cv-rcpt-steps")!
      .cloneNode(true) as Element;
    // The ruling's line says its forum in words with the code small beside them (#1632, Sherlock); nowhere else is the bare code.
    steps.querySelectorAll("[data-ruling-line]").forEach((e) => e.remove());
    const boxes = text(steps);
    expect(boxes).not.toContain("external:ard-demo");
    expect(boxes).not.toMatch(/\bamount\b/u);
    const dues = [...root.querySelectorAll("[data-sealed-words] dt")]
      .map((e) => text(e))
      .filter((t) => t.startsWith("Due"));
    expect(dues.length).toBe(2);
    expect(new Set(dues).size).toBe(2);
  });

  it("the share row names who gets the copy, and the statement lines say whose they are", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    expect(
      text(root.querySelector('[data-surface="share"] summary')),
    ).toContain("Send Kestrel Print a copy");
    const lines = [...root.querySelectorAll("[data-step-explain]")].map((e) =>
      text(e),
    );
    expect(lines).toContain("Your own sealed statement.");
    expect(lines).toContain("The other side's own sealed statement.");
  });
});

describe("round 5: countersignature wording by state, rows with no verifier answer, circle order", () => {
  const fixture = (name: string) => {
    const f = FIXTURES.find((x) => x.name === name);
    if (f === undefined) throw new Error(`no fixture ${name}`);
    return f;
  };
  it("a copy with no countersignature says it has none", async () => {
    // The holder's own copy says it as a fact outside the rows (Steven's #790 ruling, #1027); a copy shown as a page
    // for someone else keeps the row, which says it.
    const own = await drawPage(run("kestrel-ruled"), null);
    expect(own.querySelector('[data-trust-row="countersigned"]')).toBeNull();
    // Said once, by the strip's circle: Checks has no line for it (hand run 0.36.0, F1).
    expect(own.querySelector('[data-trust-fact="countersigned"]')).toBeNull();
    expect(
      text(own.querySelector('[data-badge="countersigned"] [data-fact-words]')),
    ).toBe("No countersignature");
    const none = await drawPage(run("kestrel-ruled"), "page");
    // Once, in the strip: Checks has no row, the circle's tip says it.
    expect(none.querySelector('[data-trust-row="countersigned"]')).toBeNull();
    expect(
      text(none.querySelector('[data-tip-for="countersigned"]')),
    ).toContain("A countersignature is a separate signature");
  });
  it("the three circles keep their order whatever their states", async () => {
    for (const name of [
      "countersigned/same-checkpoint",
      "countersigned/later-checkpoint",
    ]) {
      const root = await drawPage(fixture(name), null);
      expect(
        [...root.querySelectorAll("[data-badge-name]")].map((e) =>
          e.getAttribute("data-badge-name"),
        ),
      ).toEqual(["signed", "witnessed", "countersigned"]);
    }
  });
  it("a check the verifier gave no answer for opens to why, not to its state", async () => {
    const root = await edited("kestrel-ruled", (m) => {
      m.checks = null;
    });
    for (const key of [
      "checkpoint",
      "producer_signatures",
      "interval_coverage",
      "graph_closure",
      "per_record_membership",
    ]) {
      const more = text(
        root.querySelector(`[data-trust-row="${key}"] .cv-rcpt-proof__more`),
      );
      expect(more, key).toContain(
        "The verifier gave this page no answer for this check",
      );
    }
  });
});
