// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A receipt drawn into another document's host numbers its record fold group on
// that document (capsule-viewer#1173).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Record<string, unknown>;

async function group(doc: Document): Promise<string | null | undefined> {
  const host = doc.createElement("div");
  doc.body.append(host);
  await renderReceipt(testdata("keep-copy.bundle.json"), host, {
    verifierReport: testdata("keep-copy.verify.json"),
    depth: "L2",
  });
  return host.querySelector("details.td-rec")?.getAttribute("name");
}

it("counts record groups per host document", async () => {
  const other = document.implementation.createHTMLDocument();
  expect(await group(document)).toBe("cv-checked-records-1");
  expect(await group(document)).toBe("cv-checked-records-2");
  expect(await group(other)).toBe("cv-checked-records-1");
});
