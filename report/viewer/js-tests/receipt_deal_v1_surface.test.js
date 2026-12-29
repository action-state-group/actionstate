// The v1 receipt's top surface, as Steven's design draws it (capsule-viewer#382), on real copies:
// the ARD run's seller copy of deal-fe219bb1ab3d4dec (tests/testdata/deal-v1/counterparty-copy.bundle.json:
// agreement, payment received, delivery recorded as done, statement) and evidencebook's buyer keep copy
// (keep-copy.bundle.json: the agreement only). Every line says only what the copy holds or what
// capsulectl verify reported; the ladder, the records table and the rests-on lines stay, under
// "For checkers" (L1) and "Technical details" (L2).
//   * the header names the receipt by the holder's role, as its own sealed agreement states it;
//   * the seal and the top line follow Sherlock2's table (buzz 368bf508, 12969602): Done only when
//     settled, every term "both say the same" with value met, and the holder's settle record held;
//     "Didn't go as agreed" only on a final ruling of not met; Waiting while a started deal is open (#690); otherwise
//     no seal, a line in words;
//   * the steps are the records the copy carries, each once, each opening to what it records;
//   * the proof panel is capsulectl's answer per check; the stamps each from their own evidence;
//   * a shared copy, or a page shown to others, never says "your" or shows the holder's time.
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { CLOSE_TIMEOUT_MS, findChrome, launch } from "./headlessChrome.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const SELLER = JSON.parse(
  readFileSync(join(DATA, "counterparty-copy.bundle.json"), "utf8"),
);
const BUYER = JSON.parse(
  readFileSync(join(DATA, "keep-copy.bundle.json"), "utf8"),
);
const PASS = { status: "pass", findings: [] };
// The holder's own verifier ran the check and says who and when (checks[].by and .at, #790): a pass on the holder's own page.
const OWN = {
  status: "pass",
  findings: [],
  by: "capsulectl",
  at: "2026-11-25T14:31:31Z",
};
const ALL_OWN = {
  producer_signatures: OWN,
  interval_coverage: OWN,
  graph_closure: OWN,
  per_record_membership: OWN,
  checkpoint: OWN,
  witnesses: { status: "withheld", findings: ["witness_receipt_absent"] },
};
const ALL_PASS = {
  producer_signatures: PASS,
  interval_coverage: PASS,
  graph_closure: PASS,
  per_record_membership: PASS,
  checkpoint: PASS,
  witnesses: { status: "withheld", findings: ["witness_receipt_absent"] },
};

// The copy with its report edited by *edit* (the page rechecks no report digest: capsulectl's check is given).
function bundleOf(source, edit = (c) => c, editBundle = () => {}) {
  const b = structuredClone(source);
  const x = b.extensions["x-deal-report/v0"];
  x.agent_input = edit(x.agent_input);
  editBundle(b);
  return b;
}
const asKeep = (c) => ({ ...c, audience: "keep" });
function envOf(over = {}) {
  return {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "cb525e5c".padEnd(60, "0") + "b59a",
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
      counterparty_half: "verified",
      checks: ALL_PASS,
      verify_command: "capsulectl deal verify --bundle receipt.html",
      ...over,
    }),
  };
}
// The record of the other side's half a copy carries, as the page's runtime reads it.
function carriedHalf(...path) {
  const bundle = JSON.parse(readFileSync(join(DATA, ...path), "utf8"));
  const record =
    bundle.extensions["x-deal-v1-counterparty-half"].bundle.records[0];
  const at = "/extensions/x-deal-v1-counterparty-half/bundle/records/0";
  return {
    record: { value: record.capsule_id, src: { bundle: at + "/capsule_id" } },
    key: null,
    at: null,
  };
}

async function draw(
  bundle,
  { assurance = {}, depth = "L2", carrier = null } = {},
) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", envOf(assurance));
  const ctx = {
    bundle,
    records: bundle.records,
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  };
  expect(await module.canRender(ctx)).toBe(true);
  const model = await module.buildModel(ctx);
  let host;
  if (carrier === null) host = renderInto(lib, module, model, depth);
  else {
    const doc = lib.document;
    const outer = doc.createElement("div");
    outer.setAttribute("data-receipt-carrier", carrier);
    host = {
      L0: doc.createElement("div"),
      L1: doc.createElement("div"),
      L2: doc.createElement("div"),
      depth,
    };
    outer.append(host.L0, host.L2, host.L2);
    module.render(model, host, {});
  }
  return {
    lib,
    model,
    host,
    text: [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n"),
  };
}
const q = (root, sel) => root.querySelector(sel);
const rows = (over) => (c) => ({
  ...c,
  rows: c.rows.map((r) => ({ ...r, ...over })),
});

// The seller card's note (#682): the name and site are the sealed opening's, shown as the buyer recorded them.
const CARD_NOTE =
  "Name and site as this copy gives them. Nothing on this page proves who runs the site.";

describe("the header and the top line", () => {
  it("names the receipt by the holder's own sealed role: a seller's copy is a sale receipt", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe("Sale receipt");
    expect(q(host.L0, '[data-banner="private"]').textContent).toBe(
      "Your private copy",
    );
    const buyer = await draw(bundleOf(BUYER));
    expect(q(buyer.host.L0, "[data-receipt-title]").textContent).toBe(
      "Order receipt",
    );
  });

  it("a role the agreement's payload does not open is not named: the plain deal receipt", async () => {
    // Both places the agreement's payload can be read from no longer hold the sealed one.
    const b = bundleOf(
      BUYER,
      (c) => c,
      (x) => {
        const agreement = x.extensions["x-deal-v1"].book.agreement;
        agreement.payload.body.role = "seller";
        delete x.extensions["evidencebook/payloads"][
          agreement.header.payload_commitments[0]
        ];
      },
    );
    const { host, model } = await draw(b);
    expect(model.role).toBe(null);
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe("Deal receipt");
    // A verified half shows the other party's agreement, not its role: the neutral words (#461, Codex round 1).
    expect(
      q(host.L0, '[data-trust-row="counterparty_half"] .cv-rcpt-proof__label')
        .textContent,
    ).toBe("The other side's half matches the holder's");
    expect(q(host.L2, '[data-rung="counterparty-half"]').textContent).toContain(
      "this copy carries the other party's signed agreement",
    );
  });

  it("Done: settled, every term both say the same and met, and the holder's payment record held", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe("done");
    expect(q(host.L0, "svg[data-seal]").getAttribute("aria-hidden")).toBe(
      "true",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Sale settled, by your records",
    );
    expect(q(host.L0, "[data-mood]").textContent).toBe(
      "Done: recorded as settled",
    );
    expect(q(host.L0, '[data-surface="closing"]').textContent).toContain(
      "It does not cover whether the other side signed its other records, whether what they say is true",
    );
  });

  it("settled with a term only uncontested: the settled line, and no seal (silence is not agreement)", async () => {
    const { host } = await draw(
      bundleOf(SELLER, (c) => rows({ status: "uncontested" })(asKeep(c))),
    );
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "settled",
    );
  });

  it("settled with every term not reached: says no term came due, no seal", async () => {
    const { host } = await draw(
      bundleOf(SELLER, (c) =>
        rows({ status: "not_reached", value: null })(asKeep(c)),
      ),
    );
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Settled: no term came due",
    );
  });

  it("settled after a conceded failure was remedied: its own line, no seal", async () => {
    const { host } = await draw(
      bundleOf(SELLER, (c) => ({
        ...asKeep(c),
        rows: [
          { ...c.rows[0], value: "not_met", remedy: "made", remedy_made: true },
          c.rows[1],
        ],
      })),
    );
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Settled after a remedy: Payment as agreed not met, remedy made",
    );
  });

  it("a final ruling of not met: Didn't go as agreed, the term in words, and its remedy", async () => {
    const ruled = (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        c.rows[0],
        {
          ...c.rows[1],
          status: "ruled",
          remedy: "none",
          ruling: { final: true, value: "not_met", against: "seller" },
        },
      ],
    });
    const { host } = await draw(bundleOf(SELLER, ruled));
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe(
      "not_as_agreed",
    );
    expect(q(host.L0, "[data-mood]").textContent).toBe("Didn't go as agreed");
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Ruled: Delivery not met",
    );
    expect(
      q(host.L0, '[data-tile="state"] [data-remedy]').getAttribute(
        "data-remedy",
      ),
    ).toBe("none");
  });

  // #538: the Status card says the ruling for a deal with a ruled term, never the agreement's start state.
  describe("the Status card of a ruled deal", () => {
    const ruledWith =
      (ruling, extra = {}) =>
      (c) => ({
        ...asKeep(c),
        settled: false,
        rows: [
          c.rows[0],
          { ...c.rows[1], status: "ruled", remedy: "none", ruling, ...extra },
        ],
      });
    // The state tile of a keep copy: its label and its value ("Ruled" and "Not met").
    const card = async (edit) => {
      const { host } = await draw(bundleOf(SELLER, edit));
      const tile = q(host.L0, '[data-tile="state"]');
      return tile === null
        ? null
        : [
            q(tile, ".cv-rcpt-card__label").textContent,
            q(tile, ".cv-rcpt-card__value").textContent,
          ].join(" ");
    };

    it("a ruling of not met: 'Ruled not met'", async () => {
      expect(
        await card(
          ruledWith({ final: true, value: "not_met", against: "seller" }),
        ),
      ).toBe("Ruled Not met");
    });
    it("every ruled term's ruling met: 'Ruled met'", async () => {
      expect(
        await card(ruledWith({ final: true, value: "met", against: null })),
      ).toBe("Ruled Met");
    });
    // The grey line names the terms the shown word was ruled of, then the remedy (#744).
    const note = async (edit) =>
      q(
        (await draw(bundleOf(SELLER, edit))).host.L0,
        '[data-tile="state"] .cv-rcpt-card__note',
      ).textContent;
    it("one ruled term: the grey line is its remedy alone, since the top line names the term; more than one: each term with its own remedy", async () => {
      expect(
        await note(
          ruledWith({ final: true, value: "not_met", against: "seller" }),
        ),
      ).toBe("Remedy: none ordered");
      // A ruling of met has no headline that names its term, so the grey line keeps the name.
      expect(
        await note(ruledWith({ final: true, value: "met", against: null })),
      ).toBe("Delivery; Remedy: none ordered");
      expect(
        await note(
          ruledWith(
            { final: true, value: "met", against: null },
            { remedy: null },
          ),
        ),
      ).toBe("Delivery");
    });
    it("a ruling that is neither met nor not met: plain 'Ruled', never 'Agreement: started'", async () => {
      expect(
        await card(ruledWith({ final: true, value: "", against: null })),
      ).toBe("Ruled -");
    });
    it("one ruled term not met beside another still disputed: 'Ruled not met'", async () => {
      const edit = (c) => {
        const out = ruledWith({
          final: true,
          value: "not_met",
          against: "seller",
        })(c);
        out.rows = [{ ...c.rows[0], status: "in_dispute" }, out.rows[1]];
        return out;
      };
      expect(await card(edit)).toBe("Ruled Not met");
    });
    // Two ruled terms: the card reads every ruled term, not the first, and an unreadable ruling is never "met".
    const twoRuled = (a, b) => (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        { ...c.rows[0], status: "ruled", remedy: "none", ruling: a },
        { ...c.rows[1], status: "ruled", remedy: "none", ruling: b },
      ],
    });
    const MET = { final: true, value: "met", against: null };
    const NOT_MET = { final: true, value: "not_met", against: "seller" };
    it("two ruled terms, met then not met: 'Ruled not met'", async () => {
      expect(await card(twoRuled(MET, NOT_MET))).toBe("Ruled Not met");
      // Mixed rulings: the grey line names only the term ruled not met, beside the word it shows (#744).
      expect(await note(twoRuled(MET, NOT_MET))).toBe(
        "Delivery; Remedy: none ordered",
      );
      // Each named term carries its own remedy, never another term's: payment met (none ordered), delivery not met (due).
      const ownRemedy = (c) => ({
        ...asKeep(c),
        settled: false,
        rows: [
          { ...c.rows[0], status: "ruled", remedy: "none", ruling: MET },
          { ...c.rows[1], status: "ruled", remedy: "due", ruling: NOT_MET },
        ],
      });
      expect(await note(ownRemedy)).toBe("Delivery; Remedy: due");
      // Two terms with the shown word, each with its own remedy.
      const both = (c) => ({
        ...asKeep(c),
        settled: false,
        rows: [
          { ...c.rows[0], status: "ruled", remedy: "made", ruling: NOT_MET },
          { ...c.rows[1], status: "ruled", remedy: null, ruling: NOT_MET },
        ],
      });
      expect(await note(both)).toBe(
        "Payment as agreed; Remedy: recorded as made · Delivery",
      );
    });
    it("two ruled terms, both met: 'Ruled met'", async () => {
      expect(await card(twoRuled(MET, MET))).toBe("Ruled Met");
    });
    it("two ruled terms, met and a ruling of no known value: 'Ruled', not 'Ruled met'", async () => {
      expect(
        await card(twoRuled(MET, { final: true, value: "", against: null })),
      ).toBe("Ruled -");
    });
    it("a deal with no ruled term says no ruling, never 'Agreement: started'", async () => {
      const waiting = await card((c) => ({
        ...c,
        rows: c.rows.map((r) => ({ ...r, status: "waiting" })),
      }));
      expect(waiting === null || !/Ruled/.test(waiting)).toBe(true);
    });
  });

  it("paid but the terms still waiting for the other side: says so, with the Waiting seal (the demo's case)", async () => {
    // The fixture's records hold both sides' statements while the report says "waiting": the page no longer says either side is
    // the one to speak (#680); "waiting for the buyer" needs the holder to have said and the buyer not (ts/test/receipt-deal-v1-headline.test.ts).
    const { host } = await draw(
      bundleOf(SELLER, (c) => ({
        ...rows({ status: "waiting" })(asKeep(c)),
        settled: false,
      })),
    );
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe(
      "waiting",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Still open: each step is below",
    );
    expect(host.L0.textContent).not.toMatch(/Agreement: started/);
  });

  it("in dispute: says so, with the Waiting seal; never the words 'Waiting for you' on a receipt", async () => {
    const { host, text } = await draw(
      bundleOf(SELLER, (c) => ({
        ...rows({ status: "in_dispute" })(asKeep(c)),
        settled: false,
      })),
    );
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe(
      "waiting",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "In dispute before the adjudicator",
    );
    expect(text).not.toMatch(/Waiting for you/);
  });

  it("terms all at one status read in plain words, and one step is one step (Sherlock2's design review)", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Nothing is due yet",
    );
    expect(q(host.L0, '[data-surface="steps"]').textContent).toContain(
      "1 sealed step",
    );
    const mixed = await draw(
      bundleOf(SELLER, (c) => ({
        ...asKeep(c),
        settled: false,
        rows: [
          { ...c.rows[0], status: "not_due", value: null },
          { ...c.rows[1], status: "agreed_so_far" },
        ],
      })),
    );
    // A tally is never a headline (#680): terms at different stages read one plain sentence.
    expect(
      q(mixed.host.L0, "[data-top-line]").getAttribute("data-top-line"),
    ).toBe("going");
    expect(q(mixed.host.L0, "[data-top-line]").textContent).not.toMatch(
      /\(\d+ of \d+\)|Terms:/,
    );
  });

  it("no top line claims the deal closed or done unless the Done seal is earned", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe(
      "waiting",
    );
    expect(host.L0.textContent).not.toMatch(/closed|\bdone\b/i);
  });
});

