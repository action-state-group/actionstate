// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The judged section is on the holder's own page only (actionstate#2876, Sherlock): a shared copy handed the same
 * rows draws none of them.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";

type Obj = Record<string, unknown>;
const JUDGED = {
  model: "claude-cli:m",
  rows: [{ label: "One", verdict: "met", answered_by: "model" }],
};
const json = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;

async function page(
  copy: string,
  trusted = copy !== "keep-copy",
): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(json(`${copy}.bundle.json`), root, undefined, {
    depth: "L2",
    registry,
    verifierReport: json(`${copy}.verify.json`),
    judged: JUDGED,
    ...(trusted ? { trust: { copy: "shared" } } : {}),
  } as never);
  return root;
}

describe("the judged section on each copy (#2876)", () => {
  it("is on the holder's own page, and changes no headline", async () => {
    const own = await page("keep-copy");
    expect(own.querySelector("[data-judged]")).not.toBe(null);
    expect(own.querySelector("[data-headline]")!.textContent).not.toContain(
      "Met",
    );
  });

  it("is not on a copy made to send even when the caller does not say it is shared", async () => {
    const shared = await page("counterparty-copy", false);
    expect(shared.querySelector("[data-judged]")).toBeNull();
  });

  it("is not on a copy made for the other side", async () => {
    const shared = await page("counterparty-copy");
    expect(shared.querySelector("[data-judged]")).toBeNull();
    expect(shared.textContent).not.toContain("claude-cli:m");
  });
});
