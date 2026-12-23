#!/usr/bin/env node
// SPDX-License-Identifier: Apache-2.0
// The viewer's words for a host that cannot run the page (capsule-viewer#845): a Python or Go program calls this command
// and prints what it says, so the chat never keeps a second copy of the status table, the counts line or the time form.
//
//   capsule-viewer-words receipt-model BUNDLE.json [--verify REPORT.json] [--audience NAME]
//       prints {"result", "model", "rows"} (receiptModel in receipt.ts) as JSON
//   capsule-viewer-words counts --reader owner|recipient --of N --not-met N --open N [--window]
//       prints the card's counts line (historyCountsLine)
//   capsule-viewer-words time --zone IANA_ZONE --ms EPOCH_MS | --iso RFC3339
//       prints the one fixed time form (plainTime)
//   capsule-viewer-words disclosure --key shared_operator
//       prints the page's sentence for a report's ruling.independence token (deal.disclosure.adjudicator);
//       no token, an empty one or an unknown one is an error (exit 2), never silence: a host with no token does not call it
//   capsule-viewer-words text --key deal.NAME [--set NAME=VALUE ...]
//       prints one of the deal receipt's sentences with its blanks filled, so a host never copies it (actionstate#1783);
//       a key the page does not have, a blank left unfilled or a value the sentence has no blank for is an error (exit 2)
//   capsule-viewer-words amount --msat N [--msat N ...]
//       prints an amount of bitcoin the way the page does ("1,500 sat" for a whole sat, else "1,500 msat")
//   capsule-viewer-words amount --value N [--value N ...] --code USD --scale 2
//       prints an amount of any other currency the way the page does (--value counts --scale decimal places)

import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { amountText, comparedAmountTexts } from "./amount-format.generated.js";
import { historyCountsLine } from "./history-view.js";
import { plainTime } from "./plain-time.js";
import { receiptModel } from "./receipt.js";
import { RECEIPT_CORE } from "./receipt-core.generated.js";

const USAGE =
  "usage: capsule-viewer-words receipt-model BUNDLE.json [--verify REPORT.json] [--audience NAME]\n" +
  "       capsule-viewer-words counts --reader owner|recipient --of N --not-met N --open N [--window]\n" +
  "       capsule-viewer-words time --zone ZONE (--ms EPOCH_MS | --iso RFC3339)\n" +
  "       capsule-viewer-words disclosure --key shared_operator\n" +
  "       capsule-viewer-words text --key deal.NAME [--set NAME=VALUE ...]\n" +
  "       capsule-viewer-words amount --msat N [--msat N ...]\n" +
  "       capsule-viewer-words amount --value N [--value N ...] --code CUR --scale PLACES";

function flags(args: readonly string[]): {
  positional: string[];
  named: Map<string, string>;
  repeated: Set<string>;
} {
  const positional: string[] = [];
  const named = new Map<string, string>();
  const repeated = new Set<string>();
  for (let i = 0; i < args.length; i++) {
    const a = args[i] as string;
    if (!a.startsWith("--")) positional.push(a);
    else if (a === "--window") named.set("window", "1");
    else {
      const v = args[++i];
      if (v === undefined) throw new Error(`${a} needs a value`);
      if (named.has(a.slice(2))) repeated.add(a.slice(2));
      named.set(a.slice(2), v);
    }
  }
  return { positional, named, repeated };
}

