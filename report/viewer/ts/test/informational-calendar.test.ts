// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom

// capsule-viewer#1044, through the page's own entry (renderEvidenceGraph) on
// the quickstart airline week: the producer calendar's legend says what a day
// with only informational rules reads as only when the page's contract marks
// a rule the Result cites informational; and the case tiles, which exist on a
// case-set page, count every conversation once, `none-counted` included.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { makeCaseSet } from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/** The requirements the week's claims cite, all of `airline-support-outcomes@1.6.1`. */
const REFS = [
  ...new Set(
    [
      ...readFileSync(
        resolve(
          process.cwd(),
          "test",
          "testdata",
          "airline-case-set-week.bundle.json",
        ),
        "utf8",
      ).matchAll(/"requirement_ref":\s*"([^"]+)"/gu),
    ].map((m) => m[1]!),
  ),
];
const contract = (informational: string[]) => {
  const text = JSON.stringify({
    id: "airline-support-outcomes",
    version: "1.6.1",
    requirements: REFS.map((id) => ({
      id,
      profile: "outcome",
      statement: id,
      tier: informational.includes(id) ? "informational" : "must_have",
      mode: "judged",
    })),
  });
  return { text, sha256: createHash("sha256").update(text).digest("hex") };
};

async function draw(informational: string[]): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    testdata("airline-case-set-week.bundle.json"),
    root,
    undefined,
    {
      ...testdata("airline-case-set-week.options.json"),
      contract: contract(informational),
    },
  );
  return root;
}

const SENTENCE =
  "A conversation where only informational rules applied is drawn as could not decide.";

it("the calendar legend carries the informational sentence when the contract marks a cited rule informational, and not when every rule is must-have", async () => {
  const withInfo = await draw([REFS[0]!]);
  expect(withInfo.querySelector("table.cv-cal")).not.toBeNull();
  expect(withInfo.querySelector("[data-informational-only]")?.textContent).toBe(
    SENTENCE,
  );
  const allMust = await draw([]);
  expect(allMust.querySelector("table.cv-cal")).not.toBeNull();
  expect(allMust.querySelector("[data-informational-only]")).toBeNull();
}, 120000);

it("the case tiles count every conversation once under a contract with an informational rule", async () => {
  const root = await draw([REFS[0]!]);
  const tiles = [
    ...root.querySelectorAll<HTMLElement>(
      '[data-surface="case-tiles"] [data-status][data-count]',
    ),
  ];
  expect(tiles.length).toBeGreaterThan(0);
  const total = Number(
    root.querySelector<HTMLElement>('[data-surface="case-tiles"]')!.dataset
      .total,
  );
  expect(tiles.reduce((n, t) => n + Number(t.dataset.count), 0)).toBe(total);
  // Every conversation card carries one status, and the tile of each status
  // counts exactly those cards.
  for (const tile of tiles)
    expect(
      root.querySelectorAll(
        `details.conv[data-status="${tile.dataset.status}"]`,
      ).length,
    ).toBe(Number(tile.dataset.count));
}, 120000);

it("a case-set page's tiles give none-counted its own tile, and the tiles sum to the total", async () => {
  const bundle = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  const INFO = "task_resolution.right_change";
  const first = String(claims[0]!.id).split("::")[0]!;
  // Every rule may be out of scope; in the first conversation only the
  // informational one has a result.
  for (const c of claims) {
    c.out_of_scope_allowed = true;
    if (String(c.id).split("::")[0] !== first) continue;
    if (c.requirement_ref === INFO) c.verdict = "not_met";
    else c.verdict = "out_of_scope";
    c.sufficiency = "SATISFIED";
    (c.presentation as Obj).status = "SATISFIED";
  }
  const buckets: Record<string, string[]> = {};
  for (const k of Object.keys((doc.aggregate as Obj).buckets as Obj))
    buckets[k] = [];
  for (const c of claims)
    (buckets[c.verdict as string] ??= []).push(c.id as string);
  (doc.aggregate as Obj).buckets = buckets;
  makeCaseSet(bundle);
  const refs = [...new Set(claims.map((c) => c.requirement_ref as string))];
  const text = JSON.stringify({
    id: "tau2-airline-outcomes/v1",
    version: "1",
    requirements: refs.map((id) => ({
      id,
      profile: "outcome",
      statement: id,
      tier: id === INFO ? "informational" : "must_have",
      mode: "judged",
    })),
  });
  const { bundle: sealed } = await sealEvidenceBundle(bundle);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(sealed, root, undefined, {
    contract: { text, sha256: createHash("sha256").update(text).digest("hex") },
  });
  const tiles = [
    ...root.querySelectorAll<HTMLElement>(
      '[data-surface="case-tiles"] [data-status][data-count]',
    ),
  ];
  const total = Number(
    root.querySelector<HTMLElement>('[data-surface="case-tiles"]')!.dataset
      .total,
  );
  const tile = tiles.find((t) => t.dataset.status === "none-counted")!;
  expect(tile.dataset.count).toBe("1");
  expect(tile.textContent).toContain("Informational only");
  expect(tiles.reduce((n, t) => n + Number(t.dataset.count), 0)).toBe(total);
}, 120000);
