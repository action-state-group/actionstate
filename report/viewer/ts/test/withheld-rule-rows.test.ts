// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// A claim sealed WITHHELD is marked on its rule's row of a conversation, not
// only in the proof block beneath it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

function claimsOf(source: Obj): Obj[] {
  const seen: unknown[] = [source];
  while (seen.length > 0) {
    const at = seen.pop();
    if (typeof at !== "object" || at === null) continue;
    if ("aggregate" in at && "claims" in at) return at.claims as Obj[];
    seen.push(...Object.values(at));
  }
  throw new Error("no Result document");
}

async function render(source: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  // A conversation's rows are drawn when it is opened.
  for (let pass = 0; pass < 3; pass++)
    for (const d of root.querySelectorAll("details")) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  await new Promise((r) => setTimeout(r, 0));
  return root;
}

const PROOFS =
  '[data-section="conversation-proofs"], [data-section="session-proofs"]';

describe("the Withheld mark on a conversation's rule row", () => {
  for (const [name, file] of [
    ["Outcomes report", "outcome-report-bundle.json"],
    ["EU AI Act report", "eu-case-set-week.bundle.json"],
  ] as const)
    it(
      name,
      async () => {
        const source = fixture(file);
        const withheld = claimsOf(source)
          .filter((c) => c.later !== true)
          .slice(0, 3);
        for (const claim of withheld)
          claim.presentation = {
            ...(claim.presentation as Obj),
            kind: "analysis",
            status: "WITHHELD",
            summary: "withheld",
          };
        const root = await render(source);
        // Each mark on the row of a withheld claim, and on no other.
        const onRows = [...root.querySelectorAll('[data-mark="withheld"]')]
          .filter((mark) => mark.closest(PROOFS) === null)
          .map((mark) =>
            mark.closest("[data-claim-ref]")?.getAttribute("data-claim-ref"),
          );
        expect(onRows.sort()).toEqual(withheld.map((c) => c.id).sort());
      },
      120_000,
    );
});
