// SPDX-License-Identifier: Apache-2.0
/** The first screen's words (wording/first-screen.en.json, actionstate#3307). */

import PACK from "./wording/first-screen.en.json" with { type: "json" };

/** The words for `key` with their placeholders left in. */
export function firstScreenTemplate(key: string): string {
  const text = (PACK.entries as Record<string, string>)[key];
  if (text === undefined) throw new Error(`first screen wording: no ${key}`);
  return text;
}

export function firstScreenWord(
  key: string,
  vars: Readonly<Record<string, string | number>> = {},
): string {
  const text = (PACK.entries as Record<string, string>)[key];
  if (text === undefined) throw new Error(`first screen wording: no ${key}`);
  return text.replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name]));
}
