// SPDX-License-Identifier: Apache-2.0
/** The month page's words (wording/month-report.en.json, actionstate#3655). */

import PACK from "./wording/month-report.en.json" with { type: "json" };

export function monthWord(
  key: string,
  vars: Readonly<Record<string, string | number>> = {},
): string {
  const text = (PACK.entries as Record<string, string>)[key];
  if (text === undefined) throw new Error(`month report wording: no ${key}`);
  return text.replace(/\{(\w+)\}/g, (_, name: string) => {
    const value = vars[name];
    if (value === undefined)
      throw new Error(`month report wording: ${key} needs ${name}`);
    return String(value);
  });
}
