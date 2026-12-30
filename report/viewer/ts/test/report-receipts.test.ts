// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#228: on a contract report whose claims are deals, each deal
// line opens the receipt module over the receipt bundle the page carries for
// that deal (the page's `receipts` option, deal id -> the bundle's JSON text).
// A stand-in receipt module takes the place of evidencebook's deal view here
// so every case runs fast in jsdom; report-receipts-browser.test.ts runs the
// real deal view in Chrome.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import { bundleDigest } from "@action-state-group/agent-action-capsule";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import type {
  PresentationManifest,
  PresentationModule,
} from "../src/presentation-registry.js";
import type { DealReceiptEntry } from "../src/generic-report-view.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { WAIT_CEILING_MS } from "./helpers/hang-ceiling.js";

type Obj = Record<string, unknown>;
const data = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8");

const DEAL_VIEW = JSON.parse(
  data("deal-presentation-ambiguity", "capsulectl.deal-view.manifest.json"),
) as PresentationManifest;

/** A receipt module that draws the deal id the bundle names, as deal-view draws a receipt. */
const standIn: PresentationModule<string> = {
  manifest: DEAL_VIEW,
  canRender: () => true,
  buildModel: (context) => {
    const bundle = context.bundle as Obj;
    const input = ((bundle.disclosures as Obj)[bundle.root as string] as Obj)
      .agent_input as Obj;
    return (input["x-deal-v0"] as Obj).deal_id as string;
  },
  render: (model, host) => {
    const line = document.createElement("p");
    line.dataset.standInReceipt = model;
    line.textContent = `receipt of ${model}`;
    // What the host handed the module about whose copy this is.
    line.dataset.copy =
      (host as { trust?: { copy?: string } }).trust?.copy ?? "";
    line.dataset.guestRun = String(
      (host as { guestRun?: boolean }).guestRun ?? false,
    );
    host.L1.append(line);
  },
};

/** A deal receipt bundle (an x-deal-v0 bundle naming `dealId`), sealed so it verifies, as JSON text. */
async function receiptText(dealId: string): Promise<string> {
  const bundle = JSON.parse(
    data("deal-presentation-ambiguity", "unilateral-deal-bundle.json"),
  ) as Obj;
  const input = (((bundle.disclosures as Obj).root as Obj).agent_input as Obj)[
    "x-deal-v0"
  ] as Obj;
  input.deal_id = dealId;
  // The fixture's pointer names a report it does not carry, which a page
  // refuses (actionstate#4165): this copy names none and has no deal steps.
  bundle.extensions = { "x-deal-v0": {} };
  const { bundle: sealed } = await sealEvidenceBundle(bundle);
  return JSON.stringify(sealed);
}

/** The Result with claims `d1::req-1`, `d2::req-2` and `plain` (no deal), each claim named in `subjects` carrying that `subject_bundle` digest (Evidence Result §4.5). */
function dealsResult(
  subjects: Record<string, string> = {},
  contracts: Record<string, string> = {},
): Obj {
  const bundle = JSON.parse(data("result-root-bundle.json")) as Obj;
  bundle.extensions = {
    ...((bundle.extensions as Obj | undefined) ?? {}),
    "contract-report/v1": {},
  };
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  const names: Record<string, string> = {
    "claim-1": "d1::req-1",
    "claim-2": "d2::req-2",
    "claim-3": "plain",
  };
  for (const claim of doc.claims as Obj[]) {
    claim.id = names[claim.id as string]!;
    const contract = contracts[claim.id as string];
    if (contract !== undefined) claim.contract_ref = contract;
    const digest = subjects[claim.id as string];
    if (digest !== undefined)
      claim.subject_bundle = { digest_alg: "SHA-256", digest };
  }
  const buckets = (doc.aggregate as Obj).buckets as Record<string, string[]>;
  for (const key of Object.keys(buckets))
    buckets[key] = buckets[key]!.map((id) => names[id]!);
  return bundle;
}

async function draw(
  receipts: Record<string, DealReceiptEntry> | undefined,
  withModule = true,
  receiptDeals?: Record<string, string>,
  subjects?: Record<string, string>,
  trust?: { copy: "shared" | "private" },
  guestRun?: boolean,
  contracts?: Record<string, string>,
): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(dealsResult(subjects, contracts));
  const root = document.createElement("main");
  document.body.append(root);
  const registry = createPresentationRegistry();
  if (withModule) registry.register(standIn);
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    registry,
    ...(receipts === undefined ? {} : { receipts }),
    ...(receiptDeals === undefined ? {} : { receiptDeals }),
    ...(trust === undefined ? {} : { trust }),
    ...(guestRun === undefined ? {} : { guestRun }),
  });
  return root;
}

