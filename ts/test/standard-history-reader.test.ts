// The TS standard_history card check against the shared vectors:
// vectors/standard-history-v0/ (every card, /1 to /5, the same cases the
// Python and Go references run) and vectors/standard-history-reader/ (input
// handling: unknown tokens, the nesting limit, malformed inputs). Each case
// is run twice, once from JSON.parse values and once from decodeStrictJson
// values, which keep a number's spelling.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import * as browserEntry from "../src/browser.js";
import * as entry from "../src/index.js";
import {
  JsonNumber,
  decodeStrictJson,
  checkStandardHistoryCard,
  isStandardHistoryCard,
  standardHistoryDealCounted,
  standardHistoryDealReadable,
  StandardHistoryInputError,
  STANDARD_HISTORY_PROPERTIES,
  type StandardHistoryCheckInputs,
  type StandardHistoryProperties,
} from "../src/index.js";

const ROOT = resolve(process.cwd(), "..", "vectors");
const SH = resolve(ROOT, "standard-history-v0");
const READER = resolve(ROOT, "standard-history-reader");
const FILES = [
  "vectors.json",
  "vectors-2.json",
  "vectors-3.json",
  "vectors-4.json",
  "vectors-5.json",
  "vectors-6.json",
];

interface Case {
  readonly id: string;
  readonly inputs: Record<string, unknown>;
  readonly expected: {
    readonly properties?: Record<string, string>;
    readonly standard?: boolean;
    readonly fails?: readonly string[];
    readonly error?: boolean;
  };
}

/** The cases of a vector file, read both ways. */
function load(path: string): { plain: Case[]; strict: Case[] } {
  const bytes = readFileSync(path);
  const plain = (JSON.parse(bytes.toString("utf8")) as { cases: Case[] }).cases;
  const strict = (decodeStrictJson(bytes) as unknown as { cases: Case[] })
    .cases;
  return { plain, strict };
}

function inputsOf(c: Case): StandardHistoryCheckInputs {
  const i = c.inputs;
  const has = (k: string): boolean =>
    Object.prototype.hasOwnProperty.call(i, k);
  return {
    ...(has("derivation") ? { derivation: i.derivation as string } : {}),
    ...(has("policy") ? { policy: i.policy } : {}),
    ...(has("as_of") ? { asOf: i.as_of } : {}),
    ...(has("deals") ? { deals: i.deals } : {}),
  };
}

/**
 * The case's card. A nesting case gives it as JSON text (`card_text`), so the
 * vector file stays within the limit; a strict decode refuses one past it, and
 * `JSON.parse` then reads it as the plain value the check finds too deep.
 */
function cardOf(c: Case, strict: boolean): unknown {
  const text = c.inputs.card_text;
  if (typeof text !== "string") return c.inputs.card;
  if (!strict) return JSON.parse(text);
  try {
    return decodeStrictJson(text);
  } catch {
    return JSON.parse(text);
  }
}

function run(c: Case, strict = false): StandardHistoryProperties {
  return checkStandardHistoryCard(cardOf(c, strict), inputsOf(c));
}

function expectCase(c: Case, strict = false): void {
  if (c.expected.error === true) {
    expect(() => run(c, strict), c.id).toThrow(StandardHistoryInputError);
    return;
  }
  const got = run(c, strict);
  expect(Object.keys(got), c.id).toEqual([...STANDARD_HISTORY_PROPERTIES]);
  expect(got, c.id).toEqual(c.expected.properties);
  expect(isStandardHistoryCard(got), c.id).toBe(c.expected.standard);
  expect(
    STANDARD_HISTORY_PROPERTIES.filter((k) => got[k] === "FAIL"),
    c.id,
  ).toEqual(c.expected.fails);
}

