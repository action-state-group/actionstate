// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A bilateral receipt reads a carried seller copy's settled leg (capsule-viewer#1180), through the normal verify entry:
// `bilateral-settled-keep` is the bilateral-keep deal whose seller noted an x402 payment received before cutting its
// copy (capsule-cli 7a6b1014, capsulectl verify: VALID).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";

const receipt = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "receipt", name),
      "utf8",
    ),
  ) as Record<string, unknown>;

describe("a bilateral receipt with a carried settled leg (#1180)", () => {
  it("says it settled in the seller copy's half, and nowhere else", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const drawn = await renderReceipt(
      receipt("bilateral-settled-keep.bundle.json"),
      host,
      {
        verifierReport: receipt("bilateral-settled-keep.verify.json"),
        depth: "L2",
      },
    );
    expect(drawn.kind).toBe("checked");
    const lines = host.querySelectorAll('[data-rung="settlement"]');
    expect(lines).toHaveLength(1);
    expect(lines[0]!.closest("[data-party]")!.getAttribute("data-party")).toBe(
      "party-b",
    );
    // The size band names USDC on Base (#1198).
    expect(lines[0]!.textContent).toContain(" Size: 1 to under 10 USDC.");
    // The note's "the payment line at the top" holds only while this is the page's one such line (Sherlock2, #1185).
    const payment = host.querySelectorAll('[data-seller-line="payment"]');
    expect(payment).toHaveLength(1);
    expect(
      payment[0]!.closest("[data-party]")!.getAttribute("data-party"),
    ).toBe("party-b");
    expect(
      host.querySelector('[data-seller-line="payment"]')!.textContent,
    ).toBe(
      "Payment: Recorded as settled on x402; this page does not check the on-chain record",
    );
    expect(host.textContent).not.toContain("Not recorded in this copy");
    expect(host.textContent).not.toContain("carries no payment record");
    document.body.replaceChildren();
  });
});

describe("the seller half's steps never show a raw kind name as their line (#1290)", () => {
  it("says the task and the acceptance in words, and leaves an ordinary sealed line as sealed", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    await renderReceipt(receipt("bilateral-settled-keep.bundle.json"), host, {
      verifierReport: receipt("bilateral-settled-keep.verify.json"),
      depth: "L2",
    });
    // The page marks sealed text with spans, so the raw name is looked for in each sealed step line's own text.
    const sealed = [
      ...host.querySelectorAll('[data-sealed-text="step-line"]'),
    ].map((e) => e.textContent ?? "");
    expect(sealed.length).toBeGreaterThan(0);
    expect(sealed).not.toContain("The receipt's line: task_authority");
    expect(sealed).not.toContain("The receipt's line: acceptance");
    expect(sealed).toContain("The receipt's line: About to offer $6.27");
    const words = [...host.querySelectorAll("[data-step-kind-line]")].map(
      (e) => e.textContent,
    );
    expect(words).toEqual([
      "The task this agent was given",
      "The offer was accepted",
    ]);
    document.body.replaceChildren();
  });
});
