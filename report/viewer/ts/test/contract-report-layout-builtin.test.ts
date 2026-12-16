// SPDX-License-Identifier: BSD-3-Clause

// The three shipped layout documents are pinned (design note section 8,
// cases 2 and 3): each is the exact text its digest names and checks as a
// shipped document, and no code of the module, its blocks or the core's
// report chrome branches on a layout id, a grouping name or a carrier.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { BUILTIN_LAYOUTS } from "../src/layouts/builtin.js";
import {
  checkLayout,
  INTERNAL_CATALOG,
} from "../src/contract-report-layout.js";

for (const [i, b] of BUILTIN_LAYOUTS.entries())
  it(`built-in ${i} is pinned to its text and checks as shipped`, () => {
    expect(createHash("sha256").update(b.text, "utf8").digest("hex")).toBe(
      b.sha256,
    );
    const checked = checkLayout(b.text, INTERNAL_CATALOG, { shipped: true });
    expect("layout" in checked).toBe(true);
    // a host cannot carry the reserved prefix
    const host = checkLayout(b.text, INTERNAL_CATALOG, { shipped: false });
    expect("refusal" in host).toBe(true);
  });

// The code that draws a report or its chrome. The one table that maps a
// legacy grouping name to a document is contract-report-layouts.ts
// (LEGACY_LAYOUT_OF_GROUPING), read by pack reading only.
const DRAWING = [
  "contract-report.ts",
  "report-levels.ts",
  "report-view-render.ts",
  "evidence-graph-view.ts",
  "core-strip.ts",
  "record-page.ts",
  "contract-pack-text.ts",
];
const FORBIDDEN: readonly [string, RegExp][] = [
  [
    "a comparison against a layout or grouping name",
    /(?:===|!==|==|!=)\s*"(?:lines|groups|generic|outcomes|eu-ai-act)"|"(?:lines|groups|generic|outcomes|eu-ai-act)"\s*(?:===|!==)|case\s+"(?:lines|groups|eu-ai-act|outcomes)"/u,
  ],
  ["a shipped layout id", /aac\.contract-report\.[a-z-]+\/v1/u],
  [
    "a comparison of a layout id",
    /layout\.id\s*(?:===|!==)|frame\.id\s*(?:===|!==)|\.layout\.id\s*(?:===|!==)/u,
  ],
  [
    "an earlier kind's carrier",
    /eu-ai-act-compliance\/v1|eu-ai-act-obligations-report\/v2|["']outcome-report\/v1["']/u,
  ],
];

for (const file of DRAWING)
  it(`${file} branches on no layout id, grouping name or carrier`, () => {
    const text = readFileSync(resolve(process.cwd(), "src", file), "utf8")
      // comments may name them
      .replace(/\/\*[\s\S]*?\*\//gu, "")
      .replace(/(^|[^:])\/\/.*$/gmu, "$1");
    for (const [what, re] of FORBIDDEN)
      expect(text.match(re)?.[0], `${file}: ${what}`).toBeUndefined();
  });
