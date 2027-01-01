// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// actionstate#4117: an x-deal-v1 copy whose carried book was changed must not
// read passed, and no x-deal-v1 copy reads "Sealed" or "Checks passed": the
// page runs the digests and signatures of the book, not the deal rules.

import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  buildVerifiedBundleContext,
  jcs,
  sha256Hex,
} from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import { dealBookFailure } from "../src/deal-book-check.js";
import {
  createPresentationRegistry,
  OWN_COPY_NO_WITNESS_RECEIPT_LINE,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { PresentationRegistry } from "../src/presentation-registry.js";
import { receiptModules } from "../src/receipt.js";
import {
  CHECKS_PASSED_LIMIT,
  DEAL_PARTIAL_COMMAND,
  DEAL_PARTIAL_HEADLINE,
  DEAL_PARTIAL_LINE,
  trustGlyphState,
} from "../src/trust-glyph.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

const ROOT = resolve(process.cwd(), "..", "..", "..");
const VIEWER = resolve(process.cwd(), "..", "tests", "testdata", "deal-v1");
const SHARED = resolve(ROOT, "testdata", "deal-v1");
const json = (...path: string[]): any =>
  JSON.parse(readFileSync(resolve(...path), "utf8")); // eslint-disable-line @typescript-eslint/no-explicit-any

/** A pair or extension a vector gives as an object, or as the hex of its bytes. */
const given = (
  v: unknown,
): any =>  // eslint-disable-line @typescript-eslint/no-explicit-any
  typeof v === "string"
    ? JSON.parse(Buffer.from(v, "hex").toString("utf8"))
    : v;

/** An honest copy that, but for the deal rules, would read "Checks passed". */
const host = (): Obj => json(VIEWER, "cash", "cash-one.bundle.json");

/** A report that passes `bundle`, bound to it: what the page is told at its most favourable. */
async function passing(bundle: Obj): Promise<Obj> {
  const report = json(VIEWER, "cash", "cash-one.verify.json") as Obj;
  report["bundle_digest"] = (
    await buildVerifiedBundleContext(bundle)
  ).verification.bundleDigest;
  return report;
}

async function draw(bundle: Obj, verifierReport?: Obj): Promise<HTMLElement> {
  document.head.innerHTML = "";
  document.body.innerHTML = "";
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    registry,
    ...(verifierReport === undefined ? {} : { verifierReport }),
  });
  return root;
}

/** The words the page gives its mark: the headline and every glyph's accessible name. */
const headlines = (root: HTMLElement): string[] => [
  ...[...root.querySelectorAll("[data-trust-word]")].map(
    (n) => n.textContent ?? "",
  ),
  ...[...root.querySelectorAll("[data-trust-glyph][aria-label]")].map(
    (n) => n.getAttribute("aria-label") ?? "",
  ),
];

function expectNeitherSealedNorPassed(root: HTMLElement): void {
  for (const words of headlines(root))
    expect(["Sealed", "Checks passed"]).not.toContain(words);
  expect(root.textContent).not.toContain("Checks passed");
  expect(root.querySelector('[data-trust-glyph="sealed"]')).toBeNull();
  expect(root.querySelector('[data-trust-glyph="checked"]')).toBeNull();
}

const outcome = (root: HTMLElement): "failed" | "partial" | "incomplete" => {
  const state = root.dataset.trustState;
  if (state === "conflicting") return "failed";
  expect(["partial", "incomplete"]).toContain(state);
  return state as "partial" | "incomplete";
};

/** A host copy carrying a vector's book, and its report where it gives one. */
function carrying(extension: unknown, report?: unknown): Obj {
  const bundle = host();
  bundle["extensions"]["x-deal-v1"] = extension;
  if (report !== undefined) bundle["extensions"]["x-deal-report/v0"] = report;
  return bundle;
}

type Vector = {
  readonly set: string;
  readonly name: string;
  readonly refused: boolean;
  readonly bundle: () => Obj;
  readonly verify?: () => Obj;
};

