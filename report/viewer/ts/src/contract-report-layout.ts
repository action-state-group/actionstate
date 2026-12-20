// SPDX-License-Identifier: BSD-3-Clause
/**
 * The contract-report layout document and its checker
 * (docs/design/contract-report-custom-layouts.md sections 4.1 and 4.2,
 * capsule-viewer#1231). The Go reference is go/presentation/layout.go; this
 * is its port. Both run the shared vectors in
 * vectors/contract-report-layout/, which are normative for both.
 *
 * Phase 1 keeps the format and the catalog internal: no host pack may name a
 * layout, so nothing here is public until the design's phase 3.
 */

import { sha256Hex } from "./history-view.js";

export const LAYOUT_VERSION = "contract-report-layout/v1";

export type LayoutRefusalCode =
  | "layout-not-json"
  | "layout-bad-shape"
  | "layout-unsupported-member"
  | "layout-duplicate-member"
  | "layout-bad-id"
  | "layout-reserved-id"
  | "layout-unknown-block"
  | "layout-bad-parameter"
  | "layout-blocks-api"
  | "layout-misplaced-block"
  | "layout-repeated-block"
  | "layout-missing-requirement"
  | "layout-no-home"
  | "layout-missing-disclosure"
  | "layout-l0open";

/** One refusal: its code, the JSON pointer of what it refuses and, for a missing disclosure, the obligation. */
export interface LayoutRefusal {
  readonly code: LayoutRefusalCode;
  readonly pointer: string;
  readonly obligation?: string;
}

export const LAYOUT_LEVELS = ["L0open", "L0", "L1", "L2"] as const;
export type LayoutLevel = (typeof LAYOUT_LEVELS)[number];
export const LAYOUT_VIEWS = ["day", "contact", "obligation"] as const;
export type LayoutView = (typeof LAYOUT_VIEWS)[number];

/** A block parameter's type: an enum, a list of enum values, a boolean or a small integer; never a pointer, path, selector, URL or text. */
export interface ParamSpec {
  readonly type: "enum" | "enum-list" | "bool" | "int";
  readonly values?: readonly string[];
  readonly min?: number;
  readonly max?: number;
}

export interface BlockSpec {
  readonly name: string;
  readonly levels: readonly string[];
  readonly views: readonly string[];
  readonly frames: readonly string[];
  readonly single: boolean;
  readonly homes: boolean;
  readonly parameters: Readonly<Record<string, ParamSpec>>;
  readonly requires: readonly string[];
  readonly satisfies: readonly string[];
}

export interface LayoutCatalog {
  readonly blocks_api: string;
  readonly frames: readonly string[];
  readonly when: readonly string[];
  readonly obligations: readonly string[];
  /** The obligations every Result triggers. */
  readonly always: readonly string[];
  /** The obligations the fixed frame and the core strip meet on every page. */
  readonly frame_satisfies: readonly string[];
  readonly blocks: readonly BlockSpec[];
}

/**
 * Catalog v1 as it ships so far: the three bodies cut into their parts (the
 * generic and Outcomes bodies' parts, the EU body's parts) and the EU totals
 * caveats, which sit in front of the EU body. Internal until phase 3.
 * vectors/contract-report-layout/catalog.json is this value.
 */
/**
 * The generic body cut into its parts (catalog v1, section 4.3,
 * capsule-viewer#1232): each block draws what one step of the old body drew,
 * in the old body's order, and declares the obligations it always shows. The
 * two that moved to a block of their own, `notes.producer` and
 * `conversation-list`, are the closing note of the rows card and the card
 * home of the All view.
 */
