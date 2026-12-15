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

import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { historyCountsLine } from "./history-view.js";
import { plainTime } from "./plain-time.js";
import { receiptModel } from "./receipt.js";

const USAGE =
  "usage: capsule-viewer-words receipt-model BUNDLE.json [--verify REPORT.json] [--audience NAME]\n" +
  "       capsule-viewer-words counts --reader owner|recipient --of N --not-met N --open N [--window]\n" +
  "       capsule-viewer-words time --zone ZONE (--ms EPOCH_MS | --iso RFC3339)";

function flags(args: readonly string[]): {
  positional: string[];
  named: Map<string, string>;
} {
  const positional: string[] = [];
  const named = new Map<string, string>();
  for (let i = 0; i < args.length; i++) {
    const a = args[i] as string;
    if (!a.startsWith("--")) positional.push(a);
    else if (a === "--window") named.set("window", "1");
    else {
      const v = args[++i];
      if (v === undefined) throw new Error(`${a} needs a value`);
      named.set(a.slice(2), v);
    }
  }
  return { positional, named };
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

export async function run(argv: readonly string[]): Promise<string> {
  const [command, ...rest] = argv;
  const { positional, named } = flags(rest);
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
  throw new Error(USAGE);
}

// Run as a command (also through the symlink npm makes for a bin), never when imported by a test.
const entry = process.argv[1];
if (
  entry !== undefined &&
  import.meta.url === pathToFileURL(realpathSync(entry)).href
) {
  run(process.argv.slice(2)).then(
    (text) => process.stdout.write(`${text}\n`),
    (error: unknown) => {
      process.stderr.write(
        `capsule-viewer-words: ${error instanceof Error ? error.message : String(error)}\n`,
      );
      process.exit(2);
    },
  );
}