function vectors(): Vector[] {
  const out: Vector[] = [];
  for (const [set, path] of [
    ["report-bundle", [SHARED, "report-bundle", "vectors.json"]],
    [
      "deal-go-report-bundle",
      [ROOT, "deal", "go", "testdata", "deal-v1-report-bundle", "vectors.json"],
    ],
  ] as const)
    for (const c of json(...path).cases)
      out.push({
        set,
        name: c.name,
        refused: c.want.error !== undefined,
        bundle: () => carrying(given(c.extension), given(c.report)),
      });
  for (const c of json(SHARED, "report-verify", "vectors.json").cases)
    out.push({
      set: "report-verify",
      name: c.name,
      refused: c.want.error !== undefined,
      bundle: () => {
        const bundle = host();
        bundle["extensions"]["x-deal-v1"].book = {
          agreement: given(c.first),
          relied_on: {},
        };
        bundle["extensions"]["x-deal-report/v0"] = given(c.report);
        return bundle;
      },
    });
  const agreement = json(SHARED, "own-words", "base.json").agreement;
  for (const c of json(SHARED, "own-words", "cases.json"))
    out.push({
      set: "own-words",
      name: c.name,
      refused: !c.ok,
      bundle: () =>
        carrying({
          sealed_report: "",
          book: { agreement, relied_on: {}, words: c.words },
        }),
    });
  for (const c of json(ROOT, "testdata", "x-deal-v1-mldsa", "vectors.json")
    .cases)
    out.push({
      set: "mldsa",
      name: c.name,
      refused: !c.valid,
      bundle: () => {
        const bundle = host();
        const pair = given(c.pair);
        const book = bundle["extensions"]["x-deal-v1"].book;
        if (c.kind === "book") book.relied_on[pair.record.capsule_id] = pair;
        else if (c.kind === "sent") book.offer = pair;
        else bundle["extensions"]["x-deal-report/v0"] = pair;
        return bundle;
      },
    });
  const golden = resolve(ROOT, "deal/go/internal/deal/testdata/deal-verify");
  for (const file of readdirSync(golden).sort()) {
    const m = /^(v1-.*|v0-with-a-v1-.*)\.rc47\.json$/u.exec(file);
    if (m === null) continue;
    out.push({
      set: "deal-verify",
      name: m[1]!,
      refused: json(golden, file).verdict === "INVALID",
      bundle: () => json(golden, `${m[1]}.json`),
    });
  }
  for (const name of [
    "tampered",
    "dropped-step",
    "missing-step",
    "failed-countersign",
  ])
    out.push({
      set: "viewer-failures",
      name,
      refused: true,
      bundle: () => json(VIEWER, "failures", `${name}.bundle.json`),
      verify: () => json(VIEWER, "failures", `${name}.verify.json`),
    });
  return out;
}

describe("every copy deal verify refuses (#4117)", () => {
  it("reads neither Sealed nor Checks passed, with and without capsulectl's report", async () => {
    const table: Record<string, Record<string, string[]>> = {};
    for (const v of vectors()) {
      if (!v.refused) continue;
      // With no report, then with one (the vector's own, else one passing it): the outcome listed is the second.
      expectNeitherSealedNorPassed(await draw(v.bundle()));
      const bundle = v.bundle();
      const root = await draw(
        bundle,
        v.verify === undefined ? await passing(bundle) : v.verify(),
      );
      expectNeitherSealedNorPassed(root);
      const read = outcome(root);
      ((table[v.set] ??= {})[read] ??= []).push(v.name);
    }
    await expect(`${JSON.stringify(table, null, 2)}\n`).toMatchFileSnapshot(
      "testdata/deal-book-check/refused-outcomes.json",
    );
  }, 300_000);

  it("and the copies it accepts hold on this page too", async () => {
    const failed: string[] = [];
    for (const v of vectors()) {
      // These two sets are grafted onto the host's book, so what the vector holds is not what the host's agreement cites.
      if (v.refused || v.set === "report-verify") continue;
      const why = await dealBookFailure(v.bundle());
      // A grafted offer of an accepted vector gets through its signature and details, to the citation.
      if (
        why !== null &&
        !(
          v.set === "mldsa" &&
          why === "the offer the agreement cites does not match what was sealed"
        )
      )
        failed.push(`${v.set}: ${v.name}: ${why}`);
    }
    for (const file of readdirSync(VIEWER, { recursive: true }) as string[]) {
      // seller-named is re-sealed by hand (its generator.mjs.txt) without recomputing the agreement's record id.
      if (
        !file.endsWith(".bundle.json") ||
        file.startsWith("failures") ||
        file.startsWith("seller-named")
      )
        continue;
      const why = await dealBookFailure(json(VIEWER, file));
      if (why !== null) failed.push(`${file}: ${why}`);
    }
    expect(failed).toEqual([]);
  }, 300_000);
});

