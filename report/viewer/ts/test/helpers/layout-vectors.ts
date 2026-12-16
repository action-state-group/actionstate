// SPDX-License-Identifier: BSD-3-Clause
// The vectors of the contract-report layout checker
// (vectors/contract-report-layout/). Documents are written as text so that a
// duplicate member, a bad token and a digest over exact bytes are all
// expressible. The expected answers are the checker's own, recorded by the
// generator and read back by both implementations; a hand-written `code` and
// `pointer` on a negative holds the generator to the design note (section
// 4.2), so a drifting checker fails here instead of rewriting the corpus.
import {
  INTERNAL_CATALOG,
  type LayoutCatalog,
} from "../../src/contract-report-layout.js";
import { BUILTIN_LAYOUTS } from "../../src/layouts/builtin.js";

/**
 * A catalog that exercises every part of the checker the internal one does
 * not: a block with parameters of each type, one allowed in `L0open`, a
 * dependency, views, and obligations met by different blocks. It is a test
 * fixture only; no viewer draws it.
 */
export const TEST_CATALOG: LayoutCatalog = Object.freeze({
  blocks_api: "test.blocks/v1",
  frames: ["outcomes", "eu-ai-act", "generic"],
  when: ["case_set", "not_case_set"],
  obligations: [
    "provenance",
    "judge.named",
    "judge.placeholder",
    "checks.human",
    "readiness",
    "run.what-ran",
  ],
  always: ["provenance"],
  frame_satisfies: ["judge.placeholder"],
  blocks: [
    block("headline.counts", {
      levels: ["L0open", "L0"],
      single: true,
      parameters: { style: { type: "enum", values: ["sentence", "counts"] } },
    }),
    block("legend", { levels: ["L0", "L1"] }),
    block("rows", {
      levels: ["L1"],
      single: true,
      homes: true,
      parameters: {
        group_by: {
          type: "enum-list",
          values: ["contract_ref", "requirement_prefix"],
        },
        compact: { type: "bool" },
        depth: { type: "int", min: 0, max: 5 },
      },
    }),
    block("compact-rows", {
      levels: ["L1"],
      single: true,
      homes: true,
      requires: ["conversation-list"],
    }),
    block("conversation-list", { levels: ["L1", "L2"], single: true }),
    block("trust", {
      levels: ["L1", "L2"],
      single: true,
      satisfies: ["provenance", "judge.named"],
    }),
    block("human-checks", {
      levels: ["L1"],
      single: true,
      satisfies: ["checks.human"],
    }),
    block("proofs.what-ran", {
      levels: ["L2"],
      single: true,
      satisfies: ["run.what-ran"],
    }),
    block("outcomes.only", {
      levels: ["L1"],
      frames: ["outcomes"],
      homes: true,
      satisfies: ["provenance"],
    }),
    block("day.calendar", { views: ["day"], single: true }),
    block("contact.counterparty", { views: ["contact"], single: true }),
  ],
});

function block(
  name: string,
  over: Partial<{
    levels: string[];
    views: string[];
    frames: string[];
    single: boolean;
    homes: boolean;
    parameters: Record<string, unknown>;
    requires: string[];
    satisfies: string[];
  }> = {},
) {
  return {
    name,
    levels: over.levels ?? [],
    views: over.views ?? [],
    frames: over.frames ?? [],
    single: over.single ?? false,
    homes: over.homes ?? false,
    parameters: over.parameters ?? {},
    requires: over.requires ?? [],
    satisfies: over.satisfies ?? [],
  } as LayoutCatalog["blocks"][number];
}

export interface LayoutVector {
  readonly name: string;
  readonly note: string;
  /** Which catalog: the internal one the viewer ships, or the test fixture. */
  readonly catalog: "internal" | "test";
  readonly shipped?: true;
  /** The document's exact text. */
  readonly document: string;
  /** Hand-written for a negative: the code and pointer it must be refused with. */
  readonly refusal?: {
    readonly code: string;
    readonly pointer: string;
    readonly obligation?: string;
  };
  /** For a positive that is checked again at render time (see `RenderVector`). */
  readonly base?: string;
}

export interface RenderVector {
  readonly name: string;
  readonly note: string;
  readonly catalog: "internal" | "test";
  readonly document: string;
  readonly context: { readonly case_set: boolean };
  /** The obligations this Result triggers; omitted means the always-triggered ones. */
  readonly triggered?: readonly string[];
}

