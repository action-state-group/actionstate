// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3799: contents carried for a step that are not the ones it
// sealed are said as such, never as contents this copy lacks.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { payloadsMismatched } from "../src/counterparty-half.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";

const sample = join(
  process.cwd(),
  "../../..",
  "examples/tau2-live/sample/task-40-2026-12-23/report/bundle-keep.json",
);
const ALTERED =
  "This copy holds contents for this step that do not match what the step sealed.";
const MISSING = "A sealed step whose contents are not in this copy";

// The deal receipt's own model and page over the sample, with the verifier
// answered as passing: what the page's reader reaches in #3799 (2) is this.
async function draw(
  edit: (payloads: Record<string, string>, key: string) => void,
) {
  const bundle = JSON.parse(readFileSync(sample, "utf8"));
  const payloads = bundle.extensions["evidencebook/payloads"];
  const key = Object.keys(payloads).find((k) =>
    Buffer.from(payloads[k], "base64url")
      .toString()
      .includes("update_reservation_passengers"),
  )!;
  edit(payloads, key);
  const mod = (
    RECEIPT_CORE as unknown as {
      createModule(
        kind: string,
        env: object,
      ): {
        buildModel(context: unknown): Promise<unknown>;
        render(model: unknown, host: object): void;
      };
    }
  ).createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const model = await mod.buildModel({
    bundle,
    records: bundle.records.map((r: { capsule_id: string }) => r.capsule_id),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(model, host);
  return `${host.L0.textContent}${host.L1.textContent}${host.L2.textContent}`;
}

describe("a step's carried contents (#3799)", () => {
  it("are said not to match where they were replaced", async () => {
    const text = await draw((p, k) => {
      const body = Buffer.from(p[k]!, "base64url")
        .toString()
        .replace("update_reservation_passengers", "cancel_reservation");
      p[k] = Buffer.from(body).toString("base64url");
    });
    expect(text).toContain(ALTERED);
    expect(text).not.toContain("cancel_reservation");
  });

  it("are said to be missing where the copy carries none", async () => {
    const text = await draw((p, k) => {
      delete p[k];
    });
    expect(text).toContain(MISSING);
    expect(text).not.toContain(ALTERED);
  });
});

describe("a bundle's carried payloads (#3799)", () => {
  const read = () => JSON.parse(readFileSync(sample, "utf8"));

  it("match on the recorded sample", async () => {
    expect(await payloadsMismatched(read())).toBe(false);
  });

  it("do not match once one is replaced under its name", async () => {
    const bundle = read();
    const payloads = bundle.extensions["evidencebook/payloads"];
    payloads[Object.keys(payloads)[0]!] =
      Buffer.from("{}").toString("base64url");
    expect(await payloadsMismatched(bundle)).toBe(true);
  });
});