const part = (
  name: string,
  place: { level?: string; view?: string },
  more: {
    homes?: boolean;
    requires?: readonly string[];
    satisfies?: readonly string[];
  } = {},
): BlockSpec => ({
  name,
  levels: place.level === undefined ? [] : [place.level],
  views: place.view === undefined ? [] : [place.view],
  frames: ["generic"],
  single: true,
  homes: more.homes ?? false,
  parameters: {},
  requires: more.requires ?? [],
  satisfies: more.satisfies ?? [],
});
const GENERIC_BLOCKS: readonly BlockSpec[] = [
  part("headline.counts", { level: "L0open" }),
  part("title", { level: "L0" }),
  part("rows", { level: "L1" }),
  part("not-yet-in-force", { level: "L1" }, { satisfies: ["readiness"] }),
  part("notes.producer", { level: "L1" }),
  part("human-checks", { level: "L1" }, { satisfies: ["checks.human"] }),
  part("trust", { level: "L1" }, { satisfies: ["provenance", "judge.named"] }),
  // The cards of the All view are the rows' claims: the home needs them.
  part(
    "conversation-list",
    { level: "L1" },
    { homes: true, requires: ["rows"] },
  ),
  part("proofs.what-ran", { level: "L2" }, { satisfies: ["run.what-ran"] }),
  part("obligation.rows", { view: "obligation" }),
];
/**
 * The Outcomes body cut into its parts (catalog v1, section 4.3,
 * capsule-viewer#1232), in the old body's order: what `drawLines` drew, one
 * block per step, each declaring the obligations it always shows. A name the
 * generic body already holds for a block of its own is prefixed `outcomes.`,
 * since a catalog name is one block. The proofs drawer is one toggle the
 * `proofs.*` blocks fill; the Outcomes drawer has no quality or obligations
 * section, so those two blocks of the design table are not drawn here.
 */
const outcomesPart = (
  name: string,
  place: { level?: string; view?: string },
  more: {
    homes?: boolean;
    requires?: readonly string[];
    satisfies?: readonly string[];
  } = {},
): BlockSpec => ({ ...part(name, place, more), frames: ["outcomes"] });
const OUTCOMES_BLOCKS: readonly BlockSpec[] = [
  outcomesPart("outcomes.headline.counts", { level: "L0open" }),
  outcomesPart("tiles.cases", { level: "L0" }),
  outcomesPart("outcomes.title", { level: "L0" }),
  outcomesPart("meta.pack", { level: "L0" }),
  outcomesPart("lines.report", { level: "L0" }),
  outcomesPart("canvas-notes", { level: "L0" }),
  outcomesPart("rules", { level: "L1" }),
  outcomesPart(
    "outcomes.not-yet-in-force",
    { level: "L1" },
    { satisfies: ["readiness"] },
  ),
  outcomesPart(
    "outcomes.human-checks",
    { level: "L1" },
    { satisfies: ["checks.human"] },
  ),
  outcomesPart(
    "outcomes.trust",
    { level: "L1" },
    { satisfies: ["provenance", "judge.named"] },
  ),
  // The cards of the All view are the rules' conversations: the home needs the rules.
  outcomesPart(
    "outcomes.conversation-list",
    { level: "L1" },
    { homes: true, requires: ["rules"] },
  ),
  outcomesPart("proofs.cases", { level: "L2" }),
  outcomesPart("proofs.terms", { level: "L2" }),
  outcomesPart(
    "outcomes.proofs.what-ran",
    { level: "L2" },
    { satisfies: ["run.what-ran"] },
  ),
  outcomesPart("outcomes.obligation.rows", { view: "obligation" }),
  // The contact view groups the claims the obligation view's block supplies.
  outcomesPart(
    "contact.history",
    { view: "contact" },
    { requires: ["outcomes.obligation.rows"] },
  ),
];
/** The blocks the Outcomes body draws, by name. */
export const OUTCOMES_BLOCK_NAMES: ReadonlySet<string> = new Set(
  OUTCOMES_BLOCKS.map((b) => b.name),
);
/**
 * The EU AI Act body cut into its parts (catalog v1, section 4.3,
 * capsule-viewer#1232), in the old body's order: what `drawGroups` drew, one
 * block per step. A name the generic or Outcomes body already holds for a block
 * of its own is prefixed `eu.`, since a catalog name is one block. The body
 * block, the one that gives each claim its row, is `summary.tiers`. The
 * proofs drawer is one toggle the proof blocks fill. Not blocks of their own:
 * the `contact.counterparty` source (the module reads each case's committed
 * counterparty for every frame, it is no EU source) and the EU totals line
 * (`totals.caveats`, already one).
 */
