// SPDX-License-Identifier: BSD-3-Clause
// The shared contract-report layout vectors
// (vectors/contract-report-layout/). The committed files must equal what the
// generator writes, byte for byte, and every vector must pass when read back
// from disk alone. The Go package go/presentation runs the same files
// (layout_vectors_test.go).
//
//   AAC_WRITE_VECTORS=1 npx vitest run test/contract-report-layout-vectors.test.ts
//
// rewrites the corpus (and its SHA256SUMS) instead of comparing it.
import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve as resolvePath } from "node:path";
import { describe, expect, it } from "vitest";
import {
  checkLayout,
  checkLayoutForResult,
  activeBlocks,
  INTERNAL_CATALOG,
  type LayoutCatalog,
} from "../src/contract-report-layout.js";
import {
  catalogOf,
  layoutVectors,
  renderVectors,
  TEST_CATALOG,
  type LayoutVector,
  type RenderVector,
} from "./helpers/layout-vectors.js";

const DIR = resolvePath(
  process.cwd(),
  "..",
  "vectors",
  "contract-report-layout",
);
const sha256 = (bytes: Buffer | string): string =>
  createHash("sha256").update(bytes).digest("hex");

type Expect = Record<string, unknown>;

function run(v: LayoutVector, catalogs: Record<string, LayoutCatalog>): Expect {
  const r = checkLayout(v.document, catalogs[v.catalog]!, {
    shipped: v.shipped === true,
  });
  if ("refusal" in r) return { ...r.refusal };
  return {
    valid: true,
    id: r.layout.id,
    frame: r.layout.frame,
    sha256: r.layout.sha256,
    blocks: r.layout.blocks.map((b) => ({ ...b })),
  };
}

function runRender(
  v: RenderVector,
  catalogs: Record<string, LayoutCatalog>,
): Expect {
  const catalog = catalogs[v.catalog]!;
  const r = checkLayout(v.document, catalog);
  if ("refusal" in r) throw new Error(`${v.name}: document must check`);
  const ctx = { caseSet: v.context.case_set };
  const refusal = checkLayoutForResult(r.layout, catalog, ctx, v.triggered);
  return refusal === undefined
    ? { valid: true, active: activeBlocks(r.layout, ctx).map((b) => b.pointer) }
    : { ...refusal };
}

const catalogs = { internal: INTERNAL_CATALOG, test: TEST_CATALOG };
const cases = layoutVectors().map((v) => ({ ...v, expect: run(v, catalogs) }));
const renders = renderVectors().map((v) => ({
  ...v,
  expect: runRender(v, catalogs),
}));
const files: Record<string, string> = {
  "catalog.json": `${JSON.stringify(INTERNAL_CATALOG, null, 2)}\n`,
  "test-catalog.json": `${JSON.stringify(TEST_CATALOG, null, 2)}\n`,
  "cases.json": `${JSON.stringify(cases, null, 2)}\n`,
  "render.json": `${JSON.stringify(renders, null, 2)}\n`,
};
if (process.env.AAC_WRITE_VECTORS === "1") {
  mkdirSync(DIR, { recursive: true });
  for (const [name, text] of Object.entries(files))
    writeFileSync(resolvePath(DIR, name), text);
}

it("the committed corpus is exactly what the generator writes", () => {
  for (const [name, text] of Object.entries(files))
    expect(readFileSync(resolvePath(DIR, name), "utf8")).toBe(text);
  const sums = readdirSync(DIR)
    .filter((name) => name !== "SHA256SUMS")
    .sort()
    .map((name) => `${sha256(readFileSync(resolvePath(DIR, name)))}  ${name}`)
    .join("\n");
  if (process.env.AAC_WRITE_VECTORS === "1")
    writeFileSync(resolvePath(DIR, "SHA256SUMS"), `${sums}\n`);
  expect(readFileSync(resolvePath(DIR, "SHA256SUMS"), "utf8")).toBe(
    `${sums}\n`,
  );
});

describe("every vector, read back from disk", () => {
  const read = <T>(name: string): T =>
    JSON.parse(readFileSync(resolvePath(DIR, name), "utf8")) as T;
  const onDisk = read<(LayoutVector & { expect: Expect })[]>("cases.json");
  const disk = {
    internal: read<LayoutCatalog>("catalog.json"),
    test: read<LayoutCatalog>("test-catalog.json"),
  };
  const names = new Set<string>();
  for (const v of onDisk)
    it(v.name, () => {
      expect(names.has(v.name)).toBe(false);
      names.add(v.name);
      expect(run(v, disk)).toEqual(v.expect);
      // A negative's code and pointer are written by hand.
      if (v.refusal !== undefined) expect(v.expect).toEqual(v.refusal);
      // A negative changes one passing positive: its base is valid.
      if (v.base !== undefined) {
        const base = onDisk.find((b) => b.name === v.base)!;
        expect(base.expect).toHaveProperty("valid", true);
      }
    });
  for (const v of read<(RenderVector & { expect: Expect })[]>("render.json"))
    it(v.name, () => {
      expect(runRender(v, disk)).toEqual(v.expect);
    });
});

it("covers every refusal code", () => {
  const codes = new Set(
    cases.flatMap((v) => ("code" in v.expect ? [v.expect.code as string] : [])),
  );
  expect([...codes].sort()).toEqual(
    [
      "layout-not-json",
      "layout-bad-shape",
      "layout-unsupported-member",
      "layout-duplicate-member",
      "layout-bad-id",
      "layout-reserved-id",
      "layout-unknown-block",
      "layout-bad-parameter",
      "layout-blocks-api",
      "layout-misplaced-block",
      "layout-repeated-block",
      "layout-missing-requirement",
      "layout-no-home",
      "layout-missing-disclosure",
      "layout-l0open",
    ].sort(),
  );
});

it("the catalog files are the catalogs the code ships", () => {
  expect(JSON.parse(files["catalog.json"]!)).toEqual(INTERNAL_CATALOG);
});
