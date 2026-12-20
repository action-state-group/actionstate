// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1454 F6, #1457 F11: a contract report names its browser tab
// for the report, not "Evidence Graph"; a title the producer chose stays.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

afterEach(() => {
  document.body.replaceChildren();
  document.title = "";
});

async function draw(title: string): Promise<string> {
  document.title = title;
  const { bundle } = await sealEvidenceBundle(
    testdata("compliance-bundle.json"),
  );
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  return document.title;
}

describe("the tab names the report (#1454 F6, #1457 F11)", () => {
  it("replaces the emitter's default title with the report's heading", async () => {
    const title = await draw("Evidence Graph");
    expect(title).not.toBe("Evidence Graph");
    expect(title.length).toBeGreaterThan(3);
  });

  it("keeps a title the producer chose", async () => {
    expect(await draw("Monthly compliance, June")).toBe(
      "Monthly compliance, June",
    );
  });
});

describe("the tab carries the heading the page draws (#1454 F6, #1457 F11)", () => {
  async function drawCaseSet(
    title: string | undefined,
  ): Promise<{ tab: string; heading: string | undefined }> {
    const source = testdata("outcome-report-bundle.json");
    const conversations = conversationsOf(source);
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    if (title !== undefined)
      (source.extensions as Obj)["presentation/v1"] = { title };
    const { bundle, ids } = await sealEvidenceBundle(source);
    // The days the cases were run: they make the report a whole month's.
    const caseDays: Record<string, string> = {};
    for (const c of conversations)
      caseDays[ids[caseBundleId(c)]!] = "2025-06-03";
    document.title = "Evidence Graph";
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, { caseDays });
    return {
      tab: document.title,
      heading: (
        root.querySelector("header[data-presentation=header] h1") ??
        root.querySelector("h1.inv-title")
      )?.textContent?.trim(),
    };
  }

  it("a case set with its own header title is named by that title", async () => {
    const { tab, heading } = await drawCaseSet("Airline support");
    expect(heading).toBe("Airline support");
    expect(tab).toBe("Airline support");
  });

  it("a whole month's report is named by its month title, the heading the page draws", async () => {
    const { tab, heading } = await drawCaseSet(undefined);
    expect(heading).toBe("Outcome report: conversations of June 2025");
    expect(tab).toBe(heading);
  });
});