const euPart = (
  name: string,
  place: { level?: string; view?: string },
  more: {
    homes?: boolean;
    requires?: readonly string[];
    satisfies?: readonly string[];
  } = {},
): BlockSpec => ({ ...part(name, place, more), frames: ["eu-ai-act"] });
const EU_BLOCKS: readonly BlockSpec[] = [
  euPart("eu.headline.counts", { level: "L0open" }),
  euPart("eu.title", { level: "L0" }),
  euPart("eu.meta.pack", { level: "L0" }),
  euPart("pins", { level: "L0" }),
  euPart("reports-compared", { level: "L0" }),
  euPart("eu.tiles", { level: "L0" }),
  euPart("summary.tiers", { level: "L1" }),
  euPart("eu.not-yet-in-force", { level: "L1" }, { satisfies: ["readiness"] }),
  euPart("findings", { level: "L1" }),
  euPart("eu.canvas-notes", { level: "L1" }),
  // Each draws the check on the judge whenever it is placed alone; placed together they say it once, by the Result's own re-grade statement.
  euPart("judge-checked", { level: "L1" }, { satisfies: ["checks.human"] }),
  euPart("eu.human-checks", { level: "L1" }, { satisfies: ["checks.human"] }),
  euPart(
    "eu.trust",
    { level: "L1" },
    { satisfies: ["provenance", "judge.named"] },
  ),
  // The cards of the All view are the sessions the summary's tests are read in: the home needs the summary, which owns the body's fit.
  euPart(
    "eu.conversation-list",
    { level: "L1" },
    { homes: true, requires: ["summary.tiers"] },
  ),
  euPart("legend", { level: "L2" }),
  euPart("eu.proofs.cases", { level: "L2" }),
  euPart("proofs.obligations", { level: "L2" }),
  euPart("proofs.quality", { level: "L2" }),
  euPart(
    "eu.proofs.what-ran",
    { level: "L2" },
    { satisfies: ["run.what-ran"] },
  ),
  euPart("obligation.cards", { view: "obligation" }),
  euPart("day.calendar-decorated", { view: "day" }),
];
/** The blocks the EU body draws, by name. */
export const EU_BLOCK_NAMES: ReadonlySet<string> = new Set(
  EU_BLOCKS.map((b) => b.name),
);
/** The blocks the generic body draws, by name. */
export const GENERIC_BLOCK_NAMES: ReadonlySet<string> = new Set(
  GENERIC_BLOCKS.map((b) => b.name),
);
export const INTERNAL_CATALOG: LayoutCatalog = Object.freeze({
  blocks_api: "aac.contract-report-blocks/internal-1",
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
    ...OUTCOMES_BLOCKS,
    ...EU_BLOCKS,
    ...GENERIC_BLOCKS,
    {
      name: "totals.caveats",
      levels: ["L0"],
      views: [],
      frames: ["eu-ai-act"],
      single: true,
      homes: false,
      parameters: {},
      requires: [],
      satisfies: [],
    },
  ],
});

/** A placed block of a checked layout. */
export interface LayoutBlock {
  /** The JSON pointer of the entry. */
  readonly pointer: string;
  readonly name: string;
  readonly when: string;
  /** "" for a view. */
  readonly level: string;
  /** "" for a level. */
  readonly view: string;
  readonly params: Readonly<Record<string, unknown>>;
}

