// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * What a party sees after a referee's ruling (#3631): the headline says it, the step says who owes the term and, for
 * the published referee only, who runs it; a provisional ruling says how long it can be challenged.
 */
import { readFileSync } from "node:fs";
import { afterEach, describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";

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

/** The ruled run's model with *edit* applied, drawn on the holder's own page. */
async function drawn(
  edit: (step: Obj, row: Obj, model: Obj) => void = () => {},
  hide: (bundle: Obj) => void = () => {},
) {
  const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled")!;
  const bundle = f.bundle() as Obj;
  hide(bundle);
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
  const step = m["sealed_steps"].find((s: Obj) => s.ruling);
  const row = m["rows"].find((r: Obj) => r.ruling !== null);
  edit(step, row, m);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  const root = document.createElement("div");
  root.append(host.L0, host.L1, host.L2);
  return {
    root,
    step,
    headline: root.querySelector("[data-headline]")?.textContent ?? "",
    text: (root.textContent ?? "").replace(/\s+/gu, " "),
    challenge:
      root.querySelector('[data-surface="challenge"]')?.textContent ?? "",
  };
}

const provisional = (by: string | null) => (step: Obj, row: Obj) => {
  step["ruling"].value.final = false;
  row["ruling"].final = false;
  row["ruling"].finality = "provisional";
  row["challenge_by"] = by;
  row["status"] = "in_dispute";
};

const pin = (RECEIPT_CORE as unknown as { referee: Obj }).referee;
const UNNAMED = "This referee is not independent.";
const WINDOW = "Provisional. It can be challenged within 7 days of the ruling.";
const NO_END = "No end date is set yet.";

afterEach(() => {
  pin["entries"] = [];
  pin["rules"] = [];
});

describe("the receipt after a ruling (#3631)", () => {
  it("the headline states a provisional ruling while the row is still in dispute", async () => {
    const d = await drawn(provisional("2099-01-01T00:00:00Z"));
    expect(d.headline).toBe("Provisionally ruled: Delivery not met");
  });

  it("the headline states a ruling of met, provisional or final", async () => {
    const met = (step: Obj, row: Obj) => {
      row["ruling"].value = "met";
    };
    expect((await drawn(met)).headline).toBe("Ruled: Delivery met");
    expect(
      (
        await drawn((s, r) => {
          provisional(null)(s, r);
          met(s, r);
        })
      ).headline,
    ).toBe("Provisionally ruled: Delivery met");
  });

  it("the ruling says who owes the term, and no internal forum code", async () => {
    const d = await drawn();
    expect(d.text).toContain("The seller owes this term.");
    expect(d.text).not.toContain("so it carries who made it");
    expect(d.text).not.toMatch(/auto:|external:/u);
    expect(d.text).not.toContain("Recourse agreed");
    expect(d.text).toContain("Challenge the ruling");
  });

  it("nothing is said about who hosts the referee until a key and rules are pinned", async () => {
    expect((await drawn()).text).not.toContain("hosts this referee");
    expect((await drawn()).text).not.toContain(UNNAMED);
  });

  it("the hosting sentence needs the published key and the published rules, and names the host only when supplied", async () => {
    const ref = (await drawn()).step["referee_ref"] as Obj;
    const entry = { key_id: ref["key_id"], host: "Example Operator" };
    pin["rules"] = [ref["rules_digest"]];
    expect((await drawn()).text).not.toContain("Example Operator");
    pin["entries"] = [entry];
    expect((await drawn()).text).toContain(
      "Example Operator hosts this referee. It is not independent",
    );
    pin["entries"] = [{ key_id: ref["key_id"] }];
    expect((await drawn()).text).toContain(UNNAMED);
    pin["rules"] = [];
    pin["entries"] = [entry];
    expect((await drawn()).text).not.toContain("Example Operator");
  });

  it("under the published rules a provisional ruling says the 7 days, with the date it carries", async () => {
    const ref = (await drawn()).step["referee_ref"] as Obj;
    pin["rules"] = [ref["rules_digest"]];
    const dated = await drawn(provisional("2099-01-01T00:00:00Z"));
    expect(dated.challenge).toContain(WINDOW);
    expect(dated.challenge).toContain("Until ");
    const undated = await drawn(provisional(null));
    expect(undated.challenge).toContain(WINDOW);
    expect(undated.challenge).not.toContain(NO_END);
  });

  it("reads the rules from the ruling itself, so a copy without the agreement's text still says the 7 days", async () => {
    // Both places a copy can hold the agreement's text: beside the header, and in the bundle's payloads.
    const noAgreement = (b: Obj) => {
      const pair = b["extensions"]["x-deal-v1"]["book"]["agreement"];
      delete pair["payload"];
      // The sent offer is checked against that text, so a copy without it carries none.
      delete b["extensions"]["x-deal-v1"]["book"]["offer"];
      delete b["extensions"]["x-deal-v1"]["offer"];
      delete b["extensions"]["evidencebook/payloads"]?.[
        pair["header"]["payload_commitments"][0]
      ];
    };
    const ref = (await drawn(undefined, noAgreement)).step[
      "referee_ref"
    ] as Obj;
    pin["rules"] = [ref["rules_digest"]];
    const d = await drawn(provisional(null), noAgreement);
    expect(d.step["recourse"]).toBeNull();
    expect(d.challenge).toContain(WINDOW);
    expect(d.challenge).not.toContain(NO_END);
  });

  it("declares no function twice in the receipt script (a second one replaces the first)", () => {
    const script = readFileSync("../go/receipt/receipt_core.js", "utf8");
    const names = [...script.matchAll(/^ {2}function (\w+)\(/gmu)].map(
      (m) => m[1]!,
    );
    const twice = names.filter((n, i) => names.indexOf(n) !== i);
    // addDigits is declared twice on the base too.
    expect(twice.filter((n) => n !== "addDigits")).toEqual([]);
  });

  it("another adjudicator's provisional ruling shows its date, or that none is set", async () => {
    const dated = await drawn(provisional("2099-01-01T00:00:00Z"));
    expect(dated.challenge).toContain("Until ");
    expect(dated.challenge).not.toContain(WINDOW);
    expect((await drawn(provisional(null))).challenge).toContain(NO_END);
  });

  it("a final ruling without a date is not called undated or provisional", async () => {
    const d = await drawn((s, r) => {
      r["challenge_by"] = null;
    });
    expect(d.challenge).not.toContain(NO_END);
    expect(d.challenge).not.toContain(WINDOW);
  });
});

describe("a ruling the holder already challenged (#3640)", () => {
  const challenged =
    (book: string, names: "ruling" | "another") =>
    (step: Obj, _row: Obj, model: Obj) => {
      const src = step["kind"].src;
      model["sealed_steps"].push({
        ...step,
        record: "challenge-record",
        ruling: null,
        recourse: null,
        names: null,
        referee_ref: null,
        book: { value: book, src },
        kind: { value: "dispute", src },
        dispute: {
          value: {
            kind: "challenge",
            ruling_digest: names === "ruling" ? "no-such-digest" : "another",
            ruling_record: names === "ruling" ? step["record"] : null,
          },
          src,
        },
        time: { value: "2026-12-23T12:00:00Z", src },
      });
    };
  const section = async (edit: Parameters<typeof drawn>[0]) =>
    (await drawn(edit)).root.querySelector('[data-surface="challenge"]');

  it("is not taken for the holder's from a book that is unknown or the adjudicator's", async () => {
    for (const book of [null, "adjudicator"]) {
      const row = await section(challenged(book as string, "ruling"));
      expect(row?.textContent).not.toContain("You recorded a challenge on ");
    }
  });

  it("says it was recorded, offers no command and claims no receipt", async () => {
    const row = await section(challenged("holder", "ruling"));
    expect(row?.textContent).toContain("You recorded a challenge on ");
    expect(row?.textContent).toContain(
      "This page does not show whether the adjudicator received it.",
    );
    expect(row?.textContent).not.toContain("Challenge the ruling");
    expect(row?.querySelector("[data-command]")).toBeNull();
  });

  it("still offers it when the holder has not challenged this ruling", async () => {
    for (const edit of [
      undefined,
      challenged("other", "ruling"),
      challenged("holder", "another"),
    ]) {
      const row = await section(edit);
      expect(row?.textContent).toContain("Challenge the ruling");
      expect(row?.textContent).not.toContain("You recorded a challenge");
    }
  });
});
