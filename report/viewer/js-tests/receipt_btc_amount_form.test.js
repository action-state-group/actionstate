// The ruled form of every bitcoin amount a receipt says (capsule-viewer#844, Sherlock2's ruling; coordinator's decision
// company-internal-all#268, comment 7717711143): "N sat" for a whole sat, "N msat" otherwise, never a second unit beside it and
// never "sats". The frozen Python twin says every amount in msat, so js-tests/receipt_parity.test.js reads both sides with
// btcAmountsAsMsat for the BTC amount strings only (one named exception); this test pins the ruled form on every receipt
// fixture the oracle holds, in the model (the strings the script builds) and in the page it draws at every depth.
import { beforeAll, describe, expect, it } from "vitest";
import {
  btcAmountsAsMsat,
  caseInputs,
  dollarsAsRuled,
  KINDS,
  levelNodes,
  loadScript,
  readBundle,
  readVerify,
  receiptGolden,
  renderInto,
} from "./receiptScripts.js";

const AMOUNT = /(-?)(\d{1,3}(?:,\d{3})*|\d+) (msat|sats?)\b/g;

function problems(text) {
  const bad = [];
  let any = 0;
  for (const m of text.matchAll(AMOUNT)) {
    const [whole, , digits, unit] = m;
    // The viewer groups thousands by hand, so "1000 msat" is a fixture's own sealed words ("Paid 1000 msat."), not its format.
    if (digits.length >= 4 && !digits.includes(",")) continue;
    any += 1;
    const n = BigInt(digits.replace(/,/g, ""));
    if (unit === "sats") bad.push(`"${whole}" says sats`);
    if (unit === "msat" && n === 0n)
      bad.push(`"${whole}" is zero said in msat, not "0 sat"`);
    if (unit === "msat" && n >= 1000n && n % 1000n === 0n)
      bad.push(`"${whole}" is a whole sat said in msat`);
  }
  if (/ msat\s*·|·\s*[\d,]+(?:\.\d+)? sats?\b/.test(text))
    bad.push("a second unit beside an amount");
  return { bad, any };
}

describe("a receipt says every bitcoin amount in the one ruled form", () => {
  let oracle;
  const loaded = {};
  beforeAll(() => {
    oracle = receiptGolden();
    for (const kind of [...new Set([...KINDS, "provider"])])
      loaded[kind] = loadScript(kind);
  });
  it("in the model and in the page, on every fixture and depth", async () => {
    const found = { amounts: 0, sat: 0, msat: 0 };
    const wrong = [];
    for (const c of oracle.cases) {
      const { context, env } = caseInputs(c);
      for (const kind of Object.keys(loaded)) {
        const lib = loaded[kind];
        const module = lib.api.createModule(kind, env);
        if (!(await module.canRender(context))) continue;
        const model = await module.buildModel(context);
        const text = [JSON.stringify(model)];
        for (const depth of ["L0", "L1", "L2"]) {
          if (model.mesh_payment) continue;
          const nodes = levelNodes(renderInto(lib, module, model, depth));
          text.push(nodes.map((n) => n.textContent).join(" "));
        }
        for (const t of text) {
          const { bad, any } = problems(t);
          found.amounts += any;
          found.sat += (t.match(/ sat\b/g) ?? []).length;
          found.msat += (t.match(/ msat\b/g) ?? []).length;
          for (const b of bad)
            wrong.push(`${c.name} @${c.audience} ${kind}: ${b}`);
        }
      }
    }
    expect(wrong.slice(0, 10)).toEqual([]);
    // The fixtures hold both forms, so the pin is not vacuous.
    expect(found.sat).toBeGreaterThan(0);
    expect(found.msat).toBeGreaterThan(0);
  }, 300000);
});

describe("the parity exception (btcAmountsAsMsat) rewrites only whole amounts in text and string values", () => {
  it("rewrites a whole sat amount in text and in a model's string value", () => {
    expect(
      btcAmountsAsMsat("<p>Paid 2 sat. Fee 1,990 msat, back 1,500 sat</p>"),
    ).toBe("<p>Paid 2,000 msat. Fee 1,990 msat, back 1,500,000 msat</p>");
    expect(
      btcAmountsAsMsat({ received: "2 sat", total: "0 sat", n: 3 }),
    ).toEqual({ received: "2,000 msat", total: "0 msat", n: 3 });
  });
  it("leaves an attribute, a key, a fraction and a word alone, so a real change there still differs", () => {
    expect(btcAmountsAsMsat('<a title="1 sat">keep</a>')).toBe(
      '<a title="1 sat">keep</a>',
    );
    expect(btcAmountsAsMsat({ "1 sat": "x" })).toEqual({ "1 sat": "x" });
    expect(btcAmountsAsMsat("<p>1.5 sat and 2,5 sat and 3 satoshi</p>")).toBe(
      "<p>1.5 sat and 2,5 sat and 3 satoshi</p>",
    );
    expect(btcAmountsAsMsat('<a title="1 sat">keep</a>')).not.toBe(
      btcAmountsAsMsat('<a title="1,000 msat">keep</a>'),
    );
  });
});

describe("the parity exception reads the twin's dollar amounts in the ruled form", () => {
  it.each([
    ["200.00 USD", "$200.00"],
    ["1,234.5 USD", "$1,234.50"],
    ["-5 USD", "-$5.00"],
    ["7 × 10^-2 USD", "$0.07"],
    ["$200.00", "$200.00"],
    ["200.00 USDC", "200.00 USDC"],
    ["5 JPY", "5 JPY"],
  ])("%s reads %s", (twin, ruled) => {
    expect(dollarsAsRuled(twin)).toBe(ruled);
  });
});

describe("the parity exception cannot hide a fixture's own text", () => {
  it("no string in any oracle case input says a whole sat itself, so a rewrite only lands on text the receipt drew", () => {
    const says = [];
    const walk = (v, where) => {
      if (typeof v === "string") {
        if (/\d sat\b/.test(v)) says.push(where);
      } else if (v && typeof v === "object")
        for (const [k, x] of Object.entries(v)) walk(x, `${where}.${k}`);
    };
    for (const c of receiptGolden().cases)
      walk(
        {
          bundle: c.bundle ?? readBundle(c.name),
          verify: c.verify ?? readVerify(c.name),
        },
        c.name,
      );
    expect(says).toEqual([]);
  });
});