/** A document that passed the checker. */
export interface Layout {
  readonly id: string;
  readonly blocksApi: string;
  readonly frame: string;
  readonly blocks: readonly LayoutBlock[];
  /** Over the document's exact UTF-8 bytes. */
  readonly sha256: string;
}

export interface LayoutOptions {
  /** True for a document the viewer ships: only it may use the reserved `aac.` prefix. */
  readonly shipped?: boolean;
}

/** What the checker reads of a Result at render time. */
export interface LayoutContext {
  readonly caseSet: boolean;
}

/** The lowercase hex SHA-256 of a document's exact bytes, as distributed and never re-serialized. */
export function layoutSha256(text: string): string {
  return sha256Hex(text);
}

// ---------------------------------------------------------------------------
// An ordered JSON reader: a duplicate member and a member's place in the
// document are both part of what the checker answers for, which JSON.parse
// cannot give.
// ---------------------------------------------------------------------------

type JNode =
  | { kind: "o"; members: { name: string; val: JNode }[] }
  | { kind: "a"; items: JNode[] }
  | { kind: "s"; str: string }
  | { kind: "n"; raw: string }
  | { kind: "b"; raw: string }
  | { kind: "z"; raw: string };

const MAX_DEPTH = 32;
const NUMBER = /^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$/u;

class JReader {
  pos = 0;
  constructor(readonly s: string) {}
  space(): void {
    while (this.pos < this.s.length && " \t\n\r".includes(this.s[this.pos]!))
      this.pos++;
  }
  value(depth: number): JNode | undefined {
    if (depth > MAX_DEPTH) return undefined;
    this.space();
    if (this.pos >= this.s.length) return undefined;
    const c = this.s[this.pos]!;
    if (c === "{") {
      this.pos++;
      const n: JNode = { kind: "o", members: [] };
      this.space();
      if (this.s[this.pos] === "}") {
        this.pos++;
        return n;
      }
      for (;;) {
        this.space();
        if (this.s[this.pos] !== '"') return undefined;
        const name = this.str();
        if (name === undefined) return undefined;
        this.space();
        if (this.s[this.pos] !== ":") return undefined;
        this.pos++;
        const val = this.value(depth + 1);
        if (val === undefined) return undefined;
        n.members.push({ name, val });
        this.space();
        const d = this.s[this.pos];
        if (d === ",") {
          this.pos++;
          continue;
        }
        if (d === "}") {
          this.pos++;
          return n;
        }
        return undefined;
      }
    }
    if (c === "[") {
      this.pos++;
      const n: JNode = { kind: "a", items: [] };
      this.space();
      if (this.s[this.pos] === "]") {
        this.pos++;
        return n;
      }
      for (;;) {
        const val = this.value(depth + 1);
        if (val === undefined) return undefined;
        n.items.push(val);
        this.space();
        const d = this.s[this.pos];
        if (d === ",") {
          this.pos++;
          continue;
        }
        if (d === "]") {
          this.pos++;
          return n;
        }
        return undefined;
      }
    }
    if (c === '"') {
      const str = this.str();
      return str === undefined ? undefined : { kind: "s", str };
    }
    for (const [word, kind] of [
      ["true", "b"],
      ["false", "b"],
      ["null", "z"],
    ] as const)
      if (this.s.startsWith(word, this.pos)) {
        this.pos += word.length;
        return { kind, raw: word };
      }
    if (c === "-" || (c >= "0" && c <= "9")) {
      const start = this.pos;
      while (
        this.pos < this.s.length &&
        "+-.eE0123456789".includes(this.s[this.pos]!)
      )
        this.pos++;
      const raw = this.s.slice(start, this.pos);
      return NUMBER.test(raw) ? { kind: "n", raw } : undefined;
    }
    return undefined;
  }
  str(): string | undefined {
    const start = this.pos;
    this.pos++;
    while (this.pos < this.s.length) {
      const c = this.s[this.pos]!;
      if (c === '"') {
        this.pos++;
        try {
          // A lone surrogate escape decodes to U+FFFD, as Go's json does, so
          // two such keys are the one duplicate member in both checkers.
          return (JSON.parse(this.s.slice(start, this.pos)) as string).replace(
            /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/gu,
            "\ufffd",
          );
        } catch {
          return undefined;
        }
      }
      if (c === "\\") this.pos += 2;
      else if (c < " ") return undefined;
      else this.pos++;
    }
    return undefined;
  }
}

