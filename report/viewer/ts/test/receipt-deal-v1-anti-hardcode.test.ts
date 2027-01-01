// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The anti-hardcode test of the receipt view-model note's section 5
 * (docs/design/receipt-view-model.md; capsule-viewer#488), for the x-deal-v1
 * receipt: on every deal fixture, in every carrier, each visible text node of
 * the receipt module's region is a wording-pack string or a value read from
 * the copy, and each value resolves (helpers/receipt-anti-hardcode.ts says
 * how). Since PR 3 of the note (#489) no node is left out (EXCLUDED).
 */
import { bundleDigest } from "@action-state-group/agent-action-capsule";
import { readFileSync, readdirSync } from "node:fs";
import { resolve as resolvePath } from "node:path";
import { describe, expect, it } from "vitest";
import { check, core, type Inputs } from "./helpers/receipt-anti-hardcode.js";
import { renderReceipt } from "../src/receipt.js";
import {
  CARRIERS,
  FIXTURES,
  type Obj,
  drawn,
  moduleRegions,
  type Fixture,
  type Carrier,
  read,
} from "./helpers/receipt-deal-v1-pages.js";

/** The page, its regions and what the check reads besides it. */
export async function page(
  fixture: Fixture,
  carrier: Carrier,
  bundle: Obj = fixture.bundle(),
): Promise<{ regions: HTMLElement[]; inputs: Inputs }> {
  const { root, contexts } = await drawn(fixture, carrier, bundle);
  const context = contexts[contexts.length - 1] ?? {};
  const extensions = ((context["verification"] as Obj | undefined)?.[
    "extensions"
  ] ?? []) as Obj[];
  // The x-deal-v1 entry the page added for the receipt module (withVerifierReport).
  const entry =
    extensions.find(
      (e) =>
        e["kind"] === "x-deal-v1" &&
        e["report"] === "standalone" &&
        e["integrityCovered"] === true,
    ) ?? {};
  const options = fixture.options ? fixture.options() : {};
  return {
    regions: moduleRegions(root),
    inputs: {
      bundle,
      report: fixture.report(),
      given: {
        ...(options["verifyCommand"] === undefined
          ? {}
          : { verify_command: options["verifyCommand"] }),
        ...(options["dealOffer"] === undefined
          ? {}
          : { deal_offer: options["dealOffer"] }),
      },
      entry,
      digest: await bundleDigest(bundle as never),
      countersignatures: (context["countersignatures"] ?? []) as unknown[],
      memberships: ((context["completeness"] as Obj | undefined)?.[
        "memberships"
      ] ?? {}) as Obj,
    },
  };
}

describe("every word on an x-deal-v1 receipt is the pack's or the copy's (note section 5)", () => {
  for (const fixture of FIXTURES) {
    for (const carrier of CARRIERS) {
      it(`${fixture.name}, ${carrier ?? "own page"}`, async () => {
        const { regions, inputs } = await page(fixture, carrier);
        expect(regions).toHaveLength(3);
        const problems = regions.flatMap((r) => check(r, inputs));
        expect(problems).toEqual([]);
      });
    }
  }
});

// ---- the check itself fails where it should (section 5's negative test) ----

const ruled = FIXTURES.find((f) => f.name === "ruled-dispute")!;
async function ruledPage(): Promise<{
  regions: HTMLElement[];
  inputs: Inputs;
}> {
  const p = await page(ruled, null);
  expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
  return p;
}
const problemsOf = (p: { regions: HTMLElement[]; inputs: Inputs }) =>
  p.regions.flatMap((r) => check(r, p.inputs)).map((x) => x.what);

describe("the anti-hardcode check refuses text that is not the pack's or the copy's", () => {
  it("a node moved into Technical details that lost its source mark (#693)", async () => {
    for (const selector of [
      "[data-core-slot] summary [data-td-cell=name] [data-src]",
      "[data-core-slot] details[data-td-term] .td-rb [data-src]",
      "[data-core-slot] h3.td-h > [data-src]",
      "[data-core-slot] .td-foot dt > [data-src]",
    ]) {
      const p = await ruledPage();
      const node = p.regions
        .map((r) => r.querySelector(selector))
        .find((n) => n !== null)!;
      node.removeAttribute("data-src");
      expect(problemsOf(p).length, selector).toBeGreaterThan(0);
    }
  });

  it("a value hardcoded in place of the one its source holds", async () => {
    const p = await ruledPage();
    // The amount tile's amount, still marked with its source, but its text fixed.
    const amount = p.regions[0]!.querySelector(
      '[data-tile="amount"] .cv-rcpt-card__value [data-ptr]',
    )!;
    amount.textContent = "1,000 msat ";
    expect(problemsOf(p).join("\n")).toMatch(/amount of record:.* gives/);
  });
  it("a pack line replaced by its own text, unmarked, beside lines that still resolve", async () => {
    // The top line drawn as a fixed string while the checkers' line (the
    // status card says the ruling, #538) still reads the agreement's state
    // from the report.
    const p = await ruledPage();
    const node = p.regions[0]!.querySelector("[data-top-line] [data-key]")!;
    node.replaceWith(document.createTextNode(node.textContent ?? ""));
    expect(problemsOf(p).join("\n")).toMatch(
      /unmarked text "Ruled: Delivery not met"/,
    );
  });
  it("a pack literal copied into the page under a forged key", async () => {
    const p = await ruledPage();
    const forged = document.createElement("span");
    forged.setAttribute("data-src", "pack");
    forged.setAttribute("data-key", "deal.surface.title.buyer");
    forged.textContent = "Order receipt!";
    p.regions[0]!.querySelector("[data-receipt-title]")!.replaceChildren(
      forged,
    );
    expect(problemsOf(p)).toContain(
      'deal.surface.title.buyer: part 0 is not the template\'s text "Order receipt"',
    );
  });
  it("a source that names another value than the one shown", async () => {
    const p = await ruledPage();
    // The sealed-records table is in Technical details now (#713 step 6), a region of its own.
    const id = p.regions
      .map((r) => r.querySelector("[data-inventory-record] [data-ptr]"))
      .find((n) => n !== null)!;
    id.setAttribute(
      "data-ptr",
      id
        .getAttribute("data-ptr")!
        .replace("/record/capsule_id", "/record/action_id"),
    );
    expect(problemsOf(p).join("\n")).toMatch(/record:.*action_id gives/);
  });
  it("a placeholder filled with text that names no source", async () => {
    const p = await ruledPage();
    const ph = p.regions[0]!.querySelector("[data-ph]")!;
    ph.removeAttribute("data-src");
    expect(problemsOf(p).join("\n")).toMatch(/has no source/);
  });
  it("a token whose source holds another value", async () => {
    const p = await ruledPage();
    const token = p.regions
      .map(
        (r) =>
          r.querySelector('[data-key^="deal.status."][data-ptr]') ??
          r.querySelector('[data-key^="deal.state."][data-ptr]'),
      )
      .find((n) => n !== null)!;
    token.setAttribute(
      "data-key",
      token.getAttribute("data-key")!.replace(/\.[a-z_]+$/, ".settled"),
    );
    expect(problemsOf(p).length).toBeGreaterThan(0);
  });
});

describe("the page's words are read from the pack as it is now, not copied from it (pack perturbation)", () => {
  it("every pack node follows a pack whose literal text changed", async () => {
    const words = core.WORDS;
    const saved = { ...words };
    try {
      // Each template's literal text changes; its placeholders stay.
      for (const k of Object.keys(words)) words[k] = `${words[k]}⁣`;
      for (const carrier of CARRIERS) {
        const p = await page(ruled, carrier);
        expect(p.regions).toHaveLength(3);
        expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
        // And the text did change: the drawer read the pack, it held no copy of it.
        expect(
          p.regions[0]!.querySelector("[data-receipt-title]")!.textContent,
        ).toMatch(/⁣$/);
      }
    } finally {
      for (const k of Object.keys(words)) words[k] = saved[k]!;
    }
  });
});

describe("the formatters a value's text comes from", () => {
  const f = core.FORMATS;
  it("no_account: account-shaped numbers inside text, never a date", () => {
    expect(
      f["no_account"]!("pay to DE89 3700 0400 4400 5432 19 by 2027-01-07"),
    ).toBe("pay to ending 3219 by 2027-01-07");
    expect(f["no_account"]!("123456789012")).toBe("ending 9012");
    expect(f["account_ending"]!("Jane Doe")).toBe("Jane Doe");
    expect(f["account_ending"]!("GB82 WEST 1234 5698 7654 32 GBP")).toBe(
      "ending 5432 GBP",
    );
    expect(f["no_account"]!("Sort code 12-34-56, account 12345678")).toBe(
      "Sort code ending 3456, account ending 5678",
    );
    expect(f["account_ending"]!("123.456.789")).toBe("ending 6789");
    expect(f["account_ending"]!("Acme Ltd, 1234 Main Street")).toBe(
      "Acme Ltd, 1234 Main Street",
    );
    expect(f["account_ending"]!("Acme Ltd, 12-34-56 1234 5678")).toBe(
      "Acme Ltd, ending 5678",
    );
    expect(f["no_account"]!("40 on 2027-01-05, 60 on 2027-01-12")).toBe(
      "40 on 2027-01-05, 60 on 2027-01-12",
    );
  });
  it("long_day: the instant's own day in words", () => {
    expect(f["long_day"]!("2027-01-08T23:59:59Z")).toBe(
      "Friday, January 8, 2027",
    );
  });
  it("account_ending: the last four only, however the account was recorded", () => {
    expect(f["account_ending"]!("ending 5432 sha256-00")).toBe("ending 5432");
    expect(f["account_ending"]!("DE89 3700 0400 4400 5432 19")).toBe(
      "ending 3219",
    );
  });
  it("text and trim", () => {
    expect(f["text"]!(5)).toBe("5");
    expect(f["trim"]!("  200 badges \n")).toBe("200 badges");
  });
  it("amount: once, in its recorded asset", () => {
    // The one exact form (#844): a whole sat in sat, anything else of bitcoin in msat.
    expect(
      f["amount"]!({ value: "1000", assetCode: "BTC", assetScale: 11 }),
    ).toBe("1 sat");
    expect(
      f["amount"]!({ value: "1500", assetCode: "BTC", assetScale: 11 }),
    ).toBe("1,500 msat");
    // At any recorded scale, by value: zero is "0 sat", a scale finer than msat is msat or sat when no digit is lost.
    expect(f["amount"]!({ value: "0", assetCode: "BTC", assetScale: 11 })).toBe(
      "0 sat",
    );
    expect(
      f["amount"]!({ value: "20000", assetCode: "BTC", assetScale: 12 }),
    ).toBe("2 sat");
    expect(f["amount"]!({ value: "2", assetCode: "BTC", assetScale: 8 })).toBe(
      "2 sat",
    );
    expect(f["amount"]!({ value: "1", assetCode: "BTC", assetScale: 8 })).toBe(
      "1 sat",
    );
    // The integer's spelling (leading zeros, a sign) is not part of the amount.
    expect(
      f["amount"]!({ value: "0001", assetCode: "BTC", assetScale: 8 }),
    ).toBe("1 sat");
    expect(
      f["amount"]!({ value: "-2000", assetCode: "BTC", assetScale: 11 }),
    ).toBe("-2 sat");
    expect(
      f["amount"]!({ value: "1234", assetCode: "USD", assetScale: 2 }),
    ).toBe("$12.34");
  });
  it("asset: as an older line says it", () => {
    expect(
      f["asset"]!({ value: "1000", assetCode: "BTC", assetScale: 11 }),
    ).toBe("0.00000001000 BTC");
    expect(f["asset"]!({ value: "7", assetCode: "X", assetScale: 0 })).toBe(
      "7 X",
    );
    expect(f["asset"]!("nope")).toBe("-");
  });
  it("owed: what a report's term owes, in its own currency, never converted", () => {
    expect(f["owed"]!({ amount_minor: 6000, currency: "USD" })).toBe("$60.00");
    expect(f["owed"]!({ amount_minor: 6000 })).toBe("-");
    expect(f["owed"]!("nope")).toBe("-");
  });
  it("price: an offer's terms' price in its own currency, never converted", () => {
    expect(f["price"]!({ price_minor: 6000, currency: "USD" })).toBe("$60.00");
    expect(f["price"]!({ price_minor: 1500, currency: "BTC" })).toBe(
      "1,500 msat",
    );
    expect(f["price"]!({ price_minor: 6000 })).toBe("-");
    expect(f["price"]!("nope")).toBe("-");
  });
  it("head: a digest's first eight characters and an ellipsis (v15's Words row, #1293)", () => {
    expect(f["head"]!("210dc1320123456789")).toBe("210dc132\u2026");
    expect(f["head"]!("abc")).toBe("abc");
  });
  it("short: a long id as its head and tail, a short one whole", () => {
    expect(
      f["short"]!(
        "e6abc639939660cdda9781118a8d4d9ef41f4130da2ea4bded0df45b4c066a99",
      ),
    ).toBe("e6abc639…6a99");
    expect(f["short"]!("abc")).toBe("abc");
  });
  it("json and json_timeless", () => {
    const record = {
      a: 1,
      timestamp: "2026-01-01T00:00:00.5Z",
      settlement: { leg: "payer", observed_at: "x" },
    };
    expect(f["json"]!(record)).toBe(JSON.stringify(record, null, 2));
    expect(JSON.parse(f["json_timeless"]!(record))).toEqual({
      a: 1,
      settlement: { leg: "payer" },
    });
  });
  it("second: a time to the second, any other value as it is", () => {
    expect(f["second"]!("2026-11-27T14:51:23.123456Z")).toBe(
      "2026-11-27T14:51:23Z",
    );
    expect(f["second"]!("2026-11-27T14:51:23Z")).toBe("2026-11-27T14:51:23Z");
    expect(f["second"]!("2026-11-27")).toBe("2026-11-27");
    expect(f["second"]!("not a time")).toBe("not a time");
  });
  it("utc_minutes and proof_file", () => {
    expect(f["utc_minutes"]!("2026-11-27T18:56:20Z")).toBe("18:56 UTC");
    expect(f["proof_file"]!("deal-a34da1fe7277a53b")).toBe(
      "deal-a34da1fe7277a53b.bundle.json",
    );
    expect(f["proof_file"]!("")).toBe("deal.bundle.json");
    expect(f["proof_file"]!("it's")).toBe("'it'\\''s.bundle.json'");
  });
  it("shell quotes an id so it is one argument (#691)", () => {
    expect(f["shell"]!("deal-a34da1fe7277a53b")).toBe("deal-a34da1fe7277a53b");
    expect(f["shell"]!("a b")).toBe("'a b'");
    expect(f["shell"]!("x$(touch y)")).toBe("'x$(touch y)'");
    expect(f["shell"]!("it's")).toBe("'it'\\''s'");
    expect(f["shell"]!("`id`;rm")).toBe("'`id`;rm'");
    expect(f["shell"]!("=ls")).toBe("'=ls'");
    expect(f["shell"]!("a=b")).toBe("a=b");
  });
  it("is the closed list the check knows", () => {
    expect(Object.keys(f).sort()).toEqual([
      "account_ending",
      "amount",
      "asset",
      "disclosure",
      "head",
      "json",
      "json_timeless",
      "kit",
      "long_day",
      "no_account",
      "observed",
      "outcome",
      "outcome_lower",
      "owed",
      "prefix16",
      "price",
      "proof_file",
      "second",
      "shell",
      "short",
      "spaced",
      "tail",
      "text",
      "token",
      "trim",
      "utc_minutes",
    ]);
    expect([...core.DERIVATIONS].sort()).toEqual([
      "book",
      "count",
      "count_where",
      "key",
      "key_title",
      "key_words",
      "leaves",
      "length",
      "money",
      "named",
      "opposite",
      "ordinal",
      "spent",
      "tally",
      "total",
      "window_days",
    ]);
  });
});

describe("times and raw records on the page", () => {
  it("holds in another time zone: each time is its source's, said in the reader's zone", async () => {
    const before = process.env["TZ"];
    try {
      for (const tz of ["UTC", "America/Chicago", "Asia/Kolkata"]) {
        process.env["TZ"] = tz;
        const p = await page(ruled, null);
        const times = p.regions.flatMap((r) =>
          Array.from(r.querySelectorAll("[data-time][data-ptr]")),
        );
        expect(times.length).toBeGreaterThan(0);
        expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
      }
    } finally {
      if (before === undefined) delete process.env["TZ"];
      else process.env["TZ"] = before;
    }
  });
  it("a page that shows no record time shows raw records without one (json_timeless)", async () => {
    for (const fixture of FIXTURES) {
      for (const carrier of CARRIERS) {
        const p = await page(fixture, carrier);
        const own =
          carrier === null &&
          p.regions[0]!.querySelector('[data-banner="private"]') !== null;
        for (const pre of p.regions.flatMap((r) =>
          Array.from(r.querySelectorAll("pre.cv-rcpt-raw [data-fmt]")),
        )) {
          expect(
            pre.getAttribute("data-fmt"),
            `${fixture.name} / ${carrier}`,
          ).toBe(own ? "json" : "json_timeless");
          if (!own)
            expect(pre.textContent).not.toMatch(/"(timestamp|observed_at)"/);
        }
      }
    }
  });
});

describe("no literal from a fixture is in the receipt's code or its pack", () => {
  it("names, items, ids and amounts the deal fixtures hold appear in none of go/receipt, ts/src or the pack", () => {
    const ROOT = resolvePath(process.cwd(), "..");
    const literals = new Set<string>();
    // A row id is the profile's term vocabulary, which the page keys on; an act may name its row ("delivered", the
    // ARD demo's perform act in audit/ard-ruled), and that is no fixture literal.
    const rowIds = new Set<string>();
    const walk = (v: unknown, key: string | null): void => {
      if (Array.isArray(v)) v.forEach((x) => walk(x, key));
      else if (v !== null && typeof v === "object") {
        for (const [k, x] of Object.entries(v as Obj)) {
          // The tool that wrote a record (x-deal-v1.producer.name, "capsulectl") is no deal literal; every other key is read.
          if (k === "producer" && key === "x-deal-v1") continue;
          // A settlement member's amount, as the page would say it.
          if (
            ["amount", "received", "receive_fee"].includes(k) &&
            x !== null &&
            typeof x === "object"
          )
            literals.add(core.FORMATS["amount"]!(x));
          walk(x, k);
        }
      } else if (
        typeof v === "string" &&
        key !== null &&
        ["item", "name", "witness", "deal_id", "forum", "act"].includes(key)
      )
        literals.add(v);
      else if (typeof v === "string" && key === "row") rowIds.add(v);
    };
    const dir = resolvePath(ROOT, "tests", "testdata", "deal-v1");
    for (const file of readdirSync(dir, { recursive: true }) as string[]) {
      if (file.endsWith(".json") && !file.includes("vectors"))
        walk(JSON.parse(readFileSync(resolvePath(dir, file), "utf8")), null);
    }
    expect(rowIds).toContain("delivered");
    for (const id of rowIds) literals.delete(id);
    expect(literals.size).toBeGreaterThan(10);
    const sources = [
      resolvePath(ROOT, "go", "receipt", "receipt_core.js"),
      resolvePath(ROOT, "go", "receipt", "wording-en.json"),
      ...readdirSync(resolvePath(ROOT, "ts", "src"))
        .filter((f) => f.endsWith(".ts"))
        .map((f) => resolvePath(ROOT, "ts", "src", f)),
    ];
    // A literal counts as a whole word ("lamp" is not in "clamp").
    const word = (l: string): RegExp =>
      new RegExp(
        `(?<![A-Za-z0-9])${l.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?![A-Za-z0-9])`,
      );
    const found = sources.flatMap((file) => {
      const text = readFileSync(file, "utf8");
      return [...literals]
        .filter((l) => l.length > 3 && word(l).test(text))
        .map((l) => `${l} in ${file}`);
    });
    expect(found).toEqual([]);
  });
});

// ---- differential pairs (section 5): one semantic member differs, and the page differs there only ----

/**
 * What a page says, by where it read it: each marked value or token, keyed by
 * its source with record ids, digests and keys left out (a valid regeneration
 * signs with new keys, so those change in every pair), and the deal's own id
 * too. Ids, digests, raw records and times are left out: they are checked
 * only to resolve, against their own fixture.
 */
function said(regions: HTMLElement[]): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const node of regions.flatMap((r) =>
    Array.from(r.querySelectorAll("[data-ptr]")),
  )) {
    // A settlement member's name is the same in both; its value is what the pair changes.
    if (node.getAttribute("data-derive") === "key") continue;
    const fmt = node.getAttribute("data-fmt");
    if (
      fmt === "short" ||
      fmt === "json" ||
      fmt === "json_timeless" ||
      node.hasAttribute("data-time")
    )
      continue;
    const ptr = node.getAttribute("data-ptr")!;
    if (
      /capsule_id|digest|key_id|counterparty_key|\/adjudicator|log_id|deal_id|bundle_digest|payment_ref\/value|memberships|\/record$|^bundle:/.test(
        ptr,
      )
    )
      continue;
    const key = ptr.replace(/[0-9a-f]{64}/g, "<id>");
    const text = node.getAttribute("data-key") ?? node.textContent ?? "";
    out.set(key, [...(out.get(key) ?? []), text]);
  }
  return out;
}