const first = (value: Obj): Obj => Object.values(value)[0] as Obj;

/** One change to a carried part of the book, the record that sealed it left as it was. */
const CHANGES: readonly (readonly [string, (book: Obj) => void])[] = [
  [
    "the offer's item name (the #4117 case)",
    (b) => (b["offer"].agent_input.body.terms.item = "Another lamp"),
  ],
  ["the offer's signature", (b) => flip(b["offer"].record, "signature")],
  ["the offer's record", (b) => (b["offer"].record.action_id += "x")],
  ["the offer set to null", (b) => (b["offer"] = null)],
  ["the agreement's payload", (b) => (b["agreement"].payload.body.role += "x")],
  ["the agreement's header", (b) => (b["agreement"].header.seq += 1)],
  [
    "the agreement's signature",
    (b) => flip(b["agreement"].record, "signature"),
  ],
  [
    "the agreement unsigned",
    (b) => {
      delete b["agreement"].record.signature;
      delete b["agreement"].record.key_id;
    },
  ],
  ["no agreement", (b) => delete b["agreement"]],
  [
    "a relied-on payload",
    (b) => (first(b["relied_on"])["payload"].body.extra = "x"),
  ],
  [
    "a relied-on value under another id",
    (b) => {
      const [a, z] = Object.keys(b["relied_on"]) as [string, string];
      [b["relied_on"][a], b["relied_on"][z]] = [
        b["relied_on"][z],
        b["relied_on"][a],
      ];
    },
  ],
  ["no relied_on", (b) => delete b["relied_on"]],
  ["a member this page cannot read", (b) => (b["something"] = {})],
];

function flip(obj: Obj, member: string): void {
  const hex = obj[member] as string;
  const at = hex.length - 2;
  obj[member] =
    hex.slice(0, at) + (hex[at] === "0" ? "1" : "0") + hex.slice(at + 1);
}

const withOffer = (): Obj =>
  json(VIEWER, "money-direction", "sale-buyer.bundle.json");

async function expectFailedPage(root: HTMLElement): Promise<void> {
  expect(root.dataset.trustState).toBe("conflicting");
  expect(root.querySelector("[data-deal-failure]")).not.toBeNull();
  expect(root.querySelector("[data-deal-failure]")?.textContent).toContain(
    "A step was changed after it was sealed.",
  );
  expectNeitherSealedNorPassed(root);
}

describe("a changed book", () => {
  it.each(CHANGES)("fails the page: %s", async (_, change) => {
    const bundle = withOffer();
    change(bundle["extensions"]["x-deal-v1"].book);
    await expectFailedPage(await draw(bundle));
  });

  it("fails though the carried report of capsulectl passes it", async () => {
    const bundle = withOffer();
    bundle["extensions"]["x-deal-v1"].book.offer.agent_input.body.terms.item =
      "Another lamp";
    const report = json(
      VIEWER,
      "money-direction",
      "sale-buyer.verify.json",
    ) as Obj;
    report["bundle_digest"] = (
      await buildVerifiedBundleContext(bundle)
    ).verification.bundleDigest;
    await expectFailedPage(await draw(bundle, report));
  });

  it("fails an offer the agreement does not cite, genuine as it is", async () => {
    const bundle = withOffer();
    bundle["extensions"]["x-deal-v1"].book.offer = json(
      VIEWER,
      "cash",
      "cash-one.bundle.json",
    ).extensions["x-deal-v1"].book.offer;
    await expectFailedPage(await draw(bundle));
  });
});

/** capsulectl's report of the copy, saying how its witness check ended. */
function witnessed(status: "verified" | "failed"): Obj {
  const report = json(VIEWER, "cash", "cash-one.verify.json") as Obj;
  for (const e of report["extensions"] as Obj[])
    if (e["kind"] === "x-deal-v1")
      e["witnessed"] = { status, witness: "Action State's witness" };
  return report;
}

const pill = (root: HTMLElement): string =>
  root.querySelector(".cv-shell-bar .cv-pill")?.textContent ?? "";
