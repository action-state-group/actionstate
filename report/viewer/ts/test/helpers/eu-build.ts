// SPDX-License-Identifier: BSD-3-Clause
// TEST ONLY (#97): `buildPresentation` for an alias-era EU fixture (see eu-pack.ts).
// Apart from eu-pack.ts so a jsdom test that only renders does not load the emitter.
import { packifyEuWith, type PackedWording } from "./eu-pack.js";

import {
  buildPresentation as build,
  type BuildPresentationOptions,
} from "../../src/presentation-builder.js";

export const buildPresentation: typeof build = ((
  bundle: unknown,
  options: BuildPresentationOptions,
) => {
  const packed = packifyEuWith(bundle, options.wording as PackedWording);
  return build(
    packed.bundle as never,
    packed.wording === undefined
      ? options
      : { ...options, wording: packed.wording },
  );
}) as typeof build;

import {
  DEFAULT_EVIDENCE_GRAPH_BOOTSTRAP,
  emitEvidenceGraphHtml as emit,
} from "../../src/emitter.js";
import { packifyEu } from "./eu-pack.js";

/** The end of the JSON object that starts at `from` in `text` (strings honoured). */
function objectEnd(text: string, from: number): number {
  let depth = 0;
  let inString = false;
  for (let i = from; i < text.length; i++) {
    const c = text[i]!;
    if (inString) {
      if (c === "\\") i++;
      else if (c === '"') inString = false;
    } else if (c === '"') inString = true;
    else if (c === "{") depth++;
    else if (c === "}" && --depth === 0) return i + 1;
  }
  throw new Error("unbalanced options object in the bootstrap");
}

/**
 * `emitEvidenceGraphHtml` for an alias-era EU fixture: the bundle without its
 * alias block, and the block's words as the `wording` option of the page's
 * `renderEvidenceGraph(window.__BUNDLE__, …, undefined, {options})` bootstrap.
 * Any other bundle is emitted as it is.
 */
export const emitEvidenceGraphHtml: typeof emit = (
  bundle,
  core,
  options = {},
) => {
  const packed = packifyEu(bundle);
  if (packed.wording === undefined) return emit(bundle, core, options);
  const bootstrap = options.bootstrap ?? "";
  const marker = "undefined, {";
  const at = bootstrap.indexOf(marker);
  if (at < 0) {
    // The emitter's default bootstrap draws with no options.
    if (bootstrap !== "" && bootstrap !== DEFAULT_EVIDENCE_GRAPH_BOOTSTRAP)
      throw new Error("no options object in the bootstrap");
    return emit(packed.bundle as never, core, {
      ...options,
      bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify({ wording: packed.wording })});`,
    });
  }
  const from = at + marker.length - 1;
  const end = objectEnd(bootstrap, from);
  const given = JSON.parse(bootstrap.slice(from, end)) as Record<
    string,
    unknown
  >;
  const merged = packifyEuWith(bundle, given.wording as PackedWording);
  return emit(packed.bundle as never, core, {
    ...options,
    bootstrap:
      bootstrap.slice(0, from) +
      JSON.stringify({ ...given, wording: merged.wording }) +
      bootstrap.slice(end),
  });
};