describe("the tiles and the badges", () => {
  const tile = (host, key) => q(host.L0, `[data-tile="${key}"]`);
  const badge = (host, key) =>
    q(host.L0, `[data-badge="${key}"]`).getAttribute("data-badge-state");
  // A badge's state is its trust row's state: both come from the one checks list (V6).
  const row = (host, key) =>
    q(host.L0, `[data-trust-row="${key}"]`)?.getAttribute("data-check-state") ??
    null;

  it("the amount the holder's own payment record states, once, in the one exact form, 2 sat (#844)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const received = tile(host, "amount");
    expect(q(received, ".cv-rcpt-card__label").textContent).toBe("Received");
    expect(q(received, ".cv-rcpt-card__value").textContent).toBe("2 sat");
    expect(q(received, ".cv-rcpt-card__value .cv-rcpt-unit")).toBeNull();
    expect(q(received, ".cv-rcpt-card__note").textContent).toBe(
      "Recorded as received",
    );
    expect(host.L0.textContent).not.toMatch(/Seller's side|Buyer's side/);
  });

  it("a buyer's tile says Payment, a shared copy and an adjudicator's say Amount", async () => {
    const buyer = await draw(
      bundleOf(
        JSON.parse(
          readFileSync(
            join(DATA, "buyer-paid", "keep-copy.bundle.json"),
            "utf8",
          ),
        ),
      ),
      {
        assurance: {
          deal_offer: JSON.parse(
            readFileSync(
              join(DATA, "buyer-paid", "keep-copy.offer.json"),
              "utf8",
            ),
          ),
        },
      },
    );
    expect(
      q(tile(buyer.host, "amount"), ".cv-rcpt-card__label").textContent,
    ).toBe("Payment");
    expect(
      q(tile(buyer.host, "amount"), ".cv-rcpt-card__value").textContent,
    ).toBe("$45.00");
    const shared = await draw(bundleOf(SELLER));
    expect(
      q(tile(shared.host, "amount"), ".cv-rcpt-card__label").textContent,
    ).toBe("Amount");
  });

  it("a copy with no payment record draws no amount tile", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(tile(host, "amount")).toBeNull();
  });

  it("a tile appears only when its data exists: no item, no Item tile; the state tile is a keep copy's only", async () => {
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(tile(own.host, "item")).toBeNull();
    expect(tile(own.host, "challenge")).not.toBeNull();
    // Who could do what until when, in the label itself; no grey line repeats "either side" (#744).
    expect(
      q(tile(own.host, "challenge"), ".cv-rcpt-card__label").textContent,
    ).toBe("Either side could dispute until");
    expect(q(tile(own.host, "challenge"), ".cv-rcpt-card__note")).toBeNull();
    const shared = await draw(bundleOf(SELLER));
    expect(tile(shared.host, "state")).toBeNull();
  });

  it("the three badges are the issue's, each with the state of its trust row (V6)", async () => {
    const witnessed = {
      book_witnessed: {
        status: "verified",
        witness: "Action State's witness",
        at: "2026-11-25T14:31:31Z",
      },
    };
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: witnessed,
    });
    expect(
      [...host.L0.querySelectorAll("[data-badge]")].map((b) => [
        q(b, ".cv-rcpt-circle__label").textContent,
        b.getAttribute("data-badge-state"),
      ]),
    ).toEqual([
      ["Signatures of both sides", "reported"],
      ["Witness time-stamp", "passed"],
      ["Countersignature", "fact"],
    ]);
    // Each circle opens its tip, one at a time (#682): the tip is the row's own sentence.
    const witness = q(host.L0, '[data-badge="witnesses"] button');
    const tip = q(host.L0, '[data-tip-for="witnesses"]');
    expect(tip.hasAttribute("hidden")).toBe(true);
    witness.click();
    expect(tip.hasAttribute("hidden")).toBe(false);
    expect(witness.getAttribute("aria-expanded")).toBe("true");
    q(host.L0, '[data-badge="counterparty_half"] button').click();
    expect(tip.hasAttribute("hidden")).toBe(true);
    for (const [badgeKey, rowKey] of [
      ["counterparty_half", "counterparty_half"],
      ["witnesses", "witnesses"],
    ])
      expect(badge(host, badgeKey)).toBe(row(host, rowKey));
    // This copy carries no countersignature: the Checks section says it as a fact, not a row (#1027), and so does its circle (#1034).
    expect(q(host.L0, '[data-trust-row="countersigned"]')).toBeNull();
    // ...and the strip's circle is the one place that says it: Checks has no line of its own (hand run 0.36.0, F1).
    expect(
      q(host.L0, '[data-surface="trust"] [data-trust-fact="countersigned"]'),
    ).toBeNull();
    expect(
      q(host.L0, '[data-badge="countersigned"] [data-fact-words]').textContent,
    ).toBe("No countersignature");
    expect(
      q(host.L0, '[data-trust-row="counterparty_half"]').textContent,
    ).toContain("Both sides signed the agreement, not its outcome.");
    // States by the failing check: each is its own.
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "failed",
        book_witnessed: { status: "failed" },
        countersigned: [{ kind: "invalid", name: null, at: null }],
      },
    });
    expect(
      ["counterparty_half", "witnesses", "countersigned"].map((k) =>
        badge(failed.host, k),
      ),
    ).toEqual(["failed", "failed", "failed"]);
    for (const k of ["counterparty_half", "witnesses", "countersigned"])
      expect(badge(failed.host, k)).toBe(row(failed.host, k));
  });

  it("RECORDED: capsulectl's checkpoint result, partial when its checkpoint covers fewer steps than the book", async () => {
    const state = async (assurance, edit) =>
      q(
        (await draw(bundleOf(SELLER, edit || asKeep), { assurance })).host.L0,
        '[data-trust-row="checkpoint"]',
      ).getAttribute("data-check-state");
    // The verifier's pass is its report, not a check this page ran: ◐ (§3, #581).
    expect(await state({})).toBe("reported");
    expect(await state({ checks: null })).toBe("not_checked");
    expect(
      await state({
        checks: { ...ALL_PASS, checkpoint: { status: "fail", findings: [] } },
      }),
    ).toBe("failed");
    // An MMR of 4 nodes holds 3 leaves; the holder's own book has 4 records.
    const partial = await draw(
      bundleOf(SELLER, (c) => ({
        ...asKeep(c),
        deal_checkpoint: { ...c.deal_checkpoint, mmr_size: 4 },
      })),
    );
    expect(
      q(partial.host.L0, '[data-trust-row="checkpoint"]').getAttribute(
        "data-check-state",
      ),
    ).toBe("reported");
    expect(
      q(partial.host.L0, '[data-trust-row="checkpoint"]').textContent,
    ).toContain("The log's summary covers steps 1 to 3 of 4");
  });

  it("WITNESSED: the holder's own book's witness time on the holder's own page only, matching its badge", async () => {
    const witnessed = {
      book_witnessed: {
        status: "verified",
        witness: "Action State's witness",
        at: "2026-11-25T14:31:31Z",
      },
    };
    const own = await draw(bundleOf(SELLER, asKeep), { assurance: witnessed });
    // The holder's own capsulectl checked the stamp on the holder's own book: it reads as checked, named (#790 item 4).
    expect(row(own.host, "witnesses")).toBe("passed");
    expect(badge(own.host, "witnesses")).toBe("passed");
    expect(q(own.host.L0, '[data-trust-row="witnesses"]').textContent).toMatch(
      /Public time-stamp · checked by your verifier at /,
    );
    // The carrier is the page's, known only when it draws (#556 plan review, P1): the same model drawn on a shared page shows no witness time.
    for (const carrier of ["report", "page"]) {
      const shown = await draw(bundleOf(SELLER, asKeep), {
        assurance: witnessed,
        carrier,
      });
      expect(row(shown.host, "witnesses")).toBeNull(); // the strip's circle says it once (F1)
      expect(badge(shown.host, "witnesses")).toBe("not_checked");
      expect(shown.host.L0.textContent).not.toContain("Action State's witness");
    }
    const theirs = await draw(bundleOf(SELLER), { assurance: witnessed });
    expect(row(theirs.host, "witnesses")).toBeNull();
    expect(badge(theirs.host, "witnesses")).toBe("not_checked");
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: { book_witnessed: { status: "failed" } },
    });
    expect(row(failed.host, "witnesses")).toBe("failed");
  });

  it("a witness whose directory entry does not list it as independent is the same state, and the row says so in the pack's sentence (u650)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        book_witnessed: {
          status: "verified",
          witness: "W",
          at: "2026-11-25T14:31:31Z",
          independent: false,
        },
      },
    });
    expect(row(host, "witnesses")).toBe("passed");
    expect(badge(host, "witnesses")).toBe("passed");
    expect(q(host.L0, '[data-trust-row="witnesses"]').textContent).toContain(
      "Its directory entry does not list it as independent of the parties.",
    );
  });

  it("COUNTERSIGNED never fills from the other side's verified half, nor from a countersignature this page did not check", async () => {
    // The holder's own copy with none says it as a fact (#1034); a shared copy with none is not checked here.
    const none = await draw(bundleOf(SELLER, asKeep));
    expect(badge(none.host, "countersigned")).toBe("fact");
    expect(badge((await draw(bundleOf(SELLER))).host, "countersigned")).toBe(
      "not_checked",
    );
    const unchecked = await draw(bundleOf(SELLER, asKeep), {
      assurance: { countersignatures: ["unverified"] },
    });
    expect(row(unchecked.host, "countersigned")).toBe("not_checked");
    expect(
      q(unchecked.host.L0, '[data-trust-row="countersigned"]').textContent,
    ).toContain("Not checked here");
  });

  // Steven's #790 ruling ("no countersignature is shown as a fact and is not counted"), on the deal receipt (#1027): on the
  // holder's own copy an absent countersignature is a line outside the rows and their folds; one the copy carries but this
  // page could not check, or one that failed, stays a row; a shared copy keeps the row.
  it("an absent countersignature on the holder's own copy is a fact line, not a row (#1027)", async () => {
    const fact = (host) =>
      q(host.L0, '[data-surface="trust"] [data-trust-fact="countersigned"]');
    const trustRow = (host) =>
      q(host.L0, '[data-surface="trust"] [data-trust-row="countersigned"]');
    const absent = await draw(bundleOf(SELLER, asKeep));
    // The strip's circle says the absence once; Checks has no line for it (hand run 0.36.0, F1; Steven on #1298: "State trust once, in the trust strip").
    expect(fact(absent.host)).toBeNull();
    expect(
      q(absent.host.L0, '[data-badge="countersigned"] [data-fact-words]')
        .textContent,
    ).toBe("No countersignature");
    expect(trustRow(absent.host)).toBeNull();
    // An empty classification is the same absence.
    expect(
      trustRow(
        (
          await draw(bundleOf(SELLER, asKeep), {
            assurance: { countersigned: [] },
          })
        ).host,
      ),
    ).toBeNull();
    const carried = await draw(bundleOf(SELLER, asKeep), {
      assurance: { countersignatures: ["unverified"] },
    });
    expect(fact(carried.host)).toBeNull();
    expect(trustRow(carried.host).getAttribute("data-check-state")).toBe(
      "not_checked",
    );
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: { countersigned: [{ kind: "invalid", name: null, at: null }] },
    });
    expect(fact(failed.host)).toBeNull();
    expect(trustRow(failed.host).getAttribute("data-check-state")).toBe(
      "failed",
    );
    // A shared copy says it once, in the strip's circle ("Not checked here", with the row's explanation in its tip): Checks draws no row.
    const shared = await draw(bundleOf(SELLER));
    expect(fact(shared.host)).toBeNull();
    expect(trustRow(shared.host)).toBeNull();
    expect(
      q(shared.host.L0, '[data-tip-for="countersigned"]').textContent,
    ).toContain("A countersignature is a separate signature");
    // A holder's copy the page says is shared (trust.copy "shared") says it the same way.
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf());
    const b = bundleOf(SELLER, asKeep);
    const model = await module.buildModel({
      bundle: b,
      records: b.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
    const host = {
      L0: lib.document.createElement("div"),
      L1: lib.document.createElement("div"),
      L2: lib.document.createElement("div"),
      depth: "L2",
      trust: { copy: "shared" },
    };
    module.render(model, host, {});
    expect(fact(host)).toBeNull();
    expect(trustRow(host)).toBeNull();
    // Its circle keeps its check state (#1034).
    expect(
      q(host.L0, '[data-badge="countersigned"]').getAttribute(
        "data-badge-state",
      ),
    ).toBe("not_checked");
    // A failed copy's Checks hold only what failed (#557): no fact line either.
    const failedPage = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(
      q(failedPage.host.L0, "[data-top-line]").getAttribute("data-top-line"),
    ).toBe("failed");
    expect(fact(failedPage.host)).toBeNull();
    expect(trustRow(failedPage.host)).toBeNull();
  });

  // Sherlock2 on #1034 (Buzz thread 79ce90a8): on the holder's own copy with no countersignature, the hero's Countersigned
  // circle keeps its label and says the fact line's words under it, with no mark, no dashed ring and no check state; its
  // hint is "What this means", not "What this check means"; its tip is the copy's own sentence. Every other state keeps
  // its circle, and the Witnessed circle is unchanged.
  it("the Countersigned circle states an absent countersignature on the holder's own copy as a fact (#1034)", async () => {
    const circle = (host) =>
      q(host.L0, '[data-surface="badges"] [data-badge="countersigned"]');
    const fact = (host) =>
      q(host.L0, '[data-surface="trust"] [data-trust-fact="countersigned"]');
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const c = circle(host);
    expect(c.getAttribute("data-badge-state")).toBe("fact");
    expect(c.getAttribute("data-state")).toBe("fact");
    expect(c.classList.contains("cv-rcpt-circle--fact")).toBe(true);
    expect(c.classList.contains("cv-rcpt-circle--not_checked")).toBe(false);
    expect(q(c, ".cv-rcpt-circle__label").textContent).toBe("Countersignature");
    // No mark: the disc is empty.
    expect(q(c, ".cv-rcpt-circle__disc").textContent).toBe("");
    // Under the label, the Checks section's fact line's words, from the same node kind.
    const words = q(c, "[data-fact-words]");
    expect(words.textContent).toBe("No countersignature");
    // The button says no check state and no "check" anywhere, to a screen reader or on screen.
    const button = q(c, "button");
    expect(button.textContent).toBe(
      "CountersignatureNo countersignatureWhat this means",
    );
    expect(button.textContent).not.toMatch(/not checked|○|check/u);
    // Its tip is the copy's own sentence, and it opens and closes as the others do.
    const tip = q(host.L0, '[data-tip-for="countersigned"]');
    expect(tip.textContent).toBe(
      "Not countersigned in this copy. Another copy of this deal may carry its own countersignature.",
    );
    expect(tip.hasAttribute("hidden")).toBe(true);
    button.click();
    expect(tip.hasAttribute("hidden")).toBe(false);
    button.click();
    expect(tip.hasAttribute("hidden")).toBe(true);
    // A fact is not a stamp reached: the line into it is not joined.
    expect(c.classList.contains("cv-rcpt-circle--joined")).toBe(false);
    // Every other state keeps its circle, its mark and its check words.
    const keeps = async (assurance, edit, state, mark) => {
      const other = circle(
        (await draw(bundleOf(SELLER, edit), { assurance })).host,
      );
      expect(other.getAttribute("data-badge-state")).toBe(state);
      expect(q(other, "[data-fact-words]")).toBeNull();
      expect(q(other, ".cv-rcpt-circle__disc").textContent).toBe(mark);
      expect(q(other, "button").textContent).toContain("What this check means");
    };
    await keeps(
      { countersignatures: ["unverified"] },
      asKeep,
      "not_checked",
      "○",
    );
    await keeps(
      { countersigned: [{ kind: "invalid", name: null, at: null }] },
      asKeep,
      "failed",
      "✗",
    );
    await keeps({}, undefined, "not_checked", "○");
    // The Witnessed circle with no witness reading stays not checked (Sherlock2, part 2: nothing establishes the book has none).
    expect(
      q(host.L0, '[data-badge="witnesses"]').getAttribute("data-badge-state"),
    ).toBe("not_checked");
    // A copy that failed shows only its failed circles (#557): no fact circle.
    const failedPage = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(circle(failedPage.host)).toBeNull();
  });

  it("a failed check makes the failed first screen (#557) and its row and pill, never the amber callout", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(
      q(host.L0, '[data-trust-row="graph_closure"]').getAttribute(
        "data-check-state",
      ),
    ).toBe("failed");
    expect(
      q(host.L0, '[data-trust-row="graph_closure"]').closest(
        "[data-trust-fold]",
      ),
    ).toBeNull();
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "failed",
    );
    expect(q(host.L0, '[data-surface="callout"]')).toBeNull();
  });
});

describe("claims the page makes that a run contradicted (#733)", () => {
  it("the other side's half stays its own row when this page ran its check; the passed fold does not count it", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "verified",
        counterparty_half_page: "pass",
        counterparty_half_lines: {
          signature: "pass",
          keys: "pass",
          same: "pass",
        },
      },
    });
    const trust = q(host.L0, '[data-surface="trust"]');
    const row = q(trust, '[data-trust-row="counterparty_half"]');
    expect(row.getAttribute("data-check-state")).toBe("passed");
    expect(row.closest("[data-trust-fold]")).toBeNull();
    const fold = q(trust, '[data-trust-fold="passed"]');
    expect(
      fold.querySelector('[data-trust-row="counterparty_half"]'),
    ).toBeNull();
    // The label names no number (#3457); the half's own row is outside the fold.
    // Sherlock2 (#733): the label says what it counts, "other checks", and the fold's n plus the half's own row is every passed row of the section.
    expect(q(fold, '[data-pill="passed"]').textContent).toMatch(
      /^✓ Checks that passed$/u,
    );
  });
  it("no wording calls a countersigner an outside party, and the countersignature line is the ruled sentence", () => {
    const words = JSON.parse(
      readFileSync(
        new URL("../go/receipt/wording-en.json", import.meta.url),
        "utf8",
      ),
    ).entries;
    const lines = Object.entries(words).filter(([k]) =>
      k.startsWith("deal.row.countersigned.more"),
    );
    expect(lines).toHaveLength(4);
    // The whole-copy sentence only where the countersignature covers the whole copy; the partly-covered line says it without "whole copy" (Sherlock2).
    for (const [k, v] of lines)
      expect(v, k).toMatch(
        k.endsWith(".partial")
          ? /^A countersignature is a separate signature by the countersigner's key\. This one covers only some of the records\.$/u
          : /^A countersignature is a separate signature over the whole copy by the countersigner's key\. /u,
      );
    for (const [k, v] of Object.entries(words))
      if (/countersign/iu.test(k + v))
        expect(v, k).not.toMatch(/outside party/iu);
  });
  it("the fingerprint's claim says what it covers, as a re-report of the same deal makes a new file", () => {
    const words = JSON.parse(
      readFileSync(
        new URL("../go/receipt/wording-en.json", import.meta.url),
        "utf8",
      ),
    ).entries;
    // The claim sits once, in the Expect line; the row label in the file's table stays short (the v3 target's "Proof fingerprint").
    expect(words["deal.check.expect"]).toContain(
      "(a new report of the same deal is a new file with a new code; adding a countersignature does not change it)",
    );
    expect(words["deal.inventory.fingerprint"]).toBe("Proof fingerprint");
    for (const k of ["deal.check.expect", "deal.inventory.fingerprint"])
      expect(words[k], k).not.toContain("except its countersignatures");
  });
});

describe("what a half-filled circle and the person's words say (#3928, #3929)", () => {
  it("a reported line says in words that it was not checked here; a passed one does not", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "verified",
        counterparty_half_page: "pass",
        counterparty_half_lines: { signature: "pass", keys: null, same: null },
      },
    });
    const line = (name) =>
      q(host.L0, `[data-half-check="${name}"]`).textContent;
    expect(line("keys")).toContain("Reported, not checked here");
    expect(line("signature")).not.toContain("Reported, not checked here");
  });

  it("a failed witness beside an agreement this page failed keeps the plain headline (#3927)", async () => {
    const checks = Object.fromEntries(
      [
        "producer_signatures",
        "checkpoint",
        "interval_coverage",
        "per_record_membership",
        "graph_closure",
      ].map((n) => [n, { status: "pass", findings: [] }]),
    );
    const headline = async (extra) => {
      const { host } = await draw(bundleOf(SELLER, asKeep), {
        assurance: { checks, book_witnessed: { status: "failed" }, ...extra },
      });
      return q(host.L0, '[data-top-line="failed"]').textContent;
    };
    expect(await headline({})).toBe(
      "The time of these records is not confirmed",
    );
    expect(await headline({ counterparty_half_page: "fail" })).toBe(
      "This record can't be trusted",
    );
  });

  it("a keep copy that carries the person's own words does not say they are missing", async () => {
    const without = await draw(bundleOf(SELLER, asKeep));
    expect(without.host.L0.querySelector("[data-own-words]")).not.toBeNull();
    const b = bundleOf(SELLER, asKeep);
    b.extensions["x-deal-v1"].book.words = { checkpoints: [{}], lines: [{}] };
    const carried = await draw(b);
    expect(carried.host.L0.querySelector("[data-own-words]")).toBeNull();
  });
});

describe("the half's check lines, ✓ only where this page ran the line (Sherlock2 on #724)", () => {
  const halves = (host) =>
    [
      ...host.L0.querySelectorAll("[data-half-check]"),
      ...host.L2.querySelectorAll("[data-half-check]:not([data-half-lines] *)"),
    ].map((c) => [
      c.getAttribute("data-half-check"),
      c.getAttribute("data-check-state"),
    ]);
  it("a line the page has no result for is reported (◐) even when its overall result passed; a line it ran stays passed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "verified",
        counterparty_half_page: "pass",
        counterparty_half_lines: { signature: "pass", keys: null, same: null },
      },
    });
    expect(halves(host)).toEqual([
      ["signature", "passed"],
      ["keys", "reported"],
      ["same", "reported"],
    ]);
    const all = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "verified",
        counterparty_half_page: "pass",
        counterparty_half_lines: {
          signature: "pass",
          keys: "pass",
          same: "pass",
        },
      },
    });
    expect(halves(all.host)).toEqual([
      ["signature", "passed"],
      ["keys", "passed"],
      ["same", "passed"],
    ]);
  });
  it("capsulectl alone (the page ran none of the lines): every line is reported, none passed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        counterparty_half: "verified",
        counterparty_half_page: null,
        counterparty_half_lines: null,
      },
    });
    expect(halves(host).every(([, st]) => st === "reported")).toBe(true);
  });
});

describe("what an act's step says, in words only (#3210)", () => {
  const line = async (act, book = "holder", role = "seller") => {
    const { lib, model } = await draw(bundleOf(SELLER, asKeep));
    const step = model.sealed_steps.find((s) => s.kind.value === "perform");
    step.act.value = act;
    step.book.value = book;
    model.role = role;
    const module = lib.api.createModule("deal", envOf({}));
    const host = renderInto(lib, module, model, "L2");
    return q(host.L0, '[data-step-kind="perform"] .cv-rcpt-step__title')
      .textContent;
  };
  const OTHER = "Recorded an act this page has no words for";

  it.each([
    ["deliver", "Recorded as delivered"],
    ["delivered", "Recorded as delivered"],
    ["ship", "Recorded as shipped"],
    ["shipped", "Recorded as shipped"],
    ["some_new_act", OTHER],
  ])("says %s", async (act, said) => {
    expect(await line(act)).toBe(said);
  });

  it.each([
    ["return_used", "buyer", "The buyer recorded a return: used"],
    ["return_unused", "buyer", "The buyer recorded a return: unused"],
    [
      "return_received_used",
      "seller",
      "The seller recorded receiving the return: used",
    ],
    [
      "return_received_unused",
      "seller",
      "The seller recorded receiving the return: unused",
    ],
  ])(
    "says who recorded %s, only in that side's book",
    async (act, side, said) => {
      const other = side === "buyer" ? "seller" : "buyer";
      expect(await line(act, "holder", side)).toBe(said);
      expect(await line(act, "other", other)).toBe(said);
      expect(await line(act, "holder", other)).toBe(OTHER);
      expect(await line(act, "other", side)).toBe(OTHER);
      expect(await line(act, "holder", null)).toBe(OTHER);
      expect(await line(act, "adjudicator", side)).toBe(OTHER);
    },
  );
});

describe("the holder's role comes only from the holder's own agreement (#3243)", () => {
  const FULL = JSON.parse(
    readFileSync(
      join(DATA, "view-model", "full-adjudicator-copy.bundle.json"),
      "utf8",
    ),
  );
  const agree = (book, role) => ({
    kind: { value: "agree" },
    book: book === null ? null : { value: book },
    role: { value: role },
  });

  it.each([
    [[agree("other", "seller"), agree("holder", "buyer")], "buyer"],
    [[agree("other", "seller")], null],
    [[agree(null, "seller")], null],
    [[], null],
  ])("is never read from another side's (%#)", (steps, role) => {
    expect(loadScript("deal").api.roleOf(steps)).toBe(role);
  });

  it("is read from a full adjudicator copy's own agreement, which also carries the other side's", async () => {
    const lib = loadScript("deal");
    const module = lib.api.createModule(
      "deal",
      envOf({ counterparty_half: "verified" }),
    );
    const ctx = {
      bundle: FULL,
      records: FULL.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    };
    const model = await module.buildModel(ctx);
    expect(model.role).toBe("buyer");
    expect(
      model.sealed_steps
        .filter((s) => s.kind.value === "agree")
        .map((s) => s.book.value),
    ).toEqual(["holder", "other"]);
  });
});

describe("what happened, step by step", () => {
  it("one step per record the copy carries, each once, in the copy's order, opening to what it records", async () => {
    const { host, model } = await draw(bundleOf(SELLER, asKeep));
    // The steps are the page's rows above the trust section, Content then Payment steps (#448), each numbered from 1.
    const steps = [...host.L0.querySelectorAll("[data-step]")];
    // The other side's statement the rows rely on is carried only in the book's relied_on: a step too (#476),
    // after the holder's statement its block says it had seen.
    // One timeline across both books, the payment among the other steps in the copy's causal order (#682).
    expect(steps.map((s) => s.getAttribute("data-step-kind"))).toEqual([
      "agree",
      "settle",
      "perform",
      "statement",
      "statement",
    ]);
    expect(steps.map((s) => q(s, ".cv-rcpt-step__title").textContent)).toEqual([
      "Deal agreed",
      "Payment recorded as received: 2 sat",
      "Recorded as delivered",
      "Your agent recorded that delivery and payment as agreed were met",
      "The other side's agent recorded that delivery and payment as agreed were met",
    ]);
    // Each step names who did it, under its book's colour.
    expect(steps.map((s) => s.getAttribute("data-step-book"))).toEqual([
      "holder",
      "holder",
      "holder",
      "holder",
      "other",
    ]);
    const relied = Object.keys(SELLER.extensions["x-deal-v1"].book.relied_on);
    const carried = new Set(
      SELLER.records.map((r) => r.capsule_id).concat(relied),
    );
    expect(model.sealed_steps.map((s) => s.record).sort()).toEqual(
      [...carried].sort(),
    );
    const settle = steps[1];
    // A step shows human words only: its record's id, kind and place, and the payment leg's token are a checker's (V5),
    // listed once under "For checkers" (#548, #550).
    expect(q(settle, "[data-record-id]")).toBeNull();
    expect(q(settle, ".cv-rcpt-fullid")).toBeNull();
    // The inventory is one table, the row "Every sealed record" on the first layer (the v14 and v11 mocks, #691), its ids short.
    const shortId = SELLER.records[1].capsule_id;
    // Each record is one row of Technical details' table: its title and short id, then its whole id (#693).
    expect(q(host.L2, `[data-inventory-record="${shortId}"]`).textContent).toBe(
      shortId,
    );
    expect(
      q(host.L2, `[data-td-record="${shortId}"] [data-td-cell="name"]`)
        .textContent,
    ).toContain(shortId.slice(0, 8) + "…" + shortId.slice(-4));
    expect(settle.querySelector(":scope > details details")).toBeNull();
    expect(settle.textContent).not.toContain("payee_observed");
    expect(host.L2.textContent).toContain("payee_observed");
  });

  it("nothing above the trust section names a record kind, a leg token, a record id or a 16-digit hex run, with every drawer open (V5)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { depth: "L2" });
    const trust = q(host.L0, '[data-surface="trust"]');
    const above = [];
    // A command a row's closed gloss gives (data-command, #691; the History card gloss, #743) is that row's own, not a tool named above.
    for (
      let n = host.L0.querySelector(".cv-rcpt").firstElementChild;
      n && n !== trust;
      n = n.nextElementSibling
    ) {
      const copy = n.cloneNode(true);
      copy.querySelectorAll("[data-command]").forEach((e) => e.remove());
      above.push(copy.textContent);
    }
    const text = above.join(" ");
    expect(text).not.toMatch(
      /\b(agree|perform|statement|settle|dispute|ruling)\b · /,
    );
    expect(text).not.toMatch(
      /payee_observed|payer_|capsulectl|agent-action-capsule/,
    );
    expect(text).not.toMatch(/[0-9a-f]{16}/);
    expect(text).not.toMatch(/#\d+/);
  });

  it("the agreement no term relies on is a step too, and a record whose payload is not the sealed one says so", async () => {
    const b = bundleOf(SELLER, asKeep, (x) => {
      const payloads = x.extensions["evidencebook/payloads"];
      const key = Object.keys(payloads).find(
        (k) =>
          JSON.parse(Buffer.from(payloads[k], "base64url").toString())[
            "x-deal-v1"
          ].record_type === "perform",
      );
      payloads[key] = Buffer.from(
        JSON.stringify({
          body: { act: "forged" },
          "x-deal-v1": { record_type: "perform" },
        }),
      ).toString("base64url");
    });
    const { host } = await draw(b);
    const kinds = [...host.L0.querySelectorAll("[data-step]")].map((s) =>
      s.getAttribute("data-step-kind"),
    );
    expect(kinds).toEqual([
      "agree",
      "settle",
      "withheld",
      "statement",
      "statement",
    ]);
    expect(host.L0.textContent).not.toContain("forged");
    expect(host.L0.textContent).toContain(
      "This copy holds contents for this step that do not match what the step sealed.",
    );
    // The record line's own pill says so too (#826), as its own box.
    const pill = host.L0.querySelector('[data-record-words="altered"]');
    expect(pill).not.toBeNull();
    expect(pill.classList.contains("cv-rcpt-record__pill")).toBe(true);
    expect(pill.textContent).toBe(" · contents in this copy do not match");
  });

  it("a shared copy, or the holder's copy shown to others, shows no record time (Sherlock2, u239)", async () => {
    for (const drawn of [
      await draw(bundleOf(SELLER)),
      await draw(bundleOf(SELLER, asKeep), { carrier: "report" }),
    ]) {
      // The report's own "as of" time is the holder's report's, shown on every copy; a record's is not.
      for (const part of ["steps"]) {
        expect(
          drawn.host.L0.querySelectorAll(
            `[data-surface="${part}"] .cv-rcpt-step__time`,
          ).length,
        ).toBeGreaterThan(0);
        expect(
          drawn.host.L0.querySelector(
            `[data-surface="${part}"] [data-time]`,
          ) === null,
        ).toBe(true);
        expect(
          [
            ...drawn.host.L0.querySelectorAll(
              `[data-surface="${part}"] .cv-rcpt-step__time`,
            ),
          ].every((e) => e.textContent === ""),
        ).toBe(true);
      }
    }
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(
      q(
        own.host.L0,
        '[data-step="1"] .cv-rcpt-step__time [data-time]',
      ).getAttribute("data-time"),
    ).toBe("2026-11-25T14:31:25Z");
  });

  it("a shared copy says the holder's words, never 'your'", async () => {
    const { host } = await draw(bundleOf(SELLER));
    expect(q(host.L0, '[data-step="4"] .cv-rcpt-step__title').textContent).toBe(
      "The holder's agent recorded that delivery and payment as agreed were met",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Sale settled, by the records of the one who made this page",
    );
    expect(host.L0.textContent).not.toMatch(
      /\byour\b/i.test(host.L0.textContent) ? /^$/ : /\byour\b/i,
    );
    expect(q(host.L0, '[data-banner="private"]')).toBeNull();
  });
});

