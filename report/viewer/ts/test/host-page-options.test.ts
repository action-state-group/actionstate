// SPDX-License-Identifier: BSD-3-Clause
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  availablePackagings,
  buildPresentation,
} from "../src/presentation-builder.js";

// capsule-viewer#846: the html and embedded packagings carry the host
// members Go's OfflineOptions carries (receipts, receiptDeals, verifierHint,
// verifyCommand, verifierReport, trustCopy), a static page and a fragment
// carry none, and each is checked as the Go builder checks it.

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

const bundle = JSON.parse(
  readFileSync(
    resolve(
      process.cwd(),
      "test",
      "testdata",
      "result-root-bundle.sealed.json",
    ),
    "utf8",
  ),
) as unknown;
const runtime = { code: "/*rt*/" };

/** The options object a page's bootstrap passes to renderEvidenceGraph. */
function bootstrapOptions(page: string): Record<string, unknown> {
  const at = page.indexOf("undefined, ");
  expect(at, "the page has no options argument").toBeGreaterThanOrEqual(0);
  const text = page.slice(at + "undefined, ".length);
  return JSON.parse(text.slice(0, text.indexOf(");"))) as Record<
    string,
    unknown
  >;
}

const build = (extra: Record<string, unknown>, format = "html") =>
  buildPresentation(bundle, {
    presentation: "auto",
    format,
    audience: "*",
    runtime,
    ...extra,
  } as never);

const report = { schema: "capsule-cli-result/v1", ok: true, n: [1, 2] };
const given = {
  receipts: { "deal-a": '{"r":1}' },
  receiptsWithheld: ["deal-b"],
  receiptsNotClosed: ["deal-c"],
  receiptsUnsealed: { "deal-d": "" },
  receiptDeals: { "claim-1": "deal-a" },
  verifierHint: "capsulectl verify --bundle <file> </script>",
  verifyCommand: "capsulectl deal verify --bundle <file>",
  verifierReport: report,
  trustCopy: "shared",
};

describe("host page options", () => {
  it("html and embedded carry every member as the page's options", async () => {
    const html = await build(given);
    if (html.format !== "html") throw new Error("html expected");
    const embedded = await build(given, "embedded");
    if (embedded.format !== "embedded" || embedded.html === undefined)
      throw new Error("embedded expected");
    for (const page of [html.html, embedded.html]) {
      const options = bootstrapOptions(page);
      expect(options["receipts"]).toEqual({
        "deal-a": '{"r":1}',
        "deal-b": null,
        "deal-c": { state: "not-closed" },
        "deal-d": { state: "unsealed" },
      });
      expect(options["receiptDeals"]).toEqual({ "claim-1": "deal-a" });
      expect(options["verifierHint"]).toBe(given.verifierHint);
      expect(options["verifyCommand"]).toBe(given.verifyCommand);
      expect(options["verifierReport"]).toEqual(report);
      expect(options["trust"]).toEqual({ copy: "shared" });
      expect(page).not.toContain("</script> ");
    }
  });

  it("a page built without them is the default page", async () => {
    const plain = await build({});
    const empty = await build({ verifierHint: "", verifyCommand: "" });
    if (plain.format !== "html" || empty.format !== "html")
      throw new Error("html expected");
    expect(plain.html).not.toContain("verifyCommand");
    expect(plain.html).not.toContain("verifierReport");
    expect(empty.html).toBe(plain.html);
  });

  it("a static page and a fragment are unavailable with them, and probing does not throw", async () => {
    for (const format of ["static", "fragment"]) {
      await expect(
        build({ verifierHint: "x", trustCopy: "shared" }, format),
        format,
      ).rejects.toMatchObject({
        reason: { code: "host-options-not-carried" },
        message: expect.stringMatching(
          /carries none of verifierHint, trustCopy/u,
        ),
      });
    }
    const probed = await availablePackagings(bundle, {
      presentation: "auto",
      audience: "*",
      runtime,
      verifierHint: "x",
    } as never);
    expect(
      Object.fromEntries(probed.map((p) => [p.target, p.available])),
    ).toMatchObject({
      html: true,
      embedded: true,
      fragment: false,
      static: false,
    });
  });

  it("the embedded mount hands the host options to the page runtime", async () => {
    const root = host.window.document.createElement("div");
    host.window.document.body.append(root);
    const embedded = await build(given, "embedded");
    if (embedded.format !== "embedded") throw new Error("embedded expected");
    // The mount renders with the options the snippet writes out: the
    // verifier hint shows in the page's "for checkers" section, so its text
    // proves the option arrived.
    await embedded.mount(root as never);
    expect(root.textContent).toContain(given.verifierHint);
  });

  it("answers what Go answers for empty and inherited names", async () => {
    const page = await build({ trustCopy: "" });
    const plain = await build({});
    if (page.format !== "html" || plain.format !== "html")
      throw new Error("html expected");
    expect(page.html).toBe(plain.html);
    await expect(
      build({ receipts: {}, receiptsWithheld: ["constructor"] }),
    ).resolves.toBeDefined();
    await expect(
      build({ verifierReport: JSON.parse('{"a":{"__proto__":1}}') }),
    ).rejects.toThrow(/__proto__/u);
  });

  it("refuses what the Go builder refuses", async () => {
    const refused: [string, Record<string, unknown>][] = [
      ["receipt deals without receipts", { receiptDeals: { c: "d" } }],
      ["empty deal id", { receipts: { "": "{}" } }],
      ["__proto__ deal id", { receiptsWithheld: ["__proto__"] }],
      ["a deal twice", { receiptsWithheld: ["a"], receiptsNotClosed: ["a"] }],
      [
        "unsealed and not closed",
        { receiptsNotClosed: ["a"], receiptsUnsealed: { a: "" } },
      ],
      [
        "unsealed and carried",
        { receipts: { a: "{}" }, receiptsUnsealed: { a: "" } },
      ],
      [
        "unknown unsealed reason",
        { receiptsUnsealed: { a: "other" as never } },
      ],
      ["unsealed as a list", { receiptsUnsealed: ["missed"] as never }],
      ["__proto__ unsealed", { receiptsUnsealed: { ["__proto__"]: "" } }],
      [
        "receipt deals with only a wrong state",
        { receiptDeals: { c: "d" }, receiptsUnsealed: { "": "" } },
      ],
      [
        "carried and withheld",
        { receipts: { a: "{}" }, receiptsWithheld: ["a"] },
      ],
      ["a receipt that is not JSON", { receipts: { a: "{nope" } }],
      ["a bad trust copy", { trustCopy: "public" }],
      ["a report with a fraction", { verifierReport: { n: 1.5 } }],
    ];
    for (const [name, extra] of refused)
      await expect(build(extra), name).rejects.toThrow();
  });
});
