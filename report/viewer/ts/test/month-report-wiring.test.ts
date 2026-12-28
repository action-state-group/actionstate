// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// actionstate#3655: a month report draws the month page in front of the full
// record; a shorter one keeps the page it had.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import { CORE_RUNTIME_STYLES } from "../src/core-runtime-styles.js";
import { monthWord } from "../src/month-report-wording.js";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function draw(to: string): Promise<HTMLElement> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test/testdata/outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const conversations = conversationsOf(source);
  makeCaseSet(source, { from: "2026-12-01", to });
  const { bundle, ids } = await sealEvidenceBundle(source);
  const caseDays = Object.fromEntries(
    conversations.map((c, i) => [
      ids[caseBundleId(c)]!,
      `2026-12-${String((i % 20) + 1).padStart(2, "0")}`,
    ]),
  );
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, { caseDays });
  return root;
}

describe("the month page in a report", () => {
  it("stands in front of the full record for a period of 21 days", async () => {
    const root = await draw("2026-12-21");
    const month = root.querySelector(".cv-month")!;
    expect(month.querySelector(".cv-month-period b")!.textContent).toBe(
      "2026-12-01 – 2026-12-21 UTC",
    );
    expect(month.querySelector(".cv-month-cal")).not.toBeNull();
    expect(month.querySelector(".cv-month-blind-checks h2")!.textContent).toBe(
      monthWord("blind.title"),
    );
    expect(month.querySelectorAll(".cv-month-day").length).toBeGreaterThan(20);
    expect(root.querySelector('[data-first-fold="full"]')).not.toBeNull();
    // Every check that is not passed is named, the trust rows' included.
    const lines = [...month.querySelectorAll(".cv-month-check > div")].map(
      (line) => line.textContent!,
    );
    const [, passed, all] = /(\d+) of (\d+) report checks/.exec(
      lines.join("\n"),
    )!;
    expect(Number(all)).toBeGreaterThan(Number(passed));
    expect(lines.join("\n")).toMatch(/^Not run: .*Witnessed by/mu);
    // The line printed with the fingerprint keeps the sentences apart.
    expect(month.querySelector(".cv-first-line")!.textContent).toContain(
      "report checks passed Not run:",
    );
    // Every sheet the page puts in is one the sealed page's policy lists.
    const sheets = [...month.querySelectorAll("style")].map(
      (s) => s.textContent!,
    );
    expect(sheets.length).toBe(2);
    for (const sheet of sheets) expect(CORE_RUNTIME_STYLES).toContain(sheet);
    expect(sheets.join("")).toContain(".cv-month{");
    root.remove();
  });

  it("leaves a shorter period as it was", async () => {
    const root = await draw("2026-12-20");
    expect(root.querySelector(".cv-month")).toBeNull();
    root.remove();
  });
});