const need = (named: Map<string, string>, name: string): string => {
  const v = named.get(name);
  if (v === undefined) throw new Error(`--${name} is required`);
  return v;
};
const DAYS = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
/** An RFC 3339 time (a date, T, a time, and Z or +hh:mm) as epoch milliseconds, or an error: never a guess. */
function isoMs(text: string): number {
  const m =
    /^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.\d+)?(?:[Zz]|[+-](\d{2}):(\d{2}))$/.exec(
      text,
    );
  if (m === null)
    throw new Error("--iso is not RFC 3339 with an offset (Z or +hh:mm)");
  const [, , mo, d, h, mi, sec, oh, om] = m.map((x) =>
    x === undefined ? 0 : Number(x),
  );
  if (
    (mo as number) < 1 ||
    (mo as number) > 12 ||
    (d as number) < 1 ||
    (d as number) > (DAYS[(mo as number) - 1] as number) ||
    (h as number) > 23 ||
    (mi as number) > 59 ||
    (sec as number) > 60 ||
    (oh as number) > 23 ||
    (om as number) > 59
  )
    throw new Error("--iso is not a real time");
  // February 29 only in a leap year; Date.parse would roll the 29th of another year into March.
  const year = Number(m[1]);
  const leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
  if ((mo as number) === 2 && (d as number) === 29 && !leap)
    throw new Error("--iso is not a real time");
  const ms = Date.parse(text);
  if (Number.isNaN(ms)) throw new Error("--iso is not a real time");
  return ms;
}
function msOf(text: string): number {
  const n = Number(text);
  if (!/^-?\d+$/.test(text) || !Number.isSafeInteger(n))
    throw new Error("--ms is not an integer of milliseconds");
  return n;
}
const count = (named: Map<string, string>, name: string): number => {
  const text = need(named, name);
  const n = Number(text);
  if (!/^\d+$/.test(text) || !Number.isSafeInteger(n))
    throw new Error(`--${name} is not a count`);
  return n;
};

/** Refuse any flag or argument the command does not take, so a misspelled flag is never read as "no token". */
function only(
  command: string,
  positional: readonly string[],
  named: Map<string, string>,
  repeated: ReadonlySet<string>,
  allowed: readonly string[],
): void {
  if (positional.length > 0)
    throw new Error(
      `${command} takes no argument but ${allowed.map((a) => `--${a}`).join(", ")}`,
    );
  // A repeated flag is refused, never "the last one wins": it could hide an invalid value behind a valid one.
  const [again] = repeated;
  if (again !== undefined)
    throw new Error(`${command}: --${again} given twice`);
  for (const name of named.keys())
    if (!allowed.includes(name))
      throw new Error(`${command}: unknown --${name}`);
}