const claim = (root: HTMLElement, id: string): HTMLElement =>
  root.querySelector<HTMLElement>(`[data-claim-ref="${id}"]`)!;
// Opening a receipt is async (it verifies the bundle, then resolves a
// module): wait until the claim's panel says how it ended, never a fixed
// delay, which a loaded machine outruns (#406).
const settle = (scope: Element): Promise<void> =>
  vi.waitFor(
    () => {
      if (
        !scope.querySelector(".rcpt-panel")?.hasAttribute("data-receipt-state")
      )
        throw new Error("the receipt has not finished opening");
    },
    { timeout: WAIT_CEILING_MS, interval: 5 },
  );

describe("a deal line's receipt", () => {
  it("draws nothing on a page that carries no receipts, though claim ids contain ::", async () => {
    const root = await draw(undefined);
    expect(root.querySelector('[data-claim-ref="d1::req-1"]')).not.toBeNull();
    expect(root.querySelector(".rcpt")).toBeNull();
    expect(root.textContent).not.toContain("not carried");
  });

  it("gives a carried deal an open control, an uncarried deal a fixed line and no control, and a claim with no deal nothing", async () => {
    const root = await draw({ d1: await receiptText("d1") });
    const carried = claim(root, "d1::req-1");
    expect(
      carried.querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
        .textContent,
    ).toBe("Open receipt");
    expect(carried.querySelector(".rcpt-panel")!.hasAttribute("hidden")).toBe(
      true,
    );
    const missing = claim(root, "d2::req-2");
    expect(
      missing.querySelector('[data-receipt="not-carried"]')!.textContent,
    ).toBe("Receipt not carried with this page.");
    expect(missing.querySelector("button")).toBeNull();
    // never "no record": that is the node's refusal, not this page's state
    expect(
      [...root.querySelectorAll(".rcpt")]
        .map((line) => line.textContent)
        .join(" "),
    ).not.toMatch(/no record/iu);
    expect(claim(root, "plain").querySelector(".rcpt")).toBeNull();
  });

  it("takes each claim's deal from the builder's receiptDeals, not its id's prefix, and draws no line for a claim it leaves out (evidencebook#116)", async () => {
    const root = await draw(
      { "deal::A": await receiptText("deal::A"), d1: null, "deal-P": null },
      true,
      { "d1::req-1": "deal::A", plain: "deal-P" },
    );
    const a = claim(root, "d1::req-1");
    expect(a.querySelector<HTMLElement>(".rcpt")!.dataset.receiptDeal).toBe(
      "deal::A",
    );
    a.querySelector<HTMLButtonElement>('button[data-receipt="open"]')!.click();
    await settle(a);
    expect(
      a.querySelector<HTMLElement>("[data-stand-in-receipt]")!.dataset
        .standInReceipt,
    ).toBe("deal::A");
    expect(claim(root, "d2::req-2").querySelector(".rcpt")).toBeNull();
    const plain = claim(root, "plain");
    expect(plain.querySelector<HTMLElement>(".rcpt")!.dataset.receiptDeal).toBe(
      "deal-P",
    );
    expect(plain.querySelector('[data-receipt="withheld"]')).not.toBeNull();
  });

  it("opens a carried receipt of a guest run as one (#1110)", async () => {
    for (const guestRun of [true, undefined]) {
      const root = await draw(
        { d1: await receiptText("d1") },
        true,
        undefined,
        undefined,
        undefined,
        guestRun,
      );
      const line = claim(root, "d1::req-1");
      line
        .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
        .click();
      await settle(line);
      expect(
        line.querySelector<HTMLElement>("[data-stand-in-receipt]")!.dataset
          .guestRun,
      ).toBe(String(guestRun ?? false));
    }
  });

  it("opens a carried receipt in a shared report as a shared copy, and in an own report with no copy (#618)", async () => {
    for (const trust of [{ copy: "shared" as const }, undefined]) {
      const root = await draw(
        { d1: await receiptText("d1") },
        true,
        undefined,
        undefined,
        trust,
      );
      const carried = claim(root, "d1::req-1");
      carried
        .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
        .click();
      await settle(carried);
      expect(
        carried.querySelector<HTMLElement>("[data-stand-in-receipt]")!.dataset
          .copy,
      ).toBe(trust?.copy ?? "private");
    }
  });

  it("gives no claim a receipt line when receiptDeals names none, whatever its id", async () => {
    const root = await draw({ d1: null }, true, {});
    for (const id of ["d1::req-1", "d2::req-2", "plain"])
      expect(claim(root, id).querySelector(".rcpt")).toBeNull();
  });

  it("says a receipt the holder's disclosure policy keeps off the page is kept off on purpose, apart from one not carried", async () => {
    const root = await draw({ d1: null });
    const kept = claim(root, "d1::req-1");
    expect(kept.querySelector('[data-receipt="withheld"]')!.textContent).toBe(
      "The holder's disclosure policy keeps this receipt off this page.",
    );
    expect(kept.querySelector("button")).toBeNull();
    // a deal missing from the setting is a page built wrong, and says so
    expect(
      claim(root, "d2::req-2").querySelector('[data-receipt="not-carried"]')!
        .textContent,
    ).toBe("Receipt not carried with this page.");
  });

  it("says a deal with no receipt yet had not closed when the page was built, apart from not carried and withheld, with no control", async () => {
    const root = await draw({
      d1: { state: "not-closed" },
      d2: null,
    });
    const open = claim(root, "d1::req-1");
    expect(open.querySelector('[data-receipt="not-closed"]')!.textContent).toBe(
      "No receipt: this deal had not closed when this page was built.",
    );
    expect(open.querySelector("button")).toBeNull();
    expect(open.textContent).not.toContain("not carried");
    expect(open.textContent).not.toMatch(/never/iu);
    expect(
      claim(root, "d2::req-2").querySelector('[data-receipt="withheld"]'),
    ).not.toBeNull();
  });

  it("says an unsealed deal has no receipt, in Sherlock's words (2026-12-23, #2481), apart from not carried, with no control", async () => {
    const root = await draw({
      d1: { state: "unsealed" },
      d2: null,
    });
    const line = claim(root, "d1::req-1");
    expect(line.querySelector('[data-receipt="unsealed"]')!.textContent).toBe(
      "No receipt: this node sealed no deal for this exchange.",
    );
    expect(line.querySelector("button")).toBeNull();
    expect(line.querySelector('[data-receipt="not-carried"]')).toBeNull();
    expect(line.textContent).not.toContain("not carried");
  });

  it("draws the unsealed deals' claims apart from the sealed deals' under a count of deals, each deal counted once however many claims it has, and no list of ids (#2481)", async () => {
    const apart = (root: HTMLElement): Element | null =>
      root.querySelector('[data-section="unsealed-deals"]');
    const both = await draw({
      d1: { state: "unsealed" },
      d2: { state: "unsealed" },
    });
    expect(apart(both)!.querySelector("h2")!.textContent).toBe(
      "2 deals with no receipt",
    );
    expect(
      apart(both)!.querySelector('[data-claim-ref^="d1::"]'),
    ).not.toBeNull();
    expect(
      apart(both)!.querySelector('[data-claim-ref^="d2::"]'),
    ).not.toBeNull();
    // the heading says it once: the sentence is on each claim line, not on a list of ids
    expect(apart(both)!.querySelector("ul.unsealed-deals")).toBeNull();

    // the sealed deals' claims stay outside, drawn before the unsealed section
    const mixed = await draw({
      d1: { state: "unsealed" },
      d2: null,
    });
    const section = apart(mixed)!;
    expect(section.querySelector("h2")!.textContent).toBe(
      "1 deal with no receipt",
    );
    expect(section.querySelector('[data-claim-ref^="d1::"]')).not.toBeNull();
    expect(section.querySelector('[data-claim-ref^="d2::"]')).toBeNull();
    const sealedClaim = claim(mixed, "d2::req-2");
    expect(section.contains(sealedClaim)).toBe(false);
    expect(
      sealedClaim.compareDocumentPosition(section) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    // three claims filed under one unsealed deal count as one deal
    const same = await draw({ x: { state: "unsealed" } }, true, {
      "d1::req-1": "x",
      "d2::req-2": "x",
      plain: "x",
    });
    expect(apart(same)!.querySelector("h2")!.textContent).toBe(
      "1 deal with no receipt",
    );
  });

  it("keeps each contract's heading when the split leaves one contract in each part (module spec section 2)", async () => {
    const root = await draw(
      { d1: { state: "unsealed" }, d2: null },
      true,
      undefined,
      undefined,
      undefined,
      undefined,
      { "d1::req-1": "ec:a@1", "d2::req-2": "ec:b@1", plain: "ec:b@1" },
    );
    const section = root.querySelector('[data-section="unsealed-deals"]')!;
    expect(section.querySelector('[data-contract="ec:a@1"]')).not.toBeNull();
    const sealed = claim(root, "d2::req-2");
    expect(sealed.closest('[data-contract="ec:b@1"]')).not.toBeNull();
    expect(section.contains(sealed)).toBe(false);
  });

  it("says why where the entry names a reason (#2481)", async () => {
    for (const [reason, text] of [
      ["paid", "No receipt: this node sealed no deal for this exchange."],
      [
        "served",
        "No receipt: this node sealed no deal for this exchange. This node served the request; only the payer's node seals the deal.",
      ],
      [
        "no_invoice",
        "No receipt: this node sealed no deal for this exchange. Its records show no invoice.",
      ],
      [
        "missed",
        "No receipt: this node sealed no deal for this exchange. It was paid, on a version that should have sealed one.",
      ],
      [
        "records_only",
        "No receipt: the records read for this report show the terms or payment for this exchange, but not the exchange itself.",
      ],
    ] as const) {
      const root = await draw({ d1: { state: "unsealed", reason }, d2: null });
      expect(
        claim(root, "d1::req-1").querySelector('[data-receipt="unsealed"]')!
          .textContent,
      ).toBe(text);
    }
  });

  it("counts the missed and the paid deals apart from the rest, in that order (#2481)", async () => {
    const headings = (root: HTMLElement): (string | null)[] =>
      [...root.querySelectorAll('[data-section="unsealed-deals"] h2')].map(
        (h) => h.textContent,
      );
    expect(
      headings(
        await draw({
          d1: { state: "unsealed", reason: "paid" },
          d2: { state: "unsealed", reason: "missed" },
        }),
      ),
    ).toEqual([
      "Problem: 1 paid deal with no receipt, made on a version that should have sealed it",
      "1 other paid deal with no receipt",
    ]);
    expect(
      headings(
        await draw({
          d1: { state: "unsealed", reason: "served" },
          d2: { state: "unsealed", reason: "paid" },
        }),
      ),
    ).toEqual(["1 paid deal with no receipt", "1 other deal with no receipt"]);
  });

  it("draws no unsealed section when no deal is unsealed, and keeps a sealed deal with no entry as not carried", async () => {
    const root = await draw({ d1: { state: "not-closed" }, d2: null });
    expect(root.querySelector('[data-section="unsealed-deals"]')).toBeNull();
    const missing = await draw({ d1: { state: "unsealed" } });
    expect(
      claim(missing, "d2::req-2").querySelector('[data-receipt="not-carried"]')!
        .textContent,
    ).toBe("Receipt not carried with this page.");
  });

  it("never shows the built-wrong line on a page whose every deal is a receipt, withheld or not closed", async () => {
    const root = await draw({
      d1: await receiptText("d1"),
      d2: { state: "not-closed" },
    });
    expect(root.textContent).not.toContain("Receipt not carried");
    expect(root.querySelector('[data-receipt="not-carried"]')).toBeNull();
  });

  it("reads an object entry it does not know as not carried, so a typo never reads as the benign line", async () => {
    const root = await draw({
      d1: { state: "not_closed" } as unknown as DealReceiptEntry,
      d2: { state: "not-closed" },
    });
    expect(
      claim(root, "d1::req-1").querySelector('[data-receipt="not-carried"]')!
        .textContent,
    ).toBe("Receipt not carried with this page.");
  });

  it("opens the receipt module under its own claim, only that deal's receipt, and closes and reopens without drawing twice", async () => {
    const root = await draw({
      d1: await receiptText("deal-one"),
      d2: await receiptText("deal-two"),
    });
    const first = claim(root, "d1::req-1");
    const button = first.querySelector<HTMLButtonElement>(
      'button[data-receipt="open"]',
    )!;
    button.click();
    await settle(first);
    expect(first.querySelector(".rcpt-panel")!.hasAttribute("hidden")).toBe(
      false,
    );
    expect(button.textContent).toBe("Close receipt");
    expect(
      first
        .querySelector("[data-stand-in-receipt]")!
        .getAttribute("data-stand-in-receipt"),
    ).toBe("deal-one");
    // the other deal is untouched until it is opened
    expect(
      claim(root, "d2::req-2").querySelector("[data-stand-in-receipt]"),
    ).toBeNull();
    button.click();
    expect(first.querySelector(".rcpt-panel")!.hasAttribute("hidden")).toBe(
      true,
    );
    // Reopening shows the drawn receipt again and starts no second open: an
    // open disables the button at once, before it awaits anything.
    button.click();
    expect(button.disabled).toBe(false);
    expect(first.querySelectorAll("[data-stand-in-receipt]")).toHaveLength(1);
    claim(root, "d2::req-2")
      .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
      .click();
    await settle(claim(root, "d2::req-2"));
    expect(
      claim(root, "d2::req-2")
        .querySelector("[data-stand-in-receipt]")!
        .getAttribute("data-stand-in-receipt"),
    ).toBe("deal-two");
    expect(root.querySelectorAll("[data-stand-in-receipt]")).toHaveLength(2);
  });

  it("says the page has no viewer for a receipt when no receipt module takes it, and draws no fallback page", async () => {
    const root = await draw({ d1: await receiptText("d1") }, false);
    const first = claim(root, "d1::req-1");
    first
      .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
      .click();
    await settle(first);
    const panel = first.querySelector(".rcpt-panel")!;
    expect(panel.getAttribute("data-receipt-state")).toBe("no-module");
    expect(panel.textContent).toBe(
      "This page has no viewer for this kind of receipt, so it is not shown.",
    );
    expect(panel.querySelector("[data-core-strip], .cv-shell-bar")).toBeNull();
  });

  it("says a receipt could not be read when it is not JSON, and that it did not pass its checks when it does not verify, and the report stays", async () => {
    const root = await draw({
      d1: "this is not json",
      d2: JSON.stringify({ bundle_kind: "evidence-bundle/v2", records: [] }),
    });
    for (const [id, state, words] of [
      [
        "d1::req-1",
        "unreadable",
        "This receipt could not be read, so it is not shown. The rest of the report is unchanged.",
      ],
      [
        "d2::req-2",
        "unverified",
        "This receipt did not pass its checks, so it is not shown. The rest of the report is unchanged.",
      ],
    ] as const) {
      const line = claim(root, id);
      line
        .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
        .click();
      await settle(line);
      expect(line.querySelector(".rcpt-panel")!.textContent).toBe(words);
      expect(
        line.querySelector(".rcpt-panel")!.getAttribute("data-receipt-state"),
      ).toBe(state);
    }
    expect(root.querySelectorAll("[data-claim-ref]")).toHaveLength(3);
    expect(root.querySelector('[data-page="contract-report"]')).not.toBeNull();
  });
});

// capsule-viewer#353: a claim's `subject_bundle` (agent-action-capsule
// Evidence Result §4.5) names the one receipt bundle the producer meant, by
// its bundle digest. The page compares a carried receipt with it before it
// draws anything for the claim.
describe("a deal line's receipt against the claim's subject_bundle", () => {
  const digestOf = async (text: string): Promise<string> =>
    bundleDigest(JSON.parse(text) as Record<string, unknown>);
  const DIFFERENT =
    "This receipt is not the one this report names for this deal, so it is not shown. The rest of the report is unchanged.";

  it("opens a receipt whose bundle digest is the one the claim names, and draws it with its own checks", async () => {
    const text = await receiptText("deal-one");
    const root = await draw({ d1: text }, true, undefined, {
      "d1::req-1": await digestOf(text),
    });
    const line = claim(root, "d1::req-1");
    expect(line.querySelector('[data-receipt="different"]')).toBeNull();
    line
      .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
      .click();
    await settle(line);
    expect(
      line.querySelector<HTMLElement>("[data-stand-in-receipt]")!.dataset
        .standInReceipt,
    ).toBe("deal-one");
  });

  it("says a receipt filed under the claim's deal is a different one when its digest is not the one named, with no control, never as a load or check failure", async () => {
    const meant = await receiptText("deal-one");
    const filed = await receiptText("deal-two");
    const root = await draw({ d1: filed }, true, undefined, {
      "d1::req-1": await digestOf(meant),
    });
    const line = claim(root, "d1::req-1");
    expect(line.querySelector('[data-receipt="different"]')!.textContent).toBe(
      DIFFERENT,
    );
    expect(line.querySelector("button")).toBeNull();
    expect(line.querySelector(".rcpt-panel")).toBeNull();
    expect(line.textContent).not.toMatch(/could not be read|did not pass/u);
    expect(root.querySelector("[data-stand-in-receipt]")).toBeNull();
  });

  it("matches the same bundle re-serialized with other whitespace and key order, since the digest is over its JCS form", async () => {
    const text = await receiptText("deal-one");
    const reordered = (value: unknown): unknown =>
      Array.isArray(value)
        ? value.map(reordered)
        : typeof value === "object" && value !== null
          ? Object.fromEntries(
              Object.entries(value as Obj)
                .reverse()
                .map(([k, v]) => [k, reordered(v)]),
            )
          : value;
    const respaced = JSON.stringify(reordered(JSON.parse(text)), null, 3);
    expect(respaced).not.toBe(text);
    const root = await draw({ d1: respaced }, true, undefined, {
      "d1::req-1": await digestOf(text),
    });
    const line = claim(root, "d1::req-1");
    expect(line.querySelector('[data-receipt="different"]')).toBeNull();
    expect(line.querySelector('button[data-receipt="open"]')).not.toBeNull();
  });

  it("checks each claim against its own named bundle, and leaves a claim with no subject_bundle paired by its key alone", async () => {
    const one = await receiptText("deal-one");
    const two = await receiptText("deal-two");
    const root = await draw({ d1: one, d2: two }, true, undefined, {
      "d1::req-1": await digestOf(two),
    });
    expect(
      claim(root, "d1::req-1").querySelector('[data-receipt="different"]'),
    ).not.toBeNull();
    // d2's claim names no bundle: today's control, no comparison
    expect(
      claim(root, "d2::req-2").querySelector('button[data-receipt="open"]'),
    ).not.toBeNull();
  });

  it("keeps the not carried, withheld and unreadable lines for a claim that names a bundle", async () => {
    const meant = await digestOf(await receiptText("deal-one"));
    const root = await draw(
      { d1: "this is not json", d2: null },
      true,
      undefined,
      {
        "d1::req-1": meant,
        "d2::req-2": meant,
        plain: meant,
      },
    );
    const unreadable = claim(root, "d1::req-1");
    expect(unreadable.querySelector('[data-receipt="different"]')).toBeNull();
    unreadable
      .querySelector<HTMLButtonElement>('button[data-receipt="open"]')!
      .click();
    await settle(unreadable);
    expect(
      unreadable
        .querySelector(".rcpt-panel")!
        .getAttribute("data-receipt-state"),
    ).toBe("unreadable");
    expect(
      claim(root, "d2::req-2").querySelector('[data-receipt="withheld"]'),
    ).not.toBeNull();
    // `plain` has no deal on this page, so nothing is drawn for it
    expect(claim(root, "plain").querySelector(".rcpt")).toBeNull();
  });

  it("draws the report when a carried receipt has no bundle digest (JSON with no JCS form), and says that receipt is not the named one", async () => {
    const meant = await digestOf(await receiptText("deal-one"));
    const odd = JSON.parse(await receiptText("deal-one")) as Obj;
    odd["x-fraction"] = 0.5; // JSON.parse reads it; JCS has no form for it
    const root = await draw(
      { d1: JSON.stringify(odd), d2: await receiptText("deal-two") },
      true,
      undefined,
      { "d1::req-1": meant },
    );
    expect(root.querySelector('[data-page="contract-report"]')).not.toBeNull();
    expect(root.querySelectorAll("[data-claim-ref]")).toHaveLength(3);
    const line = claim(root, "d1::req-1");
    expect(line.querySelector('[data-receipt="different"]')!.textContent).toBe(
      DIFFERENT,
    );
    expect(line.querySelector("button")).toBeNull();
    // the other deal's line is untouched
    expect(
      claim(root, "d2::req-2").querySelector('button[data-receipt="open"]'),
    ).not.toBeNull();
  });
});
