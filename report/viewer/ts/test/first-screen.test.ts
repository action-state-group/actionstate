// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import {
  renderFirstScreen,
  ruleHeadline,
  stripTiles,
  type FirstScreenModel,
} from "../src/first-screen.js";

const model: FirstScreenModel = {
  subject: "rules · v1",
  headline: "1 of 2 rule checks was not met.",
  limits: [
    { kind: "missing", text: "witness" },
    { kind: "not-run", text: "judge" },
  ],
  counts: [{ value: "1", label: "Met" }],
  check: { line: "10 report checks passed", failed: false },
  seal: "incomplete",
};

const order = (screen: HTMLElement): string[] =>
  [...screen.children].map((n) => n.className).filter((c) => c !== "");

describe("the first screen's drawing (actionstate#3307)", () => {
  it("labels each limit by its type, one line each", () => {
    const screen = renderFirstScreen(document, model);
    expect(
      [...screen.querySelectorAll<HTMLElement>("[data-limit]")].map(
        (p) => p.textContent,
      ),
    ).toEqual(["Missing from file · witness", "Not checked here · judge"]);
    expect(order(screen).indexOf("cv-first-limits")).toBeLessThan(
      order(screen).indexOf("cv-first-check"),
    );
  });

  it("puts a failure before any limit", () => {
    const screen = renderFirstScreen(document, {
      ...model,
      check: { line: "1 report checks failed, 9 passed", failed: true },
    });
    expect(order(screen).indexOf("cv-first-check")).toBeLessThan(
      order(screen).indexOf("cv-first-limits"),
    );
  });

  it("fills the headline from the tiles", () => {
    const tile = (bucket: string, value: string) => ({
      bucket,
      value,
      label: bucket,
    });
    expect(ruleHeadline([tile("met", "164"), tile("not_met", "26")])).toBe(
      "26 of 190 rule checks were not met.",
    );
    expect(ruleHeadline([tile("met", "1"), tile("not_met", "0")])).toBe(
      "1 of 1 rule check was met.",
    );
    expect(ruleHeadline([])).toBeUndefined();
  });
});

describe("a rule report's page (actionstate#3307)", () => {
  async function page(): Promise<HTMLElement> {
    const { bundle } = await sealEvidenceBundle(
      JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
          "utf8",
        ),
      ) as Record<string, unknown>,
    );
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      verifierHint: "example-verifier check.json",
    });
    return root;
  }

  it("opens on the first screen with the whole page behind a fold", async () => {
    const root = await page();
    expect([...root.children].map((n) => n.className)).toEqual([
      "cv-first",
      "cv-first-fold",
      "cv-first-receipt cv-first-print",
      "cv-first-fold",
    ]);
    const [evidence, full] = [
      ...root.querySelectorAll("details.cv-first-fold"),
    ];
    expect((evidence as HTMLDetailsElement).open).toBe(false);
    expect((full as HTMLDetailsElement).open).toBe(false);
    expect(full!.querySelector("[data-technical-details]")).not.toBeNull();
    expect(full!.querySelector(".cv-strip")).not.toBeNull();
    expect(evidence!.textContent).toContain("example-verifier check.json");
    // The "Not met" count opens the fold and leads to what was not met.
    const notMet = root.querySelector<HTMLAnchorElement>(
      '.cv-first-counts li[data-bucket="not_met"] a',
    )!;
    const rows = full!.querySelectorAll<HTMLAnchorElement>(
      "[data-core-counts] [data-failed-rows] a",
    );
    expect(rows.length).toBeGreaterThan(0);
    expect(notMet.getAttribute("href")).toBe(rows[0]!.getAttribute("href"));
    notMet.click();
    expect((full as HTMLDetailsElement).open).toBe(true);
    (full as HTMLDetailsElement).open = false;
    // The counts are the strip's own figures.
    const counts = [...root.querySelectorAll(".cv-first-counts strong")].map(
      (n) => n.textContent,
    );
    expect(counts).toEqual(stripTiles(root).map((t) => t.value));
  });
});