describe("a differential pair differs on the page exactly where its one member does", () => {
  const named = (name: string): Fixture =>
    FIXTURES.find((f) => f.name === name)!;
  const PAIRS = [
    {
      a: "view-model/settled",
      b: "view-model/pair/item-b",
      member: /^report:deal_offer#\/body\/terms\/item$/,
      want: [["lamp"], ["kettle"]],
    },
    {
      a: "view-model/settled",
      b: "view-model/pair/amount-b",
      member: /\/record\/settlement\/amount$/,
      want: [["$45.00"], ["$44.00"]],
    },
    {
      a: "view-model/pair/ruled-a",
      b: "view-model/pair/ruled-b",
      // The ruling's record digest, which the challenge command names (evidencebook#2550), is a digest of the
      // ruling's payload, so it differs with `against` too.
      member: /\/against$|#\/header\/payload_commitments\/0$/,
      want: null,
    },
  ];
  for (const pair of PAIRS) {
    it(`${pair.a} and ${pair.b}`, async () => {
      const [a, b] = await Promise.all([
        page(named(pair.a), null),
        page(named(pair.b), null),
      ]);
      for (const p of [a, b])
        expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
      const [sa, sb] = [said(a.regions), said(b.regions)];
      const differs = [...new Set([...sa.keys(), ...sb.keys()])].filter(
        (k) => JSON.stringify(sa.get(k)) !== JSON.stringify(sb.get(k)),
      );
      // Something differs, and only the member the pair changes.
      expect(differs.length, JSON.stringify(differs)).toBeGreaterThan(0);
      expect(differs.filter((k) => !pair.member.test(k))).toEqual([]);
      if (pair.want !== null) {
        const shown = (s: Map<string, string[]>) =>
          [...s.entries()]
            .filter(([k]) => pair.member.test(k))
            .flatMap(([, v]) => v);
        expect([[...new Set(shown(sa))], [...new Set(shown(sb))]]).toEqual(
          pair.want,
        );
      }
    });
  }
});

