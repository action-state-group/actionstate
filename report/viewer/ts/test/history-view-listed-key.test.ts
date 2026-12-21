// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A received card's key line says the key is the one the listing named only when the caller passes that listing's full
// key, the card's signature check passed and the two keys are equal in full (capsule-viewer#1090; the words are
// Sherlock2's). The viewer reads no listing.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  buildHistoryView,
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";
import { standardPage } from "./history-view-card-disputes-input.js";
import { HISTORY_WORDS, historyAdapter } from "./helpers/history-adapter.js";
import { check } from "./helpers/receipt-anti-hardcode.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const vector = (name: string): Json =>
  JSON.parse(JSON.stringify(cases[name])) as Json;
/** The card's own full signing key, as its bundle's first record carries it. */
const KEY = (
  JSON.parse(
    (vector("card-theirs-listed")["machine"] as Json)["text"] as string,
  ) as { records: { key_id: string }[] }
).records[0]!.key_id;
const SHORT = `${KEY.slice(0, 8)}…${KEY.slice(-4)}`;
const PLAIN = `Signed by key ${SHORT}`;
const LISTING = `${PLAIN}, the key Kestrel Print's listing named when this card was received`;
const listed = (key: string = KEY): Json => ({
  ...vector("card-theirs-listed"),
  holder: { listed_name: "Kestrel Print", listed_key: key },
});
const signer = (input: Json, overlay?: Json): string | undefined => {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div, overlay)).toBe(true);
  return div.querySelector('[data-history="signer"]')?.textContent ?? undefined;
};
const withSignature = (input: Json, status: string | undefined): Json => {
  const machine = input["machine"] as Json;
  const verify = machine["verify"] as Json;
  const checks = { ...(verify["checks"] as Json) };
  if (status === undefined) delete checks["producer_signatures"];
  else checks["producer_signatures"] = status;
  return {
    ...input,
    machine: {
      ...machine,
      verify: { ...verify, verdict: "INVALID", checks },
    },
  };
};
const problems = (html: string, input: Json): string[] =>
  check(
    new JSDOM(html).window.document.querySelector(".cv-history")!,
    { input },
    HISTORY_WORDS,
    historyAdapter(),
  ).map((p) => `${p.what} @ ${p.at}`);

describe("the key line says the key is the listing's only where it was compared (#1090)", () => {
  it("says so with the listing's name when the full keys are equal and the signature passed", () => {
    expect(signer(listed())).toBe(LISTING);
  });

  it("is unchanged without the key", () => {
    expect(signer(vector("card-theirs-listed"))).toBe(PLAIN);
  });

  it("says nothing of a listing where the signature check failed or was not reported", () => {
    for (const status of ["fail", "withheld", undefined])
      expect(signer(withSignature(listed(), status))).toBe(
        `Names key ${SHORT} as its signer`,
      );
  });

  it("says nothing of a listing for another key with the same abbreviation", () => {
    const other = `${KEY.slice(0, 8)}${KEY[8] === "0" ? "1" : "0"}${KEY.slice(9)}`;
    expect(`${other.slice(0, 8)}…${other.slice(-4)}`).toBe(SHORT);
    expect(signer(listed(other))).toBe(PLAIN);
  });

  it("compares with the root record's key, not the first record's", () => {
    const input = standardPage("small-and-zero-shared");
    const machine = input["machine"] as Json;
    const doc = JSON.parse(machine["text"] as string) as {
      root: string;
      records: { capsule_id: string; key_id: string }[];
    };
    const root = doc.records.find((r) => r.capsule_id === doc.root)!;
    expect(doc.records[0]).not.toBe(root);
    const with_ = (key: string): Json => ({
      ...input,
      holder: { listed_name: "Kestrel Print", listed_key: key },
    });
    expect(signer(with_(root.key_id))).toContain("listing named");
    // The first record's key, where it differs, is not the card's.
    doc.records[0]!.key_id = "ab".repeat(32);
    const text = JSON.stringify(doc);
    const moved = {
      ...with_("ab".repeat(32)),
      machine: {
        ...machine,
        text,
        verify: {
          ...(machine["verify"] as Json),
          bundle_digest: sha256Hex(text),
        },
      },
    };
    expect(signer(moved)).not.toContain("listing named");
  });

  it("takes a card's key written in upper case as the same key", () => {
    const input = listed();
    const machine = input["machine"] as Json;
    const text = (machine["text"] as string).replaceAll(KEY, KEY.toUpperCase());
    const upper = {
      ...input,
      machine: {
        ...machine,
        text,
        verify: {
          ...(machine["verify"] as Json),
          bundle_digest: sha256Hex(text),
        },
      },
    };
    expect(signer(upper)).toContain("listing named");
    expect(problems(historyViewHtml(upper), upper)).toEqual([]);
  });

  it("where the reader's own record names the holder, the key line says the name is that record's, not the file's (#2422 H6)", () => {
    const input = listed();
    input["holder"] = { ...(input["holder"] as Json), name: "Alder Print Co." };
    expect(signer(input)).toMatch(
      /^Signed by key \S+\. The signed card does not carry the name Alder Print Co\.; that comes from this page's own record\.$/u,
    );
    expect(signer(input)).not.toContain("listing named");
  });

  it("takes a product caller's words through its overlay", () => {
    const overlay = {
      id: "test.ard-overlay",
      entries: {
        "card.module.signer.listed":
          "Signed by key {key}, the key {name}'s ARD listing named when this card was received",
      },
    };
    expect(signer({ ...listed(), surface: "product" }, overlay)).toBe(
      `${PLAIN}, the key Kestrel Print's ARD listing named when this card was received`,
    );
  });

  it("reads every word and value from its source, and the check catches a phrase the keys do not support", () => {
    const input = listed();
    const html = historyViewHtml(input);
    expect(problems(html, input)).toEqual([]);
    expect(problems(html, listed("ab".repeat(32))).join()).toContain(
      "card.module.signer.listed is not what the state",
    );
    // Pointed at the card's own key instead of the caller's, the phrase is refused.
    const fromCard = html.replace(
      'data-when="input:/holder/listed_key"',
      'data-when="card:/records/0/key_id"',
    );
    expect(fromCard).not.toBe(html);
    expect(problems(fromCard, input).join()).toContain(
      "card.module.signer.listed is not what the state",
    );
  });

  it("refuses a key without a name, on the holder's own page, or not 64 lowercase hex", () => {
    const reasons = (input: Json): readonly string[] => {
      const built = buildHistoryView(input);
      return built.ok ? [] : built.reasons;
    };
    expect(reasons({ ...listed(), holder: { listed_key: KEY } })).toEqual([
      "input.holder.listed_key: needs input.holder.listed_name",
    ]);
    expect(
      reasons({
        ...vector("card-yours"),
        holder: { name: "Maya", listed_key: KEY },
      }),
    ).toEqual(["input.holder.listed_key: is only for a card someone was sent"]);
    for (const bad of [KEY.toUpperCase(), KEY.slice(1), SHORT])
      expect(reasons(listed(bad))).toEqual([
        "input.holder.listed_key: is not 64 lowercase hex",
      ]);
  });
});
