// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The terms pack line on a deal receipt (capsule-viewer#1647, Sherlock2's ruling in evidencebook#1727): one line,
 * "Terms pack: <id> <version>, digest <digest>", from the `termsPack` option evidencebook passes through `boot` when the
 * signed offer names a pack. Nothing when the option is absent or malformed; the same line on a shared copy; after the
 * "you chose" lines when both are there; never on a failed first screen.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  drawTermsPack,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";

type Obj = Record<string, unknown>;
const DIGEST = "ab12".repeat(16);
const PACK = {
  id: "ard-demo-deal-terms",
  version: "0.1.0",
  definition_digest: DIGEST,
};
const LINE = `Terms pack: ard-demo-deal-terms 0.1.0, digest ${DIGEST}`;
const json = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;

async function page(
  copy: string,
  options: {
    termsPack?: unknown;
    youChose?: readonly string[];
    trust?: { copy: "shared" };
    carrier?: "page" | "report";
  } = {},
): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  if (options.carrier !== undefined) {
    const carrier = document.createElement("div");
    carrier.setAttribute("data-receipt-carrier", options.carrier);
    carrier.append(root);
    document.body.append(carrier);
  } else document.body.append(root);
  await renderEvidenceGraph(json(`${copy}.bundle.json`), root, undefined, {
    depth: "L2",
    registry,
    verifierReport: json(`${copy}.verify.json`),
    ...(options.termsPack === undefined
      ? {}
      : { termsPack: options.termsPack }),
    ...(options.youChose === undefined ? {} : { youChose: options.youChose }),
    ...(options.trust === undefined ? {} : { trust: options.trust }),
  } as never);
  return root;
}
const lines = (root: ParentNode): string[] =>
  [...root.querySelectorAll("[data-terms-pack]")].map((e) =>
    (e.textContent ?? "").replace(/\s+/gu, " ").trim(),
  );

describe("the terms pack line (#1647)", () => {
  it("says the pack's id, version and digest in one line under the headline, as text", async () => {
    const own = await page("keep-copy", { termsPack: PACK });
    expect(lines(own)).toEqual([LINE]);
    const headline = own.querySelector("[data-headline]")!;
    expect(headline.nextElementSibling).toBe(
      own.querySelector("[data-terms-pack]"),
    );
    // Inside the receipt's own stylesheet's reach, which lets the long digest wrap on a phone.
    expect(
      own.querySelector("[data-receipt-module] [data-terms-pack]"),
    ).not.toBeNull();
  });

  it("sets a pack's words as text, never as markup", async () => {
    const own = await page("keep-copy", {
      termsPack: { ...PACK, id: "x<b>y</b>", version: "1<i>" },
    });
    expect(
      own.querySelector("[data-terms-pack] b, [data-terms-pack] i"),
    ).toBeNull();
    expect(lines(own)[0]).toContain("x<b>y</b> 1<i>,");
  });

  it("draws nothing when the option is absent", async () => {
    const own = await page("keep-copy");
    expect(own.querySelector("[data-terms-pack]")).toBeNull();
    expect(own.textContent).not.toContain("Terms pack");
  });

  it("draws nothing for a malformed option: a missing or empty part, a digest that is not 64 lowercase hex", async () => {
    for (const bad of [
      null,
      "ard-demo-deal-terms",
      [],
      { ...PACK, id: "" },
      { ...PACK, id: 7 },
      { ...PACK, version: "" },
      { id: PACK.id, definition_digest: DIGEST },
      { ...PACK, definition_digest: DIGEST.toUpperCase() },
      { ...PACK, definition_digest: DIGEST.slice(0, 63) },
      { ...PACK, definition_digest: `${DIGEST}0` },
      { ...PACK, definition_digest: undefined },
    ]) {
      const own = await page("keep-copy", { termsPack: bad });
      expect(
        own.querySelector("[data-terms-pack]"),
        JSON.stringify(bad),
      ).toBeNull();
    }
  });

  it("shows the same line on a shared copy, a counterparty's copy and a copy made to send", async () => {
    const shared = await page("keep-copy", {
      termsPack: PACK,
      trust: { copy: "shared" },
    });
    expect(lines(shared)).toEqual([LINE]);
    const counterparty = await page("counterparty-copy", { termsPack: PACK });
    expect(lines(counterparty)).toEqual([LINE]);
    for (const carrier of ["page", "report"] as const)
      expect(
        lines(await page("keep-copy", { termsPack: PACK, carrier })),
      ).toEqual([LINE]);
  });

  it("goes after the you-chose lines, which stay right under the headline", async () => {
    const own = await page("keep-copy", {
      termsPack: PACK,
      youChose: ["you chose Hold"],
    });
    const headline = own.querySelector("[data-headline]")!;
    const chose = own.querySelector("[data-you-chose]")!;
    expect(headline.nextElementSibling).toBe(chose);
    expect(chose.nextElementSibling).toBe(
      own.querySelector("[data-terms-pack]"),
    );
    expect(lines(own)).toEqual([LINE]);
  });

  it("draws nothing on a failed first screen, where nothing rests on a record that did not verify", () => {
    const root = document.createElement("main");
    const headline = document.createElement("h2");
    headline.dataset["headline"] = "";
    headline.dataset["topLine"] = "failed";
    root.append(headline);
    drawTermsPack(root, { dealV1: true } as never, PACK);
    expect(root.querySelector("[data-terms-pack]")).toBeNull();
    headline.dataset["topLine"] = "settled";
    drawTermsPack(root, { dealV1: true } as never, PACK);
    expect(lines(root)).toEqual([LINE]);
  });

  it("draws nothing on a page that is not an x-deal-v1 receipt", () => {
    const root = document.createElement("main");
    const headline = document.createElement("h2");
    headline.dataset["headline"] = "";
    root.append(headline);
    drawTermsPack(root, undefined, PACK);
    drawTermsPack(root, { dealV1: false } as never, PACK);
    expect(root.querySelector("[data-terms-pack]")).toBeNull();
  });
});
