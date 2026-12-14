// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";

// #1468 F4: a countersign stamp ends " · not checked here" exactly when the
// Countersign rung (rung 11) reads NOT_CHECKED from the stamps, never from one
// stamp alone: every stamp under a NOT_CHECKED rung says it, none under PASS
// or FAIL.

type Obj = Record<string, unknown>;
const load = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "deal-v1",
        "countersigned",
        `${name}.json`,
      ),
      "utf8",
    ),
  ) as Obj;

async function page(
  mutate: (bundle: Obj) => void,
  withList: boolean,
): Promise<{ rung: string | undefined; stamps: [string, boolean][] }> {
  const bundle = structuredClone(load("countersigned-copy.bundle"));
  mutate(bundle);
  const root = document.createElement("main");
  document.body.append(root);
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  await renderEvidenceGraph(
    bundle,
    root,
    withList ? (load("countersigners") as never) : undefined,
    { depth: "L2", registry, verifierReport: load("same-checkpoint.verify") },
  );
  const rung = root.querySelector<HTMLElement>('[data-rung="11"]');
  return {
    rung: rung?.dataset.rungStatus,
    stamps: Array.from(
      root.querySelectorAll<HTMLElement>("[data-stamp-kind]"),
      (s): [string, boolean] => [
        s.dataset.stampKind!,
        s.firstChild!.textContent!.endsWith("not checked here"),
      ],
    ),
  };
}

const first = (bundle: Obj): Obj => (bundle["countersignatures"] as Obj[])[0]!;
const add = (bundle: Obj, entry: Obj): void => {
  (bundle["countersignatures"] as Obj[]).push(entry);
};

it("a resolved stamp whose checks are all established, under a PASS rung, has no qualifier", async () => {
  expect(await page(() => undefined, true)).toEqual({
    rung: "PASS",
    stamps: [["resolved", false]],
  });
});

it("an unlisted signer's stamp under a NOT_CHECKED rung says it", async () => {
  expect(await page(() => undefined, false)).toEqual({
    rung: "NOT_CHECKED",
    stamps: [["unresolved-signer", true]],
  });
});

it("a resolved stamp that is fine on its own still says it when another signature leaves the rung NOT_CHECKED (the unverified one says its own words)", async () => {
  const seen = await page((b) => add(b, { type: "example" }), true);
  expect(seen.rung).toBe("NOT_CHECKED");
  expect(seen.stamps).toEqual([
    ["resolved", true],
    ["unverified", false],
  ]);
});

it("no stamp says it when an invalid signature makes the rung FAIL", async () => {
  const seen = await page(
    (b) => add(b, { ...first(b), signature: "AAAA" }),
    false,
  );
  expect(seen.rung).toBe("FAIL");
  expect(seen.stamps).toEqual([
    ["unresolved-signer", false],
    ["invalid", false],
  ]);
});