describe("the check reads relations and rarer lines too", () => {
  it("a statement's named record re-pointed at another record the copy holds fails", async () => {
    const p = await ruledPage();
    const node = p.regions[0]!.querySelector('[data-derive="named"]')!;
    const [digest, target] = node.getAttribute("data-ptr")!.split(" ");
    // Another record the copy holds: the dispute.
    const other =
      "8b0dc2e82b5142f3eacccfe4731ba91cd01af49d3197a9cc338049753a35bae0";
    expect(target).not.toContain(other);
    node.setAttribute(
      "data-ptr",
      `${digest} record:${other}#/record/capsule_id`,
    );
    node.textContent = core.FORMATS["short"]!(other);
    expect(problemsOf(p).join("\n")).toMatch(/derived named says/);
  });

  // The ruled copy edited where the page reads only the sealed report and the
  // page's own checks, with capsulectl's report rebound to the edited bytes:
  // a scope line, a countersignature the page checks, a report time with
  // fractions of a second.
  it("an edited copy's scope line, countersignature status and as_of are marked and resolve", async () => {
    const bundle = ruled.bundle();
    const content = ((bundle["extensions"] as Obj)["x-deal-report/v0"] as Obj)[
      "agent_input"
    ] as Obj;
    (content["report"] as Obj)["scope"] = "Only the delivery term.";
    content["as_of"] = "2026-11-27T14:51:23.250Z";
    const copy = read("countersigned", "countersigned-copy.bundle.json");
    bundle["countersignatures"] = copy["countersignatures"];
    const report = ruled.report();
    report["bundle_digest"] = await bundleDigest(bundle as never);
    const edited: Fixture = {
      ...ruled,
      name: "ruled-dispute (edited)",
      bundle: () => bundle,
      report: () => report,
    };
    const p = await page(edited, null, bundle);
    expect(p.regions).toHaveLength(3);
    expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
    const text = p.regions.map((r) => r.textContent).join("");
    expect(text).toContain("Only the delivery term.");
    expect(
      p.regions[2]!.querySelector(
        '[data-rung="countersign"] [data-ptr^="checked:countersignatures#"]',
      ),
    ).not.toBeNull();
    // A report time the page does not read as a UTC instant is said as stored.
    expect(p.regions[2]!.querySelector("[data-as-of]")!.textContent).toContain(
      "2026-11-27T14:51:23.250Z",
    );
  });
});

