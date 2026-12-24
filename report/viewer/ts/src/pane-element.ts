// SPDX-License-Identifier: Apache-2.0
// The building block of the Evidence pane modules (Mesh-LLM/capsules-plugin#733):
// each pane is a pure function from the host's view of the records to a tree of
// `HistoryElement`s, the form history-view.ts draws with, so one tree renders
// to DOM (`historyElementToDom`) and to HTML text (`serializeHistoryElement`).
//
// The modules hold no words and no styles. Every sentence is input; a host maps
// `data-part` and `data-tone` to its own styles, puts its own controls in a
// `data-slot`, and shows `data-tip` as the hover text of the element that
// carries it.

import type { HistoryElement } from "./history-view.js";

export type PaneNode = HistoryElement;

/** A hover explanation: `key` names it for the host, `text` is what it says. */
export interface PaneTip {
  readonly key: string;
  readonly text: string;
}

/**
 * Text as one string, or as the pieces a host keeps apart (a label, an id, a
 * mark): each piece is its own text node.
 */
export type PaneText = string | readonly string[];

export type PaneChild = PaneNode | PaneText | null | false | undefined;

/** An element of a pane. An attribute whose value is undefined is left out. */
export function part(
  tag: string,
  name: string,
  attrs: Readonly<Record<string, string | undefined>>,
  ...children: readonly PaneChild[]
): PaneNode {
  const pairs: [string, string][] = [["data-part", name]];
  for (const [key, value] of Object.entries(attrs))
    if (value !== undefined) pairs.push([key, value]);
  return {
    tag,
    attrs: pairs,
    children: children.flatMap((child): readonly (PaneNode | string)[] => {
      if (child === null || child === undefined || child === false) return [];
      if (typeof child === "string") return [child];
      return "tag" in child ? [child] : child;
    }),
  };
}

/** The attributes that carry a hover explanation. */
export function tip(value: PaneTip): {
  "data-tip-key": string;
  "data-tip": string;
} {
  return { "data-tip-key": value.key, "data-tip": value.text };
}

/** A place for a control the host draws: a button, a link, a diff. */
export function slot(name: string): PaneNode {
  return part("span", "slot", { "data-slot": name });
}
