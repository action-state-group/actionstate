// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// Every report member of a deal copy removed, alone and in pairs: the page
// never says "Checks passed" of a file `capsulectl deal verify --bundle`
// reads INVALID (actionstate#4165). The verdicts are deal verify's own,
// written by testdata/removed-report/generate.py.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterAll, describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { checkReceipt, receiptModules } from "../src/receipt.js";

type Obj = Record<string, any>;
type Step = string | { capsule_id: string };
type Case = {
  base: string;
  removed: string[];
  paths: Step[][];
  set?: [string[], unknown][];
  /** A copy `deal verify` fails that the page has no failure words for: it need only not say passed. */
  page?: "not passed";
  verdict: string;
};

const cases = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "test/testdata/removed-report/verdicts.json"),
    "utf8",
  ),
) as Case[];

// "sale:" names one of deal/go's sale copies, any other a receipt fixture.
const load = (base: string): Obj =>
  JSON.parse(
    readFileSync(
      base.startsWith("sale:")
        ? resolve(
            process.cwd(),
            "../../../deal/go/internal/deal/testdata",
            base.slice("sale:".length),
          )
        : resolve(
            process.cwd(),
            "../tests/testdata/receipt",
            `${base}.bundle.json`,
          ),
      "utf8",
    ),
  ) as Obj;

// As generate.py removes one.
function remove(node: any, [head, ...rest]: Step[]): void {
  if (Array.isArray(node)) {
    for (let i = node.length - 1; i >= 0; i--) {
      if (head !== "*" && node[i].capsule_id !== (head as Obj)["capsule_id"])
        continue;
      if (rest.length === 0) node.splice(i, 1);
      else remove(node[i], rest);
    }
  } else if (Object.hasOwn(node, head as string)) {
    if (rest.length === 0) delete node[head as string];
    else remove(node[head as string], rest);
  }
}

async function page(bundle: Obj): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  document.body.innerHTML = "";
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(bundle, root, undefined, { depth: "L2", registry });
  return root;
}

describe("report members removed, against deal verify's verdict (#4165)", () => {
  // What the page drew beside deal verify's verdict, printed for the record.
  const table = ["base | removed | deal verify | page | receipt"];
  afterAll(() => console.log(table.join("\n")));

  it("holds refused and accepted cases", () => {
    expect(cases.filter((c) => c.verdict === "INVALID").length).toBeGreaterThan(
      0,
    );
    // The claimed and the honest sale copies are among them.
    expect(cases.some((c) => c.base.startsWith("sale:"))).toBe(true);
  });

  for (const c of cases) {
    const set = (c.set ?? []).map(([path]) => path.at(-1)).join(" + ");
    const name = `${c.base}, ${c.removed.join(" + ") || "nothing"} removed${set && `, ${set} set`}: ${c.verdict}`;
    it(name, async () => {
      const bundle = load(c.base);
      for (const path of c.paths) remove(bundle, path);
      for (const [path, value] of c.set ?? [])
        path.slice(0, -1).reduce((node, step) => node[step], bundle)[
          path.at(-1)!
        ] = structuredClone(value);
      const root = await page(structuredClone(bundle));
      const verify = root
        .querySelector("[data-verify]")
        ?.getAttribute("data-verify");
      const receipt = (await checkReceipt(structuredClone(bundle))).kind;
      table.push(
        `${c.base} | ${c.removed.join(" + ") || "-"}${set && ` (set ${set})`} | ${c.verdict} | ${verify} | ${receipt}`,
      );
      const refused = c.verdict === "INVALID" || c.verdict === "REFUSED";
      if (refused) {
        expect(root.textContent).not.toContain("Checks passed");
        expect(root.dataset["trustState"]).not.toMatch(/^(checked|sealed)$/u);
        expect(receipt).not.toBe("checked");
      }
      if (c.verdict === "INVALID" && c.page !== "not passed")
        expect(verify).toBe("failed");
      if (!refused) expect(verify).not.toBe("failed");
    });
  }
});