export const catalogOf = (c: "internal" | "test"): LayoutCatalog =>
  c === "internal" ? INTERNAL_CATALOG : TEST_CATALOG;

/** A document of the test catalog, `over` laid over a base that passes. */
function doc(over: Record<string, unknown> = {}): string {
  const base: Record<string, unknown> = {
    layout_version: "contract-report-layout/v1",
    id: "org.example.audit-report/v1",
    blocks_api: "test.blocks/v1",
    frame: "generic",
    levels: {
      L0open: [{ block: "headline.counts", style: "sentence" }],
      L1: [
        { block: "rows", group_by: ["contract_ref", "requirement_prefix"] },
        { block: "trust" },
        { block: "human-checks" },
      ],
      L2: [{ block: "proofs.what-ran" }],
    },
    views: {
      day: { block: "day.calendar" },
      contact: { block: "contact.counterparty" },
    },
  };
  return `${JSON.stringify({ ...base, ...over }, null, 2)}\n`;
}

const levels = (l: Record<string, unknown>): string =>
  doc({
    levels: {
      L1: [{ block: "rows" }, { block: "trust" }],
      ...l,
    },
  });

export function layoutVectors(): readonly LayoutVector[] {
  const t = (
    name: string,
    note: string,
    document: string,
    refusal?: LayoutVector["refusal"],
    base?: string,
  ): LayoutVector => ({
    name,
    note,
    catalog: "test",
    document,
    ...(refusal === undefined ? {} : { refusal }),
    ...(base === undefined ? {} : { base }),
  });
  const ok = "pos-full";
  return [
    ...BUILTIN_LAYOUTS.map(
      (b, i): LayoutVector => ({
        name: `pos-builtin-${["outcomes", "eu-ai-act", "generic"][i]}`,
        note: "a shipped document, with the reserved aac. prefix, checked as any carried one is",
        catalog: "internal",
        shipped: true,
        document: b.text,
      }),
    ),
    t("pos-full", "every part of the format once, in the test catalog", doc()),
    t(
      "pos-when",
      "a block that draws only on a case-set page, and its counterpart",
      levels({
        L0: [
          { block: "legend", when: "case_set" },
          { block: "legend", when: "not_case_set" },
        ],
      }),
    ),
    t(
      "pos-minimal",
      "no views, no L0open: the smallest document that has a home and a disclosure",
      levels({}),
    ),
    t(
      "pos-compact-rows",
      "compact rows beside the conversation list they need",
      levels({
        L1: [
          { block: "compact-rows" },
          { block: "conversation-list" },
          { block: "trust" },
        ],
      }),
    ),
    t(
      "pos-frame-block",
      "a block that names its frame, under that frame",
      doc({
        frame: "outcomes",
        levels: { L1: [{ block: "outcomes.only" }] },
      }),
    ),
    // Negatives: each changes one passing positive in one way.
    t("neg-not-json", "text that is not JSON", "{ not json", {
      code: "layout-not-json",
      pointer: "",
    }),
    t("neg-not-an-object", "JSON that is not an object", "[]\n", {
      code: "layout-not-json",
      pointer: "",
    }),
    t(
      "neg-trailing-content",
      "JSON followed by more text",
      `${doc()}{}`,
      { code: "layout-not-json", pointer: "" },
      ok,
    ),
    t(
      "neg-duplicate-member",
      "two members of the top object share a name",
      doc().replace(
        '"frame": "generic",',
        '"frame": "generic",\n  "frame": "outcomes",',
      ),
      { code: "layout-duplicate-member", pointer: "/frame" },
      ok,
    ),
    t(
      "neg-duplicate-member-escaped",
      "a duplicate spelled with an escape is still a duplicate",
      doc().replace(
        '"frame": "generic",',
        '"frame": "generic",\n  "fr\\u0061me": "outcomes",',
      ),
      { code: "layout-duplicate-member", pointer: "/frame" },
      ok,
    ),
    t(
      "neg-duplicate-member-lone-surrogates",
      "two keys that are lone surrogate escapes both decode to U+FFFD: a duplicate",
      doc().replace(
        '"frame": "generic",',
        '"frame": "generic",\n  "\\ud800": 0,\n  "\\ud801": 1,',
      ),
      { code: "layout-duplicate-member", pointer: "/\ufffd" },
      ok,
    ),
    t(
      "neg-duplicate-member-in-block",
      "a duplicate inside a block entry",
      doc().replace('"block": "trust"', '"block": "trust", "block": "trust"'),
      { code: "layout-duplicate-member", pointer: "/levels/L1/1/block" },
      ok,
    ),
    t(
      "neg-unsupported-member",
      "an unknown member of the document",
      doc({ style: "x" }),
      { code: "layout-unsupported-member", pointer: "/style" },
      ok,
    ),
    t(
      "neg-unsupported-level",
      "a level the format does not have",
      doc({ levels: { L1: [{ block: "rows" }, { block: "trust" }], L3: [] } }),
      { code: "layout-unsupported-member", pointer: "/levels/L3" },
      ok,
    ),
    t(
      "neg-unsupported-view",
      "a view the format does not have",
      doc({ views: { week: { block: "day.calendar" } } }),
      { code: "layout-unsupported-member", pointer: "/views/week" },
      ok,
    ),
    t(
      "neg-unsupported-block-member",
      "an unknown member of a block entry that is not one of its parameters",
      levels({
        L1: [{ block: "rows", url: "https://example.com" }, { block: "trust" }],
      }),
      { code: "layout-unsupported-member", pointer: "/levels/L1/0/url" },
      ok,
    ),
    t(
      "neg-no-version",
      "no layout_version",
      doc({ layout_version: undefined }),
      { code: "layout-bad-shape", pointer: "/layout_version" },
      ok,
    ),
    t(
      "neg-other-version",
      "a layout_version the checker does not read",
      doc({ layout_version: "contract-report-layout/v2" }),
      { code: "layout-bad-shape", pointer: "/layout_version" },
      ok,
    ),
    t(
      "neg-levels-not-object",
      "levels that is not an object",
      doc({ levels: [] }),
      { code: "layout-bad-shape", pointer: "/levels" },
      ok,
    ),
    t(
      "neg-level-not-array",
      "a level that is not a list",
      doc({ levels: { L1: { block: "rows" } } }),
      { code: "layout-bad-shape", pointer: "/levels/L1" },
      ok,
    ),
    t(
      "neg-entry-not-object",
      "a block entry that is not an object",
      doc({ levels: { L1: ["rows"] } }),
      { code: "layout-bad-shape", pointer: "/levels/L1/0" },
      ok,
    ),
    t(
      "neg-unknown-frame",
      "a frame the viewer does not have",
      doc({ frame: "blue" }),
      { code: "layout-bad-shape", pointer: "/frame" },
      ok,
    ),
    t(
      "neg-bad-id",
      "an id that is not <dotted name>/v<major>",
      doc({ id: "Org Example" }),
      { code: "layout-bad-id", pointer: "/id" },
      ok,
    ),
    t(
      "neg-bad-id-major",
      "an id whose major is 0",
      doc({ id: "org.example.audit-report/v0" }),
      { code: "layout-bad-id", pointer: "/id" },
      ok,
    ),
    t(
      "neg-reserved-id",
      "a carried document with an aac. id",
      doc({ id: "aac.contract-report.audit/v1" }),
      { code: "layout-reserved-id", pointer: "/id" },
      ok,
    ),
    t(
      "neg-blocks-api",
      "a blocks_api this runtime does not implement",
      doc({ blocks_api: "test.blocks/v2" }),
      { code: "layout-blocks-api", pointer: "/blocks_api" },
      ok,
    ),
    t(
      "neg-unknown-block",
      "a block the catalog lacks",
      levels({
        L1: [{ block: "rows" }, { block: "trust" }, { block: "sparkles" }],
      }),
      { code: "layout-unknown-block", pointer: "/levels/L1/2/block" },
      ok,
    ),
    t(
      "neg-misplaced-level",
      "a block at a level its entry does not allow",
      levels({ L0: [{ block: "rows" }] }),
      { code: "layout-misplaced-block", pointer: "/levels/L0/0" },
      ok,
    ),
    t(
      "neg-misplaced-view",
      "a block as a view it does not supply",
      doc({ views: { day: { block: "contact.counterparty" } } }),
      { code: "layout-misplaced-block", pointer: "/views/day" },
      ok,
    ),
    t(
      "neg-misplaced-level-view-block",
      "a view block placed in a level",
      levels({
        L1: [{ block: "rows" }, { block: "trust" }, { block: "day.calendar" }],
      }),
      { code: "layout-misplaced-block", pointer: "/levels/L1/2" },
      ok,
    ),
    t(
      "neg-misplaced-frame",
      "a block that names its frame, under another",
      doc({
        frame: "generic",
        levels: { L1: [{ block: "outcomes.only" }] },
      }),
      { code: "layout-misplaced-block", pointer: "/levels/L1/0" },
      "pos-frame-block",
    ),
    t(
      "neg-repeated-block",
      "a block its entry marks single, placed twice",
      levels({
        L1: [{ block: "rows" }, { block: "trust" }, { block: "rows" }],
      }),
      { code: "layout-repeated-block", pointer: "/levels/L1/2" },
      ok,
    ),
    t(
      "neg-repeated-across-levels",
      "a single block placed in two levels",
      levels({ L2: [{ block: "trust" }] }),
      { code: "layout-repeated-block", pointer: "/levels/L2/0" },
      ok,
    ),
    t(
      "neg-parameter-type",
      "a parameter of the wrong type",
      levels({ L1: [{ block: "rows", compact: "yes" }, { block: "trust" }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/compact" },
      ok,
    ),
    t(
      "neg-parameter-enum",
      "an enum parameter outside its values",
      doc({
        levels: {
          L0open: [{ block: "headline.counts", style: "banner" }],
          L1: [{ block: "rows" }, { block: "trust" }],
        },
      }),
      { code: "layout-bad-parameter", pointer: "/levels/L0open/0/style" },
      ok,
    ),
    t(
      "neg-parameter-list-value",
      "a list parameter holding a value outside its enum",
      levels({
        L1: [
          { block: "rows", group_by: ["contract_ref", "x"] },
          { block: "trust" },
        ],
      }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/group_by" },
      ok,
    ),
    t(
      "neg-parameter-list-repeat",
      "a list parameter that repeats a value",
      levels({
        L1: [
          { block: "rows", group_by: ["contract_ref", "contract_ref"] },
          { block: "trust" },
        ],
      }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/group_by" },
      ok,
    ),
    t(
      "neg-parameter-list-empty",
      "a list parameter that is empty",
      levels({ L1: [{ block: "rows", group_by: [] }, { block: "trust" }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/group_by" },
      ok,
    ),
    t(
      "neg-parameter-pointer",
      "a parameter that holds a JSON pointer",
      levels({
        L1: [
          { block: "rows", group_by: ["/claims/0/contract_ref"] },
          { block: "trust" },
        ],
      }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/group_by" },
      ok,
    ),
    t(
      "neg-parameter-text",
      "a parameter that holds text",
      doc({
        levels: {
          L0open: [{ block: "headline.counts", style: "Everything passed!" }],
          L1: [{ block: "rows" }, { block: "trust" }],
        },
      }),
      { code: "layout-bad-parameter", pointer: "/levels/L0open/0/style" },
      ok,
    ),
    t(
      "neg-parameter-int-range",
      "an integer parameter above its maximum",
      levels({ L1: [{ block: "rows", depth: 6 }, { block: "trust" }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/depth" },
      ok,
    ),
    t(
      "neg-parameter-int-fraction",
      "an integer parameter written with a fraction",
      levels({ L1: [{ block: "rows", depth: 1.5 }, { block: "trust" }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L1/0/depth" },
      ok,
    ),
    t(
      "neg-when-unknown",
      "a `when` value outside the closed enum",
      levels({ L0: [{ block: "legend", when: "always" }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L0/0/when" },
      ok,
    ),
    t(
      "neg-when-not-string",
      "a `when` that is not a string",
      levels({ L0: [{ block: "legend", when: true }] }),
      { code: "layout-bad-parameter", pointer: "/levels/L0/0/when" },
      ok,
    ),
    t(
      "neg-l0open-two",
      "two blocks in L0open",
      doc({
        levels: {
          L0open: [{ block: "headline.counts" }, { block: "headline.counts" }],
          L1: [{ block: "rows" }, { block: "trust" }],
        },
      }),
      { code: "layout-l0open", pointer: "/levels/L0open/1" },
      ok,
    ),
    t(
      "neg-l0open-other-block",
      "a block L0open does not allow",
      doc({
        levels: {
          L0open: [{ block: "rows" }],
          L1: [{ block: "rows" }, { block: "trust" }],
        },
      }),
      { code: "layout-l0open", pointer: "/levels/L0open/0" },
      ok,
    ),
    t(
      "neg-missing-requirement",
      "compact rows with no conversation list in that level",
      levels({ L1: [{ block: "compact-rows" }, { block: "trust" }] }),
      { code: "layout-missing-requirement", pointer: "/levels/L1/0" },
      "pos-compact-rows",
    ),
    t(
      "neg-requirement-in-other-level",
      "the conversation list is in another level",
      levels({
        L1: [{ block: "compact-rows" }, { block: "trust" }],
        L2: [{ block: "conversation-list" }],
      }),
      { code: "layout-missing-requirement", pointer: "/levels/L1/0" },
      "pos-compact-rows",
    ),
    t(
      "neg-requirement-switched-off",
      "the conversation list draws only on a case-set page",
      levels({
        L1: [
          { block: "compact-rows" },
          { block: "conversation-list", when: "case_set" },
          { block: "trust" },
        ],
      }),
      { code: "layout-missing-requirement", pointer: "/levels/L1/0" },
      "pos-compact-rows",
    ),
    t(
      "neg-no-home",
      "no block in L1 gives each claim a row of its own",
      levels({ L1: [{ block: "trust" }, { block: "human-checks" }] }),
      { code: "layout-no-home", pointer: "/levels/L1" },
      ok,
    ),
    t(
      "neg-no-home-switched-off",
      "the only block that gives claims a row draws on case-set pages alone",
      levels({ L1: [{ block: "rows", when: "case_set" }, { block: "trust" }] }),
      { code: "layout-no-home", pointer: "/levels/L1" },
      ok,
    ),
    t(
      "neg-missing-disclosure",
      "no block of the document satisfies provenance",
      levels({ L1: [{ block: "rows" }, { block: "human-checks" }] }),
      {
        code: "layout-missing-disclosure",
        pointer: "/levels",
        obligation: "provenance",
      },
      ok,
    ),
    t(
      "neg-missing-disclosure-switched-off",
      "the block that satisfies provenance draws on case-set pages alone",
      levels({ L1: [{ block: "rows" }, { block: "trust", when: "case_set" }] }),
      {
        code: "layout-missing-disclosure",
        pointer: "/levels",
        obligation: "provenance",
      },
      ok,
    ),
  ];
}

export function renderVectors(): readonly RenderVector[] {
  const plain = levels({});
  const checks = levels({
    L1: [{ block: "rows" }, { block: "trust" }, { block: "human-checks" }],
    L2: [{ block: "proofs.what-ran" }],
  });
  const caseSetOnly = levels({
    L0: [{ block: "legend", when: "case_set" }],
  });
  const r = (
    name: string,
    note: string,
    document: string,
    caseSet: boolean,
    triggered?: readonly string[],
  ): RenderVector => ({
    name,
    note,
    catalog: "test",
    document,
    context: { case_set: caseSet },
    ...(triggered === undefined ? {} : { triggered }),
  });
  return [
    r("render-always", "only provenance is triggered", plain, false),
    r(
      "render-judged-without-checks",
      "a Result with judged claims: no block shows the human checks",
      plain,
      false,
      ["provenance", "judge.named", "checks.human"],
    ),
    r(
      "render-judged-with-checks",
      "the same Result, the document places human-checks",
      checks,
      false,
      ["provenance", "judge.named", "checks.human"],
    ),
    r(
      "render-run-records-without-what-ran",
      "a Result carrying run records: no block says what ran",
      levels({
        L1: [{ block: "rows" }, { block: "trust" }, { block: "human-checks" }],
      }),
      false,
      ["provenance", "run.what-ran"],
    ),
    r(
      "render-run-records",
      "a Result carrying run records, with proofs.what-ran placed",
      checks,
      false,
      ["provenance", "run.what-ran"],
    ),
    r(
      "render-placeholder-by-frame",
      "judge.placeholder is the frame's, so no document can miss it",
      plain,
      false,
      ["provenance", "judge.placeholder"],
    ),
    r(
      "render-readiness-missing",
      "a claim not yet in force: no block places the readiness section",
      checks,
      true,
      ["provenance", "readiness"],
    ),
    r(
      "render-when-case-set",
      "a block that draws on a case-set page",
      caseSetOnly,
      true,
    ),
    r(
      "render-when-not-case-set",
      "the same document on an ordinary page",
      caseSetOnly,
      false,
    ),
  ];
}
