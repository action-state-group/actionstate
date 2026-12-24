// SPDX-License-Identifier: Apache-2.0
// The checks on one exchange, this side's beside the other's, and what each
// check's explanation says (Mesh-LLM/capsules-plugin#733). Every result, mark
// and sentence is input: nothing is checked or counted here.

import { part, slot, type PaneNode, type PaneText } from "./pane-element.js";

/** One side of a check line. */
export type CheckSide =
  | {
      readonly kind: "cell";
      /** Names the chip for the host, which may make it open `checkExplanation`. */
      readonly chip: string;
      readonly label: string;
      readonly tone: string;
      /** Whether the reader's browser redid the check. */
      readonly recomputed: boolean;
      readonly detail: string | null;
      /** Where the result came from, in words, when it is said. */
      readonly source: PaneText | null;
    }
  | {
      readonly kind: "digest";
      readonly short: string;
      readonly whole: string;
      readonly compared: {
        readonly text: string;
        readonly tone: string;
      } | null;
    }
  | { readonly kind: "text"; readonly text: string; readonly tone: string }
  | { readonly kind: "none"; readonly text: string };

export interface CheckLineInput {
  /** The element id a jump lands on. */
  readonly anchor: string | null;
  readonly name: string;
  readonly mark: string;
  readonly glyph: string;
  readonly highlighted: boolean;
  readonly yours: CheckSide;
  readonly theirs: CheckSide;
}

export interface CheckGroupInput {
  readonly key: string;
  readonly open: boolean;
  /** The question behind the open or closed mark. */
  readonly question: PaneText;
  readonly summary: string;
  /** Drawn only when the group is open. */
  readonly lines: readonly CheckLineInput[];
}

export interface CheckValue {
  readonly value: string;
  readonly note: string | null;
}

export interface CheckRecordInput {
  /** The toggle's words, the open or closed mark included. */
  readonly title: PaneText;
  readonly open: boolean;
  /** The record's bytes as text; the readable view when null. */
  readonly raw: string | null;
  readonly identity: {
    readonly heading: string;
    readonly yours: CheckValue;
    readonly theirs: CheckValue | null;
  };
  readonly header: {
    readonly heading: string;
    readonly rows: readonly {
      readonly label: string;
      readonly yours: string;
      readonly theirs: CheckValue | null;
    }[];
  };
  readonly commits: {
    readonly heading: string;
    readonly rows: readonly {
      readonly label: string;
      readonly yours: string;
      readonly theirs: {
        readonly value: string;
        readonly note: string;
        /** The whole value and note, for hover. */
        readonly whole: string;
      } | null;
    }[];
  };
}

export interface CheckListInput {
  readonly label: string;
  readonly heading: string;
  readonly headline: string;
  readonly legend: string;
  readonly columns: {
    readonly yours: string;
    readonly yoursId: string;
    readonly theirs: string;
    readonly theirsId: string | null;
    /** A sentence true of every one of their results, said once. */
    readonly theirsNote: string | null;
  };
  readonly groups: readonly CheckGroupInput[];
  readonly record: CheckRecordInput;
  /** A line under the slot `save`. */
  readonly saveNote: string;
}

const badge = (tone: string, text: string): PaneNode =>
  part("span", "badge", { "data-tone": tone }, text);

function side(value: CheckSide): PaneNode {
  if (value.kind === "none") return part("span", "check-none", {}, value.text);
  if (value.kind === "text")
    return part("span", "check-text", { "data-tone": value.tone }, value.text);
  if (value.kind === "digest")
    return part(
      "span",
      "check-digest",
      {},
      part(
        "span",
        "check-digest-value",
        { "data-digest": value.whole, title: value.whole },
        value.short,
      ),
      value.compared && badge(value.compared.tone, value.compared.text),
    );
  return part(
    "p",
    "check-cell",
    {
      "data-detail": value.detail ?? undefined,
      "data-recomputed": value.recomputed ? "true" : "false",
      "data-source": value.recomputed
        ? "recomputed-in-browser"
        : "from-sidecar",
    },
    part(
      "span",
      "check-chip",
      { "data-chip": value.chip, "data-tone": value.tone },
      value.label,
    ),
    value.source !== null &&
      part(
        "span",
        "check-source",
        { "data-check-source-words": "true" },
        value.source,
      ),
  );
}

function line(value: CheckLineInput): PaneNode {
  return part(
    "div",
    "check-line",
    {
      "data-check-line": value.name,
      "data-highlighted": value.highlighted ? "true" : undefined,
      id: value.anchor ?? undefined,
    },
    part(
      "p",
      "check-name",
      {},
      part(
        "span",
        "check-mark",
        { "aria-hidden": "true", "data-check-mark": value.mark },
        value.glyph,
      ),
      part(
        "span",
        "check-name-text",
        { "data-check-name": "true" },
        value.name,
      ),
    ),
    part("div", "check-side", {}, side(value.yours)),
    part("div", "check-side", {}, side(value.theirs)),
  );
}

