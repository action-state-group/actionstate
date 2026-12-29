// SPDX-License-Identifier: Apache-2.0
// The one sentence that may name a tool above a page's "For checkers": the line under "Checked in part", which says the
// command that checks the deal rules (actionstate#4117). The page rules drop exactly it, once; the same tool name in
// any other words, or in the sentence changed, is still a violation.

import {
  DEAL_PARTIAL_COMMAND,
  DEAL_PARTIAL_LINE,
} from "../../src/trust-glyph.js";

const SENTENCE = new RegExp(
  (DEAL_PARTIAL_LINE + DEAL_PARTIAL_COMMAND)
    .replace(/[.*+?^${}()|[\]\\]/gu, "\\$&")
    .replace(/ /gu, "\\s+"),
  "u",
);

export const withoutRuledSentence = (text: string): string =>
  text.replace(SENTENCE, "");