function parseDocument(text: string): JNode | undefined {
  const r = new JReader(text);
  const n = r.value(0);
  if (n === undefined) return undefined;
  r.space();
  return r.pos === text.length ? n : undefined;
}

const token = (s: string): string =>
  s.replace(/~/gu, "~0").replace(/\//gu, "~1");

function get(n: JNode & { kind: "o" }, name: string): JNode | undefined {
  return n.members.find((m) => m.name === name)?.val;
}

function firstDuplicate(n: JNode, pointer: string): string | undefined {
  if (n.kind === "o") {
    const seen = new Set<string>();
    for (const m of n.members) {
      const p = `${pointer}/${token(m.name)}`;
      if (seen.has(m.name)) return p;
      seen.add(m.name);
      const q = firstDuplicate(m.val, p);
      if (q !== undefined) return q;
    }
  } else if (n.kind === "a") {
    for (const [i, it] of n.items.entries()) {
      const q = firstDuplicate(it, `${pointer}/${i}`);
      if (q !== undefined) return q;
    }
  }
  return undefined;
}

// ---------------------------------------------------------------------------
// The checker
// ---------------------------------------------------------------------------

const LAYOUT_ID = /^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)*\/v[1-9][0-9]*$/u;

const refuse = (
  code: LayoutRefusalCode,
  pointer: string,
): { refusal: LayoutRefusal } => ({ refusal: { code, pointer } });

/** The first member of `n`, in document order, that `allowed` rejects. */
function unknownMember(
  n: JNode & { kind: "o" },
  pointer: string,
  allowed: (name: string) => boolean,
): { refusal: LayoutRefusal } | undefined {
  for (const m of n.members)
    if (!allowed(m.name))
      return refuse("layout-unsupported-member", `${pointer}/${token(m.name)}`);
  return undefined;
}

function paramOk(spec: ParamSpec, v: JNode): boolean {
  switch (spec.type) {
    case "enum":
      return v.kind === "s" && (spec.values ?? []).includes(v.str);
    case "enum-list": {
      if (v.kind !== "a" || v.items.length === 0) return false;
      const seen = new Set<string>();
      for (const it of v.items) {
        if (
          it.kind !== "s" ||
          !(spec.values ?? []).includes(it.str) ||
          seen.has(it.str)
        )
          return false;
        seen.add(it.str);
      }
      return true;
    }
    case "bool":
      return v.kind === "b";
    case "int": {
      if (v.kind !== "n" || /[.eE]/u.test(v.raw)) return false;
      const digits = v.raw.replace(/^-/u, "");
      if (digits.length > 9) return false;
      const n = Number(v.raw);
      return (
        (spec.min === undefined || n >= spec.min) &&
        (spec.max === undefined || n <= spec.max)
      );
    }
  }
}

function valueOf(n: JNode): unknown {
  switch (n.kind) {
    case "s":
      return n.str;
    case "a":
      return n.items.map(valueOf);
    case "o":
      return Object.fromEntries(n.members.map((m) => [m.name, valueOf(m.val)]));
    case "n":
      return Number(n.raw);
    case "b":
      return n.raw === "true";
    case "z":
      return null;
  }
}

/**
 * Check the text of a layout document against a catalog. Returns the first
 * refusal in the fixed order of the design note: the reader (not JSON, then a
 * duplicate member), the document's own members, its id, its `blocks_api`
 * and frame, each level and view in order (a block entry's block, members,
 * `when`, parameters, placement, `L0open`, repetition), then the composition
 * checks (requirements, a home for every claim, the disclosures every Result
 * triggers).
 */
