// SPDX-License-Identifier: BSD-3-Clause
/** A title cut at its ISO dates, so each date can be kept on one line (capsule-viewer#1353). */
export function titleParts(title: string): { text: string; date: boolean }[] {
  return title
    .split(/(\d{4}-\d{2}-\d{2})/u)
    .map((text, i) => ({ text, date: i % 2 === 1 }))
    .filter((part) => part.text !== "");
}
