// SPDX-License-Identifier: BSD-3-Clause
// Runs in node with its own JSDOM document: signed fixtures do not verify
// under vitest's jsdom environment.
// actionstate#3722: a receipt under an earlier-form checkpoint never reads
// "Verified", and says why in the open. The fixtures' checkpoints are the earlier
// draft's; a current-format one is drawn by taking that finding off.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it, vi } from "vitest";

const earlier = vi.hoisted(() => ({
  on: false,
  unchecked: false,
  // The root of the drawn file, when only the copies it carries are the earlier draft's.
  currentRoot: undefined as unknown,
}));

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const actual =
    await original<typeof import("@action-state-group/agent-action-capsule")>();
  return {
    ...actual,
    buildVerifiedBundleContext: async (
      ...args: Parameters<typeof actual.buildVerifiedBundleContext>
    ) => {
      const context = await actual.buildVerifiedBundleContext(...args);
      if (context.strict === undefined) return context;
      const current =
        !earlier.on ||
        (args[0] as { root?: unknown }).root === earlier.currentRoot;
      const without = (findings: readonly string[]) =>
        findings.filter((f) => f !== "checkpoint_earlier_form");
      const claims = context.strict.claims.map((c) => {
        if (current) return { ...c, findings: without(c.findings) };
        return c.name === "checkpoint"
          ? {
              ...c,
              findings: ["checkpoint_earlier_form"],
              ...(earlier.unchecked ? { status: "withheld" as const } : {}),
            }
          : c;
      });
      if (current) {
        // The library also carries the finding on the plain claims that rest on the checkpoint.
        const { intervalCoverage, perRecordMembership } = context.verification;
        return {
          ...context,
          verification: {
            ...context.verification,
            intervalCoverage: {
              ...intervalCoverage,
              findings: without(intervalCoverage.findings),
            },
            perRecordMembership: {
              ...perRecordMembership,
              findings: without(perRecordMembership.findings),
            },
          },
          strict: { ...context.strict, claims },
        } as typeof context;
      }
      return { ...context, strict: { ...context.strict, claims } };
    },
  };
});

import { renderReceipt } from "../src/receipt.js";

const page = new JSDOM().window;
globalThis.document = page.document;
globalThis.HTMLElement = page.HTMLElement;
globalThis.MutationObserver = page.MutationObserver;
globalThis.Node = page.Node;

const dir = join(process.cwd(), "..", "tests", "testdata", "receipt");
const json = (name: string): Record<string, unknown> =>
  JSON.parse(readFileSync(join(dir, name), "utf8")) as Record<string, unknown>;

async function draw(name: string): Promise<HTMLElement> {
  const host = document.createElement("div");
  await renderReceipt(json(`${name}.bundle.json`), host, { depth: "L2" });
  return host;
}

const WHY =
  "This file's log is signed and the signature holds, but it uses an older format, so this page doesn't call it verified.";

describe("a receipt under an earlier-form checkpoint (#3722)", () => {
  it.each(["bilateral-keep", "keep"])(
    "does not say Verified and says why: %s",
    async (name) => {
      earlier.on = false;
      const current = await draw(name);
      expect(
        current.querySelector(".cv-verification__outcome")?.textContent,
      ).toBe("Verified");
      expect(current.querySelector("[data-earlier-form-why]")).toBeNull();
      earlier.on = true;
      const host = await draw(name);
      const pill = host.querySelector(".cv-verification__outcome");
      expect(pill?.textContent).toBe("Checkpointed, earlier form");
      expect(host.querySelector("[data-earlier-form-why]")?.textContent).toBe(
        WHY,
      );
      expect(pill?.className).toContain("cv-tone--neutral");
      const note = pill?.closest("[data-checked]")?.textContent;
      expect(note).toContain("(checked; the witness check was not run)");
      expect(note).not.toContain("(verified");
    },
  );
});

describe("an unchecked checkpoint beside an earlier form (#3722)", () => {
  it("never says the signature was checked", async () => {
    earlier.on = true;
    earlier.unchecked = true;
    const host = await draw("keep");
    earlier.unchecked = false;
    expect(
      host.querySelector(".cv-verification__outcome")?.textContent,
    ).not.toBe("Verified");
    expect(host.querySelector("[data-earlier-form-why]")).toBeNull();
  });
});

describe("a v1 deal receipt under an earlier-form checkpoint (#3722)", () => {
  it("says why in the open, outside any closed section", async () => {
    earlier.on = true;
    const v1 = (name: string): Record<string, unknown> =>
      JSON.parse(
        readFileSync(join(dir, "..", "deal-v1", name), "utf8"),
      ) as Record<string, unknown>;
    const host = document.createElement("div");
    await renderReceipt(v1("keep-copy.bundle.json"), host, {
      verifierReport: v1("keep-copy.verify.json"),
    });
    const why = host.querySelector(
      "[data-receipt-surface] [data-earlier-form-why]",
    );
    expect(why?.textContent).toBe(WHY);
    expect(why?.closest("details")).toBeNull();
  });
});

describe("a current-format file carrying an earlier-form copy (#4137)", () => {
  it("keeps the earlier sentence, which names no log of its own", async () => {
    earlier.on = true;
    earlier.currentRoot = json("bilateral-keep.bundle.json")["root"];
    const host = await draw("bilateral-keep");
    earlier.currentRoot = undefined;
    expect(host.querySelector(".cv-verification__outcome")?.textContent).toBe(
      "Checkpointed, earlier form",
    );
    const copy =
      "The checkpoint is written in the format of an earlier draft, so this page does not call it verified.";
    const said = [...host.querySelectorAll("[data-earlier-form-why]")].map(
      (why) => why.textContent,
    );
    expect(said.length).toBeGreaterThan(0);
    expect(new Set(said)).toEqual(new Set([copy]));
    // The carried copy's own record list says the same of its rows.
    const rows = [...host.querySelectorAll<HTMLElement>("[title]")].filter(
      (row) => row.title === copy || row.title === WHY,
    );
    expect(rows.length).toBeGreaterThan(0);
    expect(new Set(rows.map((row) => row.title))).toEqual(new Set([copy]));
  });
});

describe("a filled Witnessed stamp under an earlier-form checkpoint (#4137)", () => {
  it("says whose check it is where no top note does", async () => {
    earlier.on = true;
    const run = (name: string): Record<string, unknown> =>
      JSON.parse(
        readFileSync(join(dir, "..", "ard-run", name), "utf8"),
      ) as Record<string, unknown>;
    const host = document.createElement("div");
    await renderReceipt(run("kestrel-ruled.bundle.json"), host, {
      verifierReport: run("kestrel-ruled.verify.json"),
    });
    expect(host.querySelector("[data-earlier-form-witness]")?.textContent).toBe(
      "\"Witnessed\" is your own verifier's check, not this page's.",
    );
  });
});