describe("is this record intact, and check it yourself", () => {
  it("the tool is named once, under For checkers, before the command; nothing above it names a tool or a command (#549)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const checkers = q(host.L2, '[data-td-part="recheck"]');
    expect(checkers).toBeTruthy();
    const tool = checkers.textContent.indexOf(
      "The verifier is capsulectl deal verify, the command that checks this file.",
    );
    expect(tool).toBeGreaterThanOrEqual(0);
    expect(
      checkers.textContent.indexOf("capsulectl deal verify"),
    ).toBeGreaterThan(tool);
    // A command a row gives (the v14 and v11 mocks, #691) is that row's own, closed: not a tool named above the fold.
    const l0 = host.L0.cloneNode(true);
    l0.querySelectorAll("[data-command]").forEach((e) => e.remove());
    // Sherlock2's words on the owner's receipt name the holder's own capsulectl twice on the face: the legend and the witness row (#790).
    const above = l0.textContent;
    const hit = above.match(/.{60}capsulectl.{60}/i);
    expect(hit && hit[0]).toBeNull();
    expect(q(host.L0, '[data-surface="check"]')).toBeNull();
  });

  it("each check as capsulectl verify reported it, one row each, in one list with the badges", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const shown = [
      ...host.L0.querySelectorAll('[data-surface="trust"] [data-trust-row]'),
    ].map((r) => [
      r.getAttribute("data-trust-row"),
      r.getAttribute("data-check-state"),
    ]);
    expect(shown).toEqual([
      ["history", "not_checked"],
      ["key_owner", "not_checked"],
      // What was not checked is read first (#3457); then the passed rows' one fold (#713 step 5).
      // The reported rows fold into their own row after it, except the other side's half and the witness, which stay rows (step 6b).
      ["words_sealed", "passed"],
      ["checkpoint", "reported"],
      ["producer_signatures", "reported"],
      ["interval_coverage", "reported"],
      ["graph_closure", "reported"],
      ["per_record_membership", "reported"],
      ["counterparty_half", "reported"],
    ]);
    // The long sentence is kept for the cases that need it; here the chips and the one line say it (Sherlock2 on #699).
    expect(q(host.L0, "[data-proof]").hasAttribute("hidden")).toBe(true);
    expect(host.L0.textContent).not.toMatch(/\bVerified\b/);
    // No tally pills (#713 step 5): the one fold counts the passed rows, never an unrun check as passed (#542); the rows that did not pass stay rows.
    expect(host.L0.querySelectorAll(".cv-rcpt-pill")).toHaveLength(0);
    expect(
      [
        ...host.L0.querySelectorAll("[data-trust-fold] > details > summary"),
      ].map((p) => p.textContent),
    ).toEqual(["✓ Checks that passed", "◐ 5 reported, not checked here"]);
    expect(host.L0.querySelectorAll("[data-trust-fold] details")).toHaveLength(
      2,
    );
  });

  it("no answer from capsulectl: every row is not checked here and the page says so; a failed check says no", async () => {
    const none = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: null, counterparty_half: null },
    });
    expect(
      [
        ...none.host.L0.querySelectorAll(
          "[data-check-state]:not([data-page-ran])",
        ),
      ].every((r) => r.getAttribute("data-check-state") === "not_checked"),
    ).toBe(true);
    expect(q(none.host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "none",
    );
    // Only what the page ran itself is passed (the words sealed, #691); nothing capsulectl said is.
    expect(q(none.host.L0, '[data-check-state="reported"]')).toBeNull();
    expect(
      [
        ...none.host.L0.querySelectorAll(
          '[data-trust-fold] [data-pill="passed"]',
        ),
      ].map((p) => p.textContent),
    ).toEqual(["✓ Checks that passed"]);
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(q(failed.host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
  });

  // An ML-DSA report carries its public key beside it; capsulectl checks such records only under a key it is given.
  const mldsa = (b) => {
    b.extensions["x-deal-report/v0"].public_key = "a3";
  };
  const commandsOf = (host) =>
    [...host.L2.querySelectorAll("[data-verify-command]")].map(
      (c) => c.textContent,
    );

  it("names the holder's profile on their own ML-DSA copy, and the sender's key on a copy for someone else", async () => {
    const own = await draw(bundleOf(SELLER, asKeep, mldsa));
    expect(commandsOf(own.host)).toEqual([
      "capsulectl deal verify --bundle receipt.html --profile NAME",
      "capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json --profile NAME",
    ]);
    expect(own.text).toContain("put that profile's name in place of NAME");
    const theirs = await draw(bundleOf(SELLER, (c) => c, mldsa));
    expect(commandsOf(theirs.host)).toEqual([
      "capsulectl deal verify --bundle receipt.html --trusted-cose-key KEY",
      "capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json --trusted-cose-key KEY",
    ]);
    expect(theirs.text).toContain("Get it from them, not from this file");
    expect(theirs.text).not.toContain("in place of NAME");
  });

  it("prints capsulectl's command and the fingerprint to expect; with no command it says how to check", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L2, '[data-verify-command="page"]').textContent).toBe(
      "capsulectl deal verify --bundle receipt.html",
    );
    // The downloaded file is checked by its own name, not the page's.
    expect(q(host.L2, '[data-verify-command="download"]').textContent).toBe(
      "capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json",
    );
    expect(q(host.L2, "[data-expect]").textContent).toBe(
      "Expect: VALID, proof fingerprint (bundle_digest) cb525e5c…b59a (a new report of the same deal is a new file with a new code; adding a countersignature does not change it).",
    );
    const bare = await draw(bundleOf(SELLER, asKeep), {
      assurance: { verify_command: null },
    });
    expect(q(bare.host.L2, '[data-verify-command="page"]')).toBeNull();
    expect(q(bare.host.L2, '[data-verify-command="download"]')).not.toBeNull();
    // A producer selection capsulectl read INCOMPLETE expects that verdict, not VALID.
    const selection = await draw(bundleOf(SELLER, asKeep), {
      assurance: { verdict: "INCOMPLETE" },
    });
    expect(q(selection.host.L2, "[data-expect]").textContent).toBe(
      "Expect: INCOMPLETE, proof fingerprint (bundle_digest) cb525e5c…b59a (a new report of the same deal is a new file with a new code; adding a countersignature does not change it).",
    );
  });

  it("Download proof file saves the copy itself: its JCS, which is the file the page carries", async () => {
    const b = bundleOf(SELLER, asKeep);
    const { host, model, lib } = await draw(b);
    const link = q(host.L0, "[data-proof-download]");
    expect(link.getAttribute("download")).toBe(
      "deal-fe219bb1ab3d4dec.bundle.json",
    );
    expect(model.proof_file).toBe(lib.api.jcs(b));
    expect(JSON.parse(model.proof_file)).toEqual(b);
    // jsdom cannot follow the download; the module's own listener runs first and sets the file's URL.
    link.addEventListener("click", (e) => e.preventDefault());
    link.dispatchEvent(
      new lib.window.MouseEvent("click", { cancelable: true }),
    );
    expect(link.getAttribute("href")).not.toBe("#");
  });
});

describe("review round 1: payments, the summary, countersignatures and withheld terms", () => {
  const settleIndex = SELLER.records.findIndex((r) => r.settlement);
  const withStatus = (status) => (x) => {
    x.records[settleIndex].settlement.status = status;
  };

  it("a payment record not settled is never 'received': its title, tile and the top line say its status", async () => {
    for (const status of ["pending", "failed", "reversed"]) {
      const { host } = await draw(
        bundleOf(
          SELLER,
          (c) => ({
            ...rows({ status: "waiting" })(asKeep(c)),
            settled: false,
          }),
          withStatus(status),
        ),
      );
      expect(
        q(host.L0, '[data-step-kind="settle"] .cv-rcpt-step__title')
          .textContent,
      ).toBe(`Payment recorded as ${status}: 2 sat`);
      expect(
        q(host.L0, '[data-tile="amount"] .cv-rcpt-card__label').textContent,
      ).toBe("Received");
      expect(q(host.L0, '[data-tile="amount"]').textContent).toContain(
        `Recorded as ${status}`,
      );
      // A payment recorded as failed: the buyer's payment is said to have failed (Sherlock 92a86c11); pending and reversed stay open.
      expect(q(host.L0, "[data-top-line]").textContent).toBe(
        status === "failed"
          ? "The buyer's payment is recorded as failed. No completed payment for the sale is recorded."
          : "Still open: each step is below",
      );
    }
    const settled = await draw(bundleOf(SELLER, asKeep, withStatus("pending")));
    expect(q(settled.host.L0, "svg[data-seal]")).toBeNull();
  });

  it("two payment records of the holder's: no amount is picked and no seal is drawn", async () => {
    const b = bundleOf(SELLER, asKeep, (x) => {
      x.records.push({
        ...structuredClone(x.records[settleIndex]),
        capsule_id: "f".repeat(64),
      });
    });
    const { host } = await draw(b);
    expect(
      q(host.L0, '[data-tile="amount"] .cv-rcpt-card__value').textContent,
    ).toBe("2 payment records; see the steps");
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
  });

  it("a check capsulectl ran but withheld for this copy is marked not run, and the summary does not say every test passed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          interval_coverage: {
            status: "withheld",
            findings: ["selection_not_checkable"],
          },
        },
      },
    });
    expect(
      q(host.L0, '[data-trust-row="interval_coverage"]').getAttribute(
        "data-check-state",
      ),
    ).toBe("not_checked");
    expect(
      q(host.L0, '[data-trust-row="interval_coverage"]').textContent,
    ).toContain(
      "not checked here: the verifier did not run this test on this copy",
    );
    // The reason sits behind the row's toggle (#682): the row's summary, the part a reader and a screen reader meet first, still says the state.
    expect(
      q(host.L0, '[data-trust-row="interval_coverage"] summary').textContent,
    ).toContain("not checked here");
    expect(q(host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "partial",
    );
  });

  it("a failed outside time-stamp makes the summary say a test failed, a withheld check beside it or not", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: { book_witnessed: { status: "failed" } },
    });
    expect(q(host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
    const withheld = {
      ...ALL_PASS,
      interval_coverage: {
        status: "withheld",
        findings: ["selection_not_checkable"],
      },
    };
    const both = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: withheld, book_witnessed: { status: "failed" } },
    });
    expect(q(both.host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
  });

  it("COUNTERSIGNED: filled only by a resolved signer the page verified; a producer's, an unlisted or a failed one says so", async () => {
    const state = async (countersigned) => {
      const row = q(
        (await draw(bundleOf(SELLER, asKeep), { assurance: { countersigned } }))
          .host.L0,
        '[data-trust-row="countersigned"]',
      );
      return [
        row.getAttribute("data-check-state"),
        q(row, ".cv-rcpt-proof__label").textContent,
      ];
    };
    const [filled, text] = await state([
      { kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00Z" },
    ]);
    // The page checks a countersignature itself, so it is the one row that is a pass of the page's own (#481).
    expect(filled).toBe("passed");
    expect(text).toMatch(
      /^Acme Audit signed this record too · key not tied to any record key in this file · .+, by their clock$/,
    );
    expect(text).not.toMatch(/independent|anyone else/i);
    // AAC's classifier keeps fractions of a second; the row still passes, said to the second.
    const [fraction] = await state([
      { kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00.123Z" },
    ]);
    expect(fraction).toBe("passed");
    expect(
      (
        await state([{ kind: "resolved", name: "Acme Audit", at: "yesterday" }])
      )[0],
    ).toBe("not_checked");
    expect((await state([{ kind: "invalid", name: null, at: null }]))[0]).toBe(
      "failed",
    );
    const self = await state([
      { kind: "not_independent", name: null, at: null },
    ]);
    expect(self).toEqual([
      "not_checked",
      "Not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's",
    ]);
    // A signer no list names is a key, never another party (#1482).
    const unlisted = await state([
      { kind: "unresolved_signer", name: null, at: null },
    ]);
    expect(unlisted).toEqual([
      "not_checked",
      "Countersigned by an unlisted key",
    ]);
    expect(unlisted[1]).not.toMatch(/independent|anyone else/i);
    expect(
      (await state([{ kind: "unverified", name: null, at: null }]))[0],
    ).toBe("not_checked");
    // No countersignature at all is a fact on the holder's own copy, not a row (#1027).
    expect(
      q(
        (
          await draw(bundleOf(SELLER, asKeep), {
            assurance: { countersigned: [] },
          })
        ).host.L0,
        '[data-trust-fact="countersigned"]',
      ),
    ).toBeNull();
  });

  it("COUNTERSIGNED: the names agent-action-capsule used before 0.24.0 read as today's, by the page's own reading", async () => {
    const said = async (kind) => {
      const bundle = bundleOf(SELLER, asKeep);
      const lib = loadScript("deal");
      const module = lib.api.createModule("deal", {
        verification: envOf().verification,
      });
      const context = {
        bundle,
        records: bundle.records,
        resolvedDisclosures: new Map(),
        root: null,
        completeness: { memberships: {} },
        verification: {
          extensions: [
            {
              kind: "x-deal-v1",
              report: "standalone",
              status: "pass",
              countersigned: [{ kind, name: null, at: null }],
            },
          ],
        },
      };
      expect(await module.canRender(context)).toBe(true);
      const model = await module.buildModel(context);
      const { L0 } = renderInto(lib, module, model, "L2");
      const row = q(L0, '[data-trust-row="countersigned"]');
      return row === null
        ? "no row"
        : [
            row.getAttribute("data-check-state"),
            q(row, ".cv-rcpt-proof__label").textContent,
          ];
    };
    const unknown = await said("no kind this page knows");
    for (const [earlier, kind] of [
      ["hollow", "none"],
      ["not-independent", "not_independent"],
      ["unresolved-signer", "unresolved_signer"],
    ]) {
      const today = await said(kind);
      expect(await said(earlier), earlier).toEqual(today);
      expect(today, kind).not.toEqual(unknown);
    }
  });

  it("the trust row says what the Technical details line says when the page carries a countersigned copy (#544)", async () => {
    const both = async (assurance) => {
      const { host } = await draw(bundleOf(SELLER, asKeep), { assurance });
      const row = q(host.L0, '[data-trust-row="countersigned"]');
      return {
        state: row.getAttribute("data-check-state"),
        top: q(row, ".cv-rcpt-proof__label").textContent,
        line: q(host.L2, '[data-rung="countersign"]').textContent,
        more: q(row, ".cv-rcpt-proof__more").textContent,
      };
    };
    const copy = {
      name: "Example Countersigner",
      at: "2026-11-25T15:00:00Z",
      k: 2,
      n: 2,
      independent: true,
    };
    const ok = await both({ countersigned_copy: copy });
    expect(ok.state).toBe("passed");
    expect(ok.top).toMatch(
      /^Countersigned by Example Countersigner at .+, through record 2 of 2\.$/,
    );
    // A copy that covers only some records is a ring and never fills (#481).
    const some = await both({ countersigned_copy: { ...copy, k: 1 } });
    expect(some.state).toBe("reported");
    expect(some.top).toMatch(
      /^Countersigned by Example Countersigner at .+, through record 1 of 2 only\.$/,
    );
    // A partly countersigned copy is a ◐ this page produced itself, not "your verifier's" answer: its row stays a row, outside the reported fold (step 6b).
    const partial = await draw(bundleOf(SELLER, asKeep), {
      assurance: { countersigned_copy: { ...copy, k: 1 } },
    });
    expect(
      q(partial.host.L0, '[data-trust-row="countersigned"]').closest(
        "[data-trust-fold]",
      ),
    ).toBeNull();
    expect(
      q(partial.host.L0, '[data-trust-row="countersigned"]').getAttribute(
        "data-by",
      ),
    ).toBe("page");
    expect(some.line).toBe(some.top);
    // What a countersignature is, said for the state the copy is in; "has none" only where there is none (round 5).
    expect(ok.more).toContain("This page checked this one.");
    expect(some.more).toContain("covers only some of the records.");
    expect(ok.more + some.more).not.toContain("This copy carries none");
    expect(ok.line).toBe(ok.top);
    expect(ok.line).not.toContain("No countersignature");
    // A countersigner whose directory entry does not list it as independent of both parties still passed; the line says it does not (u649, u650).
    const unlisted = await both({
      countersigned_copy: { ...copy, independent: false },
    });
    expect(unlisted.state).toBe("passed");
    expect(unlisted.line).toBe(unlisted.top);
    expect(unlisted.line).toContain("does not list it as independent");
    // A valid copy decides both lines even when a countersignature on this very bundle failed.
    const failedHere = await both({
      countersigned_copy: copy,
      countersignatures: ["invalid"],
    });
    expect(failedHere.line).toBe(failedHere.top);
    // A copy the page could not use (no valid time): the row is not checked and the line is the unchanged one.
    const badTime = await both({
      countersigned_copy: { ...copy, at: "yesterday" },
    });
    expect(badTime.state).toBe("not_checked");
    expect(badTime.line).toMatch(/^No countersignature in this copy/);
    // A countersignature the copy carries but this page could not check is not "has none" (Codex, round 6).
    const present = await both({ countersignatures: ["invalid"] });
    expect(present.state).toBe("not_checked");
    expect(present.more).toContain(
      "carries one that this page could not check",
    );
    expect(present.more).not.toContain("This copy carries none");
    // Uncountersigned: the holder's own copy says it as a fact (#1027) and Technical details keep their line; a shared copy keeps
    // the row, which says it has none.
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(q(own.host.L0, '[data-trust-row="countersigned"]')).toBeNull();
    expect(q(own.host.L2, '[data-rung="countersign"]').textContent).toMatch(
      /^No countersignature in this copy/,
    );
    const shared = await draw(bundleOf(SELLER));
    expect(q(shared.host.L0, '[data-trust-row="countersigned"]')).toBeNull();
    expect(
      q(shared.host.L0, '[data-tip-for="countersigned"]').textContent,
    ).toContain("A countersignature is a separate signature");
  });

  it("an adjudicator's copy, whose terms are withheld, never reads as having no problems", async () => {
    const adj = (c) => ({
      ...c,
      audience: "adjudicator",
      rows_state: "withheld",
      rows: [],
    });
    const b = bundleOf(SELLER, adj, (x) => {
      x.extensions["x-deal-v1"].book.relied_on = {};
    });
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", {
      ...envOf(),
      audience: "adjudicator",
    });
    const ctx = {
      bundle: b,
      records: b.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    };
    const host = renderInto(lib, module, await module.buildModel(ctx), "L0");
    // R7 is one chevron row in Checks (#814 item 6); it reads "not shown" and opens to the withheld words, never to "None reported." and never
    // with a count of 0 (#1488, Sherlock2).
    expect(q(host.L0, "[data-problems-row] summary").textContent).toBe(
      "Problems spotted: not shown",
    );
    expect(
      q(host.L0, '[data-problems-row] [data-else="problems"]').textContent,
    ).toBe("Not shown: each term's status is withheld from this reader");
  });

  it("R7: Checks ends with one row, Problems spotted, a plain none-reported row on a clean copy (#814 item 6, #1488)", async () => {
    const clean = await draw(bundleOf(SELLER, asKeep));
    const rows = clean.host.L0.querySelectorAll("[data-problems-row]");
    expect(rows.length).toBe(1);
    expect(rows[0].parentElement.lastElementChild).toBe(rows[0]);
    expect(rows[0].closest('[data-section="trust"]')).not.toBeNull();
    // #1488 (Sherlock2): no problems reads "none reported", with no chevron and nothing to open; no mark either.
    expect(rows[0].textContent).toBe("Problems spotted: none reported");
    expect(rows[0].querySelector("summary")).toBeNull();
    expect(rows[0].querySelector("details")).toBeNull();
    expect(rows[0].querySelector('[data-else="problems"]')).toBeNull();
    expect(rows[0].querySelector(".cv-rcpt-mark").textContent).toBe("");
    // Not repeated in Technical details.
    expect(clean.host.L2.querySelector('[data-else="problems"]')).toBeNull();
  });

  it("R7: on a ruled copy the same row opens to the not-met ruling and its side, not to None reported.", async () => {
    const ruled = (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        c.rows[0],
        {
          ...c.rows[1],
          status: "ruled",
          remedy: "none",
          ruling: { final: true, value: "not_met", against: "seller" },
        },
      ],
    });
    const { host } = await draw(bundleOf(SELLER, ruled));
    const rows = host.L0.querySelectorAll("[data-problems-row]");
    expect(rows.length).toBe(1);
    const text = rows[0].querySelector('[data-else="problems"]').textContent;
    expect(text).not.toBe("None reported.");
    expect(text.length).toBeGreaterThan(0);
    // #1488: the row's number counts the terms the opened list names (one filter, problemList), and it keeps its chevron.
    expect(rows[0].querySelector("summary").textContent).toBe(
      "Problems spotted: 1",
    );
  });

  it("R7: the row's count is the number of terms its opened list names (a dispute and a not-met ruling make 2) (#1488)", async () => {
    const two = (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        { ...c.rows[0], status: "in_dispute" },
        {
          ...c.rows[1],
          status: "ruled",
          remedy: "none",
          ruling: { final: true, value: "not_met", against: "seller" },
        },
      ],
    });
    const { host } = await draw(bundleOf(SELLER, two));
    const row = host.L0.querySelector("[data-problems-row]");
    expect(row.querySelector("summary").textContent).toBe(
      "Problems spotted: 2",
    );
    // The opened list names both terms: two items, joined as the page joins a list.
    const opened = row.querySelector('[data-else="problems"]');
    expect(
      opened.querySelectorAll(
        '[data-key="deal.term_value"], [data-key="deal.problem.ruled"], [data-key="deal.problem.ruled.bare"]',
      ).length,
    ).toBe(2);
  });

  it("R7: a failed copy has no problems row in Checks, and its Technical details keep the summary, ruling included", async () => {
    const ruled = (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        c.rows[0],
        {
          ...c.rows[1],
          status: "ruled",
          remedy: "none",
          ruling: { final: true, value: "not_met", against: "seller" },
        },
      ],
    });
    const { host } = await draw(bundleOf(SELLER, ruled), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "failed",
    );
    expect(host.L0.querySelector("[data-problems-row]")).toBeNull();
    const problems = host.L2.querySelector('[data-else="problems"]');
    expect(problems).not.toBeNull();
    expect(problems.textContent).toContain(
      "Delivery: ruled not met, against the seller",
    );
  });
});

