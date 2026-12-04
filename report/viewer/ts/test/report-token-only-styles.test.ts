// SPDX-License-Identifier: Apache-2.0
// The case-set report's style rules carry no colour literal (capsule-viewer#963, design note section 3): every
// rule scoped to a case-set page reads an --rpt-* token, and only the generated block from tokens/tokens.json
// (REPORT_TOKENS_CSS) declares a colour. As token-only-styles.test.ts does for the receipt and History.
import { describe, expect, it } from "vitest";
import { CHART_CSS } from "../src/chart-view.js";
import { COMPLIANCE_CSS } from "../src/compliance-styles.js";
import { CORE_STRIP_CSS } from "../src/core-strip.js";
import { OUTCOME_REPORT_CSS } from "../src/outcome-report-styles.js";
import {
  REPORT_SCOPE,
  REPORT_TOKENS_CSS,
} from "../src/report-tokens.generated.js";

const LITERAL = /#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(/gu;
const strip = (css: string): string => css.replace(/\/\*[\s\S]*?\*\//gu, "");

/** Every rule whose selector names the case-set scope, with its declarations. */
function scopedRules(css: string): string[] {
  const rules: string[] = [];
  for (let at = css.indexOf(REPORT_SCOPE); at !== -1; ) {
    const open = css.indexOf("{", at);
    const close = css.indexOf("}", open);
    rules.push(css.slice(at, close + 1));
    at = css.indexOf(REPORT_SCOPE, close);
  }
  return rules;
}

describe("the case-set report's rules read tokens, never a colour literal (#963)", () => {
  const sheets = {
    core: CORE_STRIP_CSS,
    outcomes: OUTCOME_REPORT_CSS,
    compliance: COMPLIANCE_CSS,
    chart: CHART_CSS,
  };

  it("the core's stylesheet carries the token block once, and it alone declares colours", () => {
    expect(CORE_STRIP_CSS.split(REPORT_TOKENS_CSS)).toHaveLength(2);
    expect(REPORT_TOKENS_CSS.match(LITERAL)?.length ?? 0).toBeGreaterThan(0);
    for (const css of [OUTCOME_REPORT_CSS, COMPLIANCE_CSS, CHART_CSS])
      expect(css).not.toContain(REPORT_TOKENS_CSS);
  });

  for (const [name, css] of Object.entries(sheets))
    it(`${name}: every case-set rule is token-only`, () => {
      const rules = scopedRules(strip(css.replace(REPORT_TOKENS_CSS, "")));
      expect(rules.length).toBeGreaterThan(0);
      const literal = rules.filter(
        (rule) => (rule.match(LITERAL) ?? []).length > 0,
      );
      expect(literal).toEqual([]);
      // and each reads at least one token somewhere
      expect(rules.some((rule) => rule.includes("var(--rpt-"))).toBe(true);
    });
});
