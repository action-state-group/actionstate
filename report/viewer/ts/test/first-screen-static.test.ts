// SPDX-License-Identifier: BSD-3-Clause
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { buildPresentation } from "../src/presentation-builder.js";
import { packifyEu } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

describe("a static rule report (actionstate#3307)", () => {
  it("offers no Copy button on the first screen's receipt", async () => {
    const { bundle } = await sealEvidenceBundle(
      JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
          "utf8",
        ),
      ) as Record<string, unknown>,
    );
    const packed = packifyEu(bundle);
    // A static page is rendered at build time, into a document.
    const before = globalThis.document;
    globalThis.document = new JSDOM().window.document;
    const built = await buildPresentation(packed.bundle as never, {
      presentation: "auto",
      audience: "*",
      format: "static",
      wording: packed.wording as never,
    }).finally(() => {
      globalThis.document = before;
    });
    if (built.format !== "static") throw new Error(built.format);
    const page = new JSDOM(built.html).window.document;
    const receipts = [...page.querySelectorAll(".cv-first-receipt")];
    expect(receipts.length).toBeGreaterThan(0);
    for (const receipt of receipts) {
      expect(receipt.querySelector("code")).not.toBeNull();
      expect(receipt.querySelector("button")).toBeNull();
    }
  });
});
