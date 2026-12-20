// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * Two lines a reader saw on the x-deal-v0 receipt that said nothing (capsule-viewer#1495): a heading "What you
 * approved" with nothing under it, and "Rules" printed twice in a row under "Checked by".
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
  drawn,
  type Fixture,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const DIR = resolvePath(process.cwd(), "..", "tests", "testdata", "receipt");
const read = (file: string): Obj =>
  JSON.parse(readFileSync(resolvePath(DIR, file), "utf8")) as Obj;
const NAMES = readdirSync(DIR)
  .filter((f) => f.endsWith(".bundle.json"))
  .map((f) => f.replace(".bundle.json", ""))
  .filter((n) => readdirSync(DIR).includes(`${n}.verify.json`))
  .sort();
const fixture = (name: string): Fixture => ({
  name,
  bundle: () => read(`${name}.bundle.json`),
  report: () => read(`${name}.verify.json`),
  options: () => (name.startsWith("mesh-provider") ? { audience: "keep" } : {}),
});

const sections = (root: Element, title: string): Element[] =>
  Array.from(root.querySelectorAll('[data-cv="section"]')).filter(
    (s) => s.querySelector(".cv-section__title")?.textContent === title,
  );

/** The label and value of each fact row (dt, dd) on the page. */
const rows = (root: Element): [string, string][] =>
  Array.from(root.querySelectorAll("dt")).map((dt) => [
    dt.textContent ?? "",
    dt.nextElementSibling?.textContent ?? "",
  ]);

describe("empty and doubled lines on the receipt (#1495)", () => {
  const pages = new Map<string, HTMLElement>();
  const page = async (name: string): Promise<HTMLElement> => {
    if (!pages.has(name))
      pages.set(name, (await drawn(fixture(name), null)).root);
    return pages.get(name)!;
  };

  it("no 'What you approved' heading stands with nothing under it, and a populated one stays", async () => {
    let populated = 0;
    for (const name of NAMES) {
      for (const s of sections(await page(name), "What you approved")) {
        const body = s.querySelector(".cv-section__body");
        expect(
          body?.childElementCount ?? 0,
          `${name}: What you approved`,
        ).toBeGreaterThan(0);
        populated++;
      }
    }
    expect(populated).toBeGreaterThan(0);
  });

  it("'Rules' is never a value directly followed by a row labelled 'Rules'", async () => {
    let withRulesRow = 0;
    for (const name of NAMES) {
      const r = rows(await page(name));
      r.forEach(([label, value], i) => {
        if (label === "Rules") {
          withRulesRow++;
          expect(r[i - 1]?.[1], `${name}: the row before 'Rules'`).not.toBe(
            "Rules",
          );
        }
      });
    }
    expect(withRulesRow, "rules rows").toBeGreaterThan(0);
  });

  /** The keep fixture drawn with every verdict fact named *name* set to *value*; returns the fact rows. */
  async function withFact(
    name: string,
    value: string,
  ): Promise<[string, string][]> {
    const registry = createPresentationRegistry();
    let edited = 0;
    const walk = (node: unknown): void => {
      if (Array.isArray(node)) node.forEach(walk);
      else if (node !== null && typeof node === "object") {
        const o = node as Obj;
        if (Array.isArray(o["facts"]))
          for (const f of o["facts"] as Obj[])
            if (f["name"] === name) {
              f["value"] = value;
              edited++;
            }
        Object.values(o).forEach(walk);
      }
    };
    for (const m of receiptModules())
      registry.register({
        ...m,
        buildModel: async (context: unknown) => {
          const model = await m.buildModel(context as never);
          walk(model);
          return model;
        },
      } as typeof m);
    const root = document.createElement("main");
    document.body.append(root);
    const fx = fixture("keep");
    await renderEvidenceGraph(fx.bundle(), root, undefined, {
      depth: "L2",
      registry,
      verifierReport: fx.report(),
    });
    expect(edited, `a fact named ${name}`).toBeGreaterThan(0);
    return rows(root);
  }

  it("a judge that is not the rules keeps its 'Checked by' row", async () => {
    const r = await withFact("judge", "model");
    expect(
      r.some(([l, v]) => l === "Checked by" && v.startsWith("model")),
    ).toBe(true);
  });

  // The rules row is kept for every status the rules check can have, and says it once: "Rules" is not printed again as
  // the judge's value, so "Checked by: Rules" and "Rules: <status>" never stand side by side.
  for (const [status, words] of [
    ["not_configured", "No rules checker was set for this check"],
    ["evaluated", "Checked by the rules"],
    ["not_evaluated", "The rules could not be checked"],
    ["not_applicable", "No rules apply to this step"],
  ] as const)
    it(`rules status ${status}: one 'Rules' row with its words, no 'Checked by: Rules'`, async () => {
      const r = await withFact("rules", status);
      const rules = r.filter(([l]) => l === "Rules");
      expect(rules.length, "Rules rows").toBeGreaterThan(0);
      for (const [, v] of rules) expect(v).toContain(words);
      expect(r.filter(([l, v]) => l === "Checked by" && v === "Rules")).toEqual(
        [],
      );
    });
});
