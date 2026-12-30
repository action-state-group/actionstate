// SPDX-License-Identifier: Apache-2.0
// The two places a page may name a tool above its "For checkers": the banner's own sentence under the "Checked in part"
// headline, which says the command that checks the deal rules (actionstate#4117), and the sale sentence under an
// "Incomplete" headline, which says the command that checks a sale's threads (actionstate#4280). The page rules leave
// out those nodes and no other; the same words anywhere else, or a node saying anything more, are still a violation.

import {
  DEAL_PARTIAL_COMMAND,
  DEAL_PARTIAL_HEADLINE,
  DEAL_PARTIAL_LINE,
  DEAL_SALE_LINE,
  DEAL_SALE_LINE_END,
  TRUST_GLYPH_WORDS,
} from "../../src/trust-glyph.js";

export const RULED_BANNER = {
  headline: DEAL_PARTIAL_HEADLINE,
  sentence: DEAL_PARTIAL_LINE + DEAL_PARTIAL_COMMAND,
  saleHeadline: TRUST_GLYPH_WORDS.incomplete,
  saleSentence: DEAL_SALE_LINE + DEAL_PARTIAL_COMMAND + DEAL_SALE_LINE_END,
};

/** Runs inside the page (it closes over nothing): marks the banner's sentence node where it is exactly the ruled one. */
export function markRuledSentence(ruled: typeof RULED_BANNER): void {
  // A mark the page itself carries would hide its node from the page rules.
  for (const el of document.querySelectorAll("[data-ruled-sentence]"))
    el.removeAttribute("data-ruled-sentence");
  const node = document.querySelector("[data-verify]");
  const word = node
    ?.closest(".cv-shell-bar")
    ?.querySelector("[data-trust-word]");
  if (
    word?.textContent === ruled.headline &&
    node!.textContent === ruled.sentence
  )
    node!.setAttribute("data-ruled-sentence", "");
  const sale = document.querySelector(
    "[data-banner-detail] [data-sale-threads]",
  );
  if (
    word?.textContent === ruled.saleHeadline &&
    sale?.textContent === ruled.saleSentence
  )
    sale.setAttribute("data-ruled-sentence", "");
}
