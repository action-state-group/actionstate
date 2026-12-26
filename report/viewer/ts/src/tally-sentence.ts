// SPDX-License-Identifier: Apache-2.0
/** One sentence that counts each state of a whole, a state with none left out (#3497, #3307). */

/** The words of one tally; each number arrives formatted. */
export interface TallyWords<K extends string> {
  /** The whole is one thing, in this state. */
  readonly one: (key: K) => string;
  /** Every one of `total` is met. */
  readonly all: (total: string) => string;
  /** The opening: "Of {total} …:". */
  readonly of: (total: string) => string;
  readonly part: (key: K, n: string) => string;
}

/**
 * The tally of `parts`, in their order; the part keyed "met" is the one an
 * all-met sentence speaks of. Undefined where there is nothing to count.
 */
export function tallySentence<K extends string>(
  parts: readonly (readonly [K, number])[],
  said: TallyWords<K>,
): string | undefined {
  const total = parts.reduce((sum, [, n]) => sum + n, 0);
  if (!Number.isFinite(total) || total === 0) return undefined;
  const held = parts.filter(([, n]) => n > 0);
  const fmt = (n: number): string => n.toLocaleString("en-US");
  if (total === 1) return said.one(held[0]![0]);
  if (held.length === 1 && held[0]![0] === "met") return said.all(fmt(total));
  return `${said.of(fmt(total))} ${held
    .map(([key, n]) => said.part(key, fmt(n)))
    .join(", ")}.`;
}
