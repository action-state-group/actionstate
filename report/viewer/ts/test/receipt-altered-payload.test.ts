// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3799: contents carried for a step that are not the ones it
// sealed are said as such, never as contents this copy lacks.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { jcs, sha256Hex } from "@action-state-group/agent-action-capsule";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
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
  adjust: (model: Record<string, any>) => void = () => {}, // eslint-disable-line @typescript-eslint/no-explicit-any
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
  adjust(model as Record<string, any>); // eslint-disable-line @typescript-eslint/no-explicit-any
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
    expect(text).toContain("contents in this copy do not match");
    expect(text).toContain("Does not match");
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
    expect(await payloadsMismatched(read())).toMatchObject({ bad: 0 });
  });

  it("match whatever padding they are written with", async () => {
    const bundle = read();
    const payloads = bundle.extensions["evidencebook/payloads"];
    for (const key of Object.keys(payloads))
      payloads[key] = `${payloads[key].replace(/=+$/u, "")}==`;
    expect(await payloadsMismatched(bundle)).toMatchObject({ bad: 0 });
  });

  it("do not match once one is replaced under its name", async () => {
    const bundle = read();
    const payloads = bundle.extensions["evidencebook/payloads"];
    payloads[Object.keys(payloads)[0]!] =
      Buffer.from("{}").toString("base64url");
    expect(await payloadsMismatched(bundle)).toMatchObject({ bad: 1 });
  });
});

// The verification page itself: the Extensions row of the altered block, and
// the other rows as they were.
describe("the Extensions rows of a file with a replaced payload (#3799)", () => {
  async function rows(alter: boolean) {
    const bundle = JSON.parse(readFileSync(sample, "utf8"));
    if (alter) {
      const payloads = bundle.extensions["evidencebook/payloads"];
      payloads[Object.keys(payloads)[0]!] =
        Buffer.from("{}").toString("base64url");
    }
    const host = document.createElement("main");
    document.body.replaceChildren(host);
    await renderEvidenceGraph(bundle, host, undefined, { depth: "L2" });
    const found = [...host.querySelectorAll("[data-extension-id]")].map(
      (row) => [row.getAttribute("data-extension-id"), row.textContent ?? ""],
    );
    return Object.fromEntries(found) as Record<string, string>;
  }

  it("says does not match on that block alone", async () => {
    const before = await rows(false);
    const after = await rows(true);
    expect(after["evidencebook/payloads"]).toContain(
      "contents here does not match what its step sealed.",
    );
    expect(before["evidencebook/payloads"]).not.toContain("does not match");
    for (const said of [before["x-deal-v1"], after["x-deal-v1"]])
      expect(said).toContain("not interpreted by this page's checks");
  });
});

describe("the page over a file with a replaced payload (#3799)", () => {
  it("does not say its checks passed", async () => {
    const bundle = JSON.parse(readFileSync(sample, "utf8"));
    const payloads = bundle.extensions["evidencebook/payloads"];
    const key = Object.keys(payloads).find((k) =>
      Buffer.from(payloads[k], "base64url")
        .toString()
        .includes("update_reservation_passengers"),
    )!;
    payloads[key] = Buffer.from(
      Buffer.from(payloads[key], "base64url")
        .toString()
        .replace("update_reservation_passengers", "cancel_reservation"),
    ).toString("base64url");
    const host = document.createElement("main");
    document.body.replaceChildren(host);
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    await renderEvidenceGraph(bundle, host, undefined, {
      depth: "L2",
      registry,
      // The sample's own check report, its file digest left out: the edit
      // made another file.
      // The sample's own check report, naming the edited file (anyone who
      // edits the file can write it so, #3799).
      verifierReport: {
        ...JSON.parse(
          readFileSync(join(sample, "..", "verify-keep.json"), "utf8"),
        ),
        bundle_digest: await sha256Hex(jcs(bundle)),
      },
    });
    const text = host.textContent ?? "";
    expect(text).not.toContain("Checks passed");
    expect(text).toContain("This record can't be trusted");
    expect(text).toContain(
      "Step 2 holds contents that do not match what the step sealed. The other step passed its checks and is shown below.",
    );
    expect(text).toContain(
      "No. This page compared the contents in this copy with what each step sealed, and the contents for step 2 do not match.",
    );
    expect(text).not.toContain("it did not re-check by itself");
    // The replaced words are nowhere on the page.
    expect(text).not.toContain("cancel_reservation");
    // The other steps are still there.
    expect(
      host.querySelectorAll("[data-step-record-line]").length,
    ).toBeGreaterThan(1);
    // The receipt comes before the technical details, as on any receipt.
    const receipt = host.querySelector("[data-headline]")!;
    const details = host.querySelector("[data-extensions]")!;
    expect(receipt.compareDocumentPosition(details) & 4).toBe(4);
  });
});

