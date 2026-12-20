// SPDX-License-Identifier: BSD-3-Clause

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { backfillOnly } from "../src/core-strip.js";

// The shared cases the Go presentation.BackfillOnly answers alike (#847).
it("reads the shared backfill-only cases as the Go function does", () => {
  const cases = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "vectors", "backfill-only", "cases.json"),
      "utf8",
    ),
  ) as { name: string; result: unknown; imported: boolean }[];
  expect(cases.length).toBeGreaterThan(0);
  for (const c of cases)
    expect(backfillOnly(c.result), c.name).toBe(c.imported);
});
