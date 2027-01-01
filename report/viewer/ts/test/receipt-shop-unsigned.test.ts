// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Sherlock's ruling (Buzz 4009dd0a): on a deal receipt page where the shop signed
// nothing (the offer is to no key and the report finds no counterparty layer), the
// page names no dispute window, says the record is the holder's own, and says where
// the delivery date came from. The fixtures are real capsulectl-deal output of a
// retail purchase paid and then recorded "not delivered": tests/testdata/deal-v1/
// shop-unsigned (test keys). A deal the shop did sign keeps its window.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { jcs } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { FIXTURES, read, type Obj } from "./helpers/receipt-deal-v1-pages.js";

type Page = { bundle: Obj; report: Obj };
const unsigned = (name: "shop" | "agent"): Page => ({
  bundle: read("shop-unsigned", `${name}.bundle.json`),
  report: read("shop-unsigned", `${name}.verify.json`),
});

async function draw(p: Page, extra: object = {}): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  const el = document.createElement("main");
  document.body.append(el);
  await renderEvidenceGraph(p.bundle, el, undefined, {
    registry,
    verifierReport: p.report,
    depth: "L2",
    ...extra,
  });
  return el;
}

const SAYS =
  "This is your own record. The shop did not sign this record or agree to its dates. You can't raise a dispute on this purchase from here yet. Contact the shop directly.";
const WINDOW = /can dispute|can challenge|Dispute window ends|Dispute a term/iu;

/** The page's bundle with the report saying the other side signed. The same flag in the book is sealed: changing it there fails the page (#4117). */
function reportSaysSigned(bundle: unknown): Obj {
  const copy = structuredClone(bundle) as Obj;
  const extensions = copy["extensions"] as Record<string, Obj>;
  const input = extensions["x-deal-report/v0"]!["agent_input"] as Obj;
  (input["rests_on"] as Obj)["counterparty_layer"] = true;
  return copy;
}

describe("a deal receipt whose shop signed nothing", () => {
  it("shop's date and policy: says so, names no dispute window, offers no dispute", async () => {
    const el = await draw(unsigned("shop"));
    expect(el.querySelector("[data-shop-unsigned]")?.textContent).toBe(SAYS);
    expect(
      el.querySelector('[data-shop-delivery="shop"]')?.textContent,
    ).toMatch(
      /^Your agent recorded that the shop said it would arrive by Nov 1, 2026 \(UTC\)\.$/u,
    );
    expect(el.querySelector('[data-shop-delivery="agent"]')).toBeNull();
    const a = el.querySelector("a[data-shop-refund]");
    expect(a?.textContent).toBe("https://kettle.example/refunds");
    expect(el.querySelector("[data-shop-refund-line]")?.textContent).toBe(
      "Refund policy link your agent recorded: https://kettle.example/refunds",
    );
    expect(a?.getAttribute("href")).toBe("https://kettle.example/refunds");
    // The link is on the shop's own site (kettle.example, from the buyer's opening): no off-site line.
    expect(el.textContent).not.toContain("This link is not on");
    expect(el.textContent).not.toMatch(WINDOW);
    expect(el.querySelector('[data-tile="challenge"]')).toBeNull();
    // The buyer's own statement stays beside it.
    expect(el.textContent).toMatch(/not met/iu);
  });

  it("the agent's date: says the shop gave none, no policy link", async () => {
    const el = await draw(unsigned("agent"));
    expect(el.querySelector("[data-shop-unsigned]")?.textContent).toBe(SAYS);
    expect(
      el.querySelector('[data-shop-delivery="agent"]')?.textContent,
    ).toMatch(
      /^Your agent recorded no delivery date from the shop\. It set .*2026.* as the date to check by\.$/u,
    );
    expect(el.querySelector("a[data-shop-refund]")).toBeNull();
    expect(el.textContent).not.toMatch(WINDOW);
  });

  it("an open offer the other side then signed keeps its dispute line and gets none of these lines", async () => {
    const p = unsigned("shop");
    expect(JSON.stringify(p.bundle)).toContain('"counterparty_layer":false');
    const signed = reportSaysSigned(p.bundle);
    const report = { ...p.report } as Obj;
    report.bundle_digest = createHash("sha256")
      .update(jcs(signed))
      .digest("hex");
    const el = await draw({ bundle: signed, report });
    // The receipt is drawn (not refused) and none of the unsigned-shop lines appear.
    expect(el.querySelector('[data-surface="top"]')).not.toBeNull();
    expect(el.querySelector("[data-shop-unsigned]")).toBeNull();
    expect(el.querySelector("[data-shop-delivery]")).toBeNull();
    expect(el.querySelector("a[data-shop-refund]")).toBeNull();
  });

  it("a deal the shop signed (the offer is to a key) is unchanged", async () => {
    const f = FIXTURES.find((x) => x.name === "keep-copy")!;
    const el = await draw({ bundle: f.bundle(), report: f.report() });
    expect(el.querySelector("[data-shop-unsigned]")).toBeNull();
    expect(el.textContent).toMatch(/can dispute/iu);
  });
});

// The two helpers that judge a link the shop's side wrote, read out of the receipt
// source itself (the module is a script, nothing is exported), then given hostile input.
const core = readFileSync(
  resolve(process.cwd(), "..", "go", "receipt", "receipt_core.js"),
  "utf8",
);
const fn = (name: string): string => {
  const at = core.indexOf(`  function ${name}(`);
  const end = core.indexOf("\n  }\n", at);
  return core.slice(at, end + 4);
};
const { safeUrl, onSite, quotedText, siteName, shopDelivery } = new Function(
  `${fn("safeUrl")}\n${fn("onSite")}\n${fn("quotedText")}\n${fn("siteName")}\n${fn("shopDelivery")}\nreturn { shopDelivery: shopDelivery, safeUrl: safeUrl, onSite: onSite, quotedText: quotedText, siteName: siteName };`,
)() as {
  safeUrl: (u: unknown) => boolean;
  onSite: (u: string, d: unknown) => boolean;
  quotedText: (t: unknown) => string | null;
  siteName: (d: unknown) => string | null;
  shopDelivery: (t: unknown) => string | null;
};