const second = (root: HTMLElement): HTMLElement | null =>
  root.querySelector("[data-banner-witness-line]");

describe("an honest x-deal-v1 copy", () => {
  it("with no witness reads Checked in part, its own line first, the missing witness under it", async () => {
    const root = await draw(host(), await passing(host()));
    expect(root.dataset.trustState).toBe("partial");
    expect(root.querySelector("[data-trust-word]")?.textContent).toBe(
      DEAL_PARTIAL_HEADLINE,
    );
    expect(pill(root)).toBe(DEAL_PARTIAL_LINE + DEAL_PARTIAL_COMMAND);
    expect(root.querySelector(".cv-pill code")?.textContent).toBe(
      DEAL_PARTIAL_COMMAND,
    );
    // The holder's own page: the report answers nothing of the witness, so the line says where the page did not look.
    expect(second(root)?.textContent).toBe(OWN_COPY_NO_WITNESS_RECEIPT_LINE);
    const text = root.textContent ?? "";
    expect(text.indexOf(DEAL_PARTIAL_LINE)).toBeLessThan(
      text.indexOf(OWN_COPY_NO_WITNESS_RECEIPT_LINE),
    );
    expectNeitherSealedNorPassed(root);
  });

  it("with a witness the holder's verifier checked still reads Checked in part, the witness result below", async () => {
    const root = await draw(host(), witnessed("verified"));
    expect(root.dataset.trustState).toBe("partial");
    expect(root.querySelector('[data-trust-glyph="partial"]')).not.toBeNull();
    expect(pill(root)).toBe(DEAL_PARTIAL_LINE + DEAL_PARTIAL_COMMAND);
    expect(second(root)?.textContent).toMatch(/witness/iu);
    expect(second(root)?.textContent).not.toBe(CHECKS_PASSED_LIMIT);
    expectNeitherSealedNorPassed(root);
  });

  it("with a failed witness stays as it was: not passed, and no Checked in part", async () => {
    const root = await draw(host(), witnessed("failed"));
    expect(root.dataset.trustState).toBe("incomplete");
    expect(root.textContent).not.toContain(DEAL_PARTIAL_LINE);
    expectNeitherSealedNorPassed(root);
  });

  it("draws the open mark, witnessed or not", () => {
    const facts = { bannerState: "verified", dealRules: true } as const;
    expect(trustGlyphState({ ...facts, witness: "verified" })).toBe("partial");
    expect(trustGlyphState({ ...facts, witness: "absent" })).toBe("partial");
    expect(trustGlyphState({ ...facts, witness: "not-checked" })).toBe(
      "incomplete",
    );
    expect(
      trustGlyphState({
        ...facts,
        witness: "verified",
        bannerState: "failed",
      }),
    ).toBe("conflicting");
  });
});

describe("the line under Checked in part is part of the banner a module cannot touch (#4117)", () => {
  const REFUSED = "The presentation for this bundle failed.";

  /** A page drawn by one module, which does `act` to the core's second line. */
  async function drawnWith(
    act: (line: HTMLElement) => void,
  ): Promise<HTMLElement> {
    const registry = new PresentationRegistry();
    registry.register({
      manifest: {
        spec_version: "aac.presentation-manifest/v0",
        id: "org.example.line-test/v0",
        presentation_api: "aac.presentation-api/v0",
        runtime_min: "0.1.0",
        trust_class: "trusted-executable",
        requires: { bundle_kind: "evidence-bundle/v2" },
        audiences: ["*"],
        formats: ["html", "fragment", "embedded"],
        fallback: false,
        priority: 1000,
        executable: { carrier: "module-slot", script_sha256: "0".repeat(64) },
      },
      canRender: () => true,
      buildModel: () => ({}),
      render: (_model: unknown, slot: { L1: HTMLElement }) => {
        slot.L1.append("drawn by the module");
        act(
          slot.L1.ownerDocument.querySelector<HTMLElement>(
            "[data-banner-witness-line]",
          )!,
        );
      },
    } as never);
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(host(), root, undefined, {
      depth: "L2",
      registry,
      verifierReport: await passing(host()),
    });
    return root;
  }

  it("a page with the second line passes the banner-integrity check", async () => {
    const root = await drawnWith(() => {});
    expect(second(root)?.textContent).toBe(CHECKS_PASSED_LIMIT);
    expect(root.textContent).toContain("drawn by the module");
    expect(root.textContent).not.toContain(REFUSED);
  });

  it.each<[string, (line: HTMLElement) => void]>([
    ["changed", (line) => (line.textContent = "A witness vouched.")],
    ["removed", (line) => line.remove()],
    ["hidden", (line) => (line.style.display = "none")],
  ])("a module that leaves it %s is refused", async (_, act) => {
    const root = await drawnWith(act);
    expect(root.textContent).toContain(REFUSED);
    expect(root.textContent).not.toContain("drawn by the module");
    expect(second(root)?.textContent).toBe(CHECKS_PASSED_LIMIT);
    expect(second(root)?.style.display).toBe("");
  });
});

