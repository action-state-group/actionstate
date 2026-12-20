// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A card someone was sent names who reported its witness check, from the input's `checked.by` (#1235).
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import { buildHistoryView, renderHistoryView } from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(
      join(here, "..", "..", "vectors", "history-view", "cases.json"),
      "utf8",
    ),
  ) as { cases: Record<string, Json> }
).cases;

function input(name: string, checked: Json): Json {
  return { ...structuredClone(cases[name]!), checked };
}
const by = (name: string): Json => ({ where: "builder", by: name });

function page(i: Json): HTMLElement {
  const div = document.createElement("div");
  expect(renderHistoryView(i, div)).toBe(true);
  return div;
}
const row = (p: HTMLElement, k: string): HTMLElement =>
  p.querySelector<HTMLElement>(`[data-check-row="${k}"] .cvh-trust-sub`)!;

describe("who reported a sent card's witness check", () => {
  for (const name of ["capsulectl verify", "another checker 2.0"])
    it(`names ${name} as the input writes it`, () => {
      const p = page(input("card-theirs", by(name)));
      const witnessed = row(p, "witnessed");
      expect(witnessed.textContent).toBe(
        `reported by ${name}, not checked here`,
      );
      expect(
        witnessed.querySelector('[data-ptr="input:/checked/by"]')?.textContent,
      ).toBe(name);
      // The signature answer is the builder's too, and the deal-only row is left out (#872).
      expect(row(p, "signature").textContent).toBe(
        `reported by ${name}, not checked here`,
      );
      expect(p.querySelector('[data-check-row="signed"]')).toBeNull();
    });

  for (const [label, checked] of [
    ["missing", { where: "builder" }],
    ["empty", { where: "builder", by: "" }],
  ] as const)
    it(`refuses a ${label} checked.by rather than inventing a name`, () => {
      const built = buildHistoryView(input("card-theirs", checked));
      expect(built.ok).toBe(false);
      expect(built.ok ? "" : built.reasons.join("\n")).toContain(
        "input.checked.by",
      );
    });

  for (const blank of [
    "   ",
    "\u200b",
    "\u202eAcme",
    "Acme\u2069",
    "\u034f",
    "\ufe0f",
  ])
    it(`names nobody for a blank name or one with a direction control (${JSON.stringify(blank)})`, () => {
      const p = page(input("card-theirs", by(blank)));
      expect(row(p, "witnessed").textContent).toBe(
        "reported, not checked here",
      );
    });

  it("names nobody when the witness check was withheld", () => {
    const p = page(input("card-theirs-v1-unwitnessed", by("checker-x")));
    expect(row(p, "witnessed").textContent).toBe("not checked here");
  });

  it("leaves the holder's own card as it was", () => {
    const p = page(input("card-yours", by("checker-x")));
    // Said as one thing (#1299, Sherlock2).
    expect(row(p, "witnessed").textContent).toBe(
      "Checked by your verifier, not by this page",
    );
  });

  it("draws no Checks row on a failed card, even with a passing witness check", () => {
    const i = input("card-theirs", by("checker-x"));
    const verify = (i["machine"] as Json)["verify"] as Json;
    verify["verdict"] = "INVALID";
    (verify["checks"] as Json)["producer_signatures"] = "fail";
    const p = page(i);
    expect(p.querySelector("[data-check-row]")).toBeNull();
    // Technical details still says who reported each answer the verifier gave, the failed one included (#693).
    p.querySelector('[data-history="technical"]')!.remove();
    expect(p.textContent).not.toContain("reported by checker-x");
  });
});