describe("two replaced payloads (#3799)", () => {
  it("names both steps", async () => {
    const bundle = JSON.parse(readFileSync(sample, "utf8"));
    const payloads = bundle.extensions["evidencebook/payloads"];
    const key = Object.keys(payloads).find((k) =>
      Buffer.from(payloads[k], "base64url")
        .toString()
        .includes("update_reservation_passengers"),
    )!;
    payloads[key] = Buffer.from(
      Buffer.from(payloads[key], "base64url")
        .toString()
        .replace("update_reservation_passengers", "cancel_reservation"),
    ).toString("base64url");
    for (const k of Object.keys(payloads))
      if (k !== key) payloads[k] = Buffer.from("{}").toString("base64url");
    const host = document.createElement("main");
    document.body.replaceChildren(host);
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    await renderEvidenceGraph(bundle, host, undefined, {
      depth: "L2",
      registry,
      // The sample's own check report, its file digest left out: the edit
      // made another file.
      // The sample's own check report, naming the edited file (anyone who
      // edits the file can write it so, #3799).
      verifierReport: {
        ...JSON.parse(
          readFileSync(join(sample, "..", "verify-keep.json"), "utf8"),
        ),
        bundle_digest: await sha256Hex(jcs(bundle)),
      },
    });
    const text = host.textContent ?? "";
    expect(text).toMatch(/Steps \d+(, \d+)+ hold contents that do not match/u);
    expect(text).not.toContain("[object");
  });
});

describe("another module on such a file (#3799)", () => {
  it("is not drawn", async () => {
    const bundle = JSON.parse(readFileSync(sample, "utf8"));
    const payloads = bundle.extensions["evidencebook/payloads"];
    payloads[Object.keys(payloads)[0]!] =
      Buffer.from("{}").toString("base64url");
    const registry = createPresentationRegistry();
    let drawn = false;
    for (const module of receiptModules())
      registry.register({
        ...module,
        manifest: { ...module.manifest, id: `test.${module.manifest.id}` },
        render: () => {
          drawn = true;
        },
      } as typeof module);
    const host = document.createElement("main");
    document.body.replaceChildren(host);
    await renderEvidenceGraph(bundle, host, undefined, {
      depth: "L2",
      registry,
    });
    expect(drawn).toBe(false);
    expect(host.textContent).toContain("did not verify");
  });
});

describe("what the failed top says of the other steps (#3799)", () => {
  const REST = "The other step passed its checks and is shown below.";
  const replaced = (p: Record<string, string>, k: string) => {
    p[k] = Buffer.from("{}").toString("base64url");
  };
  const passing = (model: Record<string, any>) => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    model.checks = {
      checkpoint: { status: "pass" },
      per_record_membership: { status: "pass" },
    };
    model.checkpoint_size = 7;
    model.rests_on.own_size = 4;
  };

  it("that they passed, where the whole book is covered", async () => {
    expect(await draw(replaced, passing)).toContain(REST);
  });

  it.each([
    ["covers part of the book", (m: any) => (m.rests_on.own_size = 9)], // eslint-disable-line @typescript-eslint/no-explicit-any
    ["has no known size", (m: any) => (m.checkpoint_size = null)], // eslint-disable-line @typescript-eslint/no-explicit-any
    [
      "was not checked per record",
      (m: any) => delete m.checks.per_record_membership,
    ], // eslint-disable-line @typescript-eslint/no-explicit-any
  ])("nothing where the checkpoint %s", async (_, change) => {
    const text = await draw(replaced, (model) => {
      passing(model);
      change(model);
    });
    expect(text).toContain("do not match what the step sealed.");
    expect(text).not.toContain(REST);
  });
});

// actionstate#3799, run 3435's case: the contents and the digest the disclosed
// header names, changed together.
describe("contents and their disclosed digest changed together (#3799)", () => {
  it("still fail on the page", async () => {
    const bundle = JSON.parse(readFileSync(sample, "utf8"));
    const payloads = bundle.extensions["evidencebook/payloads"];
    const key = Object.keys(payloads).find((k) =>
      Buffer.from(payloads[k], "base64url")
        .toString()
        .includes("update_reservation_passengers"),
    )!;
    const bytes = Buffer.from(
      Buffer.from(payloads[key], "base64url")
        .toString()
        .replace("update_reservation_passengers", "cancel_reservation"),
    );
    const digest = await sha256Hex(bytes);
    delete payloads[key];
    payloads[digest] = bytes.toString("base64url");
    let renamed = 0;
    for (const disclosed of Object.values<any>(bundle.disclosures)) {
      // eslint-disable-line @typescript-eslint/no-explicit-any
      const named = disclosed.agent_input?.payload_commitments;
      if (named?.[0] === key) {
        named[0] = digest;
        renamed += 1;
      }
    }
    expect(renamed).toBe(1);
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const host = document.createElement("main");
    document.body.replaceChildren(host);
    await renderEvidenceGraph(bundle, host, undefined, {
      depth: "L2",
      registry,
      verifierReport: {
        ...JSON.parse(
          readFileSync(join(sample, "..", "verify-keep.json"), "utf8"),
        ),
        bundle_digest: await sha256Hex(jcs(bundle)),
      },
    });
    const text = host.textContent ?? "";
    expect(text).toContain("did not verify");
    expect(text).not.toContain("Checks passed");
    expect(text).not.toContain("cancel_reservation");
  });
});

describe("where the verifier failed a test too (#3799)", () => {
  it("says the page's own sentence first, then the verifier's", async () => {
    const text = await draw(
      (p, k) => {
        p[k] = Buffer.from("{}").toString("base64url");
      },
      (model) => {
        model.checks = { checkpoint: { status: "fail" } };
      },
    );
    expect(text).toContain(
      "the contents for step 2 do not match. No. The verifier failed a test when this page was made.",
    );
    expect(text).not.toContain("passed its checks");
  });

  it("says both where the verdict alone is invalid", async () => {
    const text = await draw(
      (p, k) => {
        p[k] = Buffer.from("{}").toString("base64url");
      },
      (model) => {
        model.verdict = "INVALID";
      },
    );
    expect(text).toContain(
      "The verifier failed a test when this page was made.",
    );
    expect(text).not.toContain("passed its checks");
  });
});