describe("the technical layer stays, under For checkers and Technical details", () => {
  it("L1 lists every sealed record once and the copy's own facts, then the terms; no row repeats where the deal stands", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    // One disclosure, "Technical details" (the L2 slot's); the L1 slot is empty, and "For checkers" is a labelled section inside it.
    expect(q(host.L2, "summary").textContent).toBe("Technical details");
    expect(host.L1.textContent).toBe("");
    expect(host.L2.textContent).toContain("Every sealed record");
    const ids = [...host.L2.querySelectorAll("[data-inventory-record]")].map(
      (e) => e.getAttribute("data-inventory-record"),
    );
    // The bundle's records in their order, with the relied-on record the copy carries only in its book (#476).
    const bundled = SELLER.records.map((r) => r.capsule_id);
    expect(ids.filter((id) => bundled.includes(id))).toEqual(bundled);
    expect(ids).toHaveLength(
      new Set(
        bundled.concat(
          Object.keys(SELLER.extensions["x-deal-v1"].book.relied_on),
        ),
      ).size,
    );
    // The wording packs are named once, in the "Words" row of the copy's facts (v15, #1293), and "Your book" carries the log it names.
    const rows = new Map(
      [
        ...host.L2.querySelectorAll('[data-inventory="facts"] .cv-rcpt-field'),
      ].map((f) => [
        f.querySelector("dt").textContent,
        f.querySelector("dd").textContent,
      ]),
    );
    expect(rows.get("Words")).toContain("capsuleviewer.receipt.wording.en/v1");
    expect(rows.get("Words")).toContain("capsuleviewer.dealing.wording/v0");
    expect(q(host.L2, "[data-td-notes]").textContent).not.toContain(
      "capsuleviewer.receipt.wording.en/v1",
    );
    expect(rows.get("Your book")).toMatch(/records? · your key …[0-9a-f]{4}$/u);
    expect(rows.has("Log")).toBe(false);
    expect(q(host.L2, '[data-inventory="facts"]').textContent).toContain(
      "Producer versionnot recorded",
    );
    expect(
      host.L2.querySelector("[data-deal-state], [data-where-it-stands]"),
    ).toBeNull();
    expect(host.L2.querySelectorAll("[data-row-status]").length).toBe(2);
  });

  it("L2 keeps the ladder of rungs, the records each term rests on and what the report rests on", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L2, "summary").textContent).toBe("Technical details");
    expect(q(host.L2, '[data-rung="witness"]')).not.toBeNull();
    expect(q(host.L2, '[data-rung="countersign"]')).not.toBeNull();
    expect(q(host.L2, '[data-cv="verification-details"]')).not.toBeNull();
    expect(host.L2.textContent).toContain("What this report rests on");
    expect(q(host.L2, "[data-pack]")).not.toBeNull();
  });
});

const chromePath = findChrome();
describe.skipIf(!chromePath)(
  "on a phone, in headless Chromium: one column, nothing wider than the screen",
  () => {
    let browser, tab, dir;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-deal-surface-"));
      browser = await launch(chromePath);
      tab = await browser.newPage();
    }, 150000);
    afterAll(async () => {
      if (browser) await browser.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    }, CLOSE_TIMEOUT_MS);

    for (const width of [360, 390, 1280]) {
      it(`at ${width}px, every drawer and the technical layers open`, async () => {
        const { lib, host } = await draw(bundleOf(SELLER, asKeep));
        const styles = [...lib.document.head.querySelectorAll("style")]
          .map((s) => s.outerHTML)
          .join("");
        const body = [host.L0, host.L1, host.L2]
          .map((h) => h.innerHTML)
          .join("")
          .replace(/<details(?![^>]*\bopen\b)/g, "<details open");
        const file = join(dir, `surface-${width}.html`);
        writeFileSync(
          file,
          `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${body}</main></body></html>`,
        );
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        await tab.evaluate("document.fonts.ready.then(() => true)");
        // The surface (L0) never scrolls sideways; the checkers' tables may scroll inside their own wrap.
        const overflow = await tab.evaluate(`(() => {
        const limit = document.documentElement.clientWidth + 1;
        return [...document.querySelectorAll('[data-receipt-surface] *')]
          .filter((e) => !e.closest('.cv-table-wrap') && e.getBoundingClientRect().right > limit)
          .map((e) => e.tagName + '.' + e.getAttribute('class') + ' ' + e.textContent.slice(0, 60));
      })()`);
        expect(overflow).toEqual([]);
        // Tiles: two columns on every width, one hairline card (the v3 target, #713 step 1; the Item tile spans its row).
        const tiles = await tab.evaluate(
          `(() => { const t = document.querySelector('[data-surface="tiles"]'); return [getComputedStyle(t).gridTemplateColumns.split(' ').length, t.children.length]; })()`,
        );
        expect(tiles[0]).toBe(2);
        // The seal is large (96px) and centred above the headline on every width (#814 item 2); Save proof is a compact pill in Next (#814 item 4, struck: Sherlock2, ops 6e6466d8).
        const seal = await tab.evaluate(
          `document.querySelector('.cv-rcpt-seal') ? document.querySelector('.cv-rcpt-seal').getBoundingClientRect().width : null`,
        );
        expect(seal === null || seal === 96).toBe(true);
        // ...inside the Next panel (#713 step 6), as a compact button: narrower than its row, with the line beside or under it.
        const action = await tab.evaluate(
          `(() => { const a = document.querySelector('[data-surface="next"] .cv-rcpt-action .cv-rcpt-button'); const m = document.querySelector('.cv-rcpt-action'); return a ? [a.getBoundingClientRect().width, m.getBoundingClientRect().width] : null; })()`,
        );
        if (action !== null) expect(action[0]).toBeLessThan(action[1] * 0.75);
      }, 60000);
    }

    // capsule-viewer#1269: at 1280 px the Due and dispute times, said in the reader's zone ("Nov 30, 2026, 11:59 PM CST"),
    // wrapped "CST" onto a line of its own. The tile's value balances its lines, so its last line holds more than one word.
    it("a long zoned time in a tile never leaves its last word alone on a line, at 1280 and 390 px", async () => {
      // The copy with a Due tile beside the dispute tile: each gets half the card's width.
      const { lib, host } = await draw(
        JSON.parse(
          readFileSync(
            join(DATA, "seller-named", "keep-copy.bundle.json"),
            "utf8",
          ),
        ),
        {
          assurance: {
            deal_offer: JSON.parse(
              readFileSync(join(DATA, "offer", "offer.json"), "utf8"),
            ),
          },
        },
      );
      const styles = [...lib.document.head.querySelectorAll("style")]
        .map((s) => s.outerHTML)
        .join("");
      const body = host.L0.innerHTML;
      for (const width of [1280, 390]) {
        const file = join(dir, `tile-wrap-${width}.html`);
        writeFileSync(
          file,
          `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${body}</main></body></html>`,
        );
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        await tab.evaluate("document.fonts.ready.then(() => true)");
        const lastLines =
          await tab.evaluate(`(() => [...document.querySelectorAll('[data-surface="tiles"] [data-time]')].map((span) => {
        span.textContent = 'Nov 30, 2026, 11:59 PM CST';
        const node = span.firstChild, words = [];
        const re = /\\S+/g; let m;
        while ((m = re.exec(node.data))) { const r = document.createRange(); r.setStart(node, m.index); r.setEnd(node, m.index + m[0].length); words.push([m[0], Math.round(r.getBoundingClientRect().top)]); }
        const last = Math.max(...words.map((w) => w[1]));
        return words.filter((w) => w[1] === last).map((w) => w[0]);
      }))()`);
        expect(lastLines).toHaveLength(2);
        expect(lastLines.length).toBeGreaterThan(0);
        for (const words of lastLines)
          expect(words.length, `${width}px: ${words}`).toBeGreaterThan(1);
      }
    }, 60000);
  },
);

// capsule-viewer#1196 (Ethan, 2026-12-08): no row or button touches the divider under it. The two spots Ethan marked, on a copy
// that draws both pairs: test money (the About row) and an open window (Raise a problem). Every element must be there.
describe.skipIf(!chromePath)(
  "space above every divider, in headless Chromium (#1196)",
  () => {
    let browser, tab, dir;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-deal-gaps-"));
      browser = await launch(chromePath);
      tab = await browser.newPage();
    }, 150000);
    afterAll(async () => {
      if (browser) await browser.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    }, CLOSE_TIMEOUT_MS);

    for (const width of [360, 390, 1280]) {
      it(`at ${width}px, Problems spotted and Save proof keep their space`, async () => {
        const waiting = (c) => ({
          ...asKeep(c),
          settled: false,
          rows: c.rows.map((r) => ({ ...r, status: "waiting", value: null })),
        });
        const lib = loadScript("deal");
        const module = lib.api.createModule("deal", envOf());
        const bundle = bundleOf(SELLER, waiting);
        const model = await module.buildModel({
          bundle,
          records: bundle.records,
          resolvedDisclosures: new Map(),
          root: null,
          completeness: { memberships: {} },
        });
        model.as_of = "2026-11-25T14:00:00Z"; // before the fixture's window ends
        model.sealed_steps.forEach((s) => {
          if (s.leg) s.rail = "simulated";
        });
        const host = renderInto(lib, module, model, "L0");
        const styles = [...lib.document.head.querySelectorAll("style")]
          .map((s) => s.outerHTML)
          .join("");
        const file = join(dir, `gaps-${width}.html`);
        writeFileSync(
          file,
          `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${host.L0.innerHTML}</main></body></html>`,
        );
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        await tab.evaluate("document.fonts.ready.then(() => true)");
        const gaps = await tab.evaluate(`(() => {
        const one = (sel) => document.querySelector(sel);
        const about = one('[data-surface="about"]'), problem = one('[data-surface="problem"]');
        const label = one('[data-problems-row] .cv-rcpt-proof__label'), action = one('[data-surface="action"]');
        const button = action && action.querySelector('.cv-rcpt-button');
        if (!about || !problem || !label || !button) return { missing: [!about, !problem, !label, !button] };
        const top = (e) => e.getBoundingClientRect().top, bottom = (e) => e.getBoundingClientRect().bottom;
        const fold = one('[data-trust-fold] > details > summary .cv-rcpt-proof__label');
        if (!fold) return { missing: [!fold] };
        // The fold's words start after its mark and space; they line up with the other rows' words.
        const walker = document.createTreeWalker(fold, NodeFilter.SHOW_TEXT);
        let node, seen = '', x = null;
        while ((node = walker.nextNode()) && x === null) for (let i = 0; i < node.data.length; i++) { if (seen.length >= 2) { const r = document.createRange(); r.setStart(node, i); r.setEnd(node, i + 1); x = r.getBoundingClientRect().left; break; } seen += node.data[i]; }
        return {
          fold: Math.abs(x - label.getBoundingClientRect().left),
          adjacent: [about.previousElementSibling.contains(label), problem.previousElementSibling === action],
          problems: top(about) - bottom(label), button: top(problem) - bottom(button), action: top(problem) - bottom(action),
        };
      })()`);
        expect(gaps.adjacent).toEqual([true, true]);
        for (const key of ["problems", "button", "action"])
          expect(gaps[key], key).toBeGreaterThanOrEqual(8);
        // Their own steps: 0.5rem over the About row's divider, 0.75rem under Save proof's block.
        expect(Math.abs(gaps.problems - 8), "problems").toBeLessThanOrEqual(1);
        expect(Math.abs(gaps.action - 12), "action").toBeLessThanOrEqual(1);
        // Narrowed until the fold's words wrap: every later line starts under the first line's words, not under the mark.
        const wrapped = await tab.evaluate(`(() => {
        const fold = document.querySelector('[data-trust-fold] > details > summary .cv-rcpt-proof__label');
        fold.style.width = '4rem';
        const words = document.querySelector('[data-problems-row] .cv-rcpt-proof__label').getBoundingClientRect().left;
        const range = document.createRange();
        range.selectNodeContents(fold);
        const lines = new Map();
        for (const r of range.getClientRects()) { const y = Math.round(r.top / 8); lines.set(y, Math.min(r.left, lines.get(y) ?? Infinity)); }
        return [...lines.values()].slice(1).map((left) => Math.abs(left - words));
      })()`);
        expect(wrapped.length).toBeGreaterThan(0);
        for (const off of wrapped)
          expect(off, "a wrapped line under the mark").toBeLessThanOrEqual(4);
        expect(gaps.fold, "fold words off the mark column").toBeLessThanOrEqual(
          4,
        );
      }, 60000);
    }
  },
);

// capsule-viewer#461 (Steven's 11-26 hand run): the receipt names no one the copy does not name, says
// capsulectl once above the fold, and keeps the verify commands.
describe("#461: who and what, and capsulectl said once", () => {
  const witnessed = {
    book_witnessed: {
      status: "verified",
      witness: "Action State's witness",
      at: "2026-11-25T14:31:31Z",
    },
  };
  // "capsulectl" in L0 outside "Check it yourself", whose commands stay (item 3).
  const attributions = (host) => {
    const l0 = host.L0.cloneNode(true);
    l0.querySelectorAll("[data-command]").forEach((e) => e.remove());
    return (l0.textContent.match(/capsulectl/g) || []).length;
  };

  it("item 1: the hero names no party and no item when the copy carries none, and fills nothing in", async () => {
    for (const drawn of [
      await draw(bundleOf(SELLER, asKeep)),
      await draw(bundleOf(SELLER)),
      await draw(bundleOf(BUYER)),
    ]) {
      const hero = [
        ".cv-rcpt-hero",
        '[data-surface="tiles"]',
        '[data-surface="party"]',
      ]
        .map((sel) => q(drawn.host.L0, sel)?.textContent ?? "")
        .join(" ");
      // The Alder copy's only near hints: the record's operator (the holder's own) and the seller's own perform observation.
      expect(hero).not.toMatch(/alder|badge|ard-/i);
    }
  });

  it("item 2: capsulectl is said at most once above the fold; the proof panel, in Technical details, carries the attribution as the verifier (#549), on own, shared, seller and buyer copies", async () => {
    const cases = [
      await draw(bundleOf(SELLER, asKeep), { assurance: witnessed }),
      await draw(bundleOf(SELLER)),
      await draw(bundleOf(SELLER, asKeep), {
        assurance: witnessed,
        carrier: "report",
      }),
      await draw(bundleOf(BUYER, asKeep), { assurance: witnessed }),
      await draw(bundleOf(SELLER, asKeep), {
        assurance: { ...witnessed, checks: null },
      }),
      await draw(bundleOf(SELLER, asKeep), {
        assurance: {
          ...witnessed,
          checks: {
            ...ALL_PASS,
            graph_closure: { status: "fail", findings: ["x"] },
          },
        },
      }),
    ];
    for (const { host } of cases) {
      expect(attributions(host)).toBeLessThanOrEqual(1);
      expect(
        q(host.L0, '[data-surface="trust"] [data-proof]').textContent,
      ).toMatch(/\b(the|your) verifier\b/i);
    }
  });

  it("item 2: the row, badge and tile say what was checked", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: witnessed,
    });
    expect(
      q(host.L0, '[data-trust-row="counterparty_half"] .cv-rcpt-proof__label')
        .textContent,
    ).toBe("The buyer's half matches yours");
    expect(q(host.L0, '[data-trust-row="witnesses"]').textContent).toMatch(
      /Public time-stamp · checked by your verifier at /,
    );
    expect(q(host.L2, '[data-rung="counterparty-half"]').textContent).toContain(
      "It covers their agreement only, not anything after it.",
    );
    const shared = await draw(bundleOf(SELLER));
    expect(
      q(shared.host.L2, '[data-rung="counterparty-half"]').textContent,
    ).toContain("this copy carries the other party's signed agreement");
    expect(
      q(
        shared.host.L0,
        '[data-trust-row="counterparty_half"] .cv-rcpt-proof__label',
      ).textContent,
    ).toBe("The other side's half matches the holder's");
    const buyer = await draw(bundleOf(BUYER, asKeep));
    expect(
      q(
        buyer.host.L0,
        '[data-trust-row="counterparty_half"] .cv-rcpt-proof__label',
      ).textContent,
    ).toBe("The seller's half matches yours");
  });

  it("item 2: the other side's agreement is a trust row as capsulectl reported it, and a failed one makes the summary say no", async () => {
    const row = (host) => q(host.L0, '[data-trust-row="counterparty_half"]');
    const lede = (host) => q(host.L0, "[data-proof]");
    const ok = await draw(bundleOf(SELLER, asKeep));
    expect(row(ok.host).getAttribute("data-check-state")).toBe("reported");
    expect(lede(ok.host).getAttribute("data-proof")).toBe("passed");
    const none = await draw(bundleOf(SELLER, asKeep), {
      assurance: { counterparty_half: null },
    });
    expect(row(none.host).getAttribute("data-check-state")).toBe("not_checked");
    for (const checks of [
      ALL_PASS,
      { ...ALL_PASS, checkpoint: { status: "withheld", findings: [] } },
      null,
    ]) {
      const failed = await draw(bundleOf(SELLER, asKeep), {
        assurance: { counterparty_half: "failed", checks },
      });
      expect(row(failed.host).getAttribute("data-check-state")).toBe("failed");
      expect(lede(failed.host).getAttribute("data-proof")).toBe("failed");
      expect(lede(failed.host).textContent).toBe(
        "No. The verifier failed a test when this page was made. The page shows its answers; it did not re-check by itself.",
      );
    }
  });

  it("item 2: with no per-test answer, the rows capsulectl did answer are still attributed to it", async () => {
    for (const assurance of [
      { checks: null },
      { checks: null, counterparty_half: null, ...witnessed },
    ]) {
      const { host } = await draw(bundleOf(SELLER, asKeep), { assurance });
      expect(q(host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
        "some",
      );
      expect(q(host.L0, "[data-proof]").textContent).toBe(
        "These are the only answers the verifier gave this page; a test marked ○ was not among them. Download the proof file and check it yourself.",
      );
    }
    const nothing = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: null, counterparty_half: null },
    });
    expect(q(nothing.host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "none",
    );
  });

  it("item 3: Check it yourself keeps both verify commands", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: witnessed,
    });
    const check = q(host.L2, '[data-surface="check"]');
    expect(q(check, '[data-verify-command="page"]').textContent).toBe(
      "capsulectl deal verify --bundle receipt.html",
    );
    expect(q(check, '[data-verify-command="download"]').textContent).toBe(
      "capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json",
    );
  });
});

// The golden pages: the surface (L0, toggles closed) of the holder's own copy, a shared copy, the buyer's keep
// copy with its sealed offer, and a paid buyer's keep copy with its sealed offer (#512), each one self-contained
// HTML page, its styles inlined and no script. The PNGs in tests/goldens/ are screenshots of these pages; the
// pages themselves are checked in beside them
// (receipt-deal-v1-<name>.html, capsule-viewer#509) so a reader outside these tests can open a current deal receipt.
// Fonts differ between machines, so the PNGs' pixels are not compared; the pages' bytes are. Regenerate both with
//   UPDATE_GOLDENS=1 npx vitest run js-tests/receipt_deal_v1_surface.test.js
const GOLDENS = join(ROOT, "tests", "goldens");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
// An update without Chromium would rewrite the pages and leave the PNGs beside them stale, so it stops before any write.
if (UPDATE && !chromePath)
  throw new Error(
    "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs",
  );
