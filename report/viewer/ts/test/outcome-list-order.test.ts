// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { byCaseNumber } from "../src/report-levels.js";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

// actionstate#4141: conversations are listed in number order, whatever order
// the report lists them in, in a rule's list and in the By contact groups.
it("a list of conversations is by task and trial number", async () => {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test/testdata/outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Record<string, unknown>;
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  // A rule's list and a reason's list are built when their toggle opens.
  for (const d of root.querySelectorAll<HTMLDetailsElement>("details")) {
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
  }
  const lists = [
    ...root.querySelectorAll<HTMLElement>(
      "[data-conversations-for], .vs-group > ul, .vs-group > ol",
    ),
  ]
    .map((list) =>
      [...list.querySelectorAll<HTMLElement>("[data-row-case]")].map(
        (row) => row.dataset.rowCase!,
      ),
    )
    .filter((ids) => ids.length > 1);
  expect(lists.length).toBeGreaterThan(0);
  for (const ids of lists) expect(ids).toEqual([...ids].sort(byCaseNumber));
});