export function checkLayout(
  text: string,
  catalog: LayoutCatalog,
  options: LayoutOptions = {},
): { layout: Layout } | { refusal: LayoutRefusal } {
  const root = parseDocument(text);
  if (root === undefined || root.kind !== "o")
    return refuse("layout-not-json", "");
  const dup = firstDuplicate(root, "");
  if (dup !== undefined) return refuse("layout-duplicate-member", dup);
  const topNames = [
    "layout_version",
    "id",
    "blocks_api",
    "frame",
    "levels",
    "views",
  ];
  const unknown = unknownMember(root, "", (s) => topNames.includes(s));
  if (unknown !== undefined) return unknown;
  const str = (name: string): string | { refusal: LayoutRefusal } => {
    const v = get(root, name);
    return v?.kind === "s" ? v.str : refuse("layout-bad-shape", `/${name}`);
  };
  const version = str("layout_version");
  if (typeof version !== "string") return version;
  if (version !== LAYOUT_VERSION)
    return refuse("layout-bad-shape", "/layout_version");
  const id = str("id");
  if (typeof id !== "string") return id;
  const api = str("blocks_api");
  if (typeof api !== "string") return api;
  const frame = str("frame");
  if (typeof frame !== "string") return frame;
  if (!LAYOUT_ID.test(id)) return refuse("layout-bad-id", "/id");
  if (id.startsWith("aac.") && options.shipped !== true)
    return refuse("layout-reserved-id", "/id");
  if (api !== catalog.blocks_api)
    return refuse("layout-blocks-api", "/blocks_api");
  if (!catalog.frames.includes(frame))
    return refuse("layout-bad-shape", "/frame");
  const levels = get(root, "levels");
  if (levels === undefined || levels.kind !== "o")
    return refuse("layout-bad-shape", "/levels");
  const badLevel = unknownMember(levels, "/levels", (s) =>
    (LAYOUT_LEVELS as readonly string[]).includes(s),
  );
  if (badLevel !== undefined) return badLevel;
  const views = get(root, "views");
  if (views !== undefined) {
    if (views.kind !== "o") return refuse("layout-bad-shape", "/views");
    const badView = unknownMember(views, "/views", (s) =>
      (LAYOUT_VIEWS as readonly string[]).includes(s),
    );
    if (badView !== undefined) return badView;
  }
  const blocks: LayoutBlock[] = [];
  const placed = new Set<string>();
  const entry = (
    n: JNode,
    pointer: string,
    level: string,
    view: string,
  ): { refusal: LayoutRefusal } | undefined => {
    if (n.kind !== "o") return refuse("layout-bad-shape", pointer);
    const name = get(n, "block");
    if (name === undefined || name.kind !== "s")
      return refuse("layout-bad-shape", `${pointer}/block`);
    const spec = catalog.blocks.find((b) => b.name === name.str);
    if (spec === undefined)
      return refuse("layout-unknown-block", `${pointer}/block`);
    const bad = unknownMember(
      n,
      pointer,
      (s) => s === "block" || s === "when" || Object.hasOwn(spec.parameters, s),
    );
    if (bad !== undefined) return bad;
    let when = "";
    const w = get(n, "when");
    if (w !== undefined) {
      if (w.kind !== "s" || !catalog.when.includes(w.str))
        return refuse("layout-bad-parameter", `${pointer}/when`);
      when = w.str;
    }
    const params: Record<string, unknown> = {};
    for (const m of n.members) {
      if (m.name === "block" || m.name === "when") continue;
      if (!paramOk(spec.parameters[m.name]!, m.val))
        return refuse("layout-bad-parameter", `${pointer}/${token(m.name)}`);
      params[m.name] = valueOf(m.val);
    }
    if (level !== "") {
      if (level === "L0open" && !spec.levels.includes("L0open"))
        return refuse("layout-l0open", pointer);
      if (!spec.levels.includes(level))
        return refuse("layout-misplaced-block", pointer);
    } else if (!spec.views.includes(view))
      return refuse("layout-misplaced-block", pointer);
    if (spec.frames.length > 0 && !spec.frames.includes(frame))
      return refuse("layout-misplaced-block", pointer);
    if (spec.single && placed.has(spec.name))
      return refuse("layout-repeated-block", pointer);
    placed.add(spec.name);
    blocks.push({ pointer, name: spec.name, when, level, view, params });
    return undefined;
  };
  for (const level of LAYOUT_LEVELS) {
    const list = get(levels, level);
    if (list === undefined) continue;
    const base = `/levels/${level}`;
    if (list.kind !== "a") return refuse("layout-bad-shape", base);
    if (level === "L0open" && list.items.length > 1)
      return refuse("layout-l0open", `${base}/1`);
    for (const [i, it] of list.items.entries()) {
      const r = entry(it, `${base}/${i}`, level, "");
      if (r !== undefined) return r;
    }
  }
  if (views !== undefined)
    for (const view of LAYOUT_VIEWS) {
      const v = get(views, view);
      if (v === undefined) continue;
      const r = entry(v, `/views/${view}`, "", view);
      if (r !== undefined) return r;
    }
  const layout: Layout = {
    id,
    blocksApi: api,
    frame,
    blocks,
    sha256: layoutSha256(text),
  };
  for (const caseSet of [true, false]) {
    const refusal = layoutComposition(layout, catalog, { caseSet });
    if (refusal !== undefined) return { refusal };
  }
  return { layout };
}