it("a file that is no x-deal-v1 copy, its witness missing, reads as before", async () => {
  const bundle = json(
    VIEWER,
    "..",
    "receipt",
    "main-standalone-keep.bundle.json",
  );
  expect(await dealBookFailure(bundle)).toBeNull();
  const root = await draw(bundle);
  expect(root.textContent).not.toContain(DEAL_PARTIAL_LINE);
  expect(second(root)).toBeNull();
  expect(pill(root)).toContain("No outside witness has vouched for this log");
});

/** A book member Go reads as absent when it is null (`ReportBook`: each is a pointer, map or slice). */
describe("an optional book member given as null", () => {
  it.each(["records", "received", "received_other", "opening", "words"])(
    "%s reads as left out",
    async (member) => {
      const bundle = host();
      bundle["extensions"]["x-deal-v1"].book[member] = null;
      expect(await dealBookFailure(bundle)).toBeNull();
      const root = await draw(bundle, await passing(bundle));
      expect(root.dataset.trustState).toBe("partial");
    },
  );

  // A raw value in Go, so a null offer is read and refused; agreement and relied_on are required.
  it.each(["offer", "agreement", "relied_on"])(
    "%s still fails the page",
    async (member) => {
      const bundle = withOffer();
      bundle["extensions"]["x-deal-v1"].book[member] = null;
      await expectFailedPage(await draw(bundle));
    },
  );
});

/** The keep copy's openings of what a deal was opened with (actionstate#4320), from the shared vectors. */
describe("a keep copy's opened_with openings", () => {
  const cases = (json(SHARED, "report-bundle", "vectors.json").cases as Obj[])
    .filter((c) => (c["name"] as string).startsWith("opened-with-"))
    .map((c) => [c["name"] as string, c] as const);
  // Refused by a rule the page does not run (digests only): an audience, a side, a deal, a committed text.
  const rulesOnly =
    /^opened-with-(on-a-|of-the-other-side|refundable-true|rail-empty|an-intent-of-another-deal)/u;
  const why = (c: Obj): Promise<string | null> =>
    dealBookFailure(carrying(given(c["extension"]), given(c["report"])));

  it("has the cases it reads", () => {
    const names = cases.map(([name]) => name);
    expect(names).toContain("opened-with-and-no-seller");
    expect(names).toContain("opened-with-seller-side");
    expect(names).toContain("opened-with-wrong-value");
  });

  it.each(cases.filter(([, c]) => c["want"].error === undefined))(
    "holds: %s",
    async (_, c) => expect(await why(c)).toBeNull(),
  );

  it.each(
    cases.filter(
      ([name, c]) => c["want"].error !== undefined && !rulesOnly.test(name),
    ),
  )("fails: %s", async (_, c) => expect(await why(c)).not.toBeNull());

  it("fails a part it cannot read, and takes a part given as null as left out", async () => {
    const [, c] = cases.find(([name]) => name === "opened-with-all-known")!;
    const bundle = carrying(given(c["extension"]), given(c["report"]));
    const opened =
      bundle["extensions"]["x-deal-v1"].book.opening["opened_with"];
    opened["rail"] = null;
    expect(await dealBookFailure(bundle)).toBeNull();
    opened["payee"] = opened["channel"];
    expect(await dealBookFailure(bundle)).toContain("cannot be read");
  });
});

it("names its digest of the offer as the agreement does", async () => {
  const book = withOffer()["extensions"]["x-deal-v1"].book;
  expect(await sha256Hex(jcs(book.offer.agent_input))).toBe(
    book.agreement.payload.body.offer.digest,
  );
});