describe("vectors/standard-history-v0", () => {
  let total = 0;
  for (const file of FILES) {
    const { plain, strict } = load(resolve(SH, file));
    total += plain.length;
    it(`${file}: every case from JSON.parse values (${plain.length})`, () => {
      for (const c of plain) expectCase(c);
    });
    it(`${file}: every case from decodeStrictJson values`, () => {
      for (const c of strict) expectCase(c, true);
    });
  }
  // The set's manifest records each file's case count (the generator writes
  // it, and check_vector_index.py checks VECTORS.md against it): every
  // file it names is run, and every case of them.
  it("covers every case the set's manifest counts", () => {
    const manifest = JSON.parse(
      readFileSync(resolve(SH, "manifest.json"), "utf8"),
    ) as { files: { path: string; count: number | null }[] };
    const sets = manifest.files.filter((f) => f.count !== null);
    expect(sets.map((f) => f.path).sort()).toEqual([...FILES].sort());
    expect(total).toBe(sets.reduce((n, f) => n + (f.count ?? 0), 0));
  });
});

describe("vectors/standard-history-reader", () => {
  const { plain, strict } = load(resolve(READER, "vectors.json"));
  it(`every case from JSON.parse values (${plain.length})`, () => {
    for (const c of plain) {
      // A spelling case is only decidable with the spelling kept.
      if (c.id === "deal-asset-scale-spelled-2.0") continue;
      expectCase(c);
    }
  });
  it("every case from decodeStrictJson values", () => {
    for (const c of strict) expectCase(c, true);
  });
  it("covers every token, refusals and reports", () => {
    const tokens = new Set(plain.map((c) => c.inputs.derivation));
    for (const t of [
      "standard_history/1",
      "standard_history/2",
      "standard_history/3",
      "standard_history/4",
      "standard_history/5",
      "standard_history/6",
    ])
      expect(tokens.has(t), t).toBe(true);
    expect(plain.some((c) => c.expected.error === true)).toBe(true);
    expect(plain.some((c) => c.expected.error !== true)).toBe(true);
  });
});

/** A check that disagrees with the reference in one way must disagree with a vector. */
describe("defective checks disagree with the vectors", () => {
  const cases = FILES.flatMap((f) => load(resolve(SH, f)).plain);
  const disagrees = (
    check: (c: Case) => StandardHistoryProperties | "error",
  ): boolean =>
    cases.some((c) => {
      let got: StandardHistoryProperties | "error";
      try {
        got = check(c);
      } catch {
        got = "error";
      }
      return JSON.stringify(got) !== JSON.stringify(c.expected.properties);
    });

  it("one that recomputes over the policy's window instead of the card's", () => {
    // The viewer's former copy did this: the policy window replaces the card's.
    expect(
      disagrees((c) => {
        const policy = c.inputs.policy as { window?: unknown } | undefined;
        const card = c.inputs.card as Record<string, unknown>;
        const swapped =
          policy?.window !== undefined &&
          card !== null &&
          typeof card === "object"
            ? { ...card, window: policy.window }
            : card;
        const p = checkStandardHistoryCard(swapped, inputsOf(c));
        const own = checkStandardHistoryCard(card, inputsOf(c));
        return { ...own, counts_recompute: p.counts_recompute };
      }),
    ).toBe(true);
  });

  it("one that refuses standard_history/5", () => {
    expect(
      disagrees((c) => {
        if (inputsOf(c).derivation === "standard_history/5") return "error";
        return run(c);
      }),
    ).toBe(true);
  });
});

describe("the package entries", () => {
  it("export the check from the Node and the browser entry", () => {
    for (const e of [entry, browserEntry] as Record<string, unknown>[])
      for (const name of [
        "checkStandardHistoryCard",
        "isStandardHistoryCard",
        "standardHistoryDealCounted",
        "standardHistoryDealReadable",
      ])
        expect(typeof e[name], name).toBe("function");
  });
});

