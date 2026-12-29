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

async function subject(
  mutate?: (source: Obj) => void,
): Promise<{ line: string; stated: string | undefined }> {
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

it("says how many rows the import passes read, as the producer states (#4186)", async () => {
  expect(
    (await subject(deployment({ rows_read: "4", import_passes: "1" }))).stated,
  ).toBe(
    "Rows read from the log: 4, in one import pass, as the producer states",
  );
  expect(
    (await subject(deployment({ rows_read: "7", import_passes: "2" }))).stated,
  ).toBe(
    "Rows read from the log: 7, across 2 import passes, as the producer states",
  );
  expect(
    (await subject(deployment({ rows_read: "four", import_passes: "1" })))
      .stated,
  ).toBeUndefined();
});