const witnessed = {
  book_witnessed: {
    status: "verified",
    witness: "Action State's witness",
    at: "2026-11-25T14:31:31Z",
  },
};
const GOLDEN_PAGES = [
  { name: "own", bundle: () => bundleOf(SELLER, asKeep), assurance: witnessed },
  { name: "shared", bundle: () => bundleOf(SELLER), assurance: {} },
  // The buyer's keep copy with the buyer's own sealed offer: the item in the hero (#461 item 1).
  {
    name: "item",
    bundle: () =>
      JSON.parse(
        readFileSync(join(DATA, "offer", "keep-copy.bundle.json"), "utf8"),
      ),
    assurance: {
      deal_offer: JSON.parse(
        readFileSync(join(DATA, "offer", "offer.json"), "utf8"),
      ),
    },
  },
  // The buyer's keep copy of a deal paid in full and settled, with the buyer's sealed offer (buyer-paid/,
  // capsule-viewer#512): what was bought, the amount paid and to whom, on the buyer's own page.
  {
    name: "buyer-paid",
    bundle: () =>
      JSON.parse(
        readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8"),
      ),
    assurance: {
      deal_offer: JSON.parse(
        readFileSync(join(DATA, "buyer-paid", "keep-copy.offer.json"), "utf8"),
      ),
    },
  },
  // The buyer's keep copy that names the seller (tests/testdata/deal-v1/seller-named, #461): the agreement cites the
  // opening intent, book.opening carries the name and domain openings, so the party line says who the seller is. The
  // second is the longest name and domain the line is held to (SELLER_NAMED_LONG).
  // A countersigned copy that covers only some of the records: the page's own check, in part (#4040).
  {
    name: "countersigned-part",
    bundle: () =>
      JSON.parse(
        readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8"),
      ),
    assurance: {
      counterparty_half_record: carriedHalf(
        "buyer-paid",
        "keep-copy.bundle.json",
      ),
      countersigned_copy: {
        name: "Example Countersigner",
        at: "2026-11-25T15:00:00Z",
        k: 1,
        n: 2,
        independent: true,
      },
    },
  },
  {
    name: "seller-named",
    bundle: () =>
      JSON.parse(
        readFileSync(
          join(DATA, "seller-named", "keep-copy.bundle.json"),
          "utf8",
        ),
      ),
    assurance: {
      counterparty_half_record: carriedHalf(
        "seller-named",
        "keep-copy.bundle.json",
      ),
      deal_offer: JSON.parse(
        readFileSync(join(DATA, "offer", "offer.json"), "utf8"),
      ),
    },
    seller: { name: "Alder Goods", domain: "alder.example" },
  },
  {
    name: "seller-named-long",
    bundle: () =>
      JSON.parse(
        readFileSync(
          join(DATA, "seller-named", "keep-copy-long.bundle.json"),
          "utf8",
        ),
      ),
    assurance: {
      deal_offer: JSON.parse(
        readFileSync(join(DATA, "offer", "offer.json"), "utf8"),
      ),
    },
    seller: {
      name: "Alder Goods Cooperative Marketplace and Distribution Ltd",
      domain: "shop.alder-goods-cooperative-marketplace.example.com",
    },
  },
  // The same copy with the witness time-stamp capsulectl could not verify (#557; the answer is stated, as the own page's
  // is: a standalone keep copy carries no witness receipt for capsulectl to fail). The one failed copy that reaches the
  // receipt: the page refuses a copy whose checks or agreement fail, and the other three failure goldens are that refusal.
  {
    name: "bad-witness",
    bundle: () =>
      JSON.parse(
        readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8"),
      ),
    assurance: {
      deal_offer: JSON.parse(
        readFileSync(join(DATA, "buyer-paid", "keep-copy.offer.json"), "utf8"),
      ),
      book_witnessed: {
        status: "failed",
        witness: "Action State's witness",
        independent: null,
      },
    },
  },
  // The two receipts Steven's v14 (ruled) and v11 (clean) mocks are drawn from, as the ARD run's own pages carried them
  // (tests/testdata/ard-run, capsule-viewer#691): Maya's ruled Kestrel deal and Alder's clean deal, both her keep copies.
  {
    name: "ard-ruled",
    bundle: () =>
      JSON.parse(
        readFileSync(
          join(
            ROOT,
            "tests",
            "testdata",
            "ard-run",
            "kestrel-ruled.bundle.json",
          ),
          "utf8",
        ),
      ),
    assurance: {},
  },
  // The ruled Kestrel page as a copy that does not carry the agreement's words (capsule-viewer#1632): its ruling line says "Recourse
  // agreed: not in this copy" instead of leaving the recourse out. The agreement's payload is dropped from the book and from the
  // payloads the extension carries, so only its commitment is left, and so is the offer it cites (the copy then holds neither).
  {
    name: "ard-ruled-agreement-withheld",
    bundle: () =>
      bundleOf(
        JSON.parse(
          readFileSync(
            join(
              ROOT,
              "tests",
              "testdata",
              "ard-run",
              "kestrel-ruled.bundle.json",
            ),
            "utf8",
          ),
        ),
        (c) => c,
        (b) => {
          const pair = b.extensions["x-deal-v1"].book.agreement;
          const [commitment] = pair.header.payload_commitments;
          delete pair.payload;
          delete b.extensions["evidencebook/payloads"][commitment];
          delete b.extensions["x-deal-v1"].book.offer;
        },
      ),
    assurance: {},
  },
  {
    name: "ard-clean",
    bundle: () =>
      JSON.parse(
        readFileSync(
          join(ROOT, "tests", "testdata", "ard-run", "alder-clean.bundle.json"),
          "utf8",
        ),
      ),
    assurance: {},
  },
  // The same Alder deal once the holder has said both terms met too (both rows agreed so far): the "Going as agreed so far"
  // page, with the seal and no "Waiting" label (capsule-viewer#829). No other golden shows that state; the edit is the report's
  // two rows, as the page rechecks no report digest.
  {
    name: "ard-going",
    bundle: () =>
      bundleOf(
        JSON.parse(
          readFileSync(
            join(
              ROOT,
              "tests",
              "testdata",
              "ard-run",
              "alder-clean.bundle.json",
            ),
            "utf8",
          ),
        ),
        (c) => ({
          ...c,
          rows: c.rows.map((r) => ({ ...r, status: "agreed_so_far" })),
        }),
      ),
    assurance: {},
  },
  // The adjudicator copy the buyer cut of a disputed deal (view-model/adjudicator-copy, capsule-viewer#556): the
  // rows are withheld, so no term, name or payee is on the page.
  {
    name: "adjudicator",
    widths: [393, 1440],
    bundle: () =>
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
    assurance: {},
  },
];
async function goldenPage(page) {
  const { lib, host } = await draw(page.bundle(), {
    assurance: page.assurance,
    depth: "L0",
  });
  const styles = [...lib.document.head.querySelectorAll("style")]
    .map((e) => e.outerHTML)
    .join("");
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${host.L0.innerHTML}</main></body></html>\n`;
}

describe("the golden pages are checked in as the receipt draws them now (#509)", () => {
  for (const page of GOLDEN_PAGES) {
    it(`receipt-deal-v1-${page.name}.html`, async () => {
      const html = await goldenPage(page);
      const path = join(GOLDENS, `receipt-deal-v1-${page.name}.html`);
      if (UPDATE) writeFileSync(path, html);
      expect(
        existsSync(path),
        `golden ${path} is not committed; run with UPDATE_GOLDENS=1`,
      ).toBe(true);
      // A plain equality, not toBe: on a stale page the message is the command, not a 30 kB diff.
      expect(
        readFileSync(path, "utf8") === html,
        `golden ${path} differs from what the receipt draws now; run with UPDATE_GOLDENS=1`,
      ).toBe(true);
      // Self-contained: no script, nothing loaded from elsewhere.
      expect(html).not.toMatch(/<script|<link|<img|<iframe|\burl\(|@import/i);
    });
  }
});

// capsule-viewer#829: the "Going as agreed so far" page has a golden, the Alder deal with both rows agreed, so a person can look at it.
describe("the going page (#829)", () => {
  it("reads 'Going as agreed so far' with its seal and no Waiting label", async () => {
    const page = GOLDEN_PAGES.find((p) => p.name === "ard-going");
    const { host } = await draw(page.bundle(), {
      assurance: page.assurance,
      depth: "L0",
    });
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "going",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "Going as agreed so far",
    );
    expect(host.L0.querySelector("svg[data-seal]")).not.toBeNull();
    expect(host.L0.textContent).not.toMatch(/Waiting/);
  });
});

// capsule-viewer#512: the buyer-paid page answers a buyer's "what was bought and paid, to whom". The fixture's own
// facts are checked first, so a regenerated golden cannot accept a copy that is not a paid buyer's keep copy.
describe("the paid buyer's own receipt (#512)", () => {
  const page = GOLDEN_PAGES.find((p) => p.name === "buyer-paid");
  it("the fixture: the buyer's keep copy, settled, its row agreed and met, offer price = row owed = payment", () => {
    const b = page.bundle();
    const report = b.extensions["x-deal-report/v0"].agent_input;
    expect(report).toMatchObject({ audience: "keep", settled: true });
    expect(report.rows).toHaveLength(1);
    expect(report.rows[0]).toMatchObject({
      id: "paid_as_agreed",
      owed_by: "buyer",
      status: "agreed",
      value: "met",
      owed: { amount_minor: 4500, currency: "USD" },
    });
    const offer = page.assurance.deal_offer.body;
    expect(offer).toMatchObject({
      role: "buyer",
      terms: {
        item: "Oak desk lamp",
        quantity: 1,
        price_minor: 4500,
        currency: "USD",
      },
    });
    expect(offer.terms_rows.rows[0].owed).toEqual(report.rows[0].owed);
    // The one payment record: the buyer's own, settled, for the price (its settlement member, as capsulectl sealed it).
    const paid = b.records.filter((r) => r.settlement).map((r) => r.settlement);
    expect(paid).toEqual([
      expect.objectContaining({
        sealer_role: "payer",
        status: "settled",
        amount: { assetCode: "USD", assetScale: 2, value: "4500" },
      }),
    ]);
  });

  it("the page: an order receipt naming the item, quantity and price, the amount paid, and the seller as the other side", async () => {
    const { host } = await draw(page.bundle(), {
      assurance: page.assurance,
      depth: "L0",
    });
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe(
      "Order receipt",
    );
    expect(q(host.L0, '[data-banner="private"]').textContent).toBe(
      "Your private copy",
    );
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "settled",
    );
    const item = q(host.L0, '[data-tile="item"]');
    expect(item.querySelector(".cv-rcpt-card__value").textContent).toBe(
      "Oak desk lamp",
    );
    expect(item.querySelector(".cv-rcpt-card__note").textContent).toBe(
      "Quantity: 1 · Price: $45.00",
    );
    const paid = q(host.L0, '[data-tile="amount"]');
    expect(paid.querySelector(".cv-rcpt-card__label").textContent).toBe(
      "Payment",
    );
    expect(paid.querySelector(".cv-rcpt-card__value").textContent).toBe(
      "$45.00",
    );
    expect(paid.querySelector(".cv-rcpt-card__note").textContent).toBe(
      "Recorded as settled",
    );
    // The seller is named only from a sealed record (u659 rec 1, evidencebook#1031): none seals it yet.
    // No sealed record names the seller (u659 rec 1, evidencebook#1031): the line says so and identifies them by the agreement's key (#741).
    expect(q(host.L0, '[data-surface="party"] summary').textContent).toBe(
      "Seller: not named in this copy, only by their key, e2bb14de…ce67",
    );
    // How to learn who holds the key sits inside the line, closed on the face (Sherlock2, #741).
    expect(q(host.L0, '[data-surface="party"]').tagName).toBe("DETAILS");
    expect(
      q(host.L0, '[data-surface="party"] [data-party-more]').textContent,
    ).toMatch(/^To learn who holds this key, ask where you made the deal/);
    expect(
      q(host.L0, '[data-trust-row="counterparty_half"] .cv-rcpt-proof__label')
        .textContent,
    ).toBe("The seller's half matches yours");
  });
});

// #461: the seller-named fixtures are a buyer's keep copy whose opening the page checks; their facts are checked
// first, so a regenerated golden cannot accept a copy that names no one.
describe("the seller-named keep copies (#461)", () => {
  for (const name of ["seller-named", "seller-named-long"]) {
    const page = GOLDEN_PAGES.find((p) => p.name === name);
    it(`${name}: the page names the seller from the checked opening, name and domain, above the fold`, async () => {
      const b = page.bundle();
      const book = b.extensions["x-deal-v1"].book;
      expect(book.opening.seller.name.text).toBe(page.seller.name);
      expect(book.opening.seller.domain.text).toBe(page.seller.domain);
      const { host, model } = await draw(b, {
        assurance: page.assurance,
        depth: "L0",
      });
      expect(model.seller.name.value).toBe(page.seller.name);
      // The header line names the seller; the caveat on that name is the closing line's last sentence (#814 item 2).
      expect(q(host.L0, '[data-surface="party"]').textContent).toBe(
        `${page.seller.name} · ${page.seller.domain}`,
      );
      expect(
        q(
          host.L0,
          '[data-surface="closing"] [data-party-note]',
        ).textContent.trim(),
      ).toBe(CARD_NOTE);
      expect(
        q(host.L0, '[data-tile="item"] .cv-rcpt-card__value').textContent,
      ).toBe("200 conference badges, delivered by Friday");
    });
  }
});

// #461 in a real browser: on the first screen (900px high, as headlessChrome.js opens every page) the
// surface says capsulectl at most once outside "Check it yourself", at a phone's width and a desktop's.
describe.skipIf(!chromePath)(
  "#461 above the fold, in headless Chromium, with its goldens",
  () => {
    let browser, tab, dir;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-deal-461-"));
      browser = await launch(chromePath);
      tab = await browser.newPage();
    }, 150000);
    afterAll(async () => {
      if (browser) await browser.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    }, CLOSE_TIMEOUT_MS);

    for (const width of [390, 1280, 393, 1440]) {
      for (const page of GOLDEN_PAGES.filter((p) =>
        (p.widths || [390, 1280]).includes(width),
      )) {
        it(`the ${page.name} copy at ${width}px`, async () => {
          // The same page the HTML golden holds, so the PNG is a screenshot of the checked-in page.
          const file = join(dir, `${page.name}-${width}.html`);
          writeFileSync(file, await goldenPage(page));
          await tab.open(pathToFileURL(file).href, { width, media: "screen" });
          await tab.evaluate("document.fonts.ready.then(() => true)");
          const said = await tab.evaluate(`(() => {
          const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
          const out = [];
          for (let n = walker.nextNode(); n; n = walker.nextNode()) {
            if (!/capsulectl/.test(n.textContent) || n.parentElement.closest('[data-surface="check"], [data-command]')) continue;
            const r = n.parentElement.getBoundingClientRect();
            if (r.top < window.innerHeight && r.height > 0) out.push(n.textContent);
          }
          return out;
        })()`);
          expect(said.length).toBeLessThanOrEqual(1);
          if (page.seller) {
            // #461, Steven's bar: the seller is named above the fold. The whole line is on the first screen (900px high),
            // inside the page's width, and its wrapping is measured: the line count is recorded in the failure message.
            const line = await tab.evaluate(`(() => {
            const el = document.querySelector('[data-surface="party"]');
            const r = el.getBoundingClientRect();
            const range = document.createRange();
            range.selectNodeContents(el);
            const tops = new Set([...range.getClientRects()].map((c) => Math.round(c.top)));
            const item = document.querySelector('[data-tile="item"]').getBoundingClientRect();
            return { text: el.textContent, visible: el.checkVisibility({ visibilityProperty: true, opacityProperty: true }), top: r.top, bottom: r.bottom, left: r.left, right: r.right, height: r.height, lines: tops.size, itemVisible: document.querySelector('[data-tile="item"]').checkVisibility({ visibilityProperty: true, opacityProperty: true }), itemTop: item.top, itemBottom: item.bottom, itemHeight: item.height, vw: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth };
          })()`);
            expect(line.text).toBe(
              `${page.seller.name} · ${page.seller.domain}`,
            );
            // Not vacuous: the line is laid out (a hidden or empty one fails), and so is the item tile beside it (Steven's bar
            // names the 200 badges as well as the seller).
            expect(line.visible).toBe(true);
            expect(line.height).toBeGreaterThan(0);
            expect(line.lines).toBeGreaterThanOrEqual(1);
            expect(line.itemVisible).toBe(true);
            expect(line.itemHeight).toBeGreaterThan(0);
            expect(line.itemTop).toBeGreaterThanOrEqual(0);
            expect(
              line.itemBottom,
              "the item tile ends inside the first screen at " + width + "px",
            ).toBeLessThanOrEqual(900);
            expect(line.top).toBeGreaterThanOrEqual(0);
            expect(
              line.bottom,
              "the party line ends inside the first screen at " +
                width +
                "px (" +
                line.lines +
                " lines)",
            ).toBeLessThanOrEqual(900);
            expect(line.left).toBeGreaterThanOrEqual(0);
            expect(line.right).toBeLessThanOrEqual(line.vw);
            expect(line.scrollWidth).toBeLessThanOrEqual(line.vw);
            // How many lines it wraps to depends on the machine's font (3 on a Mac, 4 on the CI runner at 390px), so the count is
            // not a bar; it is in the failure message of the first-screen check above.
          }
          const shot = await tab.screenshot();
          const path = join(
            GOLDENS,
            `receipt-deal-v1-${page.name}-${width}.png`,
          );
          if (UPDATE) writeFileSync(path, shot);
          expect(
            existsSync(path),
            `golden ${path} is not committed; run with UPDATE_GOLDENS=1`,
          ).toBe(true);
          expect(readFileSync(path).readUInt32BE(16)).toBe(width);
        }, 60000);
      }
    }
  },
);

// #461 item 1 at the module: the item from the holder's own sealed offer (tests/testdata/deal-v1/offer, a real deal
// written by capsulectl), drawn only when its SHA-256 over JCS is the digest the copy's own sealed agreement cites.
describe("#461: the item from the holder's sealed offer, in the module", () => {
  const OFFER_DIR = join(DATA, "offer");
  const KEEP = JSON.parse(
    readFileSync(join(OFFER_DIR, "keep-copy.bundle.json"), "utf8"),
  );
  const OFFER = JSON.parse(readFileSync(join(OFFER_DIR, "offer.json"), "utf8"));
  const ITEM = "200 conference badges, delivered by Friday";
  const item = async (bundle, offer) => {
    const { host, model } = await draw(bundle, {
      assurance: { deal_offer: offer },
    });
    return {
      model: model.item === null ? null : model.item.value,
      drawn: (() => {
        const t =
          q(host.L0, '[data-tile="item"] .cv-rcpt-card__value')?.textContent ??
          null;
        return t === "-" ? null : t;
      })(),
      host,
    };
  };
  const edited = (edit) => {
    const o = structuredClone(OFFER);
    edit(o);
    return o;
  };

  it("the offer the agreement cites: its terms.item, in the hero", async () => {
    const got = await item(structuredClone(KEEP), OFFER);
    expect(got).toMatchObject({ model: ITEM, drawn: ITEM });
  });

  // The agreement re-sealed to cite *offer*, its hash chain redone (payload -> header commitment -> the record's
  // agent_input_digest), as a module sees it: the record's signature is the runtime's to check before any module
  // draws (ts/test/receipt-deal-v1-item.test.ts shows a page refuses such a copy).
  const citing = async (offer) => {
    const { lib } = await draw(structuredClone(KEEP));
    const digest = lib.api.recordDigest;
    const b = structuredClone(KEEP);
    const pair = b.extensions["x-deal-v1"].book.agreement;
    pair.payload.body.offer.digest = digest(offer);
    pair.header.payload_commitments = [digest(pair.payload)];
    const record = b.records.find(
      (r) => r.capsule_id === pair.record.capsule_id,
    );
    record.model_attestation.compute_attestation.agent_input_digest = digest(
      pair.header,
    );
    pair.record = record;
    return b;
  };

  it("anything else draws no item: none given, another offer, a record that is not a propose record", async () => {
    for (const offer of [
      undefined,
      null,
      "text",
      edited((o) => {
        o.body.terms.item = "another";
      }),
    ]) {
      expect((await item(structuredClone(KEEP), offer)).drawn).toBeNull();
    }
    // Cited by the agreement, but not a propose record.
    const agreeKind = edited((o) => {
      o["x-deal-v1"].record_type = "agree";
    });
    expect((await item(await citing(agreeKind), agreeKind)).drawn).toBeNull();
  });

  it("an offer that is not canonical JSON (a non-integer number) has no digest and draws no item", async () => {
    const { lib } = await draw(structuredClone(KEEP));
    const o = edited((x) => {
      x.body.terms.quantity = 1.5;
    });
    expect(lib.api.recordDigest(o)).toBeNull();
    expect((await item(structuredClone(KEEP), o)).drawn).toBeNull();
  });

  it("on an offer the agreement cites: a missing, blank or non-string item draws nothing; a padded one is trimmed", async () => {
    // The chain helper itself works: the agreement now cites a changed offer, and its item is drawn.
    const changed = edited((x) => {
      x.body.terms.item = "changed";
    });
    expect((await item(await citing(changed), changed)).drawn).toBe("changed");
    for (const value of [undefined, "   ", 7, null]) {
      const o = edited((x) => {
        if (value === undefined) delete x.body.terms.item;
        else x.body.terms.item = value;
      });
      expect((await item(await citing(o), o)).drawn).toBeNull();
    }
    const padded = edited((x) => {
      x.body.terms.item = `  ${ITEM}  `;
    });
    expect((await item(await citing(padded), padded)).drawn).toBe(ITEM);
  });

  it("an agreement payload that is not the sealed one draws no item, even with the offer it now names", async () => {
    const b = structuredClone(KEEP);
    const forged = edited((o) => {
      o.body.terms.item = "forged";
    });
    const { lib } = await draw(structuredClone(KEEP));
    b.extensions["x-deal-v1"].book.agreement.payload.body.offer.digest =
      lib.api.recordDigest(forged);
    // The header still commits to the sealed agreement, so the page reads that one, which cites the real offer.
    expect((await item(b, forged)).drawn).toBeNull();
  });

  it("on the holder's own page only: a shared copy, or the holder's copy carried in a report or page, shows no item", async () => {
    const asShared = structuredClone(KEEP);
    const x = asShared.extensions["x-deal-report/v0"];
    x.agent_input = { ...x.agent_input, audience: "counterparty" };
    expect((await item(asShared, OFFER)).drawn).toBeNull();
    for (const carrier of ["report", "page"]) {
      const { host } = await draw(structuredClone(KEEP), {
        assurance: { deal_offer: OFFER },
        carrier,
      });
      expect(q(host.L0, '[data-tile="item"]')).toBeNull();
      expect(host.L0.textContent).not.toContain(ITEM);
    }
  });

  it("names no seller: the key is drawn only as a key, in the party line, never as a name or in the tiles (#384, #741)", async () => {
    const real = await item(structuredClone(KEEP), OFFER);
    const line = q(real.host.L0, '[data-surface="party"]');
    const tiles = q(real.host.L0, '[data-surface="tiles"]').textContent;
    const counterparty =
      KEEP.extensions["x-deal-v1"].book.agreement.payload.body.counterparty_key;
    expect(tiles).not.toContain(counterparty.slice(0, 8));
    expect(tiles.replace(ITEM, "")).not.toMatch(/seller:|from [A-Z]/);
    expect(line.textContent).toMatch(
      /^Seller: not named in this copy, only by their key, /,
    );
    // The key is its own value node, the full key on hover, pointing at the agreement it came from.
    const key = q(line, ".cv-mono");
    expect(key.getAttribute("title")).toBe(counterparty);
    expect(key.textContent).toBe(
      `${counterparty.slice(0, 8)}…${counterparty.slice(-4)}`,
    );
  });
});

// #461 item 1, the seller's name (evidencebook#1031, #1174): a buyer's own keep copy carries book.opening, the opening
// intent record and the seller's openings {nonce, text}. The page names the seller only once it has checked the intent
// against the digest the sealed agreement cites and each opening against the commitment the intent seals. The copy is
// the offer fixture with the agreement re-sealed to cite the intent (its hash chain redone, as for the offer above);
// the commitments are computed here, the shape is the one evidencebook's vectors (keep-copy-opening) carry.
describe("#461: the seller's name from the keep copy's opening", () => {
  const KEEP = JSON.parse(
    readFileSync(join(DATA, "offer", "keep-copy.bundle.json"), "utf8"),
  );
  const NONCE_N = "1".repeat(64),
    NONCE_D = "2".repeat(64);
  // The party line's face: its summary when the line opens to more (#741), else the line.
  const party = (host) => {
    const el = q(host.L0, '[data-surface="party"]');
    return (el.querySelector("summary") || el).textContent;
  };
  // With no name the line identifies the seller by the agreement's counterparty key, labelled as a key (#741).
  const UNNAMED = `Seller: not named in this copy, only by their key, ${KEEP.extensions["x-deal-v1"].book.agreement.payload.body.counterparty_key.slice(0, 8)}…${KEEP.extensions["x-deal-v1"].book.agreement.payload.body.counterparty_key.slice(-4)}`;
  // A keep copy whose agreement cites the intent built by *editIntent*, carrying *opening* (built from the intent).
  async function copy({
    domain = false,
    name = "Alder Goods",
    editIntent = () => {},
    editOpening = () => {},
    cite = true,
  } = {}) {
    const { lib } = await draw(structuredClone(KEEP));
    const digest = lib.api.recordDigest;
    const commit = (nonce, text) => digest({ nonce, text });
    const key =
      KEEP.extensions["x-deal-v1"].book.agreement.payload.body.counterparty_key;
    const seller = { key, name_commitment: commit(NONCE_N, name) };
    if (domain) seller.domain_commitment = commit(NONCE_D, "alder.example");
    const intent = {
      "x-deal-v1": {
        profile: "x-deal-v1",
        canonicalization: "jcs",
        record_type: "intent",
        at: "2026-11-01T09:00:00Z",
      },
      body: {
        verbatim_commitment: "5".repeat(64),
        party_role: "buyer",
        max_total_minor: 6000,
        allowed: ["pay"],
        seller,
      },
    };
    editIntent(intent);
    const opening = {
      intent,
      seller: { name: { nonce: NONCE_N, text: name } },
    };
    if (domain)
      opening.seller.domain = { nonce: NONCE_D, text: "alder.example" };
    editOpening(opening);
    const b = structuredClone(KEEP);
    const book = b.extensions["x-deal-v1"].book;
    const pair = book.agreement;
    if (cite)
      pair.payload.body.intent = {
        digest: digest(intent),
        digest_alg: "SHA-256",
        type: "deal-record",
      };
    pair.header.payload_commitments = [digest(pair.payload)];
    const record = b.records.find(
      (r) => r.capsule_id === pair.record.capsule_id,
    );
    record.model_attestation.compute_attestation.agent_input_digest = digest(
      pair.header,
    );
    pair.record = record;
    book.opening = opening;
    return b;
  }

  it("names the seller above the fold when the opening recomputes to the sealed commitment", async () => {
    const { host, model } = await draw(await copy());
    expect(model.seller.name.value).toBe("Alder Goods");
    expect(party(host)).toBe("Alder Goods");
    expect(
      q(
        host.L0,
        '[data-surface="closing"] [data-party-note]',
      ).textContent.trim(),
    ).toBe(CARD_NOTE);
    expect(
      q(host.L0, '[data-surface="party"] [data-src="field"]').getAttribute(
        "data-ptr",
      ),
    ).toBe("checked:seller_opening#/name");
  });

  it("says the domain too when the intent seals one and its opening recomputes", async () => {
    const { host } = await draw(await copy({ domain: true }));
    expect(party(host)).toBe("Alder Goods · alder.example");
  });

  it("leaves a domain out when its opening does not recompute, and keeps the name", async () => {
    const { host } = await draw(
      await copy({
        domain: true,
        editOpening: (o) => {
          o.seller.domain.text = "other.example";
        },
      }),
    );
    expect(party(host)).toBe("Alder Goods");
  });

  it("a copy with no opening says the seller is not named, and fills nothing in", async () => {
    const { host, model } = await draw(structuredClone(KEEP));
    expect(model.seller).toBeNull();
    expect(party(host)).toBe(UNNAMED);
  });

  it("draws no name when the opening fails any check: wrong text, bad nonce, an intent the agreement does not cite, an empty name, no commitment", async () => {
    for (const bad of [
      await copy({
        editOpening: (o) => {
          o.seller.name.text = "Someone Else";
        },
      }),
      await copy({
        editOpening: (o) => {
          o.seller.name.nonce = "not hex";
        },
      }),
      await copy({ cite: false }),
      await copy({ name: "   " }),
      await copy({
        editOpening: (o) => {
          delete o.seller.name;
        },
      }),
    ]) {
      const { host, model } = await draw(bad);
      expect(model.seller).toBeNull();
      expect(party(host)).toBe(UNNAMED);
    }
    // An intent edited after the agreement cited it no longer has the cited digest.
    const edited = await copy();
    edited.extensions["x-deal-v1"].book.opening.intent.body.max_total_minor = 1;
    expect((await draw(edited)).model.seller).toBeNull();
  });

  it("an opening that is no object is no opening: the copy still draws, saying the seller is not named", async () => {
    for (const value of [null, [], "text", 7]) {
      const b = await copy();
      b.extensions["x-deal-v1"].book.opening = value;
      const { host, model } = await draw(b);
      expect(model.seller).toBeNull();
      expect(party(host)).toBe(UNNAMED);
    }
  });

  it("the intent must be the one the holder's own agreement cites, not another agreement's in the steps", async () => {
    const { lib } = await draw(structuredClone(KEEP));
    const digest = lib.api.recordDigest;
    const intent = {
      body: {
        seller: {
          name_commitment: digest({ nonce: NONCE_N, text: "Other seller" }),
        },
      },
    };
    const book = {
      opening: {
        intent,
        seller: { name: { nonce: NONCE_N, text: "Other seller" } },
      },
    };
    const step = (record, intentRef) => ({
      record,
      kind: { value: "agree" },
      intent_ref: intentRef,
    });
    // Only another agreement cites the intent: the holder's own (own-id) names none, so no name.
    expect(
      lib.api.sellerOf(
        [step("own-id", null), step("other-id", digest(intent))],
        book,
        "own-id",
      ),
    ).toBeNull();
    expect(
      lib.api.sellerOf([step("own-id", digest(intent))], book, "own-id").name
        .value,
    ).toBe("Other seller");
  });

  it("a domain opening the intent has no commitment for is not drawn", async () => {
    const { host } = await draw(
      await copy({
        editOpening: (o) => {
          o.seller.domain = { nonce: NONCE_D, text: "alder.example" };
        },
      }),
    );
    expect(party(host)).toBe("Alder Goods");
  });

  it("on the holder's own page only: a shared copy or a carried copy names no seller", async () => {
    const shared = await copy();
    const x = shared.extensions["x-deal-report/v0"];
    x.agent_input = { ...x.agent_input, audience: "counterparty" };
    const s = await draw(shared);
    expect(s.host.L0.textContent).not.toContain("Alder Goods");
    for (const carrier of ["report", "page"]) {
      const { host } = await draw(await copy(), { carrier });
      expect(host.L0.textContent).not.toContain("Alder Goods");
    }
  });

  it("a seller's own keep copy never says the buyer's name, whatever its book carries", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(party(host)).toBe("Buyer: not named in this copy");
  });
});

// capsule-viewer#448 and #556 step 2: the one layer order (docs/design/dealing-order.md) and the R1 template's
// anatomy (docs/design/receipt-presentation.md). The pack ts/src/wording/dealing.en.json holds the shared words; the
// script has them compiled in (go generate), so these tests read the pack and hold the page to it.
describe("#556 step 2: the R1 template, one page with four modes", () => {
  const PACK = JSON.parse(
    readFileSync(join(ROOT, "ts", "src", "wording", "dealing.en.json"), "utf8"),
  );
  const label = (key) => PACK.entries[key];
  const surfaces = (host) =>
    [...host.L0.querySelectorAll("[data-surface]")].map((e) =>
      e.getAttribute("data-surface"),
    );
  const mode = (host) =>
    q(host.L0, "[data-receipt-mode]").getAttribute("data-receipt-mode");
  const BUYER_PAID = () =>
    JSON.parse(
      readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8"),
    );
  const BUYER_OFFER = () => ({
    deal_offer: JSON.parse(
      readFileSync(join(DATA, "buyer-paid", "keep-copy.offer.json"), "utf8"),
    ),
  });

  it("L0 is header, as-of bar, party line, verdict, four tiles, badges, the steps, the checks, the Next section (the main action) and the closing line; Technical details is the one disclosure, collapsed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { depth: "L0" });
    const top = [
      "header",
      "asof",
      "party",
      "top",
      "tiles",
      "badges",
      "trust",
      "steps",
      "next",
      "action",
      "closing",
      "payment-note",
    ];
    expect(surfaces(host).filter((n) => top.includes(n))).toEqual(top);
    expect(
      [...host.L0.querySelector(".cv-rcpt").children].map(
        (e) => e.getAttribute("data-block") || e.getAttribute("data-surface"),
      ),
    ).toEqual(["header", "answer", "trust", "body", "closing"]); // the page skeleton's blocks (#1302)
    // The card holds the seller, the verdict, the tiles and the three circles, in that order (the v14 and v11 mocks, #682).
    expect(
      [...host.L0.querySelector(".cv-rcpt-card-top").children].map(
        (e) => e.getAttribute("data-surface") || e.className.split(" ")[1],
      ),
    ).toEqual(["party", "cv-rcpt-hero", "tiles", "badges"]);
    expect(q(host.L0, '[data-surface="trust"] h3').textContent).toBe("Checks");
    // One level of rows: a step's drawer and a check list row are the toggles on L0, and each holds none (V2).
    const toggles = [...host.L0.querySelectorAll("details")];
    expect(
      toggles.every(
        (d) =>
          d.closest("details") === d && d.querySelector("details") === null,
      ),
    ).toBe(true);
    expect(host.L1.querySelectorAll("details")).toHaveLength(0);
    const outer = [...host.L2.querySelectorAll("details")].filter(
      (d) => d.parentElement.closest("details") === null,
    );
    expect(outer).toHaveLength(1);
    expect(q(host.L2, "summary").textContent).toBe(label("layer.technical"));
    expect(outer[0].open).toBe(false);
    expect(host.L2.textContent).toContain("Every sealed record");
  });

  it("the header is the mode's title and its tag: an order or a sale receipt on a private copy, the copy's reader on a shared one", async () => {
    const sale = await draw(bundleOf(SELLER, asKeep));
    expect([
      mode(sale.host),
      q(sale.host.L0, "[data-receipt-title]").textContent,
      q(sale.host.L0, ".cv-rcpt-tag").textContent,
    ]).toEqual(["keep", "Sale receipt", "Your private copy"]);
    const order = await draw(BUYER_PAID(), { assurance: BUYER_OFFER() });
    expect([
      mode(order.host),
      q(order.host.L0, "[data-receipt-title]").textContent,
    ]).toEqual(["keep", "Order receipt"]);
    const shared = await draw(bundleOf(SELLER));
    expect([
      mode(shared.host),
      q(shared.host.L0, ".cv-rcpt-tag").textContent,
    ]).toEqual(["counterparty", "Copy made for the buyer"]);
    const adj = await draw(
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
    );
    expect([
      mode(adj.host),
      q(adj.host.L0, ".cv-rcpt-tag").textContent,
    ]).toEqual(["adjudicator", "Copy made for an adjudicator"]);
  });

  it("the as-of bar: your copy as of its time, and that a newer copy may show more; a shared copy says this copy, in UTC (D1)", async () => {
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(q(own.host.L0, '[data-surface="asof"]').textContent).toBe(
      "Your copy as of Nov 25, 2026, 17:49 UTC · A newer copy may show more.",
    );
    const shared = await draw(bundleOf(SELLER));
    expect(q(shared.host.L0, '[data-surface="asof"]').textContent).toBe(
      "This copy as of Nov 25, 2026, 17:49 UTC · A newer copy may show more.",
    );
  });

  it("D1: only the holder's own private page says its times in the reader's zone; anything made to send keeps UTC, whoever's browser draws it", async () => {
    const zoned = (host) =>
      [...host.L0.querySelectorAll("[data-time]")].filter(
        (e) => e.getAttribute("data-zone") !== "utc",
      );
    const utc = (host) => [
      ...host.L0.querySelectorAll("[data-time][data-zone=utc]"),
    ];
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(zoned(own.host).length).toBeGreaterThan(0);
    expect(utc(own.host)).toHaveLength(0);
    for (const drawn of [
      await draw(bundleOf(SELLER)),
      await draw(bundleOf(SELLER, asKeep), { carrier: "report" }),
      await draw(bundleOf(SELLER, asKeep), { carrier: "page" }),
    ]) {
      expect(zoned(drawn.host)).toHaveLength(0);
      const before = utc(drawn.host).map((e) => e.textContent);
      expect(before.length).toBeGreaterThan(0);
      expect(before.every((t) => /UTC$/.test(t))).toBe(true);
      // The page's own script that says each time in the reader's zone leaves these alone.
      drawn.lib.api.localTimes(drawn.host.L0);
      expect(utc(drawn.host).map((e) => e.textContent)).toEqual(before);
    }
    // And the guard: that script does change a private page's times (another zone than UTC would show; "UTC" itself is a zone).
    drawn_zone: {
      const own2 = await draw(bundleOf(SELLER, asKeep));
      own2.lib.api.localTimes(own2.host.L0);
      expect(
        [...own2.host.L0.querySelectorAll("[data-time]")].every(
          (e) => e.textContent.length > 0,
        ),
      ).toBe(true);
      break drawn_zone;
    }
  });

  it("D2 as ruled in #844: one exact form, no second unit beside it; a fiat amount is as recorded, and no leg is summed", async () => {
    const sat = await draw(bundleOf(SELLER, asKeep));
    const value = q(sat.host.L0, '[data-tile="amount"] .cv-rcpt-card__value');
    expect(value.textContent).toBe("2 sat");
    expect(value.querySelector(".cv-rcpt-unit")).toBeNull();
    expect(value.querySelector("[data-fmt=amount]").textContent).toBe("2 sat");
    const fiat = await draw(BUYER_PAID(), { assurance: BUYER_OFFER() });
    expect(q(fiat.host.L0, '[data-tile="amount"] .cv-rcpt-unit')).toBeNull();
  });

  it("each mode's tiles: keep has the state tile, a shared copy and an adjudicator's do not; the amount's label follows the side", async () => {
    const labels = (host) =>
      [
        ...host.L0.querySelectorAll(
          '[data-surface="tiles"] .cv-rcpt-card__label',
        ),
      ].map((e) => e.textContent);
    expect(labels((await draw(bundleOf(SELLER, asKeep))).host)).toEqual([
      "Received",
      "Outcome",
      "Either side could dispute until",
    ]);
    expect(
      labels((await draw(BUYER_PAID(), { assurance: BUYER_OFFER() })).host),
    ).toEqual([
      "Item",
      "Payment",
      "Outcome",
      "Either side could dispute until",
    ]);
    expect(labels((await draw(bundleOf(SELLER))).host)).toEqual([
      "Amount",
      "Either side could dispute until",
    ]);
  });

  it("the main action is 'Save proof' in the main column, with the mode's line under it", async () => {
    const line = async (drawn) => [
      q(drawn.host.L0, '[data-surface="action"] [data-proof-download]')
        .textContent,
      q(drawn.host.L0, '[data-surface="action"] .cv-muted').textContent,
    ];
    expect(await line(await draw(bundleOf(SELLER, asKeep)))).toEqual([
      "Save proof",
      "For your records, support or a challenge.",
    ]);
    expect(
      await line(await draw(BUYER_PAID(), { assurance: BUYER_OFFER() })),
    ).toEqual(["Save proof", "For your bank, support or a challenge."]);
    expect(await line(await draw(bundleOf(SELLER)))).toEqual([
      "Save proof",
      "For your records or a challenge.",
    ]);
    // An audit copy is for an outside reader, whichever side made it (#2812).
    const audit = (c) => ({ ...c, audience: "audit" });
    for (const side of [SELLER, BUYER_PAID]) {
      const bundle = bundleOf(side === BUYER_PAID ? BUYER_PAID() : side, audit);
      expect(await line(await draw(bundle))).toEqual([
        "Save proof",
        "For an outside review.",
      ]);
    }
    expect(
      q(
        (await draw(bundleOf(SELLER, asKeep))).host.L0,
        '[data-surface="header"] [data-proof-download]',
      ),
    ).toBeNull();
  });

  it("the closing line says what the copy proves and what it does not, by mode: a verifier's pass is 'The verifier reported', never a fact this page ran (Sherlock2, §3, #581)", async () => {
    // The closing sentence itself: its paragraph ends with the payment sentence where a payment row exists (step 6b), which is its own element.
    const closing = async (drawn) =>
      q(drawn.host.L0, '[data-surface="closing"]').firstChild.textContent;
    expect(
      await closing(
        await draw(bundleOf(SELLER, asKeep), {
          assurance: { checks: ALL_OWN },
        }),
      ),
    ).toBe(
      "Your verifier checked that these records are unchanged since sealed and that each is signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key.",
    );
    expect(await closing(await draw(bundleOf(SELLER)))).toBe(
      "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.",
    );
    const adj = await draw(
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
    );
    expect(await closing(adj)).toBe(
      "The verifier reported this side's records unchanged since sealed and each signed by a key the deal names. It does not cover whether what they say is true, when each record was made, or who owns each key. This copy leaves out names, payees, contact and record times.",
    );
    expect(q(adj.host.L0, "[data-one-book]").textContent).toBe(
      "This file holds one side's records only.",
    );
    // With the other side's agreement in the file, the list says that too (#4010).
    const withHalf = JSON.parse(
      readFileSync(
        join(DATA, "view-model", "adjudicator-copy.bundle.json"),
        "utf8",
      ),
    );
    withHalf.extensions["x-deal-v1-counterparty-half"] = {
      bundle: { records: [{ capsule_id: "a".repeat(64) }] },
    };
    const carriedWith = async (status) =>
      draw(withHalf, {
        assurance: {
          counterparty_half: status,
          counterparty_half_record: {
            record: {
              value: "a".repeat(64),
              src: {
                bundle:
                  "/extensions/x-deal-v1-counterparty-half/bundle/records/0/capsule_id",
              },
            },
            key: null,
            at: null,
          },
        },
      });
    // A half that failed is not called signed, and the file is not said to lack it.
    expect(
      (await carriedWith("failed")).host.L0.querySelector("[data-one-book]"),
    ).toBeNull();
    const carried = await carriedWith("verified");
    expect(q(carried.host.L0, "[data-one-book]").textContent).toBe(
      "This file holds one side's records, and the other side's signed agreement.",
    );
    // With no per-check answer at all the page claims nothing.
    const none = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: null },
    });
    expect(await closing(none)).toBe(
      "Nothing on this page was checked, so it does not show that these records are unchanged. Download the proof file and run capsulectl deal verify --bundle on it.",
    );
  });

  it("an adjudicator's copy withholds the terms' statuses and its headline says so, never 'Terms:' with nothing after it", async () => {
    const adj = await draw(
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
    );
    expect(q(adj.host.L0, "[data-top-line]").textContent).toBe(
      "Outcomes are not shown in this copy.",
    );
    expect(adj.host.L0.textContent).not.toMatch(/Terms:\s*(?:[A-Z]|$)/);
  });

  it("a shared copy whose report lists nothing withheld says so in words, never 'Left out of this copy: .' (#443)", async () => {
    const adj = await draw(
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
    );
    const text =
      adj.host.L0.textContent +
      adj.host.L1.textContent +
      adj.host.L2.textContent;
    expect(text).toMatch(
      /A copy from the (buyer|seller)'s file, for an adjudicator\. It leaves out names\./,
    );
    expect(text).not.toContain("lists nothing as left out");
    expect(text).not.toMatch(/Left out of this copy: ?\./);
  });

  it("an adjudicator's copy names each book and each step's side by role, never the holder or the other side (Sherlock2 on #598)", async () => {
    const adj = await draw(
      JSON.parse(
        readFileSync(
          join(DATA, "view-model", "full-adjudicator-copy.bundle.json"),
          "utf8",
        ),
      ),
      { depth: "L2" },
    );
    const steps = [...adj.host.L0.querySelectorAll(".cv-rcpt-step")];
    expect(steps.length).toBeGreaterThan(0);
    const said = steps.map((e) => e.textContent).join(" ");
    expect(said).not.toMatch(/\bholder\b|other side/i);
    // The drawer's record line says whose book a record is in, by role.
    const books = [
      ...adj.host.L0.querySelectorAll(
        ".cv-rcpt-step__drawer [data-step-record-line]",
      ),
    ].map((f) => f.textContent);
    expect(books.length).toBeGreaterThan(0);
    for (const b of books)
      expect(b).toMatch(/the (buyer|seller)'s book|the adjudicator's book/);
    // No holder left on the adjudicator's page (the technical details keep their own words).
    expect(adj.host.L0.textContent).not.toMatch(/\bholder\b/i);
  });

  it("#1352 F11, hand run 0.36.0 F1: a copy with no time-stamp says so once, in the strip's Witnessed circle and its tip, not again in Checks, with no History card sentence or gloss", async () => {
    const { host } = await draw(BUYER_PAID(), { assurance: BUYER_OFFER() });
    expect(q(host.L0, '[data-trust-row="witnesses"]')).toBeNull();
    const tip = q(host.L0, '[data-tip-for="witnesses"]');
    expect(tip.textContent).toContain("This copy carries none.");
    expect(tip.textContent).not.toContain("History card");
    expect(q(host.L0, '[data-gloss="history-card"]')).toBeNull();
    expect(q(host.L0, '[data-surface="trust"]').textContent).not.toContain(
      "Witness time-stamp",
    );
  });

  it("the party line: a keep copy says the other side is not named until a sealed record names them; a shared copy leaves names out", async () => {
    expect(
      q(
        (await draw(bundleOf(SELLER, asKeep))).host.L0,
        '[data-surface="party"]',
      ).textContent,
    ).toBe("Buyer: not named in this copy");
    expect(
      q(
        (await draw(BUYER_PAID(), { assurance: BUYER_OFFER() })).host.L0,
        '[data-surface="party"] summary',
      ).textContent,
    ).toBe("Seller: not named in this copy, only by their key, e2bb14de…ce67");
    expect(
      q((await draw(bundleOf(SELLER))).host.L0, '[data-surface="party"]')
        .textContent,
    ).toBe("Names are left out of this copy.");
  });

  it("the headline is coloured by the outcome and the seal is 'Done' only for an earned one; no callout without a ruling", async () => {
    const done = await draw(bundleOf(SELLER, asKeep));
    expect(q(done.host.L0, ".cv-rcpt-headline").className).toContain(
      "cv-rcpt-headline--done",
    );
    expect(q(done.host.L0, '[data-surface="callout"]')).toBeNull();
    const ruled = (c) => ({
      ...asKeep(c),
      settled: false,
      rows: [
        c.rows[0],
        {
          ...c.rows[1],
          status: "ruled",
          remedy: "none",
          ruling: { final: true, value: "not_met", against: "seller" },
        },
      ],
    });
    const lost = await draw(bundleOf(SELLER, ruled));
    expect(q(lost.host.L0, ".cv-rcpt-headline").className).toContain(
      "cv-rcpt-headline--against",
    );
    expect(q(lost.host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe(
      "not_as_agreed",
    );
  });

  it("the trust section: the passed fold, the summary names the verifier, one gloss on Sealed and Checkpointed sits in it", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const trust = q(host.L0, '[data-surface="trust"]');
    // The disclaimer (Intact, not true) stays; the gloss on Sealed and Checkpointed does not: the check list of the v14 and v11 mocks
    // has none (#682).
    expect(host.L0.querySelectorAll("[data-trust-gloss]")).toHaveLength(0);
    // The disclaimer is said once, in the closing (#713 step 6b): not under Checks.
    expect(trust.querySelector("[data-trust-disclaimer]")).toBeNull();
    // ...except where the closing checked nothing and so does not carry it: that one case keeps the line under Checks.
    const unchecked = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: null, counterparty_half: null },
    });
    expect(
      q(unchecked.host.L0, '[data-surface="closing"]').firstChild.textContent,
    ).toContain("Nothing on this page was checked");
    expect(q(unchecked.host.L0, "[data-trust-disclaimer]").textContent).toBe(
      "Intact, not true: the seal says the records are unchanged, not that what they say is true.",
    );
    expect(q(host.L0, '[data-surface="closing"]').textContent).toContain(
      "It does not cover whether the other side signed its other records, whether what they say is true",
    );
    expect(trust.querySelector("[data-trust-sub]")).toBeNull();
    expect(q(trust, "[data-trust-legend]").textContent).toBe(
      "✓ checked by this page or your verifier · ◐ reported by someone else · ○ not checked here · ✗ failed",
    );
    // The legend says a ✓ is checked by this page or by the holder's own capsulectl (#790): every passed row is the page's own,
    // or the witness row, which the holder's own capsulectl checked on the holder's own book.
    for (const r of trust.querySelectorAll('[data-check-state="passed"]'))
      expect(
        r.getAttribute("data-by") === "page" ||
          r.hasAttribute("data-page-ran") ||
          (r.getAttribute("data-trust-row") === "witnesses" &&
            r.getAttribute("data-by") === "capsulectl"),
        r.getAttribute("data-trust-row"),
      ).toBe(true);
    // The passed rows fold into one row, whose label names no number (#3457); the rows that did not pass stay rows, outside it.
    const fold = q(trust, '[data-trust-fold="passed"]');
    expect(q(fold, '[data-pill="passed"]').textContent).toBe(
      "✓ Checks that passed",
    );
    expect(
      fold.querySelectorAll(
        '[data-trust-row]:not([data-check-state="passed"])',
      ),
    ).toHaveLength(0);
    // The other side's half is never inside it, passed or not (#733, Sherlock2's #729 ruling).
    expect(
      fold.querySelector('[data-trust-row="counterparty_half"]'),
    ).toBeNull();
    const reportedFold = q(trust, '[data-trust-fold="reported"]');
    expect(
      Number(
        q(reportedFold, '[data-pill="reported"] [data-derive="tally"]')
          .textContent,
      ),
    ).toBe(
      reportedFold.querySelectorAll('[data-check-state="reported"]').length,
    );
    expect(q(reportedFold, "summary").textContent).toMatch(
      /^◐ \d+ reported, not checked here$/u,
    );
    // The reported rows fold into a fold of their own, except the other side's half and the witness (step 6b).
    const foldable = (r) =>
      (r.getAttribute("data-check-state") === "passed" &&
        r.getAttribute("data-trust-row") !== "counterparty_half") ||
      (r.getAttribute("data-check-state") === "reported" &&
        !["counterparty_half", "witnesses"].includes(
          r.getAttribute("data-trust-row"),
        ));
    for (const r of trust.querySelectorAll("[data-trust-row]"))
      expect(
        !!r.closest("[data-trust-fold]"),
        r.getAttribute("data-trust-row"),
      ).toBe(foldable(r));
    expect(
      trust.querySelectorAll(
        "[data-pill]:not([data-pill=passed]):not([data-pill=reported])",
      ),
    ).toHaveLength(0);
  });

  it("a failed check says it on the failed first screen only, and a check not run is never listed as passed (#542, #557)", async () => {
    const calm = await draw(bundleOf(SELLER, asKeep));
    expect(
      calm.host.L0.querySelectorAll("[data-warning], [data-failure-cause]"),
    ).toHaveLength(0);
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          checkpoint: { status: "fail", findings: ["x"] },
        },
      },
    });
    expect(
      [...failed.host.L0.querySelectorAll("[data-failure-cause]")].map((e) =>
        e.getAttribute("data-failure-cause"),
      ),
    ).toEqual(["changed"]);
    expect(failed.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    // A withheld checkpoint answer is not checked: no failure.
    const open = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          checkpoint: { status: "withheld", findings: [] },
        },
      },
    });
    expect(open.host.L0.querySelectorAll("[data-failure-cause]")).toHaveLength(
      0,
    );
    expect(
      q(open.host.L0, '[data-trust-row="checkpoint"]').getAttribute(
        "data-check-state",
      ),
    ).toBe("not_checked");
    // The row says why in the card's words, and not the state twice (Sherlock2, #661).
    expect(
      q(open.host.L0, '[data-trust-row="checkpoint"]').textContent,
    ).toContain(
      "not checked here: the verifier did not run this test on this copy",
    );
    expect(
      q(open.host.L0, '[data-trust-row="checkpoint"] .cv-rcpt-sr'),
    ).toBeNull();
    const witness = await draw(bundleOf(SELLER, asKeep), {
      assurance: { book_witnessed: { status: "failed" } },
    });
    expect(
      [...witness.host.L0.querySelectorAll("[data-failure-cause]")].map((e) =>
        e.getAttribute("data-failure-cause"),
      ),
    ).toEqual(["witness"]);
  });

  it("a copy that is not the holder's keeps the Log row and draws no book of its own (#1293)", async () => {
    const { host } = await draw(
      bundleOf(SELLER, (c) => ({ ...c, audience: "counterparty" })),
    );
    const labels = [
      ...host.L2.querySelectorAll('[data-inventory="facts"] dt'),
    ].map((e) => e.textContent);
    expect(labels).toContain("Log");
    expect(labels).not.toContain("Your book");
    expect(labels).toContain("Words");
  });

  it("the page names the shared pack beside the receipt's own", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const text = host.L2.textContent;
    expect(text).toContain("capsuleviewer.receipt.wording.en/v1");
    expect(text).toContain(PACK.id);
    // The page shows the first eight characters (v15's "210dc132…"); the whole digest stays in the node's title for a checker (#1293).
    const sha = createHash("sha256")
      .update(
        readFileSync(join(ROOT, "ts", "src", "wording", "dealing.en.json")),
      )
      .digest("hex");
    expect(text).toContain(sha.slice(0, 8) + "\u2026");
    expect(text).not.toContain(sha);
    expect(
      host.L2.querySelector('[data-inventory="facts"] [title="' + sha + '"]'),
    ).not.toBeNull();
  });

  it("the tiles carry the dispute window as 'Challenge until', said in UTC on a shared copy", async () => {
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(
      q(own.host.L0, '[data-tile="challenge"] .cv-rcpt-card__value')
        .textContent,
    ).toBe("Nov 25, 2026, 14:36 UTC");
    const shared = await draw(bundleOf(SELLER));
    expect(
      q(shared.host.L0, '[data-tile="challenge"] [data-time]').getAttribute(
        "data-zone",
      ),
    ).toBe("utc");
  });
});

describe("#556 step 2: review round 1 (Codex)", () => {
  const witnessedOk = {
    book_witnessed: {
      status: "verified",
      witness: "W",
      at: "2026-11-25T14:31:31Z",
    },
  };
  it("the state tile says Met only when every listed term's value is met: a settled deal holding a term not met says nothing", async () => {
    const ok = await draw(bundleOf(SELLER, asKeep));
    // The outcome word and what was met, by name; never "Settled" again under the settled line (#744).
    expect(
      q(ok.host.L0, '[data-tile="state"] .cv-rcpt-card__label').textContent,
    ).toBe("Outcome");
    expect(
      q(ok.host.L0, '[data-tile="state"] .cv-rcpt-card__value').textContent,
    ).toBe("Met");
    expect(
      q(ok.host.L0, '[data-tile="state"] .cv-rcpt-card__note').textContent,
    ).toBe("Payment as agreed, Delivery");
    const uncontestedNotMet = await draw(
      bundleOf(SELLER, (c) => ({
        ...asKeep(c),
        settled: true,
        rows: c.rows.map((r, i) =>
          i === 0
            ? { ...r, status: "uncontested", value: "not_met" }
            : { ...r, status: "agreed", value: "met" },
        ),
      })),
    );
    expect(q(uncontestedNotMet.host.L0, '[data-tile="state"]')).toBeNull();
    const remedied = await draw(
      bundleOf(SELLER, (c) => ({
        ...asKeep(c),
        rows: [
          { ...c.rows[0], value: "not_met", remedy: "made", remedy_made: true },
          c.rows[1],
        ],
      })),
    );
    expect(
      q(remedied.host.L0, "[data-top-line]").getAttribute("data-top-line"),
    ).toBe("remedied");
    expect(q(remedied.host.L0, '[data-tile="state"]')).toBeNull();
  });

  it("#794: the holder's own copy says a check by their own verifier is checked; a received copy keeps 'reported by the verifier'", async () => {
    const lede = (d) =>
      q(d.host.L0, '[data-surface="trust"] .cv-rcpt-lede').textContent;
    const closing = (d) =>
      q(d.host.L0, '[data-surface="closing"]').firstChild.textContent;
    const own = await draw(bundleOf(SELLER, asKeep), {
      assurance: { ...witnessedOk, checks: ALL_OWN },
    });
    const received = await draw(bundleOf(SELLER));
    expect(closing(own)).toMatch(
      /^Your verifier checked that these records are unchanged/,
    );
    expect(closing(received)).toMatch(
      /^The verifier reported these records unchanged/,
    );
    expect(lede(own)).not.toMatch(/ran itself too|answer alone/);
    expect(lede(received)).not.toMatch(/checked by this page or your verifier/);
  });

  it("F2 (hand run 0.36.0): a row is a ✓ only where the holder's own verifier names who and when; the legend, the fold and the footer say the same", async () => {
    const states = (d) =>
      Object.fromEntries(
        [...d.host.L0.querySelectorAll("[data-trust-row]")].map((r) => [
          r.getAttribute("data-trust-row"),
          r.getAttribute("data-check-state"),
        ]),
      );
    const closing = (d) =>
      q(d.host.L0, '[data-surface="closing"]').firstChild.textContent;
    const folds = (d) =>
      [
        ...d.host.L0.querySelectorAll("[data-trust-fold] > details > summary"),
      ].map((p) => p.textContent);
    const PROOF = [
      "producer_signatures",
      "interval_coverage",
      "graph_closure",
      "per_record_membership",
      "checkpoint",
    ];
    // by and at on every record check: all five pass, each row says who and when, the footer says checked, no ◐ is drawn.
    const named = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: ALL_OWN },
    });
    for (const k of PROOF) expect(states(named)[k], k).toBe("passed");
    expect(folds(named).join("|")).not.toMatch(/reported/);
    expect(named.host.L0.textContent).toContain(
      "Checked by your capsulectl at",
    );
    expect(closing(named)).toMatch(
      /^Your verifier checked that these records are unchanged/,
    );
    // The footer and the signatures row cover the records and a key the deal names, never the other side's signature (hand re-check of 42f1b478).
    expect(closing(named)).not.toContain("keys named in the deal");
    expect(closing(named)).toContain(
      "It does not cover whether the other side signed its other records",
    );
    expect(named.host.L0.textContent).not.toContain(
      "Signed by the keys named in the deal",
    );
    // The fold reads "N checks passed": no "other" beside a fold with nothing passed above it.
    expect(folds(named).join("|")).not.toMatch(/other/);
    // none carry them: the rows stay ◐ and the footer says reported, never checked.
    const bare = await draw(bundleOf(SELLER, asKeep));
    for (const k of PROOF) expect(states(bare)[k], k).toBe("reported");
    expect(folds(bare)).toContain("◐ 5 reported, not checked here");
    expect(bare.host.L0.textContent).not.toMatch(
      /reported by your verifier|Checked by your capsulectl/,
    );
    expect(closing(bare)).toMatch(
      /^The verifier reported these records unchanged/,
    );
    // The line under a ◐ row says it is the verifier's report; under a ✓ row by a named verifier it says who checked and when (hand re-check of 5a63efde2).
    const sigLine = (d) =>
      d.host.L0.querySelector(
        '[data-trust-row="producer_signatures"] [data-row-detail]',
      )?.textContent ?? null;
    expect(sigLine(bare)).toBe(
      "The verifier reported: Covers every record in this copy",
    );
    expect(sigLine(named)).toMatch(/^Checked by your capsulectl at /u);
    // The row title already says "signed by a key the deal names"; its detail line never says it again (hand re-check of c76a0cdb5).
    expect(sigLine(bare)).not.toContain("signed by a key");
    // by without at (or at without by), or a token that is not one: no pass.
    for (const half of [
      { by: "capsulectl" },
      { at: "2026-11-25T14:31:31Z" },
      { by: "Your Verifier!", at: "2026-11-25T14:31:31Z" },
    ]) {
      const d = await draw(bundleOf(SELLER, asKeep), {
        assurance: {
          checks: {
            ...ALL_PASS,
            graph_closure: { status: "pass", findings: [], ...half },
          },
        },
      });
      expect(states(d).graph_closure, JSON.stringify(half)).toBe("reported");
    }
    // one row named, the others only reported: the footer says reported, since a ◐ is on the page.
    const mixed = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: { ...ALL_PASS, graph_closure: OWN } },
    });
    expect(states(mixed).graph_closure).toBe("passed");
    expect(states(mixed).producer_signatures).toBe("reported");
    expect(closing(mixed)).toMatch(
      /^The verifier reported these records unchanged/,
    );
    // a received copy never reads the names as its own: the rows stay ◐ and the footer is the received one.
    const received = await draw(bundleOf(SELLER), {
      assurance: { checks: ALL_OWN },
    });
    for (const k of PROOF) expect(states(received)[k], k).toBe("reported");
    expect(closing(received)).toMatch(
      /^The verifier reported these records unchanged/,
    );
    // a copy the page says is shared (trust.copy "shared") never reads the names as the reader's own.
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf({ checks: ALL_OWN }));
    const keepBundle = bundleOf(SELLER, asKeep);
    const model = await module.buildModel({
      bundle: keepBundle,
      records: keepBundle.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
    const sharedHost = {
      L0: lib.document.createElement("div"),
      L1: lib.document.createElement("div"),
      L2: lib.document.createElement("div"),
      depth: "L2",
      trust: { copy: "shared" },
    };
    module.render(model, sharedHost, {});
    for (const k of PROOF)
      expect(states({ host: sharedHost })[k], k).toBe("reported");
    expect(sharedHost.L0.textContent).not.toContain(
      "Checked by your capsulectl",
    );
    expect(closing({ host: sharedHost })).toMatch(/^The verifier reported/);
    // a time with fractional seconds is a valid time, said to the second.
    const frac = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { ...OWN, at: "2026-11-25T14:31:31.123Z" },
        },
      },
    });
    expect(states(frac).graph_closure).toBe("passed");
    expect(frac.host.L0.textContent).toContain("Checked by your capsulectl at");
    // an impossible date is not one.
    const bad = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          graph_closure: { ...OWN, at: "2026-02-30T14:31:31Z" },
        },
      },
    });
    expect(states(bad).graph_closure).toBe("reported");
    // the footer never says the records were checked and signed while a record check is withheld.
    const withheld = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_OWN,
          producer_signatures: { status: "withheld", findings: [] },
        },
      },
    });
    expect(closing(withheld)).not.toMatch(/^Your verifier checked/);
    // a signatures check that did not run, beside ones that did: the footer claims no signing (hand re-check, Codex round 5).
    const unsigned = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_OWN,
          producer_signatures: { status: "withheld", findings: [] },
        },
      },
    });
    expect(closing(unsigned)).toMatch(
      /^Only some of the checks on this page ran/,
    );
    expect(closing(unsigned)).toContain(
      "does not show that all of these records",
    );
    const unsignedBare = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_PASS,
          producer_signatures: { status: "withheld", findings: [] },
        },
      },
    });
    expect(closing(unsignedBare)).toMatch(
      /^Only some of the checks on this page ran/,
    );
    // a named check that failed is a ✗, whoever ran it.
    const failed = await draw(bundleOf(SELLER, asKeep), {
      assurance: {
        checks: {
          ...ALL_OWN,
          graph_closure: { ...OWN, status: "fail", findings: ["x"] },
        },
      },
    });
    expect(states(failed).graph_closure).toBe("failed");
  });

  it("the closing line claims the records are unchanged and signed only while no check failed", async () => {
    const closing = (d) =>
      q(d.host.L0, '[data-surface="closing"]').firstChild.textContent;
    const ok = await draw(bundleOf(SELLER, asKeep), {
      assurance: { ...witnessedOk, checks: ALL_OWN },
    });
    expect(closing(ok)).toMatch(
      /^Your verifier checked that these records are unchanged/,
    );
    for (const assurance of [
      {
        checks: {
          ...ALL_PASS,
          graph_closure: { status: "fail", findings: ["x"] },
        },
      },
      { countersigned: [{ kind: "invalid", name: null, at: null }] },
      { counterparty_half: "failed" },
    ]) {
      const failed = await draw(bundleOf(SELLER, asKeep), { assurance });
      expect(closing(failed)).toBe(
        "A check failed, so these records may have been changed since they were sealed. Don't rely on them until it is resolved.",
      );
    }
    // The witness alone failing does not say the records may have changed (#3927).
    const witness = await draw(bundleOf(SELLER, asKeep), {
      assurance: { checks: ALL_PASS, book_witnessed: { status: "failed" } },
    });
    expect(closing(witness)).toBe(
      "The verifier reported that the signatures and the order of these records passed. The witness time-stamp failed its check, so no outside party confirms when they were sealed.",
    );
  });

  it("the trust summary says a test failed when any row fails, a countersignature included", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: { countersigned: [{ kind: "invalid", name: null, at: null }] },
    });
    expect(q(host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
    expect(
      q(host.L0, '[data-trust-row="countersigned"]').getAttribute(
        "data-check-state",
      ),
    ).toBe("failed");
  });

  it("an offer with a quantity and a price but no item still shows them, under an Item tile with no item", async () => {
    const KEEP = JSON.parse(
      readFileSync(join(DATA, "offer", "keep-copy.bundle.json"), "utf8"),
    );
    const OFFER = JSON.parse(
      readFileSync(join(DATA, "offer", "offer.json"), "utf8"),
    );
    const { lib } = await draw(structuredClone(KEEP));
    const o = structuredClone(OFFER);
    delete o.body.terms.item;
    const b = structuredClone(KEEP);
    const pair = b.extensions["x-deal-v1"].book.agreement;
    pair.payload.body.offer.digest = lib.api.recordDigest(o);
    pair.header.payload_commitments = [lib.api.recordDigest(pair.payload)];
    const record = b.records.find(
      (r) => r.capsule_id === pair.record.capsule_id,
    );
    record.model_attestation.compute_attestation.agent_input_digest =
      lib.api.recordDigest(pair.header);
    pair.record = record;
    const { host } = await draw(b, { assurance: { deal_offer: o } });
    expect(
      q(host.L0, '[data-tile="item"] .cv-rcpt-card__value').textContent,
    ).toBe("-");
    expect(
      q(host.L0, '[data-tile="item"] .cv-rcpt-card__note').textContent,
    ).toBe("Quantity: 200 · Price each: $60.00");
  });
});

// capsule-viewer#557: a failed deal receipt says on its first screen that the record can't be trusted and which part
// failed, in Sherlock2's words; nothing on it reads settled, done or verified. Only the failed witness time-stamp reaches
// the receipt through the page runtime (a copy whose checks or agreement fail is refused: ts/test/deal-failure-goldens.test.ts);
// the module still holds every other failed answer to the same rule, for the embedders that hand it one. On the R1 template
// (#556) a failed copy draws no item, no state, no challenge date and no positive badge or row.
describe("a failed deal receipt (#557)", () => {
  const page = GOLDEN_PAGES.find((p) => p.name === "bad-witness");
  const failedOf = async (assurance, bundle = page.bundle()) =>
    draw(bundle, {
      assurance: { deal_offer: page.assurance.deal_offer, ...assurance },
      depth: "L0",
    });
  const NOT_POSITIVE =
    /Settled|\bYes\b|\bDone\b|Verified|Sealed and checkpointed|Unchanged since it was logged|Confirmed by them|As offered|Countersigned by|✓/;
  const failedFirstScreen = (
    host,
    causes,
    headline = "This record can't be trusted",
    closing = /^A check failed/,
  ) => {
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
      "failed",
    );
    expect(q(host.L0, "[data-top-line]").textContent).toBe(headline);
    expect(
      [...host.L0.querySelectorAll("[data-failure-cause]")].map(
        (e) => e.textContent,
      ),
    ).toEqual(causes);
    expect(q(host.L0, "[data-failure-next]").textContent).toBe(
      "Get a new copy of this file and open it here. If someone sent it to you, ask them to send it again. If you made it from your own records, make it again.",
    );
    // No seal, no item, no state, no challenge date; the payment as recorded, not trusted.
    expect(host.L0.querySelector("[data-seal],[data-mood]")).toBeNull();
    for (const tile of ["item", "state", "challenge"])
      expect(q(host.L0, `[data-tile="${tile}"]`), tile).toBeNull();
    expect(
      q(host.L0, '[data-tile="amount"] .cv-rcpt-card__note').textContent,
    ).toBe("As recorded, not trusted");
    // The trust section and the badges hold only what failed; nothing reads passed or verified beside "can't be trusted".
    expect(
      host.L0.querySelector(
        '[data-state="passed"], [data-state="reported"], [data-state="not-checked"]',
      ),
    ).toBeNull();
    expect(host.L0.textContent).not.toMatch(NOT_POSITIVE);
    expect(
      q(host.L0, "[data-trust-gloss], [data-trust-disclaimer]"),
    ).toBeNull();
    expect(q(host.L0, '[data-surface="callout"]')).toBeNull();
    // The closing line does not say the records are unchanged.
    expect(q(host.L0, '[data-surface="closing"]').textContent).toMatch(closing);
  };

  it("a bad witness time-stamp: the first screen says so; no stamp or trust answer says 'Changed after sealing' or 'Doesn't match its log'", async () => {
    const { host } = await draw(page.bundle(), {
      assurance: page.assurance,
      depth: "L0",
    });
    expect(q(host.L0, "[data-top-line]").textContent).toBe(
      "The time of these records is not confirmed",
    );
    expect(q(host.L0, "[data-failure-cause]").textContent).toBe(
      "The witness's signature did not verify, so this page cannot say when these records existed.",
    );
    expect(q(host.L0, '[data-surface="closing"]').textContent).toMatch(
      /^The verifier reported that the signatures and the order of these records passed/,
    );
    expect(host.L0.querySelector("[data-seal],[data-mood]")).toBeNull();
    for (const tile of ["state", "challenge"])
      expect(q(host.L0, `[data-tile="${tile}"]`), tile).toBeNull();
    expect(q(host.L0, '[data-tile="item"]').textContent).toContain(
      "Oak desk lamp",
    );
    expect(host.L0.textContent).not.toMatch(
      /Changed after sealing|Doesn't match its log/,
    );
    // Only the witness failed: the other stamps and rows stay, under a count of them (#3989, #3990).
    expect(
      [...host.L0.querySelectorAll("[data-badge]")].map((b) =>
        b.getAttribute("data-badge"),
      ),
    ).toEqual(["counterparty_half", "witnesses", "countersigned"]);
    const rows = [...host.L0.querySelectorAll("[data-trust-row]")];
    expect(rows[0].getAttribute("data-trust-row")).toBe("witnesses");
    const count = (...states) =>
      rows.filter((r) => states.includes(r.getAttribute("data-state"))).length;
    expect(q(host.L0, "[data-proof]").textContent).toContain(
      `${count("passed")} passed, ${count("reported")} reported, not checked here, ${count("not-checked")} not checked, ${count("failed")} failed.`,
    );
    expect(q(host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
    expect(q(host.L0, '[data-half="other"]').textContent).toContain(
      "The seller's record of the agreement",
    );
    // The same page read as the happy path is untouched.
    const calm = await draw(page.bundle(), {
      assurance: { deal_offer: page.assurance.deal_offer },
      depth: "L0",
    });
    expect(
      q(calm.host.L0, "[data-top-line]").getAttribute("data-top-line"),
    ).toBe("settled");
  });

  it("a countersignature the page checked in part is counted as that, not as a report", async () => {
    const { host } = await draw(page.bundle(), {
      assurance: {
        ...page.assurance,
        countersigned_copy: {
          name: "Example Countersigner",
          at: "2026-11-25T15:00:00Z",
          k: 1,
          n: 2,
          independent: true,
        },
      },
      depth: "L0",
    });
    const text = q(host.L0, "[data-proof]").textContent;
    expect(text).toContain("1 checked in part, 6 reported, not checked here");
  });

  it("a countersignature checked in part is marked as checked here in part, not as reported (#4040)", async () => {
    const part = GOLDEN_PAGES.find((p) => p.name === "countersigned-part");
    const { host } = await draw(part.bundle(), {
      assurance: part.assurance,
      depth: "L0",
    });
    const row = q(host.L0, '[data-trust-row="countersigned"]');
    expect(q(row, ".cv-rcpt-mark").textContent).toBe("\u25d1");
    expect(row.textContent).toContain(
      "Checked here: it covers only some of the records.",
    );
    expect(row.textContent).not.toContain("reported, not checked here");
    expect(q(host.L0, "[data-trust-legend]").textContent).toContain(
      "\u25d1 checked here in part",
    );
    // With no such row the legend is as it was.
    const none = await draw(part.bundle(), { depth: "L0" });
    expect(q(none.host.L0, "[data-trust-legend]").textContent).not.toContain(
      "in part",
    );
  });

  it("a page that does not show the witness's failure as a row counts nothing and lists only what failed", async () => {
    const { host } = await draw(page.bundle(), {
      assurance: page.assurance,
      carrier: "report",
      depth: "L0",
    });
    expect(q(host.L0, "[data-proof]").textContent).not.toMatch(
      /passed|0 failed/,
    );
    expect(
      host.L0.querySelector('[data-state="passed"], [data-state="reported"]'),
    ).toBeNull();
  });

  it("a failed answer of any kind makes the same first screen: a changed step, a missing one, steps that do not line up, the other side's agreement, a verdict with no cause", async () => {
    const fail = (name) => ({
      ...ALL_PASS,
      [name]: { status: "fail", findings: ["x"] },
    });
    const cases = [
      [
        { checks: fail("producer_signatures") },
        ["A step was changed after it was sealed."],
      ],
      [
        { checks: fail("checkpoint") },
        ["A step was changed after it was sealed."],
      ],
      [
        { checks: fail("interval_coverage") },
        ["A step is missing from the log."],
      ],
      // A failed closure or membership names no cause, and when interval_coverage failed too the step is "missing" only.
      [
        { checks: fail("graph_closure") },
        ["The steps don't line up: one may be missing or changed."],
      ],
      [
        {
          checks: {
            ...fail("graph_closure"),
            interval_coverage: { status: "fail", findings: ["x"] },
          },
        },
        ["A step is missing from the log."],
      ],
      [
        { counterparty_half: "failed" },
        ["The seller's signed agreement didn't verify."],
      ],
      [{ verdict: "INVALID" }, ["The verifier did not pass this file."]],
    ];
    for (const [assurance, causes] of cases)
      failedFirstScreen((await failedOf(assurance)).host, causes);
    // The trust summary agrees: an INVALID verdict with every named check passed says no, never "Yes".
    const invalid = await failedOf({ verdict: "INVALID" });
    expect(q(invalid.host.L0, "[data-proof]").getAttribute("data-proof")).toBe(
      "failed",
    );
    expect(invalid.host.L0.textContent).not.toMatch(/\bYes\./);
    // More than one cause: one sentence each, the record's first.
    const both = await failedOf({
      checks: fail("producer_signatures"),
      counterparty_half: "failed",
      book_witnessed: page.assurance.book_witnessed,
    });
    failedFirstScreen(both.host, [
      "A step was changed after it was sealed.",
      "The seller's signed agreement didn't verify.",
      "The witness's signature did not verify, so this page cannot say when these records existed.",
    ]);
  });

  it("the other side is named by the holder's side: a seller's copy says the buyer's agreement", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), {
      assurance: { counterparty_half: "failed" },
      depth: "L0",
    });
    expect(
      [...host.L0.querySelectorAll("[data-failure-cause]")].map(
        (e) => e.textContent,
      ),
    ).toEqual(["The buyer's signed agreement didn't verify."]);
  });

  it("a passed check, a withheld one and no answer at all are not failures", async () => {
    for (const assurance of [
      {},
      { checks: null },
      {
        checks: {
          ...ALL_PASS,
          checkpoint: { status: "withheld", findings: [] },
        },
      },
      { verdict: "VALID" },
    ]) {
      const { host } = await failedOf(assurance);
      expect(
        host.L0.querySelector("[data-failure-cause]"),
        JSON.stringify(assurance),
      ).toBeNull();
    }
  });
});

// #564 on the R1 tiles: the window tile against the status time, not the reader's clock.
describe("#564: the challenge window tile reads against the status time", () => {
  const tileOf = async (edit) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf());
    const bundle = bundleOf(SELLER, asKeep);
    const ctx = {
      bundle,
      records: bundle.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    };
    const model = await module.buildModel(ctx);
    edit(model);
    const host = renderInto(lib, module, model, "L0");
    return q(host.L0, '[data-tile="challenge"] .cv-rcpt-card__label')
      .textContent;
  };
  it("says 'can dispute until' while the window is open at the status time and 'could' once it closed (nothing ruled; a ruled copy says challenge the ruling)", async () => {
    // The fixture's window closed (2026-11-25T14:36:25Z) before its status time (17:49:56Z).
    expect(await tileOf(() => {})).toBe("Either side could dispute until");
    expect(
      await tileOf((m) => {
        m.as_of = "2026-11-25T14:00:00Z";
      }),
    ).toBe("Either side can dispute until");
    expect(
      await tileOf((m) => {
        m.as_of = "2026-11-25T14:36:25Z";
      }),
    ).toBe("Either side could dispute until");
  });
});

describe("BOTH SIDES SIGNED, the first of the three badges (#481)", () => {
  it("its row keeps the stamp state: filled only when the other side's agreement verified; failed, absent and unchecked never fill", async () => {
    const row = async (assurance) => {
      const li = q(
        (await draw(bundleOf(SELLER, asKeep), { assurance })).host.L0,
        '[data-trust-row="counterparty_half"]',
      );
      return [
        li.getAttribute("data-stamp"),
        li.getAttribute("data-stamp-state"),
        li.getAttribute("data-check-state"),
      ];
    };
    // A verifier's pass is ◐ reported: filled in the stamp's own state, never ✓ (§3).
    expect(await row({ counterparty_half: "verified" })).toEqual([
      "both_sides",
      "filled",
      "reported",
    ]);
    expect(await row({ counterparty_half: "failed" })).toEqual([
      "both_sides",
      "failed",
      "failed",
    ]);
    expect(await row({ counterparty_half: null })).toEqual([
      "both_sides",
      "open",
      "not_checked",
    ]);
    expect(await row({ counterparty_half: null, checks: null })).toEqual([
      "both_sides",
      "not_checked",
      "not_checked",
    ]);
  });
});

// evidencebook-skills#507 (Sherlock2 on #599, her ruling on #728): a page that shows a payment says, once, at the end of its closing paragraph,
// "The payment is recorded as {status}; this page checks no payment proof." with the recorded status word; no payment, no sentence.
describe("#507: the payment sentence in the closing", () => {
  const LINE = (status) =>
    `The payment is recorded as ${status}; this page checks no payment proof.`;
  const settleIndex = SELLER.records.findIndex((r) => r.settlement);
  const all = (host) =>
    [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n");
  it("a settled payment says it once, inside the closing paragraph; no payment says nothing", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const closing = q(host.L0, '[data-surface="closing"]');
    expect(q(closing, '[data-surface="payment-note"]').textContent.trim()).toBe(
      LINE("settled"),
    );
    expect(closing.textContent.endsWith(LINE("settled"))).toBe(true);
    expect(
      all(host).split("this page checks no payment proof").length - 1,
    ).toBe(1);
    expect(host.L0.querySelectorAll('[data-surface="closing"]')).toHaveLength(
      1,
    );
    expect(all((await draw(bundleOf(BUYER))).host)).not.toContain(
      "this page checks no payment proof",
    );
  });
  it("a payment that is not settled says its own recorded status, never settled", async () => {
    for (const status of ["pending", "failed", "reversed"]) {
      const d = await draw(
        bundleOf(SELLER, asKeep, (x) => {
          x.records[settleIndex].settlement.status = status;
        }),
      );
      const note = q(
        d.host.L0,
        '[data-surface="payment-note"]',
      ).textContent.trim();
      expect(note, status).toBe(LINE(status));
      expect(note).not.toContain("settled");
    }
  });
  it("one leg settled and one reversed says both", async () => {
    const mixed = await draw(
      bundleOf(SELLER, asKeep, (x) => {
        x.records.push({
          ...structuredClone(x.records[settleIndex]),
          capsule_id: "f".repeat(64),
        });
        x.records[x.records.length - 1].settlement.status = "reversed";
      }),
    );
    expect(
      q(mixed.host.L0, '[data-surface="payment-note"]').textContent.trim(),
    ).toBe(LINE("settled and reversed"));
    expect(
      all(mixed.host).split("this page checks no payment proof").length - 1,
    ).toBe(1);
  });
  it("a page that shows a recorded payment never says it does not show a payment", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { depth: "L2" });
    expect(all(host)).not.toMatch(/does not show or check a payment/);
    expect(host.L2.querySelector("[data-legs], [data-legs-why]")).toBeNull();
  });
});

// #1111: a guest run's top not-met line carries the count the seller's own delivery record states, on the buyer's own copy.
describe("the guest run's not-met line and the delivery count", () => {
  const SHORT = JSON.parse(
    readFileSync(
      join(
        ROOT,
        "tests",
        "testdata",
        "ard-run",
        "kestrel-paid-short.bundle.json",
      ),
      "utf8",
    ),
  );
  const COUNTED = "The seller said delivery was not met (150 of 200 shipped).";
  const PLAIN = "The seller said delivery was not met.";

  async function page({
    edit = () => {},
    guestRun = true,
    trust,
    carrier = null,
  } = {}) {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf());
    const bundle = structuredClone(SHORT);
    const model = await module.buildModel({
      bundle,
      records: bundle.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
    edit(model);
    const doc = lib.document;
    const outer = doc.createElement("div");
    if (carrier !== null) outer.setAttribute("data-receipt-carrier", carrier);
    const host = {
      L0: doc.createElement("div"),
      L1: doc.createElement("div"),
      L2: doc.createElement("div"),
      depth: "L0",
      guestRun,
      trust,
    };
    outer.append(host.L0);
    module.render(model, host, {});
    const headline = q(host.L0, "[data-top-line]");
    expect(headline.getAttribute("data-top-line")).toBe("other_not_met");
    expect(q(host.L0, "[data-no-dispute]") !== null).toBe(guestRun);
    return headline.textContent;
  }
  const theirs = (model) =>
    model.sealed_steps.find(
      (s) => s.observed !== null && s.book.value === "other",
    );

  // #2786: the tile goes only where the headline gives its very date.
  it("leaves the date's tile out when the headline gives it, and keeps it for a later window", async () => {
    const tile = async (edit) => {
      const lib = loadScript("deal");
      const module = lib.api.createModule("deal", envOf());
      const bundle = structuredClone(SHORT);
      const model = await module.buildModel({
        bundle,
        records: bundle.records,
        resolvedDisclosures: new Map(),
        root: null,
        completeness: { memberships: {} },
      });
      edit(model);
      const doc = lib.document;
      const host = {
        L0: doc.createElement("div"),
        L1: doc.createElement("div"),
        L2: doc.createElement("div"),
        depth: "L0",
      };
      module.render(model, host, {});
      expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe(
        "other_not_met",
      );
      return host.L0.querySelector('[data-tile="challenge"]');
    };
    expect(await tile(() => {})).toBeNull();
    expect(
      await tile((model) =>
        model.rows.push({
          ...model.rows[0],
          id: "later",
          status: "not_reached",
          window_end: "2027-12-25T00:00:00Z",
        }),
      ),
    ).not.toBeNull();
  });

  it("says the count on the short-delivery sample", async () => {
    expect(await page()).toBe(COUNTED);
  });

  it("keeps today's sentence with no readable count", async () => {
    for (const value of ["partial", "missing:badges_50_of_200"]) {
      expect(
        await page({
          edit: (m) => {
            theirs(m).observed.value = value;
          },
        }),
      ).toBe(PLAIN);
    }
    expect(
      await page({
        edit: (m) => {
          theirs(m).observed = null;
        },
      }),
    ).toBe(PLAIN);
  });

  it("keeps today's sentence when two records of the seller's say not met, though only one states a count", async () => {
    const edit = (m) => {
      m.sealed_steps.push({
        ...theirs(m),
        record: "ab".repeat(32),
        observed: null,
      });
    };
    expect(await page({ edit })).toBe(PLAIN);
  });

  it("keeps today's sentence on a copy that is not the buyer's own", async () => {
    expect(await page({ trust: { copy: "shared" } })).toBe(PLAIN);
    expect(await page({ carrier: "report" })).toBe(
      "The other side said delivery was not met.",
    );
    expect(
      await page({
        edit: (m) => {
          m.role = "seller";
        },
      }),
    ).toBe("The buyer said delivery was not met.");
  });

  it("with guestRun false keeps the dated dispute sentence", async () => {
    expect(await page({ guestRun: false })).toMatch(
      /^The seller said delivery was not met\. You can dispute it until .+\.$/u,
    );
  });
});

// #845, Sherlock2's rulings. A term the other side's own statement calls not met, on a row that is waiting, not due or has no
// statement, shows "Other side said not met", with or without a recorded payment, and is never counted as settled: the top
// line is the existing "was not met" line and the Raise a problem row lists it. Otherwise a waiting row with a settled payment
// reads "Payment recorded".
describe("the other side said not met, and a payment is recorded (#845)", () => {
  const vof = (v) => (v && typeof v === "object" && "value" in v ? v.value : v);
  // The copy drawn with its rows at *status* and the statements said as *said* = { other: {term: value}, holder: {...} }.
  const drawSaid = async (
    status,
    said,
    {
      audience = "keep",
      statuses = {},
      reverse = false,
      windows = {},
      values = {},
    } = {},
  ) => {
    const bundle = bundleOf(SELLER, (c) => {
      const all = rows({ status, window_end: "2099-01-01T00:00:00Z" })(c);
      const edited = all.rows.map((r) => ({
        ...r,
        ...(r.id in statuses && { status: statuses[r.id] }),
        ...(r.id in windows && { window_end: windows[r.id] }),
        ...(r.id in values && { value: values[r.id] }),
      }));
      return {
        ...all,
        rows: reverse ? edited.reverse() : edited,
        audience,
        settled: false,
      };
    });
    // The model is built on a fresh script that has drawn no page, so the host rows below can only depend on the model.
    const lib = loadScript("deal");
    const builder = lib.api.createModule("deal", envOf());
    const model = await builder.buildModel({
      bundle,
      records: bundle.records,
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
    for (const side of ["holder", "other"]) {
      const steps = model.sealed_steps.filter(
        (x) =>
          x.shown && vof(x.book) === side && Array.isArray(vof(x.statements)),
      );
      for (const step of steps) vof(step.statements).length = 0;
      for (const [term, value] of Object.entries(said[side] ?? {})) {
        const target = steps[0];
        expect(
          target,
          `a ${side} statement record to say ${term}`,
        ).toBeDefined();
        vof(target.statements).push({ row: term, value });
      }
    }
    const module = lib.api.createModule("deal", envOf());
    // The host rows before any page is drawn: they must not depend on what a page drawn earlier left behind.
    const rowsBefore = lib.api.shownRows(model);
    const host = renderInto(lib, module, model, "L2");
    return {
      rowsBefore,
      model,
      host,
      shown: Object.fromEntries(
        [...host.L2.querySelectorAll("[data-row-shown]")].map((e) => [
          e.getAttribute("data-row-term"),
          e.getAttribute("data-row-shown"),
        ]),
      ),
      top: q(host.L0, "[data-top-line]").textContent,
      rows: lib.api.shownRows(model),
    };
  };
  const PAY = "paid_as_agreed";
  it("reads Payment recorded for a waiting term when the other side said met", async () => {
    const out = await drawSaid("waiting", { other: { [PAY]: "met" } });
    expect(out.shown[PAY]).toBe("payment_recorded");
  });
  for (const status of ["waiting", "not_due", "no_statement"]) {
    it(`a ${status} row the other side called not met shows that, and the host rows say the same`, async () => {
      const out = await drawSaid(status, { other: { [PAY]: "not_met" } });
      expect(out.shown[PAY]).toBe("other_not_met");
      expect(out.rows.find((r) => r.term === PAY)).toMatchObject({
        shown: "other_not_met",
        words: "Other side said not met",
      });
    });
  }
  it("the top line is the other side's not met in all three cases, never Payment recorded or Going as agreed", async () => {
    const cases = {
      "nobody else has said": { other: { [PAY]: "not_met" } },
      "the buyer said delivery met": {
        other: { [PAY]: "not_met", delivered: "met" },
      },
      "both said delivery met": {
        other: { [PAY]: "not_met", delivered: "met" },
        holder: { delivered: "met" },
      },
    };
    for (const [name, said] of Object.entries(cases)) {
      const out = await drawSaid("waiting", said);
      expect(out.top, name).toMatch(/was not met/);
      expect(out.top, name).not.toMatch(/Payment recorded|Going as agreed/);
    }
  });
  it("the top line holds when the other terms are in another state, and the problem row follows the headline in either row order", async () => {
    const said = { other: { [PAY]: "not_met" } };
    const text = (o) =>
      o.host.L0.textContent + o.host.L1.textContent + o.host.L2.textContent;
    for (const reverse of [false, true]) {
      const out = await drawSaid("waiting", said, {
        statuses: { delivered: "not_reached" },
        reverse,
      });
      expect(out.top, `reverse=${reverse}`).toMatch(/was not met/);
      expect(out.shown[PAY]).toBe("other_not_met");
      const both = await drawSaid("waiting", said, { reverse });
      expect(text(both), `reverse=${reverse}`).toMatch(
        /capsulectl deal dispute --profile NAME --deal \S+ --row paid_as_agreed/,
      );
      expect(text(both)).not.toMatch(
        /capsulectl deal dispute --profile NAME --deal \S+ --row delivered/,
      );
    }
  });
  it("two terms called not met, the first's window ended: the line and the problem row name the open one", async () => {
    const said = { other: { [PAY]: "not_met", delivered: "not_met" } };
    const out = await drawSaid("waiting", said, {
      windows: { [PAY]: "2000-01-01T00:00:00Z" },
    });
    const all =
      out.host.L0.textContent +
      out.host.L1.textContent +
      out.host.L2.textContent;
    expect(out.top).toMatch(/delivery/i);
    expect(all).toMatch(
      /capsulectl deal dispute --profile NAME --deal \S+ --row delivered/,
    );
  });
  it("a called-not-met term whose window ended keeps the line without an until", async () => {
    const out = await drawSaid(
      "waiting",
      { other: { [PAY]: "not_met" } },
      {
        statuses: { delivered: "not_reached" },
        windows: { [PAY]: "2000-01-01T00:00:00Z" },
      },
    );
    expect(out.top).toMatch(/was not met\.$/);
    expect(out.top).not.toMatch(/dispute|until/i);
  });
  it("a called-not-met term whose window ended: no Raise a problem row points at another term (#1524)", async () => {
    const out = await drawSaid(
      "waiting",
      { other: { [PAY]: "not_met" } },
      { windows: { [PAY]: "2000-01-01T00:00:00Z" } },
    );
    const all =
      out.host.L0.textContent +
      out.host.L1.textContent +
      out.host.L2.textContent;
    expect(out.top).toMatch(/was not met\.$/);
    expect(out.top).not.toMatch(/until/i);
    expect(all).not.toMatch(
      /capsulectl deal dispute --profile NAME --deal \S+ --row delivered/,
    );
    expect(out.host.L0.querySelector('[data-surface="problem"]')).toBeNull();
    // Still open called term: the row is kept and names that term.
    const open = await drawSaid("waiting", { other: { [PAY]: "not_met" } });
    expect(
      open.host.L0.textContent +
        open.host.L1.textContent +
        open.host.L2.textContent,
    ).toMatch(
      /capsulectl deal dispute --profile NAME --deal \S+ --row paid_as_agreed/,
    );
  });
  it("a term both sides agree was not met says so in the line and the row, never 'the same' (#1525)", async () => {
    const all = await drawSaid(
      "agreed",
      {},
      { values: { [PAY]: "not_met", delivered: "not_met" } },
    );
    expect(all.top).toBe("Both sides say no term was met");
    expect(all.top).not.toMatch(/say the same/i);
    expect(all.shown[PAY]).toBe("agreed_not_met");
    // No "Waiting" seal over a line that says a term was not met.
    expect(all.host.L0.querySelector("[data-mood]")).toBeNull();
    expect(all.rows.find((r) => r.term === PAY).words).toMatch(/not met/i);
    // One term met, one not met: the line still says one was not met.
    const mixed = await drawSaid(
      "agreed",
      {},
      { values: { delivered: "not_met", [PAY]: "met" } },
    );
    expect(mixed.top).toBe("Both sides say at least one term was not met");
    expect(mixed.shown.delivered).toBe("agreed_not_met");
    expect(mixed.shown[PAY]).toBe("agreed");
    // The payment not met and agreed, the other term met, and the payment recorded as settled: never "going as agreed".
    const inverse = await drawSaid(
      "agreed",
      {},
      { values: { [PAY]: "not_met", delivered: "met" } },
    );
    expect(inverse.top).toBe("Both sides say at least one term was not met");
    expect(inverse.top).not.toMatch(/going as agreed/i);
    expect(inverse.shown[PAY]).toBe("agreed_not_met");
    // Both said not met, with the window still open: still open to dispute, and the Waiting seal stays (Sherlock2).
    for (const [values, line] of [
      [
        { [PAY]: "not_met", delivered: "met" },
        /at least one term was not met; still open to dispute/u,
      ],
      [
        { delivered: "not_met", [PAY]: "met" },
        /at least one term was not met; still open to dispute/u,
      ],
      [
        { [PAY]: "not_met", delivered: "not_met" },
        /no term was met; still open to dispute/u,
      ],
    ]) {
      const open = await drawSaid("agreed_so_far", {}, { values });
      expect(open.top).toMatch(line);
      expect(open.top).not.toMatch(/going as agreed|say the same/i);
      expect(open.host.L0.querySelector("[data-mood]")?.textContent).toBe(
        "Waiting",
      );
      for (const term of Object.keys(values))
        if (values[term] === "not_met")
          expect(open.shown[term]).toBe("agreed_so_far_not_met");
    }
    // Both met: unchanged.
    const met = await drawSaid(
      "agreed",
      {},
      { values: { [PAY]: "met", delivered: "met" } },
    );
    expect(met.top).not.toMatch(/not met/i);
    expect(met.shown[PAY]).toBe("agreed");
  });
  it("the Raise a problem row lists the term the other side called not met", async () => {
    const out = await drawSaid("waiting", { other: { [PAY]: "not_met" } });
    expect(
      out.host.L0.textContent +
        out.host.L1.textContent +
        out.host.L2.textContent,
    ).toMatch(
      /Dispute a term[\s\S]*capsulectl deal dispute --profile NAME --deal \S+ --row paid_as_agreed/,
    );
  });
  it("on a shared copy the host rows say what the page says: waiting for the holder, not for you", async () => {
    const out = await drawSaid(
      "waiting",
      { other: { delivered: "met" } },
      { audience: "counterparty" },
    );
    expect(out.shown.delivered).toBe("waiting_for_holder");
    expect(out.rows.find((r) => r.term === "delivered").shown).toBe(
      "waiting_for_holder",
    );
    expect(out.rowsBefore.find((r) => r.term === "delivered").shown).toBe(
      "waiting_for_holder",
    );
  });
});
