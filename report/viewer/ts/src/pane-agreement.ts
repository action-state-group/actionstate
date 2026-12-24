// SPDX-License-Identifier: Apache-2.0
// The service agreement's line on an exchange (Mesh-LLM/capsules-plugin#733).

import {
  part,
  tip,
  type PaneNode,
  type PaneText,
  type PaneTip,
} from "./pane-element.js";

export interface AgreementBadge {
  readonly text: PaneText;
  readonly tone: "good" | "warn" | "muted";
  readonly tip: PaneTip;
}

export interface AgreementInput {
  readonly label: string;
  readonly coverageKey: string;
  /** `null` when the coverage is not this reader's to see. */
  readonly coverage: AgreementBadge | null;
  readonly finding: { readonly text: PaneText; readonly tip: PaneTip } | null;
  readonly side: { readonly text: PaneText; readonly tip: PaneTip } | null;
  readonly count: PaneText | null;
  /** Said when the agreement's own spend passed its cap. */
  readonly overCap: PaneText | null;
  /** The spend against the cap, and whose statement the cap is. */
  readonly spend: {
    readonly text: PaneText;
    readonly source: string;
    readonly tip: PaneTip;
  } | null;
}

export function agreementLine(input: AgreementInput): PaneNode {
  const { coverage, finding, side, spend } = input;
  return part(
    "div",
    "agreement",
    {
      role: "group",
      "aria-label": input.label,
      "data-agreement-coverage": input.coverageKey,
    },
    coverage &&
      part(
        "span",
        "badge",
        { "data-tone": coverage.tone, ...tip(coverage.tip) },
        coverage.text,
      ),
    finding &&
      part(
        "span",
        "badge",
        { "data-tone": "muted", ...tip(finding.tip) },
        finding.text,
      ),
    side && part("span", "agreement-side", tip(side.tip), side.text),
    input.count && part("span", "agreement-count", {}, input.count),
    input.overCap &&
      part(
        "span",
        "over-cap",
        { role: "alert", "data-over-cap": "true" },
        input.overCap,
      ),
    spend && part("span", "agreement-spend", {}, spend.text),
    spend &&
      part("span", "agreement-spend-source", tip(spend.tip), spend.source),
  );
}