// ---- audit copies (capsule-viewer#539; evidencebook#1058 items 2 and 3) ----

const AUDIT = FIXTURES.filter((f) => f.name.startsWith("audit/"));
const short = (k: string): string => `${k.slice(0, 8)}…${k.slice(-4)}`;
type Agreement = {
  record: { key_id: string };
  payload: { body: { role: string; counterparty_key: string } };
};
const agreementOf = (b: Obj): Agreement =>
  (
    (b["extensions"] as Obj)["x-deal-v1"] as {
      book: { agreement: Agreement };
    }
  ).book.agreement;
const other = (role: string): string => (role === "buyer" ? "seller" : "buyer");
const textOf = (root: HTMLElement): string =>
  (root.textContent ?? "").replace(/\s+/g, " ");

describe("an audit copy's page (note section 5 and evidencebook#1058)", () => {
  it("covers a clean deal, an offer that names an ask, a ruled dispute and the ARD demo's paid, ruled deal", () => {
    expect(AUDIT.map((f) => f.name)).toEqual([
      "audit/clean",
      "audit/ask",
      "audit/ruled",
      "audit/ard-ruled",
    ]);
    for (const f of AUDIT) {
      const content = (
        (f.bundle()["extensions"] as Obj)["x-deal-report/v0"] as {
          agent_input: { audience: string };
        }
      ).agent_input;
      expect(content.audience, f.name).toBe("audit");
    }
  });
  for (const fixture of AUDIT) {
    for (const carrier of CARRIERS) {
      it(`${fixture.name}, ${carrier ?? "own page"}: says it is an audit copy, names each party by role and short key, and states the limit`, async () => {
        const bundle = fixture.bundle();
        const a = agreementOf(bundle);
        const holder = a.payload.body.role;
        const { root } = await drawn(fixture, carrier);
        const region = moduleRegions(root)[0]!;
        const text = textOf(region);
        // The L0 line, the tag and the limit are the pack's words.
        expect(text).toContain(
          "Copy made for an outside reader: personal details removed",
        );
        expect(region.querySelector('[data-banner="audit"]')).not.toBeNull();
        expect(text).toContain(
          "The parties' keys stay in the signed records, so a reader can link the same party across copies.",
        );
        // Each party by its role word and its key, shortened as record.short does; the other's role is derived.
        const roleWord = (r: string): string =>
          r === "buyer" ? "Buyer" : "Seller";
        expect(text).toContain(
          `${roleWord(holder)} · ${short(a.record.key_id)}`,
        );
        expect(text).toContain(
          `${roleWord(other(holder))} · ${short(a.payload.body.counterparty_key)}`,
        );
        // The full keys are at L2 (the party-key list), not only the short form.
        const full = Array.from(root.querySelectorAll("[data-party-key]")).map(
          (e) => e.textContent,
        );
        expect(full).toContain(`${roleWord(holder)} · ${a.record.key_id}`);
        expect(full).toContain(
          `${roleWord(other(holder))} · ${a.payload.body.counterparty_key}`,
        );
        // The audience is the page's own: no holder voice, and the withheld time is never "not witnessed".
        const page = textOf(root);
        expect(page).not.toMatch(/not witnessed|not time-stamped/i);
        expect(page).not.toMatch(/no time from a named witness/i);
        expect(page).not.toMatch(
          /Only your side|Private: your copy|Order receipt|Sale receipt/,
        );
        // The witness row of the trust section says the copy leaves the time out (never "not witnessed").
        expect(
          region.querySelector('[data-trust-row="witnesses"]')!.textContent,
        ).toContain("left out of this copy");
      });
    }
  }
  it("says the item and quantity were left out when the copy carries no offer, and only then", async () => {
    for (const f of AUDIT) {
      const { root } = await drawn(f, null);
      const region = moduleRegions(root)[0]!;
      const carried =
        ((f.bundle()["extensions"] as Obj)["x-deal-v1"] as { book: Obj }).book[
          "offer"
        ] !== undefined;
      const line = region.querySelector('[data-audit="offer-left-out"]');
      expect(line !== null, f.name).toBe(!carried);
      expect(region.querySelector('[data-tile="item"]') !== null, f.name).toBe(
        carried,
      );
      if (line)
        expect(line.textContent).toBe(
          "The item and quantity were left out because the signed offer carries a way to contact whoever made it.",
        );
    }
    expect(
      (
        (
          AUDIT.find((f) => f.name === "audit/ask")!.bundle()[
            "extensions"
          ] as Obj
        )["x-deal-v1"] as { book: Obj }
      ).book["offer"],
    ).toBeUndefined();
  });
  it("draws no record time and no named-witness column", async () => {
    for (const f of AUDIT) {
      const { root } = await drawn(f, null);
      expect(root.querySelector("[data-named-witness]"), f.name).toBeNull();
      expect(textOf(root), f.name).toContain(
        "Record times are shown only on the holder's own copy.",
      );
    }
  });
  it("is not drawn on a keep or counterparty copy", async () => {
    for (const name of ["keep-copy", "counterparty-copy"]) {
      const { root } = await drawn(
        FIXTURES.find((f) => f.name === name)!,
        null,
      );
      expect(root.querySelector('[data-surface="audit"]'), name).toBeNull();
      expect(textOf(root)).not.toContain("outside reader");
    }
  });
  it("draws a paid deal's payment leg, which the copy carries whole (evidencebook#1120)", async () => {
    type Leg = {
      settlement?: { payment_ref?: { type: string; value: string } };
    };
    const refsOf = (b: Obj): { type: string; value: string }[] =>
      ((b["records"] as Leg[] | undefined) ?? []).flatMap((r) =>
        r.settlement?.payment_ref ? [r.settlement.payment_ref] : [],
      );
    const paid = AUDIT.filter((f) => refsOf(f.bundle()).length > 0);
    expect(paid.map((f) => f.name)).toEqual(["audit/ard-ruled"]);
    for (const f of paid)
      for (const carrier of CARRIERS) {
        const { root } = await drawn(f, carrier);
        const region = moduleRegions(root)[0]!;
        expect(
          region.querySelector('[data-surface="payment-note"]'),
          `${f.name} ${carrier}`,
        ).not.toBeNull();
        for (const ref of refsOf(f.bundle()))
          expect(textOf(root), `${f.name} ${carrier}`).toContain(ref.value);
      }
  });
  it("refuses a party's role hardcoded against its source, and a key text that is not its source's", async () => {
    const clean = AUDIT[0]!;
    const p = await page(clean, null);
    expect(p.regions.flatMap((r) => check(r, p.inputs))).toEqual([]);
    const derived = p.regions[0]!.querySelector('[data-derive="opposite"]')!;
    const key = derived.getAttribute("data-key")!;
    derived.setAttribute(
      "data-key",
      key === "deal.party.buyer" ? "deal.party.seller" : "deal.party.buyer",
    );
    expect(problemsOf(p).join("\n")).toMatch(/is not the opposite of/);
    derived.setAttribute("data-key", key);
    const keyNode = p.regions[0]!.querySelector(
      '[data-audit="parties"] [data-fmt="short"]',
    )!;
    keyNode.textContent = "0123456789…abcd";
    expect(problemsOf(p).join("\n")).toMatch(/short of/);
  });
});