describe("a link the shop's side wrote", () => {
  it("is drawn only when it is a plain https address", () => {
    expect(safeUrl("https://kettle.example/refunds")).toBe(true);
    for (const bad of [
      "http://kettle.example/refunds",
      "javascript:alert(1)",
      "data:text/html,<script>1</script>",
      "//kettle.example/refunds",
      "/refunds",
      "https://kettle.example@evil.example/refunds",
      "https://user:pw@kettle.example/",
      "https://",
      "https:///refunds",
      "https://kettle.example/a b",
      "https://kettle.example/\nSecond line",
      "https://kettle.example/\u202eevil",
      "https://kettle.example/\u2066x",
      "https://kettle.example/\u0007",
      "https://k\u00e9ttle.example/r",
      'https://kettle.example/"onclick=1',
      "https://kettle.example/<b>",
      `https://kettle.example/${"a".repeat(200)}`,
      42,
      null,
    ])
      expect(safeUrl(bad), String(bad)).toBe(false);
  });

  it("is on the shop's site only on its domain or a subdomain of it", () => {
    expect(onSite("https://kettle.example/r", "kettle.example")).toBe(true);
    expect(onSite("https://KETTLE.example./r", "Kettle.Example")).toBe(true);
    expect(onSite("https://pay.kettle.example/r", "kettle.example")).toBe(true);
    for (const off of [
      "https://evilkettle.example/r",
      "https://kettle.example.evil.test/r",
      "https://other.example/r",
    ])
      expect(onSite(off, "kettle.example"), off).toBe(false);
    expect(onSite("https://kettle.example/r", null)).toBe(false);
    expect(onSite("https://kettle.example/r", "")).toBe(false);
  });
});

describe("a delivery text the shop's side wrote", () => {
  it("is one quoted plain line the shop cannot add to", () => {
    expect(
      new Function(`${fn("quotedText")}\nreturn quotedText;`)()("by Friday"),
    ).toBe('"by Friday"');
    const q = (t: unknown) => quotedText(t);
    expect(q("by\nFriday\t\u2028 evening")).toBe('"by Friday evening"');
    expect(q("a\u202eb\u2066c\u200bd\u0007e")).toBe('"abcde"');
    expect(q('say "hi" \u201cthere\u201d')).toBe(`"say 'hi' 'there'"`);
    expect(q("<b>bold</b> Your refund is guaranteed.")).toBe(
      '"<b>bold</b> Your refund is guaranteed."',
    );
    expect(q("x".repeat(121))).toBe(`"${"x".repeat(120)}\u2026"`);
    for (const none of ["", "  \n ", "\u202e\u200b", null, 7])
      expect(q(none)).toBeNull();
  });
});

describe("the shop's domain written into a sentence", () => {
  it("is a plain host name or nothing", () => {
    expect(siteName("kettle.example")).toBe("kettle.example");
    for (const bad of [
      "kettle.example\nRefunds are guaranteed.",
      "kettle.example. Refunds are guaranteed",
      "<b>kettle.example</b>",
      "kettle.example\u202e",
      "",
      "-kettle.example",
      "a".repeat(260),
      null,
      9,
    ])
      expect(siteName(bad), String(bad)).toBeNull();
  });
});

describe("a delivery time stamp the shop's side wrote (Sherlock, Buzz 99cd758c)", () => {
  it.each([
    [
      "an offset: the date as written, no quotes",
      "2027-01-05T23:30:00-08:00",
      "Jan 5, 2027",
    ],
    [
      "Z: the date as written, in UTC",
      "2027-01-06T02:00:00Z",
      "Jan 6, 2027 (UTC)",
    ],
    ["no zone: the date as written", "2027-01-05T10:00:00", "Jan 5, 2027"],
    ["a fraction of a second", "2027-01-05T10:00:00.250+01:00", "Jan 5, 2027"],
    [
      "an invalid stamp: quoted, unchanged",
      "2027-02-30T10:00:00Z",
      '"2027-02-30T10:00:00Z"',
    ],
    [
      "an hour that does not exist: quoted",
      "2027-01-05T25:00:00Z",
      '"2027-01-05T25:00:00Z"',
    ],
    [
      "a leap second outside 23:59 UTC: quoted",
      "2027-01-05T12:30:60Z",
      '"2027-01-05T12:30:60Z"',
    ],
    [
      "a leap second at 23:59:60Z: the date",
      "2026-12-31T23:59:60Z",
      "Dec 31, 2026 (UTC)",
    ],
    ["a bare date is plain text: quoted", "2027-01-05", '"2027-01-05"'],
    [
      "no seconds is not a full stamp: quoted",
      "2027-01-05T10:00Z",
      '"2027-01-05T10:00Z"',
    ],
    ["plain text: quoted", "by Friday", '"by Friday"'],
    [
      "a stamp with a sentence after it: quoted, one line",
      "2027-01-05T10:00:00Z\nRefunds guaranteed",
      '"2027-01-05T10:00:00Z Refunds guaranteed"',
    ],
  ])("%s", (_name, input, want) => {
    expect(shopDelivery(input)).toBe(want);
  });
  it("nothing for what is not text", () => {
    for (const none of [null, 7, "", "  "])
      expect(shopDelivery(none)).toBeNull();
  });
});