function group(value: CheckGroupInput): PaneNode {
  return part(
    "div",
    "check-group",
    { "data-check-group": value.key },
    part(
      "button",
      "check-group-head",
      { "aria-expanded": value.open ? "true" : "false", type: "button" },
      part("span", "check-question", {}, value.question),
      part(
        "span",
        "check-summary",
        { "data-group-summary": "true" },
        value.summary,
      ),
    ),
    ...(value.open ? value.lines.map(line) : []),
  );
}

const two = (yours: PaneNode, theirs: PaneNode | null): PaneNode =>
  part(
    "div",
    "record-pair",
    {},
    part("div", "record-side", {}, yours),
    part("div", "record-side", {}, theirs),
  );

const blockHeading = (text: string): PaneNode =>
  part("p", "block-heading", { "data-block-heading": text }, text);

const identity = (value: CheckValue): PaneNode =>
  part(
    "p",
    "record-identity",
    {},
    value.value,
    part("span", "record-identity-note", {}, value.note),
  );

function record(value: CheckRecordInput): PaneNode {
  const bytes =
    value.raw !== null
      ? [part("pre", "record-raw", {}, value.raw)]
      : [
          part(
            "div",
            "record-block",
            {},
            blockHeading(value.identity.heading),
            two(
              identity(value.identity.yours),
              value.identity.theirs && identity(value.identity.theirs),
            ),
          ),
          part(
            "div",
            "record-block",
            {},
            blockHeading(value.header.heading),
            ...value.header.rows.map((row) =>
              part(
                "div",
                "record-row",
                {},
                part("p", "record-label", {}, row.label),
                two(
                  part("p", "record-value", {}, row.yours),
                  row.theirs &&
                    part(
                      "p",
                      "record-value",
                      {},
                      row.theirs.value,
                      row.theirs.note &&
                        part("span", "record-note-after", {}, row.theirs.note),
                    ),
                ),
              ),
            ),
          ),
          part(
            "div",
            "record-block",
            {},
            blockHeading(value.commits.heading),
            ...value.commits.rows.map((row) =>
              part(
                "div",
                "record-row",
                {},
                part("p", "record-label", {}, row.label),
                two(
                  part("p", "record-digest", { title: row.yours }, row.yours),
                  row.theirs &&
                    part(
                      "p",
                      "record-digest",
                      { title: row.theirs.whole },
                      row.theirs.value,
                      part("span", "record-note-after", {}, row.theirs.note),
                    ),
                ),
              ),
            ),
          ),
        ];
  return part(
    "div",
    "record",
    { "data-record-section": "true" },
    part(
      "button",
      "record-head",
      { "aria-expanded": value.open ? "true" : "false", type: "button" },
      value.title,
    ),
    ...(value.open ? [slot("record-tools"), ...bytes] : []),
  );
}

/** Slots \`fetch\`, \`record-tools\` and \`save\`. */
export function checkList(input: CheckListInput): PaneNode {
  const { columns } = input;
  const column = (
    label: string,
    id: string | null,
    note: string | null,
  ): PaneNode =>
    part(
      "div",
      "check-column",
      {},
      part("span", "check-column-label", {}, label),
      id !== null &&
        part(
          "p",
          "check-column-id",
          {},
          part("span", "check-column-id-text", {}, id),
        ),
      note &&
        part(
          "p",
          "check-column-note",
          { "data-theirs-column-note": "true" },
          note,
        ),
    );
  return part(
    "div",
    "checks",
    {
      "aria-label": input.label,
      "data-security-view": "expanded",
      role: "region",
    },
    part(
      "div",
      "checks-head",
      {},
      blockHeading(input.heading),
      part(
        "p",
        "checks-headline",
        { "data-checks-headline": "true" },
        input.headline,
      ),
      part(
        "p",
        "checks-legend",
        { "data-check-source-legend": "true" },
        input.legend,
      ),
      slot("fetch"),
      part(
        "div",
        "check-columns",
        { "data-record-ids": "true" },
        part("span", "check-column-blank", {}),
        column(columns.yours, columns.yoursId, null),
        column(columns.theirs, columns.theirsId, columns.theirsNote),
      ),
    ),
    part("div", "check-groups", {}, ...input.groups.map(group)),
    record(input.record),
    part(
      "div",
      "checks-save",
      {},
      slot("save"),
      part("p", "checks-save-note", {}, input.saveNote),
    ),
  );
}

export interface CheckExplanationInput {
  readonly parts: readonly { readonly label: string; readonly text: string }[];
}

/** The parts of one check's explanation, each under its own label. */
export function checkExplanation(
  input: CheckExplanationInput,
): readonly PaneNode[] {
  return input.parts.map(({ label, text }) =>
    part(
      "p",
      "explanation",
      {},
      part("span", "explanation-label", {}, label),
      text,
    ),
  );
}
