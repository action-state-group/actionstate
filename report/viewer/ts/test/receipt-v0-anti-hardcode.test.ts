// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The anti-hardcode test of the receipt view-model note's section 5
 * (docs/design/receipt-view-model.md; capsule-viewer#488) for the x-deal-v0
 * receipts (unilateral, seller, bilateral) and the provider's receipt
 * (capsule-viewer#533; docs/design/one-viewer.md section 2.2, point 3): on every
 * receipt fixture, in every carrier, each visible text node of the module's
 * region is a wording-pack string or a value read from the copy, and each value
 * resolves and says what its sources give (helpers/receipt-v0-adapter.ts).
 *
 * The drawers of these modules build their lines as strings, so they mark their
 * words and values with private-use characters that expandMarks turns into the
 * nodes the x-deal-v1 drawer draws (go/receipt/receipt_core.js, "source marks").
 */
import { readFileSync, readdirSync } from "node:fs";
import { resolve as resolvePath } from "node:path";
import { describe, expect, it } from "vitest";
import { check, core } from "./helpers/receipt-anti-hardcode.js";
import {
  v0Adapter,
  v0Inputs,
  type V0Inputs,
} from "./helpers/receipt-v0-adapter.js";
import {
  CARRIERS,
  drawn,
  type Carrier,
  type Fixture,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const DIR = resolvePath(process.cwd(), "..", "tests", "testdata", "receipt");
const read = (file: string): Obj =>
  JSON.parse(readFileSync(resolvePath(DIR, file), "utf8")) as Obj;

/** Every receipt fixture capsulectl's report is kept beside. */
const NAMES = readdirSync(DIR)
  .filter((f) => f.endsWith(".bundle.json"))
  .map((f) => f.replace(".bundle.json", ""))
  .filter((n) => readdirSync(DIR).includes(`${n}.verify.json`))
  .sort();

const KINDS = ["unilateral", "seller", "bilateral", "provider"] as const;
const moduleId = (kind: string): string => `capsuleviewer.receipt.${kind}/v0`;

const fixture = (name: string, audience?: string): Fixture => ({
  name,
  bundle: () => read(`${name}.bundle.json`),
  report: () => read(`${name}.verify.json`),
  // The provider receipt is drawn for its holder only.
  options: () => (audience === undefined ? {} : { audience }),
});

type Page = {
  kind: (typeof KINDS)[number];
  regions: Element[];
  inputs: V0Inputs;
  carrier: Carrier;
};

/** The pages one fixture draws in one carrier: one per receipt module that took it. */
async function pagesOf(
  name: string,
  carrier: Carrier,
  audience?: string,
): Promise<Page[]> {
  const fx = fixture(name, audience);
  const { root, contexts } = await drawn(fx, carrier);
  const out: Page[] = [];
  for (const kind of KINDS) {
    const regions = Array.from(
      root.querySelectorAll(`[data-receipt-module="${moduleId(kind)}"]`),
    );
    if (regions.length === 0) continue;
    const inputs = await v0Inputs(
      fx.bundle(),
      fx.report(),
      contexts[contexts.length - 1] as never,
      kind,
    );
    out.push({ kind, regions, inputs, carrier });
  }
  return out;
}
const problemsOf = (p: Page): string[] =>
  p.regions
    .flatMap((r) =>
      check(r, p.inputs, undefined, v0Adapter(p.carrier, p.inputs)),
    )
    .map((x) => x.what);

describe("every word on an x-deal-v0 or provider receipt is the pack's or the copy's (note section 5)", () => {
  it("covers each module, on fixtures the oracle golden also holds", () => {
    expect(NAMES.length).toBeGreaterThan(25);
    for (const name of [
      "keep",
      "counterparty",
      "adjudicator",
      "main-standalone-keep",
      "seller-keep",
      "seller-counterparty",
      "bilateral-keep",
      "bilateral-counterparty",
      "one-sided-keep",
      "mesh-provider-selected",
    ])
      expect(NAMES, name).toContain(name);
  });
  const seen = new Set<string>();
  // Fixtures no v0 module takes: their report is kept for another receipt, so they draw no v0 page in any
  // carrier. Named, so a fixture that starts drawing one fails here and is moved into the checked set (#1272).
  const NO_V0_PAGE = [
    "main-standalone-simulated-keep",
    "one-sided-refusal-keep",
  ];
  it("names the fixtures no v0 module takes", () => {
    for (const name of NO_V0_PAGE) expect(NAMES, name).toContain(name);
  });
  for (const name of NAMES) {
    for (const carrier of CARRIERS) {
      it(`${name}, ${carrier ?? "own page"}`, async () => {
        const pages = [
          ...(await pagesOf(name, carrier)),
          ...(name.startsWith("mesh-provider")
            ? await pagesOf(name, carrier, "keep")
            : []),
        ];
        if (NO_V0_PAGE.includes(name)) {
          expect(pages, `${name} draws no v0 page`).toEqual([]);
          return;
        }
        expect(pages.length, `${name} draws a v0 page`).toBeGreaterThan(0);
        for (const page of pages) {
          seen.add(page.kind);
          expect(page.regions, `${name} ${page.kind}`).toHaveLength(3);
          expect(problemsOf(page), `${name} ${page.kind}`).toEqual([]);
        }
      });
    }
  }
  it("checked a page of each of the four modules", () => {
    expect([...seen].sort()).toEqual([...KINDS].sort());
  });
});

// ---- the check itself fails where it should (section 5's negative test) ----

const pageOf = async (
  name: string,
  kind: Page["kind"],
  audience?: string,
): Promise<Page> => {
  const page = (await pagesOf(name, null, audience)).find(
    (p) => p.kind === kind,
  );
  expect(page, `${name} draws a ${kind} page`).toBeDefined();
  expect(
    problemsOf(page!),
    `${name} ${kind} is clean before the change`,
  ).toEqual([]);
  return page!;
};
const FIXTURE_OF = {
  unilateral: "keep",
  seller: "seller-keep",
  bilateral: "bilateral-keep",
  provider: "mesh-provider-selected",
} as const;

describe("the check refuses text that is not the pack's or the copy's, on each module", () => {
  for (const kind of KINDS) {
    const audience = kind === "provider" ? "keep" : undefined;
    it(`${kind}: a value hardcoded in place of the one its source holds`, async () => {
      const p = await pageOf(FIXTURE_OF[kind], kind, audience);
      const node = p.regions
        .flatMap((r) =>
          Array.from(
            r.querySelectorAll(
              '[data-src="field"][data-fmt="token"], [data-src="field"][data-fmt="prefix16"], [data-src="field"][data-derive="provider_amount"]',
            ),
          ),
        )
        .find((n) => (n.textContent ?? "").length > 2)!;
      node.textContent = `${node.textContent ?? ""}!`;
      expect(problemsOf(p).join("\n")).toMatch(/gives|derived/);
    });
    it(`${kind}: a pack line replaced by its own text, unmarked`, async () => {
      const p = await pageOf(FIXTURE_OF[kind], kind, audience);
      const node = p.regions[0]!.querySelector(
        '[data-src="pack"]:not([data-ph])',
      )!;
      const text = node.textContent ?? "";
      node.replaceWith(document.createTextNode(text));
      expect(problemsOf(p).join("\n")).toContain(
        `unmarked text ${JSON.stringify(text)}`,
      );
    });
    it(`${kind}: a pack literal copied into the page under a forged key`, async () => {
      const p = await pageOf(FIXTURE_OF[kind], kind, audience);
      const node = p.regions[0]!.querySelector(
        '[data-src="pack"]:not([data-ph])',
      )!;
      const key = node.getAttribute("data-key")!;
      node.textContent = `${node.textContent ?? ""} (changed)`;
      expect(problemsOf(p).join("\n")).toContain(
        `${key}: part 0 is not the template's text`,
      );
    });
    it(`${kind}: a source that names another value than the one shown`, async () => {
      const p = await pageOf(FIXTURE_OF[kind], kind, audience);
      const node = Array.from(
        p.regions[0]!.querySelectorAll('[data-src="field"][data-ptr]'),
      )[0]!;
      node.setAttribute(
        "data-ptr",
        `${node.getAttribute("data-ptr")!}/missing`,
      );
      expect(problemsOf(p).join("\n")).toMatch(/unresolved|gives|derived/);
    });
  }
});

/** A pack phrase that is valid but says something else than the state it was chosen by. */
function swapPhrase(node: Element, key: string): void {
  const template = core.WORDS[key]!;
  const holders = new Map<string, Element>();
  node
    .querySelectorAll(":scope > [data-ph]")
    .forEach((e) => holders.set(e.getAttribute("data-ph")!, e));
  node.setAttribute("data-key", key);
  node.replaceChildren();
  let last = 0;
  for (const m of template.matchAll(/\{([a-z_]+)\}/g)) {
    if (m.index! > last)
      node.append(document.createTextNode(template.slice(last, m.index)));
    node.append(holders.get(m[1]!) ?? document.createElement("span"));
    last = m.index! + m[0].length;
  }
  if (last < template.length)
    node.append(document.createTextNode(template.slice(last)));
}

describe("a valid pack phrase does not stand for a check that did not run (Codex plan review, finding 3)", () => {
  it("the page claiming its check ran in this browser needs the page's own result to say so", async () => {
    // The page's context has no strict result (no Ed25519 here), so its own check did not run in full: a page that
    // still says "Checked in this browser" is refused, though that phrase is in the pack.
    const p = await pageOf("keep", "unilateral");
    expect(
      p.regions[0]!.querySelector('[data-key="verify.tested_here"]'),
    ).not.toBeNull();
    const lying: Page = {
      ...p,
      inputs: {
        ...p.inputs,
        context: { ...p.inputs.context, strict: undefined },
      },
    };
    expect(problemsOf(lying).join("\n")).toContain(
      "verify.tested_here is not what the state at",
    );
  });
  it("a check that ran here, said as one that only the verifier reported, is refused too", async () => {
    for (const name of NAMES) {
      const pages = await pagesOf(name, null);
      for (const p of pages) {
        const here = p.regions[0]!.querySelector(
          '[data-key="verify.tested_here"]',
        );
        if (here === null) continue;
        expect(problemsOf(p)).toEqual([]);
        swapPhrase(here, "verify.tested");
        expect(problemsOf(p).join("\n")).toContain(
          "verify.tested is not what the state at",
        );
        return;
      }
    }
    throw new Error("no fixture draws a copy whose checks ran in this browser");
  });
  it("a phrase picked by a state names its state; one that is not picked by any names none", async () => {
    const p = await pageOf("keep", "unilateral");
    const node = p.regions[0]!.querySelector("[data-when]")!;
    node.removeAttribute("data-when");
    expect(problemsOf(p).join("\n")).toContain(
      "is picked by a state and names none",
    );
    node.setAttribute("data-when", "checked:verification#");
    const plain = p.regions[0]!.querySelector(
      '[data-src="pack"][data-key="l0.item"]',
    )!;
    plain.setAttribute("data-when", "checked:verification#");
    expect(problemsOf(p).join("\n")).toContain(
      "names a state it has no rule for",
    );
  });
  it("a provider page says what its exchange record's effect says, not another", async () => {
    const p = await pageOf("mesh-provider-selected", "provider", "keep");
    const title = p.regions[0]!.querySelector('[data-key="provider.title"]')!;
    swapPhrase(title, "provider.title_asked");
    expect(problemsOf(p).join("\n")).toContain(
      "provider.title_asked is not what the state at",
    );
  });
});

describe("the provider's lines hold with a payment missing its figures", () => {
  it("each missing figure is the pack's 'not shown', in its own cell, and the check still passes", async () => {
    const p = await pageOf("mesh-provider-selected", "provider", "keep");
    const cells = p.regions[0]!.querySelectorAll(
      'td[data-label] > [data-key="provider.not_shown"]',
    );
    // The fixture's payments carry their figures; a page drawn from a model without them says "not shown" once per cell.
    expect(cells.length).toBe(0);
    const host = document.createElement("div");
    const module = (await import("../src/receipt.js"))
      .receiptModules()
      .find((m) => m.manifest.id === moduleId("provider"))!;
    const fx = fixture("mesh-provider-selected", "keep");
    const { contexts } = await drawn(fx, null);
    const model = (await module.buildModel(
      contexts[contexts.length - 1] as never,
    )) as {
      payments: {
        received: string | null;
        fee: string | null;
        payment_hash: string | null;
      }[];
    };
    expect(model.payments.length).toBeGreaterThan(1);
    for (const payment of model.payments) {
      payment.received = null;
      payment.fee = null;
      payment.payment_hash = null;
    }
    const regions = {
      L0: document.createElement("div"),
      L1: document.createElement("div"),
      L2: document.createElement("div"),
      depth: "L2",
    };
    (
      module as unknown as { render(m: unknown, h: unknown, o: unknown): void }
    ).render(model, regions, {});
    host.append(regions.L0);
    const shown = host.querySelectorAll('td [data-key="provider.not_shown"]');
    expect(shown.length).toBe(model.payments.length * 3);
    expect(new Set(Array.from(shown).map((n) => n.parentElement)).size).toBe(
      shown.length,
    );
  });
});

describe("the page's words are read from the pack as it is now, not copied from it (pack perturbation)", () => {
  it("every pack node follows a pack whose literal text changed", async () => {
    const words = core.WORDS;
    const saved = { ...words };
    try {
      for (const k of Object.keys(words)) words[k] = `${words[k]}⁣`;
      for (const kind of KINDS) {
        const audience = kind === "provider" ? "keep" : undefined;
        const page = (await pagesOf(FIXTURE_OF[kind], null, audience)).find(
          (p) => p.kind === kind,
        )!;
        expect(problemsOf(page), kind).toEqual([]);
        expect(page.regions[0]!.textContent).toContain("⁣");
      }
    } finally {
      for (const k of Object.keys(words)) words[k] = saved[k]!;
    }
  });
});

describe("times and fixed words on the pages", () => {
  it("holds in another time zone: each time is its source's, said in the reader's zone", async () => {
    const before = process.env["TZ"];
    try {
      for (const tz of ["UTC", "America/Chicago", "Asia/Kolkata"]) {
        process.env["TZ"] = tz;
        for (const kind of KINDS) {
          const audience = kind === "provider" ? "keep" : undefined;
          const page = (await pagesOf(FIXTURE_OF[kind], null, audience)).find(
            (p) => p.kind === kind,
          )!;
          expect(problemsOf(page), `${kind} in ${tz}`).toEqual([]);
        }
      }
    } finally {
      if (before === undefined) delete process.env["TZ"];
      else process.env["TZ"] = before;
    }
  });
  it("the composition section's every text follows from the page verifier's composed result", async () => {
    const p = await pageOf("bilateral-keep", "bilateral");
    const section = p.regions[2]!.querySelector(
      '[data-composition="true"] [data-src="field"][data-derive="composition"]',
    );
    expect(section).not.toBeNull();
    section!.textContent = "composed/v1 check: pass, and then some";
    expect(problemsOf(p).join("\n")).toContain("derived composition says");
  });
  it("the closed lists the v0 check adds are the ones the core exposes", () => {
    for (const f of [
      "token",
      "outcome",
      "outcome_lower",
      "disclosure",
      "prefix16",
    ])
      expect(core.FORMATS, f).toHaveProperty(f);
  });
});

describe("review round 1: a phrase stands only for the state that picked it, and text is text", () => {
  /** The first page, in any fixture, with a node that matches `selector`. */
  async function pageWith(
    kind: Page["kind"],
    selector: string,
  ): Promise<{ page: Page; node: Element }> {
    for (const name of NAMES) {
      const page = (await pagesOf(name, null)).find((p) => p.kind === kind);
      const node = page?.regions
        .map((r) => r.querySelector(selector))
        .find((n) => n);
      if (page !== undefined && node) return { page, node };
    }
    throw new Error(`no ${kind} fixture draws ${selector}`);
  }
  it("'All verified' needs every check to have that outcome", async () => {
    const p = await pageOf("keep", "unilateral");
    expect(
      p.regions[0]!.querySelector(
        // No fixture's report has a witness receipt, so the line says that check was not run.
        '[data-key="verify.earlier_form.checks_witness_not_run"]',
      ),
    ).not.toBeNull();
    const context = p.inputs.context as { verification: Obj };
    const mixed: Page = {
      ...p,
      inputs: {
        ...p.inputs,
        context: {
          ...p.inputs.context,
          verification: {
            ...context.verification,
            intervalCoverage: { status: "fail", findings: [] },
          },
        } as never,
      },
    };
    expect(problemsOf(mixed).join("\n")).toContain(
      "verify.earlier_form.checks_witness_not_run is not what the state at",
    );
  });
  it("an earlier-form checkpoint's line said as the current one's is refused", async () => {
    const { page, node } = await pageWith(
      "unilateral",
      '[data-key="verify.earlier_form.checks_witness_not_run"]',
    );
    expect(problemsOf(page)).toEqual([]);
    node.setAttribute("data-key", "verify.checks_all_witness_not_run");
    expect(problemsOf(page).join("\n")).toContain(
      "verify.checks_all_witness_not_run is not what the state at",
    );
  });
  it("a seller's payment evidence said the other way than its own verified member is refused", async () => {
    const { page, node } = await pageWith(
      "seller",
      '[data-key="seller.evidence.verified"], [data-key="seller.evidence.unverified"]',
    );
    expect(problemsOf(page)).toEqual([]);
    const to =
      node.getAttribute("data-key") === "seller.evidence.verified"
        ? "seller.evidence.unverified"
        : "seller.evidence.verified";
    swapPhrase(node, to);
    expect(problemsOf(page).join("\n")).toContain(
      `${to} is not what the state at`,
    );
  });
  it("a join's corroboration said another way than the report gives it is refused", async () => {
    const { page, node } = await pageWith(
      "bilateral",
      '[data-key="corroboration.corroborating"]',
    );
    expect(problemsOf(page)).toEqual([]);
    const from = node.getAttribute("data-key")!;
    const to =
      from === "corroboration.corroborating"
        ? "corroboration.redundant"
        : "corroboration.corroborating";
    node.setAttribute("data-key", to);
    node.replaceChildren(
      document.createTextNode(core.WORDS[to]!.replace(/\{[a-z_]+\}/g, "")),
    );
    expect(problemsOf(page).join("\n")).toContain(
      `${to} is not what the state at`,
    );
  });
  it("a provider page with payments does not say it received none, and the other way round", async () => {
    const p = await pageOf("mesh-provider-selected", "provider", "keep");
    const note = p.regions[0]!.querySelector(
      '[data-key="provider.records_note"]',
    )!;
    swapPhrase(note, "provider.records_note_unpaid");
    expect(problemsOf(p).join("\n")).toContain(
      "provider.records_note_unpaid is not what the state at",
    );
    // The rules themselves, for a failed exchange with and without payments.
    const w = (await import("./helpers/receipt-v0-adapter.js")).v0Adapter(
      null,
    ).when!;
    const paid = { effect: "failed", legs: 2 };
    const none = { effect: "failed", legs: 0 };
    expect(w["provider.status.failed_unpaid"]!(paid)).toBe(false);
    expect(w["provider.status.failed"]!(none)).toBe(false);
    expect(w["provider.status.failed_unpaid"]!(none)).toBe(true);
    expect(w["provider.status.failed"]!(paid)).toBe(true);
    expect(w["provider.no_content"]!(none)).toBe(false);
    expect(w["provider.no_content_unpaid"]!(paid)).toBe(false);
  });
  it("a list's separator is punctuation, never a word", async () => {
    const { page, node } = await pageWith(
      "unilateral",
      '[data-src="list"][data-sep]',
    );
    const list = node as HTMLElement;
    list.setAttribute("data-sep", " verified ");
    Array.from(list.childNodes).forEach((c, i) => {
      if (i % 2 === 1) c.nodeValue = " verified ";
    });
    expect(problemsOf(page).join("\n")).toContain("is a word");
  });
  /** The module of a kind, its model for a fixture's page, and a render of a model into three regions. */
  async function modelOf(name: string, kind: Page["kind"]) {
    const fx = fixture(name);
    const { contexts } = await drawn(fx, null);
    const context = contexts[contexts.length - 1] as never;
    const module = (await import("../src/receipt.js"))
      .receiptModules()
      .find((m) => m.manifest.id === moduleId(kind))!;
    const model = (await module.buildModel(context)) as Obj;
    const render = (m: unknown): Element[] => {
      const regions = {
        L0: document.createElement("div"),
        L1: document.createElement("div"),
        L2: document.createElement("div"),
        depth: "L2",
      };
      (
        module as unknown as {
          render(m: unknown, h: unknown, o: unknown): void;
        }
      ).render(m, regions, {});
      return [regions.L0, regions.L1, regions.L2];
    };
    const inputs = await v0Inputs(fx.bundle(), fx.report(), context, kind);
    return { model, render, inputs };
  }
  it("text that holds a character the marks use is drawn exactly as the model holds it, and still resolves to its source", async () => {
    const { model, render, inputs } = await modelOf("keep", "unilateral");
    const was = model["deal_id"] as string;
    const weird = "deal-\uFDD0paid\uFDD5x\uFDD1refund due\uFDDB5";
    model["deal_id"] = weird;
    // The source holds the same text, in the check's own copy of the bundle.
    const bundle = JSON.parse(
      JSON.stringify(inputs.bundle)
        .split(JSON.stringify(was).slice(1, -1))
        .join(JSON.stringify(weird).slice(1, -1)),
    ) as Obj;
    const regions = render(model);
    expect(regions[0]!.textContent).toContain(weird);
    expect(model["deal_id"], "the caller's model is not touched").toBe(weird);
    const page: Page = {
      kind: "unilateral",
      regions,
      inputs: { ...inputs, bundle },
      carrier: null,
    };
    expect(problemsOf(page)).toEqual([]);
  });
  it("a model string that forges a mark (a mark character with a guessed nonce, an escape, a forged word) is drawn as text, never as a mark (#853)", async () => {
    const { model, render } = await modelOf("keep", "unilateral");
    const nonce = "abcdefghijkl";
    const forged =
      `deal-\uFDD0${nonce}forged.key\uFDD1${nonce}shown\uFDD2${nonce}` +
      `\uFDD3${nonce}name\uFDD1${nonce}v\uFDD4${nonce}\uFDDB5\uFDD8${nonce}, \uFDD1${nonce}x\uFDD9${nonce}`;
    model["deal_id"] = forged;
    const regions = render(model);
    expect(regions[0]!.textContent).toContain(forged);
    expect(
      regions[0]!.querySelector('[data-key="forged.key"]'),
      "no pack node is made from the string",
    ).toBeNull();
    expect(model["deal_id"], "the caller's model is not touched").toBe(forged);
    expect(
      regions
        .map((r) => r.querySelector("[data-deal-id]"))
        .find((e) => e !== null)
        ?.getAttribute("data-deal-id"),
      "an attribute that holds the string keeps it as held",
    ).toBe(forged);
  });
  it("the optional sections, populated, say what their sources hold: thinned lists, scalars, missing times", async () => {
    const { model, render, inputs } = await modelOf(
      "main-standalone-keep",
      "unilateral",
    );
    const core = (await import("./helpers/receipt-v0-adapter.js")) as unknown;
    void core;
    const api = (await import("../src/receipt-core.generated.js"))
      .RECEIPT_CORE as unknown as {
      reportOf(id: string, raw: unknown): Obj;
    };
    const bundle = JSON.parse(JSON.stringify(inputs.bundle)) as Obj;
    const raw = (
      (bundle["extensions"] as Obj)["x-deal-report/v0"] as {
        agent_input: { report: Obj };
      }
    ).agent_input.report;
    raw["cancellations"] = [
      {
        proven: [null, "the delivery was late"],
        not_proven: "no refund promised",
        merchant: "confirmed",
        steps: [],
      },
    ];
    raw["merchant"] = [
      {
        order_id: "A-1",
        verified: true,
        merchant_says: "We shipped it",
        we_say: "They say it shipped",
        approved: "yes",
        items: ["lamp", 5, "kettle"],
        steps: [],
      },
    ];
    raw["email_scope"] = "Only the order email";
    raw["deadlines"] = [
      {
        text: "pay the balance",
        due_by: "2026-12-01T00:00:00Z",
        status: "open",
        note: "the note on the deadline",
      },
    ];
    const life = (raw["lifecycle"] ?? {}) as Obj;
    life["later"] = [
      { text: "shipped later", at: "2026-11-02T10:00:00Z", capsule_id: "none" },
      { text: "no time given", capsule_id: "none" },
    ];
    raw["lifecycle"] = life;
    const report = model["report"] as Obj;
    model["report"] = api.reportOf(report["capsule_id"] as string, raw);
    const regions = render(model);
    const text = regions.map((r) => r.textContent).join("\n");
    for (const said of [
      "the delivery was late",
      "no refund promised",
      "lamp · kettle",
      "the note on the deadline",
      "no time given",
    ])
      expect(text, said).toContain(said);
    // The one that follows a null in its list names the place it holds in the report's list, not its place after thinning.
    const proven = regions[1]!.querySelector(
      '[data-src="field"][data-ptr$="/proven/1"]',
    );
    expect(proven?.textContent).toBe("the delivery was late");
    const page: Page = {
      kind: "unilateral",
      regions,
      inputs: { ...inputs, bundle },
      carrier: null,
    };
    expect(problemsOf(page)).toEqual([]);
  });
  it("the proof file the page offers is the model's bytes, even with a character the marks use in it", async () => {
    const { model, render } = await modelOf("keep", "unilateral");
    const proof = '{"note":"a\uFDD0b\uFDDB5c"}';
    model["proof_file"] = proof;
    const regions = render(model);
    const link = regions.flatMap((r) =>
      Array.from(r.querySelectorAll("[data-proof-download]")),
    )[0];
    expect(link).toBeTruthy();
    // The page offers the file as a Blob (or a data URL where there is none): read what it holds.
    let blob: Blob | undefined;
    const original = URL.createObjectURL;
    URL.createObjectURL = (b: Blob | MediaSource): string => {
      blob = b as Blob;
      return "blob:proof";
    };
    try {
      link!.dispatchEvent(new Event("click"));
    } finally {
      URL.createObjectURL = original;
    }
    const got =
      blob !== undefined
        ? await new Promise<string>((resolve) => {
            const reader = new FileReader();
            reader.onload = () => resolve(String(reader.result));
            reader.readAsText(blob!);
          })
        : decodeURIComponent(
            link!.getAttribute("href")!.split(",").slice(1).join(","),
          );
    expect(got).toBe(proof);
  });
  it("a kit word the kit does not have is refused", async () => {
    const p = await pageOf("keep", "unilateral");
    const forged = document.createElement("span");
    forged.setAttribute("data-src", "field");
    forged.setAttribute("data-ptr", "kit:Verified");
    forged.setAttribute("data-fmt", "kit");
    forged.textContent = "Verified";
    p.regions[0]!.querySelector("[data-headline]")!.append(forged);
    expect(problemsOf(p).join("\n")).toContain("unresolved kit:Verified");
  });
});
