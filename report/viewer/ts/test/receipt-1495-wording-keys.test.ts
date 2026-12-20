// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A reader never sees a raw wording key on a receipt (capsule-viewer#1495): the x-deal-v0 page printed
 * "[fact.asked.when]" as the label above "Saturday" because the pack had no such key. Three checks:
 *   1. every `fact.asked.*` key the pack holds has its report ("owner") and seller forms, so the next asked field
 *      cannot be added in one form only (Sherlock2's acceptance add);
 *   2. a copy whose opening step asks for a time draws the pack's label above the value, in every receipt carrier;
 *   3. no visible text on any receipt fixture, in any carrier, is a "[key]" placeholder.
 */
import { readFileSync, readdirSync } from "node:fs";
import { resolve as resolvePath } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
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
const WORDS = (
  JSON.parse(
    readFileSync(
      resolvePath(process.cwd(), "..", "go", "receipt", "wording-en.json"),
      "utf8",
    ),
  ) as { entries: Record<string, string> }
).entries;

const NAMES = readdirSync(DIR)
  .filter((f) => f.endsWith(".bundle.json"))
  .map((f) => f.replace(".bundle.json", ""))
  .filter((n) => readdirSync(DIR).includes(`${n}.verify.json`))
  .sort();
const fixture = (name: string): Fixture => ({
  name,
  bundle: () => read(`${name}.bundle.json`),
  report: () => read(`${name}.verify.json`),
  // The provider receipt is drawn for its holder only.
  options: () => (name.startsWith("mesh-provider") ? { audience: "keep" } : {}),
});

/** A wording key in square brackets, the form `wText` prints for a key the pack lacks. */
const PLACEHOLDER = /\[[a-z][a-z0-9_]*(?:\.[a-z0-9_]+)+\]/u;
const textOf = (root: Element): string => {
  const clone = root.cloneNode(true) as Element;
  clone.querySelectorAll("script, style").forEach((n) => n.remove());
  return clone.textContent ?? "";
};

/**
 * A fixture drawn through the page runtime with a time added beside every asked item of its model: the model is edited
 * rather than the bundle, whose digests a changed record would fail. Returns the text of the receipt regions.
 */
async function withATime(
  name: string,
  carrier: Carrier,
): Promise<{ text: string; added: number }> {
  let added = 0;
  const walk = (node: unknown): void => {
    if (Array.isArray(node)) node.forEach(walk);
    else if (node !== null && typeof node === "object") {
      const o = node as Obj;
      if (Array.isArray(o["facts"])) {
        const facts = o["facts"] as Obj[];
        const at = facts.findIndex((f) => f["name"] === "asked.item");
        if (at >= 0) {
          facts.splice(at + 1, 0, {
            name: "asked.when",
            value: "Saturday",
            kind: "token",
          });
          added++;
        }
      }
      Object.values(o).forEach(walk);
    }
  };
  const registry = createPresentationRegistry();
  for (const m of receiptModules())
    registry.register({
      ...m,
      buildModel: async (context: unknown) => {
        const model = await m.buildModel(context as never);
        walk(model);
        return model;
      },
    } as typeof m);
  const outer = document.createElement("div");
  if (carrier !== null) outer.setAttribute("data-receipt-carrier", carrier);
  const root = document.createElement("main");
  outer.append(root);
  document.body.append(outer);
  const fx = fixture(name);
  await renderEvidenceGraph(fx.bundle(), root, undefined, {
    depth: "L2",
    registry,
    verifierReport: fx.report(),
    ...(fx.options ? fx.options() : {}),
  });
  return { text: textOf(root), added };
}

describe("a receipt never shows a raw wording key (#1495)", () => {
  it("every fact.asked.* key has its report and seller forms", () => {
    const keys = Object.keys(WORDS).filter((k) =>
      /^fact\.asked\.[a-z_]+$/u.test(k),
    );
    expect(keys).toEqual(
      expect.arrayContaining([
        "fact.asked.item",
        "fact.asked.quantity",
        "fact.asked.when",
      ]),
    );
    for (const k of keys) {
      expect(WORDS, `${k}.report`).toHaveProperty([`${k}.report`]);
      expect(WORDS, `seller.${k}`).toHaveProperty([`seller.${k}`]);
    }
  });

  for (const [kind, name] of [
    ["unilateral", "keep"],
    ["seller", "seller-keep"],
    ["bilateral", "bilateral-keep"],
  ] as const) {
    for (const carrier of CARRIERS)
      it(`${kind} (${carrier ?? "own page"}): a time that was asked for has the pack's label above its value`, async () => {
        const { text, added } = await withATime(name, carrier);
        expect(
          added,
          `${name} has an opening step that asked for an item`,
        ).toBeGreaterThan(0);
        expect(text).toContain("Saturday");
        // The seller's own words say "Wanted for" in every carrier; the others say "You asked for" on the holder's own
        // page and "The owner asked for" on a copy shown to others (the ".report" form).
        const label =
          kind === "seller"
            ? "Wanted for (when)"
            : carrier === null
              ? "You asked for (when)"
              : "The owner asked for (when)";
        expect(text).toContain(label);
        if (kind !== "seller" && carrier !== null)
          expect(text).not.toContain("You asked for (when)");
        expect(text).not.toMatch(PLACEHOLDER);
      });
  }

  for (const name of NAMES) {
    it(`${name}: no "[key]" placeholder in any carrier`, async () => {
      for (const carrier of CARRIERS) {
        const { root } = await drawn(fixture(name), carrier as Carrier);
        expect(textOf(root), `${name} ${carrier ?? "own page"}`).not.toMatch(
          PLACEHOLDER,
        );
      }
    });
  }
});
