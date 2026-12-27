// @vitest-environment jsdom
// SPDX-License-Identifier: BSD-3-Clause
// The first screen's pack line names the deployer, as the producer states it,
// and the case set's period, only where the Result states them (#3749).
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { makeCaseSet } from "./helpers/case-set.js";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function subject(mutate?: (source: Obj) => void): Promise<string> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  mutate?.(source);
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root.querySelector(".cv-first-subject")!.textContent!;
}

it("adds the stated deployer and period to the pack's line", async () => {
  const plain = await subject();
  const stated = await subject((source) => {
    makeCaseSet(source, { from: "2026-12-01", to: "2026-12-07" });
    const result = (source.disclosures as Obj).result as Obj;
    (result.agent_input as Obj)["x-deployment"] = { deployer: "Acme Air" };
  });
  expect(stated).toBe(
    `${plain} · Deployer: Acme Air, as the producer states · 2026-12-01 to 2026-12-07`,
  );
});

it("leaves the line as it is without them", async () => {
  const line = await subject((source) => {
    const result = (source.disclosures as Obj).result as Obj;
    (result.agent_input as Obj)["x-deployment"] = { deployer: "  " };
  });
  expect(line).not.toContain("Deployer");
  expect(line).not.toContain(" to ");
});