export async function run(argv: readonly string[]): Promise<string> {
  const [command, ...rest] = argv;
  const { positional, named, repeated } = flags(rest);
  if (command === "receipt-model") {
    const path = positional[0];
    if (path === undefined || positional.length !== 1)
      throw new Error("receipt-model takes one BUNDLE.json");
    const verify = named.get("verify");
    const out = await receiptModel(readFileSync(path, "utf8"), {
      audience: named.get("audience") ?? "keep",
      ...(verify !== undefined && {
        verifierReport: JSON.parse(readFileSync(verify, "utf8")) as unknown,
      }),
    });
    return JSON.stringify(out);
  }
  if (command === "counts") {
    const reader = need(named, "reader");
    if (reader !== "owner" && reader !== "recipient")
      throw new Error("--reader is owner or recipient");
    return historyCountsLine(
      {
        of: count(named, "of"),
        didNotHold: count(named, "not-met"),
        undecided: count(named, "open"),
      },
      reader,
      named.has("window"),
    );
  }
  if (command === "time") {
    const iso = named.get("iso");
    // Exactly one of the two, and each strictly read: a time with no offset is in no zone, never the machine's.
    if ((iso === undefined) === !named.has("ms"))
      throw new Error("time takes exactly one of --iso and --ms");
    const ms = iso !== undefined ? isoMs(iso) : msOf(need(named, "ms"));
    return plainTime(ms, need(named, "zone"));
  }
  if (command === "disclosure") {
    only(command, positional, named, repeated, ["key"]);
    const key = named.get("key");
    if (key === undefined) throw new Error("--key is required");
    // The one token a report's ruling.independence carries; its words are receipt-core's deal.disclosure.adjudicator.
    if (key !== "shared_operator")
      throw new Error(`--key ${key} is not a known token (shared_operator)`);
    const text = (RECEIPT_CORE as { WORDS: Record<string, string> }).WORDS[
      "deal.disclosure.adjudicator"
    ];
    if (text === undefined)
      throw new Error("the viewer has no words for shared_operator");
    return text;
  }
  if (command === "text") {
    // --set may be given more than once, one value per blank of the sentence.
    only(command, positional, named, new Set(), ["key", "set"]);
    if (rest.filter((a) => a === "--key").length > 1)
      throw new Error("text: --key given twice");
    const key = need(named, "key");
    const all = (RECEIPT_CORE as { WORDS: Record<string, string> }).WORDS;
    if (!key.startsWith("deal.") || !Object.hasOwn(all, key))
      throw new Error(`--key ${key} is not a sentence of the deal receipt`);
    const values = new Map<string, string>();
    for (const pair of rest.filter((_, i) => rest[i - 1] === "--set")) {
      const at = pair.indexOf("=");
      const name = pair.slice(0, at);
      if (at < 1 || at === pair.length - 1 || values.has(name))
        throw new Error("--set takes NAME=VALUE, each name once");
      values.set(name, pair.slice(at + 1));
    }
    const used = new Set<string>();
    const text = (all[key] as string).replace(
      /\{([a-z_]+)\}/g,
      (_, name: string) => {
        const value = values.get(name);
        if (value === undefined)
          throw new Error(`${key} needs --set ${name}=...`);
        used.add(name);
        return value;
      },
    );
    for (const name of values.keys())
      if (!used.has(name)) throw new Error(`${key} has no {${name}}`);
    return text;
  }
  if (command === "amount") {
    // --msat may be given more than once: the amounts one line compares, printed one a line, all in one unit.
    only(command, positional, named, new Set(), [
      "msat",
      "value",
      "code",
      "scale",
    ]);
    const given = (flag: string) => rest.filter((_, i) => rest[i - 1] === flag);
    if (named.has("value") || named.has("code") || named.has("scale")) {
      if (named.has("msat"))
        throw new Error("amount takes --msat or --value, never both");
      if (repeated.has("code") || repeated.has("scale"))
        throw new Error("--code and --scale are given once");
      need(named, "value");
      const code = need(named, "code");
      // Bitcoin goes by --msat, which keeps compared amounts in one unit.
      if (!/^[A-Z][A-Z0-9]{2,11}$/.test(code) || code === "BTC")
        throw new Error("--code is a currency code other than BTC");
      const places = need(named, "scale");
      if (!/^(?:0|[1-9]|1[0-8])$/.test(places))
        throw new Error("--scale is a whole number from 0 to 18");
      const values = given("--value");
      if (!values.every((v) => /^(?:0|[1-9][0-9]*)$/.test(v)))
        throw new Error("--value is not a whole number");
      return values.map((v) => amountText(v, code, Number(places))).join("\n");
    }
    const msats = given("--msat");
    need(named, "msat");
    // The page's own check of integer digits: no sign, no leading zero, no limit (a string, never a Number).
    if (!msats.every((m) => /^(?:0|[1-9][0-9]*)$/.test(m)))
      throw new Error("--msat is not a whole number of millisatoshi");
    return comparedAmountTexts(msats).join("\n");
  }
  throw new Error(USAGE);
}

// Run as a command (also through the symlink npm makes for a bin), never when imported by a test.
const entry = process.argv[1];
if (
  entry !== undefined &&
  import.meta.url === pathToFileURL(realpathSync(entry)).href
) {
  run(process.argv.slice(2)).then(
    (text) => {
      process.stdout.write(`${text}\n`);
    },
    (error: unknown) => {
      process.stderr.write(
        `capsule-viewer-words: ${error instanceof Error ? error.message : String(error)}\n`,
      );
      process.exit(2);
    },
  );
}
