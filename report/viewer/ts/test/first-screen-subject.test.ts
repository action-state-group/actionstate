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

async function subject(mutate?: (source: Obj) => void): Promise<{
  line: string;
  stated: string | undefined;
  notes: readonly string[] | undefined;
}> {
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
  return {
    line: root.querySelector(".cv-first-subject")!.textContent!,
    stated: root.querySelector(".cv-first-stated")?.textContent ?? undefined,
    notes: [...root.querySelectorAll(".cv-first-note")].map(
      (node) => node.textContent!,
    ),
  };
}

const withPeriod = (from: string, to: string) => (source: Obj) => {
  makeCaseSet(source, { from, to });
  const result = (source.disclosures as Obj).result as Obj;
  (result.agent_input as Obj)["x-deployment"] = { deployer: "Acme Air" };
};

it("draws the stated deployer and period on a line under the pack's", async () => {
  const plain = await subject();
  const got = await subject(withPeriod("2026-12-01", "2026-12-07"));
  expect(got.line).toBe(plain.line);
  expect(got.stated).toBe(
    "Deployer: Acme Air, as the producer states · Selection period: Dec 1 to Dec 7, 2026",
  );
});

it("says both years for a period across a year's end, and one date for one day", async () => {
  expect((await subject(withPeriod("2026-12-28", "2027-01-03"))).stated).toBe(
    "Deployer: Acme Air, as the producer states · Selection period: Dec 28, 2026 to Jan 3, 2027",
  );
  expect((await subject(withPeriod("2026-12-01", "2026-12-01"))).stated).toBe(
    "Deployer: Acme Air, as the producer states · Selection period: Dec 1, 2026",
  );
});

it("draws nothing without them", async () => {
  const got = await subject((source) => {
    const result = (source.disclosures as Obj).result as Obj;
    (result.agent_input as Obj)["x-deployment"] = { deployer: "  " };
  });
  expect(got.stated).toBeUndefined();
});

const deployment = (value: Obj) => (source: Obj) => {
  const result = (source.disclosures as Obj).result as Obj;
  (result.agent_input as Obj)["x-deployment"] = value;
};

it("says how many entries the report covers, in the owner's name (#4186)", async () => {
  const tail =
    " The number comes from the log's owner, and this page can't show whether entries are missing.";
  const said = async (entries: string, passes: string) =>
    (await subject(deployment({ entries, import_passes: passes }))).notes?.[0];
  const head = "This report covers ";
  const log = " from the agent's tool-call log";
  expect(await said("4", "1")).toBe(`${head}4 entries${log}.${tail}`);
  expect(await said("1", "1")).toBe(`${head}1 entry${log}.${tail}`);
  expect(await said("7", "2")).toBe(
    `${head}7 entries${log}, read on 2 occasions.${tail}`,
  );
  expect(await said("1", "3")).toBe(
    `${head}1 entry${log}, read on 3 occasions.${tail}`,
  );
  expect(
    (await subject(deployment({ entries: "four", import_passes: "1" }))).notes,
  ).not.toContain(`${head}four entries${log}.${tail}`);
});