describe("number spelling in deal entries", () => {
  const base = load(resolve(SH, "vectors-2.json")).plain.find(
    (c) => c.id === "unpriced-counted",
  )!;
  const priced = (base.inputs.deals as Record<string, unknown>[]).findIndex(
    (d) => "amount" in d,
  );
  const withScale = (scale: unknown): unknown[] =>
    (base.inputs.deals as Record<string, unknown>[]).map((d, i) =>
      i === priced
        ? { ...d, amount: { ...(d.amount as object), assetScale: scale } }
        : d,
    );

  it("assetScale spelled 2 recomputes; spelled 2.0 is an input error, as in Python and Go", () => {
    const inputs = inputsOf(base);
    expect(
      checkStandardHistoryCard(base.inputs.card, {
        ...inputs,
        deals: withScale(new JsonNumber("2")),
      }).counts_recompute,
    ).toBe("PASS");
    expect(() =>
      checkStandardHistoryCard(base.inputs.card, {
        ...inputs,
        deals: withScale(new JsonNumber("2.0")),
      }),
    ).toThrow(StandardHistoryInputError);
  });

  it("a plain 2.0 cannot be told from 2 (JSON.parse drops the spelling)", () => {
    expect(
      checkStandardHistoryCard(base.inputs.card, {
        ...inputsOf(base),
        deals: withScale(JSON.parse("2.0")),
      }).counts_recompute,
    ).toBe("PASS");
  });

  it("a policy window of 3.0 months is the window of 3", () => {
    const inputs = inputsOf(base);
    const policy = inputs.policy as Record<string, unknown>;
    expect(
      checkStandardHistoryCard(base.inputs.card, {
        ...inputs,
        policy: { ...policy, window: { months: new JsonNumber("3.0") } },
      }).window_from_policy,
    ).toBe("PASS");
  });
});

describe("the per-deal rules", () => {
  const v1 = load(resolve(SH, "vectors.json")).plain;
  const v5 = load(resolve(SH, "vectors-5.json")).plain;
  const anchorTime = (c: Case): string =>
    (c.inputs.as_of as { anchor_time: string }).anchor_time;
  const dealsOf = (c: Case): Record<string, unknown>[] =>
    c.inputs.deals as Record<string, unknown>[];

  it("count exactly the in_window.counted deals of every standard card that carries its deals", () => {
    let checked = 0;
    for (const c of FILES.flatMap((f) => load(resolve(SH, f)).plain)) {
      if (!c.expected.standard || !Array.isArray(c.inputs.deals)) continue;
      if (c.expected.properties?.counts_recompute !== "PASS") continue;
      const card = c.inputs.card as {
        window: unknown;
        in_window: { counted: number };
      };
      const derivation = inputsOf(c).derivation ?? "standard_history/1";
      const n = dealsOf(c).filter((d) =>
        standardHistoryDealCounted(d, derivation, card.window, anchorTime(c)),
      ).length;
      expect(n, c.id).toBe(card.in_window.counted);
      checked += 1;
    }
    expect(checked).toBeGreaterThan(10);
  });

  it("count a shop purchase under /5 and not under /4", () => {
    const c = v5.find(
      (x) =>
        x.expected.standard &&
        Array.isArray(x.inputs.deals) &&
        dealsOf(x).some((d) => d.counterparty_class === "shop_preauth"),
    )!;
    const shop = dealsOf(c).find(
      (d) => d.counterparty_class === "shop_preauth",
    )!;
    const window = (c.inputs.card as { window: unknown }).window;
    expect(
      standardHistoryDealCounted(
        shop,
        "standard_history/5",
        window,
        anchorTime(c),
      ),
    ).toBe(true);
    expect(
      standardHistoryDealCounted(
        shop,
        "standard_history/4",
        window,
        anchorTime(c),
      ),
    ).toBe(false);
  });

  it("read a /1 entry and refuse one without an amount, which only /2 on may leave out", () => {
    const c = v1.find((x) => Array.isArray(x.inputs.deals))!;
    const deal = dealsOf(c)[0]!;
    expect(standardHistoryDealReadable(deal, "standard_history/1")).toBe(true);
    const { amount: _amount, ...unpriced } = deal;
    expect(standardHistoryDealReadable(unpriced, "standard_history/1")).toBe(
      false,
    );
    expect(standardHistoryDealReadable(unpriced, "standard_history/2")).toBe(
      true,
    );
    expect(standardHistoryDealReadable(null, "standard_history/2")).toBe(false);
    expect(() =>
      standardHistoryDealReadable(deal, "standard_history/7"),
    ).toThrow(StandardHistoryInputError);
  });

  it("refuse a malformed window or anchor time", () => {
    const c = v1.find((x) => Array.isArray(x.inputs.deals))!;
    const deal = dealsOf(c)[0]!;
    expect(() =>
      standardHistoryDealCounted(
        deal,
        "standard_history/1",
        { months: 0 },
        anchorTime(c),
      ),
    ).toThrow(StandardHistoryInputError);
    expect(() =>
      standardHistoryDealCounted(
        deal,
        "standard_history/1",
        { all: true },
        "2026-02-30T00:00:00Z",
      ),
    ).toThrow(StandardHistoryInputError);
  });
});

