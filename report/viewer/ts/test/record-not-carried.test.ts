// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
//
// A record's entry says why a committed member's content is not shown: this
// file carries only its digest, and how to get a page that shows it
// (actionstate#4105). A disclosed member says neither.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { RECEIPT_PAGE_WORDS } from "../src/receipt-core-words.generated.js";
import { openToggle, recordAddress } from "../src/report-levels.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

/** case-1's entry on a report page, with or without the file carrying its input. */
async function entryOfCase(carried: boolean) {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  return entryOf(source, "case-1", carried);
}

/** A plain record's page: one record, no receipt module and no report. */
async function entryOfPlainRecord(carried: boolean) {
  const source = {
    bundle_kind: "evidence-bundle/v2",
    bundle_version: "2",
    root: "act",
    records: [{ capsule_id: "act", action_id: "order-1", action_type: "fyi" }],
    disclosures: { act: { agent_input: { order: 1 } } },
  };
  return entryOf(source, "act", carried);
}

async function entryOf(source: Obj, alias: string, carried: boolean) {
  // Seal first, so the record commits to the input either way.
  const { bundle, ids } = await sealEvidenceBundle(source);
  const id = ids[alias]!;
  if (!carried) delete (bundle.disclosures as Obj)[id];
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const entry = root
    .querySelector(`#${recordAddress(id)}`)!
    .closest<HTMLDetailsElement>("details.cv-record")!;
  openToggle(entry);
  return { entry, root, id };
}

it("a plain record's page explains an absent member once, beside the count, and says how to get it", async () => {
  const { entry, root, id } = await entryOfPlainRecord(false);
  expect(entry.querySelector('[data-disclosure="withheld"]')).not.toBeNull();
  const why = root.querySelectorAll("[data-not-carried]");
  expect(why).toHaveLength(1);
  expect(why[0]!.textContent).toBe(
    RECEIPT_PAGE_WORDS["receipt_page.content.not_carried"],
  );
  expect(why[0]!.closest('[data-rung="2"]')).not.toBeNull();
  expect(root.querySelectorAll("[data-how-to-get]")).toHaveLength(1);
  const how = entry.querySelector("[data-how-to-get]")!;
  expect(how.textContent).not.toContain("`");
  expect(how.querySelector("code")!.getAttribute("class")).toBe("cv-mono");
  expect(how.querySelector("code")!.textContent).toBe(
    `capsulectl disclose --profile PROFILE --root ${id} --closure-depth 0 --html FILE`,
  );
});

it("a report page explains it too, but offers no command", async () => {
  const { entry, root } = await entryOfCase(false);
  expect(entry.querySelector('[data-disclosure="withheld"]')).not.toBeNull();
  expect(root.querySelectorAll("[data-not-carried]")).toHaveLength(1);
  expect(root.querySelector("[data-how-to-get]")).toBeNull();
});

it("a report/v1 page offers no command either", async () => {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "report-rows-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const { entry, root } = await entryOf(source, "act-established", false);
  expect(entry.querySelector('[data-disclosure="withheld"]')).not.toBeNull();
  expect(root.querySelector("[data-how-to-get]")).toBeNull();
});

it("a member the file carries gets neither line", async () => {
  const { entry, root } = await entryOfPlainRecord(true);
  expect(entry.querySelector('[data-disclosure="withheld"]')).toBeNull();
  expect(root.querySelector("[data-not-carried]")).toBeNull();
  expect(root.querySelector("[data-how-to-get]")).toBeNull();
});
