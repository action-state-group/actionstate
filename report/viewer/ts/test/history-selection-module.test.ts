// SPDX-License-Identifier: Apache-2.0
// The sent-History module's reader rule (capsule-viewer#524 row 8) over
// sealed bundles, in Node (a browser-less environment verifies them): every
// refusal draws no row. The page it draws is history-selection-page.test.ts.
import {
  buildVerifiedBundleContext,
  jsonDigest,
} from "@action-state-group/agent-action-capsule";
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  buildHistorySelectionModel,
  historySelectionModule,
  type HistorySelectionModel,
} from "../src/history-selection-module.js";
import {
  dealCopy,
  DEAL_A,
  DEAL_B,
  pickBundle,
  type PickOptions,
} from "./helpers/history-selection-bundle.js";

const model = async (o: PickOptions = {}): Promise<HistorySelectionModel> =>
  buildHistorySelectionModel(
    await buildVerifiedBundleContext((await pickBundle(o)).bundle),
  );

describe("the reader rule", () => {
  it("draws the picked deals, oldest first, from a sealed pick", async () => {
    const m = await model({ steps: { [DEAL_B]: 2 } });
    expect(m.state).toBe("pick");
    expect(m.rows?.map((r) => r.at?.value)).toEqual([
      "2026-08-30T10:00:00Z",
      "2026-09-02T09:00:00Z",
    ]);
    expect(m.rows?.map((r) => [r.recorded, r.failed, r.later])).toEqual([
      [true, false, false],
      [true, true, true],
    ]);
    expect(m.recipient?.value).toBe("Sam, who is buying my bike");
    // Every value says where it came from.
    expect(m.rows![0]!.deal_digest.src).toEqual({
      record: expect.any(String),
      path: expect.stringMatching(
        /^\/agent_input\/selection\/\d+\/bundle_digest$/u,
      ),
    });
  });

  it("marks a row whose copy carries a payment leg, and only that row", async () => {
    const paidCopy = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]]);
    (paidCopy["records"] as Record<string, unknown>[])[0]!["settlement"] = {
      leg: "payer_observed",
      amount: { value: "6000", currency: "USD", scale: 2 },
      payment_ref: { type: "ln.payment_hash", value: "ab".repeat(32) },
    };
    // A delivered leg carries no amount or payment reference: not paid.
    const plainCopy = dealCopy([["2026-09-02T09:00:00Z", "dispatched"]]);
    (plainCopy["records"] as Record<string, unknown>[])[0]!["settlement"] = {
      leg: "delivered",
      delivery: { direction: "sent" },
    };
    const m = await model({
      carried: { [DEAL_A]: paidCopy, [DEAL_B]: plainCopy },
      digestOf: {
        [DEAL_A]: await jsonDigest(paidCopy),
        [DEAL_B]: await jsonDigest(plainCopy),
      },
    });
    expect(m.state).toBe("pick");
    expect(m.rows?.map((r) => r.paid)).toEqual([true, undefined]);
    const unpaid = await model();
    expect(unpaid.rows?.every((r) => !("paid" in r))).toBe(true);
  });

  it("draws one deal", async () => {
    const m = await model({ deals: [DEAL_A] });
    expect(m.state).toBe("pick");
    expect(m.rows).toHaveLength(1);
  });

  const refusals: [string, () => Promise<PickOptions>][] = [
    [
      "a carried copy that is not the one the pick sealed",
      async () => ({
        carried: {
          [DEAL_A]: dealCopy([["2026-08-30T10:00:00Z", "confirmed"]]),
          [DEAL_B]: dealCopy([
            ["2026-09-02T09:00:00Z", "dispatched"],
            ["2026-09-02T09:30:00Z", "failed"],
          ]),
        },
        digestOf: {
          [DEAL_A]: await jsonDigest(
            dealCopy([["2026-08-30T10:00:00Z", "dispatched"]]),
          ),
        },
      }),
    ],
    [
      "a deal carried that the pick does not name",
      async () => ({
        deals: [DEAL_A],
        carried: {
          [DEAL_A]: dealCopy([
            ["2026-08-30T10:00:00Z", "dispatched"],
            ["2026-08-30T10:05:00Z", "confirmed"],
          ]),
          [DEAL_B]: dealCopy([["2026-09-02T09:00:00Z", "dispatched"]]),
        },
      }),
    ],
    [
      "a picked deal that is not carried",
      async () => ({
        carried: {
          [DEAL_A]: dealCopy([
            ["2026-08-30T10:00:00Z", "dispatched"],
            ["2026-08-30T10:05:00Z", "confirmed"],
          ]),
        },
      }),
    ],
    ["a duplicate deal id", async () => ({ deals: [DEAL_A, DEAL_A] })],
    ["an empty selection", async () => ({ deals: [], carried: {} })],
    ["a keep audience", async () => ({ audience: "keep" })],
    ["a counterparty audience", async () => ({ audience: "counterparty" })],
    [
      "a block whose selection is not the sealed pick's",
      async () => ({ blockSelection: [] }),
    ],
    [
      "a copy that discloses a payload",
      async () => {
        const leaky = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]], {
          disclosures: { r0: { agent_input: { item: "bike" } } },
        });
        return {
          deals: [DEAL_A],
          carried: { [DEAL_A]: leaky },
          digestOf: { [DEAL_A]: await jsonDigest(leaky) },
        };
      },
    ],
    [
      "a malformed deal id (its copy and digest are otherwise right)",
      async () => {
        const copy = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]]);
        return {
          deals: ["deal-xyz"],
          carried: { "deal-xyz": copy },
          digestOf: { "deal-xyz": await jsonDigest(copy) },
        };
      },
    ],
    [
      "a negative steps_after_checkpoint",
      async () => ({ entry: { steps_after_checkpoint: -1 } }),
    ],
    ["a pick of another type", async () => ({ pick: { type: "other" } })],
    [
      "a pick of another profile",
      async () => ({ pick: { profile: "x-other/v0" } }),
    ],
    [
      "a block that names another record as the pick",
      async () => ({ block: { selection_record: "0".repeat(64) } }),
    ],
    [
      "a copy that is not an evidence-bundle/v2",
      async () => {
        const odd = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]], {
          bundle_kind: "other/v1",
        });
        return {
          deals: [DEAL_A],
          carried: { [DEAL_A]: odd },
          digestOf: { [DEAL_A]: await jsonDigest(odd) },
        };
      },
    ],
    [
      "a copy with another bundle_version",
      async () => {
        const odd = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]], {
          bundle_version: "3",
        });
        return {
          deals: [DEAL_A],
          carried: { [DEAL_A]: odd },
          digestOf: { [DEAL_A]: await jsonDigest(odd) },
        };
      },
    ],
    ["a pick that is withheld", async () => ({ withhold: true })],
  ];
  for (const [name, options] of refusals)
    it(`refuses ${name}, and draws no row`, async () => {
      const o = await options();
      // The digest map stands in for a pick sealed over another copy.
      let m: HistorySelectionModel;
      try {
        m = await model(o);
      } catch (error) {
        // A fixture that cannot even be built (the copy it needs is not there) is not a refusal test.
        throw new Error(`fixture for ${name}: ${String(error)}`);
      }
      expect(m.state).toBe("refused");
      expect(m.rows).toBeUndefined();
    });

  it("orders rows by instant, not by text, and puts a row with no date last", async () => {
    const early = dealCopy([["2026-09-01T00:30:00+02:00", "dispatched"]]);
    const late = dealCopy([["2026-08-31T23:00:00Z", "dispatched"]]);
    const none = dealCopy([]);
    const D = [
      "deal-00000000000000c3",
      "deal-00000000000000d4",
      "deal-00000000000000e5",
    ];
    const copies = { [D[0]!]: none, [D[1]!]: late, [D[2]!]: early };
    const { bundle } = await pickBundle({
      deals: D,
      carried: copies,
      digestOf: Object.fromEntries(
        await Promise.all(
          D.map(async (d) => [d, await jsonDigest(copies[d]!)] as const),
        ),
      ),
    });
    const m = await buildHistorySelectionModel(
      await buildVerifiedBundleContext(bundle),
    );
    expect(m.state).toBe("pick");
    // The copy's own records are out of order too: its earliest instant is the row's date.
    const mixed = dealCopy([
      ["2026-08-31T23:00:00Z", "confirmed"],
      ["2026-09-01T00:30:00+02:00", "dispatched"],
    ]);
    const ds = [D[0]!, "deal-00000000000000f6"];
    const two = { [ds[0]!]: none, [ds[1]!]: mixed };
    const withMixed = await buildHistorySelectionModel(
      await buildVerifiedBundleContext(
        (
          await pickBundle({
            deals: ds,
            carried: two,
            digestOf: Object.fromEntries(
              await Promise.all(
                ds.map(async (d) => [d, await jsonDigest(two[d]!)] as const),
              ),
            ),
          })
        ).bundle,
      ),
    );
    // 00:30+02:00 on 1 Sep is 22:30Z on 31 Aug: earlier than 23:00Z, though its text sorts later.
    expect(withMixed.rows?.[0]?.at?.value).toBe("2026-09-01T00:30:00+02:00");
    // 2026-09-01T00:30+02:00 is 2026-08-31T22:30Z, before 23:00Z.
    expect(m.rows?.map((r) => r.at?.value)).toEqual([
      "2026-09-01T00:30:00+02:00",
      "2026-08-31T23:00:00Z",
      undefined,
    ]);
  });

  for (const [name, rootSignature] of [
    ["a root record signed by another key than it names", "bad"],
    ["a root record with no signature", "none"],
  ] as const)
    it(`draws nothing for ${name}: sealed says signed when made`, async () => {
      const m = await model({ rootSignature });
      expect(m.state).toBe("unverified");
      expect(m.rows).toBeUndefined();
    });

  it("draws nothing from a bundle that did not verify", async () => {
    const { bundle } = await pickBundle();
    // A disclosed pick edited after sealing no longer matches its record's digest.
    for (const d of Object.values(
      bundle["disclosures"] as Record<
        string,
        Record<string, Record<string, unknown>>
      >,
    ))
      d["agent_input"]!["recipient"] = "someone else";
    const m = await buildHistorySelectionModel(
      await buildVerifiedBundleContext(bundle),
    );
    expect(m.state).toBe("unverified");
    expect(m.rows).toBeUndefined();
  });
});

describe("the module", () => {
  it("is selected for a sent History only", async () => {
    const { bundle } = await pickBundle();
    const context = await buildVerifiedBundleContext(bundle);
    expect(historySelectionModule.canRender(context)).toBe(true);
    const plain = structuredClone(bundle);
    delete (plain as Record<string, unknown>)["extensions"];
    expect(
      historySelectionModule.canRender(await buildVerifiedBundleContext(plain)),
    ).toBe(false);
  });
});

describe("the words that point at the check", () => {
  // #1151 removed the "For checkers" heading; the command is in Technical details (#1321).
  it("name Technical details, not a heading the page no longer has", () => {
    const pack = JSON.parse(
      readFileSync(
        new URL("../src/wording/history-selection.en.json", import.meta.url),
        "utf8",
      ),
    ) as { entries: Record<string, string> };
    const text = (k: string): string => String(pack.entries[k]);
    for (const k of ["seal.sub", "unverified.text"]) {
      expect(text(k), k).toContain(
        "Technical details, below, says how to check",
      );
      expect(text(k), k).not.toContain("For checkers");
    }
  });
});
