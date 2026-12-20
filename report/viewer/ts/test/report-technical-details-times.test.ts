// SPDX-License-Identifier: Apache-2.0
// @vitest-environment node
// A shared report's Technical details says each record's time in named UTC, the
// same text in every reader's zone (Steven D1, evidencebook#1170). The page's
// checks only pass outside vitest's jsdom environment (the signed checkpoint
// reads as malformed there), so this test runs in node with its own jsdom.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { afterEach, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealSignedBundle } from "./helpers/sealed-bundle.js";

const ZONE = process.env["TZ"];
afterEach(() => {
  if (ZONE === undefined) delete process.env["TZ"];
  else process.env["TZ"] = ZONE;
});

async function recordTimes(
  zone: string,
  copy: "shared" | "private",
): Promise<string[]> {
  process.env["TZ"] = zone;
  const dom = new JSDOM("<body></body>");
  const g = globalThis as Record<string, unknown>;
  for (const name of [
    "window",
    "document",
    "Node",
    "Element",
    "HTMLElement",
    "Event",
    "DocumentFragment",
  ])
    g[name] = (dom.window as unknown as Record<string, unknown>)[name];
  try {
    const source = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
        "utf8",
      ),
    ) as Record<string, unknown>;
    const { bundle } = await sealSignedBundle(source);
    const root = dom.window.document.createElement("main");
    dom.window.document.body.append(root);
    await renderEvidenceGraph(
      bundle,
      root as unknown as HTMLElement,
      undefined,
      {
        trust: { copy, checkedAt: new Date("2026-12-04T22:47:00Z") },
      },
    );
    const details = root.querySelector("[data-technical-details]")!;
    for (let i = 0; i < 6; i++)
      for (const d of details.querySelectorAll("details:not([open])")) {
        (d as HTMLDetailsElement).open = true;
        d.dispatchEvent(new dom.window.Event("toggle"));
      }
    return [...details.querySelectorAll("details.td-rec time")].map(
      (n) => n.textContent ?? "",
    );
  } finally {
    for (const name of [
      "window",
      "document",
      "Node",
      "Element",
      "HTMLElement",
      "Event",
      "DocumentFragment",
    ])
      delete g[name];
  }
}

it("a shared report's Technical details record times are the same named-UTC text in a UTC and an Asia/Tokyo browser (D1, #1170)", async () => {
  const utc = await recordTimes("UTC", "shared");
  const tokyo = await recordTimes("Asia/Tokyo", "shared");
  expect(utc.length).toBeGreaterThan(0);
  expect(tokyo).toEqual(utc);
  for (const time of tokyo) expect(time).toMatch(/ UTC$/u);
});
