// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The R1 receipt's one amber callout (capsule-viewer#556 step 2; Sherlock2's copy, buzz 1d866498). Only the
 * challenge recorded beside a ruling is drawn. The copy's other callout, "a ruling made without the ruled-against
 * side's answer", is not: "didn't answer in time" is a fact no record of the copy states (the report's row `late`
 * would, and the page does not read it yet), and each review round found another case where reading the statements
 * asserted a non-answer that was not one.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { drawPage, FIXTURES } from "./helpers/receipt-deal-v1-pages.js";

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
const read = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;
/** The ruled deal's model, edited by *edit*, drawn on the holder's page. */
async function editedCallout(edit: (m: Obj) => void): Promise<string[] | null> {
  const bundle = read("ruled-dispute.bundle.json");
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
    depth: "L0",
  };
  mod.render(m, host);
  const c = host.L0.querySelector('[data-surface="callout"]');
  return c === null
    ? null
    : [...c.querySelectorAll("p")].map((p) => p.textContent ?? "");
}

const fixture = (name: string) => {
  const f = FIXTURES.find((x) => x.name === name);
  if (f === undefined) throw new Error(`no fixture ${name}`);
  return f;
};
const callout = (root: HTMLElement): string[] | null => {
  const c = root.querySelector('[data-surface="callout"]');
  return c === null
    ? null
    : [...c.querySelectorAll("p")].map((p) => p.textContent ?? "");
};

describe("the amber callout", () => {
  it("never says a side did not answer in time: no record of the copy states it (review rounds 1 to 3)", async () => {
    for (const name of [
      "ruled-dispute",
      "view-model/pair/ruled-a",
      "view-model/pair/ruled-b",
      "audit/ruled",
      "audit/ard-ruled",
    ])
      for (const carrier of [null, "report", "page"] as const)
        expect(
          callout(await drawPage(fixture(name), carrier)),
          `${name} ${carrier}`,
        ).toBeNull();
  });

  it("a deal with no ruling has no callout, and a failed check is never one", async () => {
    expect(callout(await drawPage(fixture("keep-copy"), null))).toBeNull();
  });
});

describe("a challenge recorded beside the ruling", () => {
  // A step cloned from the dispute, said to be a challenge.
  const withChallenge = (time: string | null) => (m: Obj) => {
    const base = m.sealed_steps.find((s: Obj) => s.kind.value === "dispute");
    m.sealed_steps.push({
      ...base,
      record: "ee".repeat(32),
      dispute: {
        ...base.dispute,
        value: { ...base.dispute.value, kind: "challenge" },
      },
      time: time === null ? null : { ...base.time, value: time },
    });
  };
  it("is the callout, with its date on the holder's page", async () => {
    expect(await editedCallout(withChallenge("2026-11-27T15:00:00Z"))).toEqual([
      "Challenged on Nov 27, 2026, 15:00 UTC.",
      "The ruling stands unless the adjudicator rules again.",
    ]);
  });
  it("says it without a date where the copy holds none", async () => {
    expect(await editedCallout(withChallenge(null))).toEqual([
      "Challenged.",
      "The ruling stands unless the adjudicator rules again.",
    ]);
  });
  it("is not drawn when no term is ruled", async () => {
    expect(
      await editedCallout((m) => {
        withChallenge(null)(m);
        m.rows.forEach((r: Obj) => {
          r.status = "waiting";
          r.ruling = null;
        });
      }),
    ).toBeNull();
  });
});
