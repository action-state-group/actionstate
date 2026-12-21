// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The line for a second agreement of the other side (evidencebook#2240), drawn through the module's own render on a
 * holder's page: the sentence by basis, the counted agreement's record id and each other agreement's, beside the
 * "log forks" line. The reader's text is checked here; the page's values keep their source tags (the value of each id
 * is traced to the sealed report by `data-src`).
 */
import { describe, expect, it } from "vitest";
import { editedDealPage, FIXTURES } from "./helpers/receipt-deal-v1-pages.js";

const fixture = FIXTURES.find((f) => f.name === "offer/keep-copy")!;
type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const A = "a".repeat(64);
const B = "b".repeat(64);

async function lines(conflict: object | null, forkAt = 0): Promise<string> {
  const root = await editedDealPage(fixture, (model: Obj) => {
    const cp = model["rests_on"].counterparty ?? { counted: 2, fork_at: 0 };
    model["rests_on"].counterparty = { ...cp, fork_at: forkAt, conflict };
    model["sources"].conflict_agreement = {
      record: "r",
      path: "/agent_input/x",
    };
    model["sources"].conflict_others = [
      { record: "r", path: "/agent_input/y" },
    ];
  });
  return root.textContent ?? "";
}

describe("a second agreement of the other side", () => {
  it("says which agreement the report counts, by basis, with the record ids", async () => {
    const first = await lines({
      basis: "first_received",
      agreement: A,
      others: [B],
    });
    expect(first).toContain(
      "The other side signed a second agreement for this offer. This report counts the first.",
    );
    expect(first).toContain(`Agreement counted: ${A}`);
    expect(first).toContain(`Other agreement: ${B}`);
    const named = await lines({ basis: "named", agreement: A, others: [B] });
    expect(named).toContain(
      "This report counts the one your own records name.",
    );
    const none = await lines(
      { basis: "first_received", agreement: null, others: [B] },
      1,
    );
    expect(none).toContain(
      "The other side signed more than one agreement for this offer. This report counts none of them.",
    );
    expect(none).not.toContain("Agreement counted:");
    expect(none).toContain("The other side's log forks at record 1.");
  });

  it("is silent without a second agreement and never says fraud", async () => {
    const plain = await lines(null);
    expect(plain).not.toMatch(
      /second agreement|Other agreement|Agreement counted/,
    );
    const said = await lines({
      basis: "first_received",
      agreement: A,
      others: [B],
    });
    expect(said).not.toMatch(/fraud|forg|attack|cheat/i);
  });
});