describe("an audit copy drawn by the receipt module alone (no page core)", () => {
  for (const fixture of AUDIT) {
    it(`${fixture.name}: its own proof panel says the witness stamp is left out, with no unresolved pack key`, async () => {
      const host = document.createElement("div");
      document.body.append(host);
      const result = await renderReceipt(fixture.bundle(), host, {
        verifierReport: fixture.report(),
        depth: "L2",
      });
      expect(result.kind).toBe("checked");
      const text = textOf(host);
      expect(text).toContain("Witness time-stamp: left out of this copy");
      expect(text).not.toMatch(/\[deal\.[a-z_.]+\]/);
      expect(text).not.toMatch(/not witnessed|History card/i);
    });
  }
});

describe("a total of several records' money", () => {
  const money = { assetCode: "USD", assetScale: 2, value: "1000" };
  const inputs = {
    bundle: {
      extensions: {
        "x-deal-v1": {
          book: {
            records: {
              a: { record: { capsule_id: "a", amount: money } },
              b: { record: { capsule_id: "b", amount: money } },
            },
          },
        },
      },
    },
  } as unknown as Inputs;
  const total = (refs: string[]): number => {
    const region = document.createElement("div");
    const node = region.appendChild(document.createElement("span"));
    node.setAttribute("data-src", "field");
    node.setAttribute("data-derive", "total");
    node.setAttribute(
      "data-ptr",
      refs.map((r) => `record:${r}#/record/amount`).join(" "),
    );
    node.textContent = "$20.00";
    return check(region, inputs).length;
  };
  it("is taken from each record once", () => {
    expect(total(["a", "b"])).toBe(0);
    expect(total(["a", "a"])).toBeGreaterThan(0);
  });
});
