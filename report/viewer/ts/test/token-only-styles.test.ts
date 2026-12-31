// SPDX-License-Identifier: Apache-2.0
// The receipt's and History's own style rules carry no colour literal (capsule-viewer#713 step 1): every colour is a token from
// tokens/tokens.json (the kit's --cv-* tokens), declared by the generated block. Comments are left out.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { historyViewStyles } from "../src/history-view.js";
import { HISTORY_TOKENS_CSS } from "../src/history-view-tokens.generated.js";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const LITERAL = /#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(/gu;
const strip = (css: string): string => css.replace(/\/\*[\s\S]*?\*\//gu, "");

describe("style rules read tokens, never a colour literal (#713)", () => {
  it("receipt.css has none", () => {
    const css = strip(
      readFileSync(join(root, "go", "receipt", "receipt.css"), "utf8"),
    );
    expect(css.match(LITERAL) ?? []).toEqual([]);
  });
  // jsdom, which the page tests draw in, matches `:has` with a structural pseudo-class so slowly that one such rule made
  // drawing every deal page six times slower (actionstate#4497). Count in the script and select an attribute instead.
  it("receipt.css asks no :has about a child's position", () => {
    const css = strip(
      readFileSync(join(root, "go", "receipt", "receipt.css"), "utf8"),
    );
    expect(
      css.match(/:has\((?:[^()]|\([^()]*\))*:(?:nth|first|last|only)-/gu) ?? [],
    ).toEqual([]);
  });
  it("History's hand-written rules have none; only the generated token block declares colours", () => {
    expect(historyViewStyles.startsWith(HISTORY_TOKENS_CSS)).toBe(true);
    const rules = historyViewStyles.slice(HISTORY_TOKENS_CSS.length);
    expect(strip(rules).match(LITERAL) ?? []).toEqual([]);
    expect(HISTORY_TOKENS_CSS.match(LITERAL)?.length ?? 0).toBeGreaterThan(0);
  });

  it("History's shapes read the library's tokens: pill buttons, the card radius, two tile columns and the focus ring", () => {
    expect(historyViewStyles).toMatch(
      /\.cvh-button\{[^}]*border-radius:var\(--cv-radius-pill\)/u,
    );
    expect(historyViewStyles).toMatch(
      /\.cvh-share-button\{[^}]*border-radius:var\(--cv-radius-pill\)/u,
    );
    expect(historyViewStyles).toContain("border-radius:var(--cv-radius-card)");
    expect(historyViewStyles).toContain(
      ".cvh-tiles{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr))",
    );
    expect(historyViewStyles).toContain(
      ".cvh-outcome .cvh-tiles{grid-template-columns:repeat(2,minmax(0,1fr))}",
    );
    expect(historyViewStyles).toMatch(
      /\.cv-history a:focus-visible[^{]*\{[^}]*box-shadow:var\(--cv-focus-ring\)/u,
    );
    // no fixed pixel radius is left except the small chips
    expect(
      historyViewStyles.match(/border-radius:(?:1[0-9]|[2-9][0-9])px/gu) ?? [],
    ).toEqual([]);
  });
});
