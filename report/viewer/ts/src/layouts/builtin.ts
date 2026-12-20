// SPDX-License-Identifier: BSD-3-Clause
/**
 * The three built-in contract-report layouts as ordinary layout documents
 * (docs/design/contract-report-custom-layouts.md section 4.4,
 * capsule-viewer#1231): Outcomes, EU AI Act and generic. Each is checked by
 * the same checker a carried document would be (the shipped flag only lifts
 * the reserved `aac.` prefix), pinned by the SHA-256 of its exact bytes, and
 * named by a default pack through the pack-reading selector
 * (contract-report-layout-select.ts). Nothing here is read by id.
 *
 * Each document places the catalog's parts of its body (capsule-viewer#1232).
 * The documents are the exact text below; a change to one changes its pin
 * (contract-report-layout-builtin.test.ts holds them together).
 */

export interface BuiltinLayoutSource {
  readonly text: string;
  /** The lowercase hex SHA-256 of `text`'s UTF-8 bytes. */
  readonly sha256: string;
}

const OUTCOMES = `{
  "layout_version": "contract-report-layout/v1",
  "id": "aac.contract-report.outcomes/v1",
  "blocks_api": "aac.contract-report-blocks/internal-1",
  "frame": "outcomes",
  "levels": {
    "L0open": [{ "block": "outcomes.headline.counts" }],
    "L0": [
      { "block": "tiles.cases", "when": "case_set" },
      { "block": "outcomes.title", "when": "case_set" },
      { "block": "meta.pack" },
      { "block": "lines.report" },
      { "block": "canvas-notes" }
    ],
    "L1": [
      { "block": "rules" },
      { "block": "outcomes.not-yet-in-force" },
      { "block": "outcomes.human-checks" },
      { "block": "outcomes.trust" },
      { "block": "outcomes.conversation-list" }
    ],
    "L2": [
      { "block": "proofs.cases" },
      { "block": "proofs.terms" },
      { "block": "outcomes.proofs.what-ran" }
    ]
  },
  "views": {
    "obligation": { "block": "outcomes.obligation.rows" },
    "contact": { "block": "contact.history" }
  }
}
`;

const EU_AI_ACT = `{
  "layout_version": "contract-report-layout/v1",
  "id": "aac.contract-report.eu-ai-act/v1",
  "blocks_api": "aac.contract-report-blocks/internal-1",
  "frame": "eu-ai-act",
  "levels": {
    "L0open": [{ "block": "eu.headline.counts" }],
    "L0": [
      { "block": "totals.caveats" },
      { "block": "eu.title" },
      { "block": "eu.meta.pack" },
      { "block": "pins" },
      { "block": "reports-compared" },
      { "block": "eu.tiles" }
    ],
    "L1": [
      { "block": "summary.tiers" },
      { "block": "eu.not-yet-in-force" },
      { "block": "findings" },
      { "block": "eu.canvas-notes" },
      { "block": "judge-checked" },
      { "block": "eu.human-checks" },
      { "block": "eu.trust" },
      { "block": "eu.conversation-list" }
    ],
    "L2": [
      { "block": "legend" },
      { "block": "eu.proofs.cases" },
      { "block": "proofs.obligations" },
      { "block": "proofs.quality" },
      { "block": "eu.proofs.what-ran" }
    ]
  },
  "views": {
    "day": { "block": "day.calendar-decorated" },
    "obligation": { "block": "obligation.cards" }
  }
}
`;

const GENERIC = `{
  "layout_version": "contract-report-layout/v1",
  "id": "aac.contract-report.generic/v1",
  "blocks_api": "aac.contract-report-blocks/internal-1",
  "frame": "generic",
  "levels": {
    "L0open": [{ "block": "headline.counts" }],
    "L0": [{ "block": "title" }],
    "L1": [
      { "block": "rows" },
      { "block": "not-yet-in-force" },
      { "block": "notes.producer" },
      { "block": "human-checks" },
      { "block": "trust" },
      { "block": "conversation-list" }
    ],
    "L2": [{ "block": "proofs.what-ran" }]
  },
  "views": {
    "obligation": { "block": "obligation.rows" }
  }
}
`;

/**
 * The shipped documents, each with its pinned digest, in the order the
 * registry lists them. A document is found by the id a pack names
 * (contract-report-layout-select.ts), never by position or by what it draws.
 */
export const BUILTIN_LAYOUTS: readonly BuiltinLayoutSource[] = Object.freeze([
  {
    text: OUTCOMES,
    sha256: "33371de928fcadbca9ef127aeb4f77ef9c89fa75634450f534322cebf849958a",
  },
  {
    text: EU_AI_ACT,
    sha256: "cfe9f3f202faf979639150730affb13fb5ced6288e9b99c1019954b0b2e8a4d9",
  },
  {
    text: GENERIC,
    sha256: "7af1bd452cdbc9ddefbb12c5f7c02994eabb59879fead9ef7f9ccdddf42ad0b8",
  },
]);