describe("review round 1 cases", () => {
  const v1 = load(resolve(SH, "vectors.json"));
  const v2 = load(resolve(SH, "vectors-2.json"));
  const text = JSON.stringify(
    v1.plain.find((c) => c.id === "person-3-months")!.inputs.card,
  );

  it("orders decades past 2^53 exactly, as Python's integers do", () => {
    // Python: card_form PASS, counts_integral FAIL; then FAIL for the swapped order.
    const big = (first: string, second: string): unknown =>
      decodeStrictJson(
        text
          .replace('"decade":1,', `"decade":${first},`)
          .replace('"decade":2,', `"decade":${second},`),
      );
    const inOrder = checkStandardHistoryCard(
      big("9007199254740992", "9007199254740993"),
    );
    expect([inOrder.card_form, inOrder.counts_integral]).toEqual([
      "PASS",
      "FAIL",
    ]);
    const swapped = checkStandardHistoryCard(
      big("9007199254740993", "9007199254740992"),
    );
    expect([swapped.card_form, swapped.counts_integral]).toEqual([
      "FAIL",
      "FAIL",
    ]);
  });

  it("orders an integer decade past the float range below an infinite one, as Python does", () => {
    const big = "1" + "0".repeat(400);
    const card = (first: string, second: string): unknown =>
      decodeStrictJson(
        text
          .replace('"decade":1,', `"decade":${first},`)
          .replace('"decade":2,', `"decade":${second},`),
      );
    const inOrder = checkStandardHistoryCard(card(big, "1e400"));
    expect([inOrder.card_form, inOrder.counts_integral]).toEqual([
      "PASS",
      "FAIL",
    ]);
    const swapped = checkStandardHistoryCard(card("1e400", big));
    expect([swapped.card_form, swapped.counts_integral]).toEqual([
      "FAIL",
      "FAIL",
    ]);
  });

  it("keeps its constants frozen and its own copies", () => {
    expect(() =>
      (STANDARD_HISTORY_PROPERTIES as unknown as string[]).pop(),
    ).toThrow(TypeError);
    expect(Object.isFrozen(entry.STANDARD_HISTORY_DERIVATIONS)).toBe(true);
    expect(Object.keys(checkStandardHistoryCard(null))).toHaveLength(6);
  });

  it("checks a card shown with no request under the token the host accepts", () => {
    const c = v2.plain.find((x) => x.id === "unpriced-counted")!;
    const card = c.inputs.card as { derivation: string };
    const own = checkStandardHistoryCard(card, { derivation: card.derivation });
    expect([own.card_form, own.counts_integral, own.denominator]).toEqual([
      "PASS",
      "PASS",
      "PASS",
    ]);
    expect(checkStandardHistoryCard(card).card_form).toBe("FAIL");
  });
});
