// SPDX-License-Identifier: Apache-2.0
/**
 * The shipped wording carries no emoji (capsule-viewer#959): the PM's
 * decision u676 (2026-12-01) says emoji glyphs are presentation, not wording,
 * and the design targets carry none, so a warning is words alone (u712). The mono
 * marks the targets use (✓ ✗ ◐ ○ ✦ ⚑ ↔ → ›) are text glyphs, not emoji, and
 * stay allowed. This reads every wording pack the pages ship; the warning
 * receipt_core.js drew in code is checked on the drawn page
 * (js-tests/receipt_deal_view_lines.test.js).
 */
import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = resolve(process.cwd(), "..");

// A pictograph drawn as emoji by default, or any character followed by the
// emoji presentation selector U+FE0F (which turns ⚠ into ⚠️).
const EMOJI = /\p{Emoji_Presentation}|️/u;

function strings(value: unknown, path: string, out: [string, string][]): void {
  if (typeof value === "string") out.push([path, value]);
  else if (Array.isArray(value))
    value.forEach((v, i) => strings(v, `${path}[${i}]`, out));
  else if (value !== null && typeof value === "object")
    for (const [k, v] of Object.entries(value)) strings(v, `${path}.${k}`, out);
}

const PACKS = [
  "go/receipt/wording-en.json",
  ...readdirSync(resolve(ROOT, "ts/src/wording"))
    .filter((f) => f.endsWith(".json"))
    .map((f) => `ts/src/wording/${f}`),
];

describe("shipped wording carries no emoji (#959, u676)", () => {
  it.each(PACKS)("%s has no emoji in any value", (pack) => {
    const all: [string, string][] = [];
    strings(JSON.parse(readFileSync(resolve(ROOT, pack), "utf8")), "", all);
    expect(all.length).toBeGreaterThan(0);
    const hits = all
      .filter(([, s]) => EMOJI.test(s))
      .map(([p, s]) => `${p}: ${s}`);
    expect(hits).toEqual([]);
  });

  it("the pattern catches the emoji it is for and passes the mono marks", () => {
    expect(EMOJI.test("⚠️ warning")).toBe(true);
    expect(EMOJI.test("\u{1F50F}")).toBe(true);
    expect(EMOJI.test("✓ ✗ ◐ ○ ✦ ⚑ ↔ → ›")).toBe(false);
  });
});