/** The blocks of a checked layout that draw for this Result: those with no `when`, or one this context meets. */
export function activeBlocks(
  layout: Layout,
  ctx: LayoutContext,
): readonly LayoutBlock[] {
  return layout.blocks.filter(
    (b) =>
      b.when === "" || (b.when === "case_set" ? ctx.caseSet : !ctx.caseSet),
  );
}

/** Whether a placed block is the card home of the All view (its catalog entry's `homes`). */
export function homesCards(block: LayoutBlock): boolean {
  return (
    block.level === "L1" &&
    INTERNAL_CATALOG.blocks.find((b) => b.name === block.name)?.homes === true
  );
}

/**
 * The composition checks again at render time, against the blocks active for
 * this Result and the disclosure obligations it triggers: a dependency
 * present in the document but switched off by `when` does not count.
 */
export function checkLayoutForResult(
  layout: Layout,
  catalog: LayoutCatalog,
  ctx: LayoutContext,
  triggered?: readonly string[],
): LayoutRefusal | undefined {
  return layoutComposition(layout, catalog, ctx, triggered);
}

function layoutComposition(
  layout: Layout,
  catalog: LayoutCatalog,
  ctx: LayoutContext,
  triggered?: readonly string[],
): LayoutRefusal | undefined {
  const active = activeBlocks(layout, ctx);
  const spec = (name: string): BlockSpec =>
    catalog.blocks.find((b) => b.name === name)!;
  // A block's dependency is a block in the same level.
  for (const b of active)
    for (const need of spec(b.name).requires)
      if (!active.some((o) => o.level === b.level && o.name === need))
        return { code: "layout-missing-requirement", pointer: b.pointer };
  if (!active.some((b) => b.level === "L1" && spec(b.name).homes))
    return { code: "layout-no-home", pointer: "/levels/L1" };
  for (const ob of triggered ?? catalog.always)
    if (
      !catalog.frame_satisfies.includes(ob) &&
      !active.some((b) => spec(b.name).satisfies.includes(ob))
    )
      return {
        code: "layout-missing-disclosure",
        pointer: "/levels",
        obligation: ob,
      };
  return undefined;
}
