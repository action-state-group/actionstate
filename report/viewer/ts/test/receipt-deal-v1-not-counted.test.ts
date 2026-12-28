// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The line for a received record the holder keeps and does not count (the report's `not_counted`), drawn through the
 * module's own render: its id and the reason the report sealed.
 */
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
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

  it("says every record of a longer list", async () => {
    const other = "b".repeat(64);
    const text = await lines([
      { record_id: A, why: WHY },
      { record_id: other, why: WHY },
    ]);
    expect(text).toContain(`Record ${A}: ${WHY}.`);
    expect(text).toContain(`Record ${other}: ${WHY}.`);
  });

  it("is silent when the report lists none", async () => {
    expect(await lines([])).not.toContain("not counted:");
  });
});

/** The model the reader builds from the fixture's bundle with *list* put in its sealed report. */
async function read(list: unknown): Promise<Obj> {
  const bundle = fixture.bundle();
  (bundle["extensions"] as Obj)["x-deal-report/v0"].agent_input.not_counted =
    list;
  const mod = (
    RECEIPT_CORE as unknown as {
      createModule(kind: string, env: object): Obj;
    }
  ).createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  return mod["buildModel"]({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
}

describe("reading not_counted from the sealed report", () => {
  const entry = { record_id: A, why: WHY };

  it("reads the list", async () => {
    expect((await read([entry]))["not_counted"]).toEqual([entry]);
  });

  it.each([
    "kept, but not counted: this record does not follow the record before it in the other side's book; keep the file, and if there is a dispute, show it to the referee",
    "kept, but not counted: this record names a different agreement, not this deal's; keep the file, and if there is a dispute, show it to the referee",
    "kept, but not counted: it follows a record in the other side's book that is itself not counted; keep the file, and if there is a dispute, show it to the referee",
  ])("reads the reason %s", async (why) => {
    expect((await read([{ record_id: A, why }]))["not_counted"]).toEqual([
      { record_id: A, why },
    ]);
  });

  it.each([
    ["an empty list", []],
    ["another member", [{ ...entry, extra: true }]],
    ["another reason", [{ record_id: A, why: "because" }]],
    ["an id that is not one", [{ record_id: "x", why: WHY }]],
    ["a repeated id", [entry, entry]],
  ])("declines %s", async (_name, list) => {
    await expect(async () => read(list)).rejects.toThrow(/not_counted/);
  });
});
