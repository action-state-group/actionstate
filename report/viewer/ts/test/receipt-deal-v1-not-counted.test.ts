// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The line for a received record the holder keeps and does not count (the report's `not_counted`), drawn through the
 * module's own render: its id and the reason the report sealed.
 */
import { describe, expect, it } from "vitest";
import { editedDealPage, FIXTURES } from "./helpers/receipt-deal-v1-pages.js";

const fixture = FIXTURES.find((f) => f.name === "offer/keep-copy")!;
type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const A = "a".repeat(64);
const WHY =
  "kept, but not counted: this record names a different agreement, not this deal's; keep the file, and if there is a dispute, show it to the referee";

async function lines(list: object[]): Promise<string> {
  const root = await editedDealPage(fixture, (model: Obj) => {
    model["not_counted"] = list;
    model["sources"].not_counted = list.map(() => ({
      record_id: { record: "r", path: "/agent_input/x" },
      why: { record: "r", path: "/agent_input/y" },
    }));
  });
  return root.textContent ?? "";
}

describe("records that are not counted", () => {
  it("says each record's id and why", async () => {
    expect(await lines([{ record_id: A, why: WHY }])).toContain(
      `Record ${A}: ${WHY}.`,
    );
  });

  it("is silent when the report lists none", async () => {
    expect(await lines([])).not.toContain("not counted:");
  });
});
