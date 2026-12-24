// SPDX-License-Identifier: Apache-2.0
// What the reports group says beside its buttons (Mesh-LLM/capsules-plugin#733).

import { part, slot, type PaneNode } from "./pane-element.js";

export interface ReportStatusInput {
  readonly heading: string;
  readonly headingId: string;
  /** Whether a report is ready, or why not. */
  readonly status: string | null;
  /** What the last press came to. */
  readonly note: string | null;
  /** The report this page cannot make, and why. */
  readonly unavailable: string;
}

/** Slot `buttons`: the host's controls. A status the note repeats is said once. */
export function reportStatus(input: ReportStatusInput): PaneNode {
  return part(
    "section",
    "reports",
    { "aria-labelledby": input.headingId, "data-testid": "reports-panel" },
    part(
      "div",
      "reports-bar",
      {},
      part("h2", "reports-heading", { id: input.headingId }, input.heading),
      slot("buttons"),
    ),
    input.status !== null &&
      input.status !== input.note &&
      part("p", "reports-note", { id: "report-status-line" }, input.status),
    input.note !== null &&
      part("p", "reports-note", { role: "status" }, input.note),
    part("p", "reports-note", {}, input.unavailable),
  );
}
