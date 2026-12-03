// SPDX-License-Identifier: Apache-2.0
// The card pages the received-disputes tests draw (capsule-viewer#900): real signed cards, each with a verify answer
// bound to its bundle by the digest, as the ARD demo's received-card page builds one
// (evidencebook-skills demo/ard/pages.py received_card_input).
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { sha256Hex } from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const ROOT = join(here, "..", "..");
const readJson = (path: string): Json =>
  JSON.parse(readFileSync(path, "utf8")) as Json;

/**
 * Kestrel Print's card from the hand run of evidencebook-skills PR 792 (copied from its head a1e04371, which carries
 * commit 96faaf61): 11 deals, the 10 sample deals held, 1 real deal ruled against, and `disputes.received` of 1,
 * `by_outcome.against` 1, in one record the bundle's `root` names.
 */
export const KESTREL = join(
  here,
  "fixtures",
  "history-view",
  "kestrel-card-ruled-against.json",
);
const STANDARD = join(ROOT, "tests", "testdata", "standard-history");

/** A bundle file's canonical text (RFC 8785), the text capsulectl verify answers for. */
export function canonicalText(path: string): string {
  return new TextDecoder().decode(jcs(readJson(path)));
}

/** The base of a sent card's page: the recipient frame, the card's text and a verify answer for it. */
function sentCard(
  text: string,
  verify: Json,
  holder: Json,
  file: string,
): Json {
  return {
    view: "history-view/v0",
    kind: "deal",
    surface: "neutral",
    reader: "recipient",
    holder,
    audience: { kind: "shared" },
    built_at: "2026-12-03T08:00:00Z",
    checked: { where: "builder", by: "capsulectl verify" },
    rows: [],
    checks: [],
    machine: { file, text, verify },
  };
}

/**
 * Maya's page for Kestrel's card as the demo draws it after PR 792: capsulectl's answer with its producer signature,
 * checkpoint and witness passed (a passed witness names its time, the card's as-of), the 10 sample deals said once
 * and said held, so the real deal is counted.
 */
export function kestrelPage(
  over: { verdict?: string; holder?: Json; text?: string } = {},
): Json {
  const text = over.text ?? canonicalText(KESTREL);
  const doc = JSON.parse(text) as {
    extensions: Record<string, { as_of: { anchor_time: string } }>;
  };
  const at = doc.extensions["x-standard-history/v0"]!.as_of.anchor_time;
  return {
    ...sentCard(
      text,
      {
        verdict: over.verdict ?? "VALID",
        bundle_digest: sha256Hex(text),
        checks: {
          producer_signatures: "pass",
          checkpoint: "pass",
          witnesses: "pass",
        },
        witness: { by: "the demo's witness", at },
      },
      over.holder ?? { name: "Kestrel Print" },
      "card.json",
    ),
    sample: 10,
    sample_outcomes: { held: 10, did_not_hold: 0, undecided: 0 },
  };
}

/** A real capsulectl card from tests/testdata/standard-history with capsulectl verify's real answer for it. */
export function standardPage(name: string): Json {
  const text = canonicalText(join(STANDARD, `${name}.bundle.json`));
  const out = readJson(join(STANDARD, "verify", `${name}.json`)) as Record<
    string,
    { status: string }
  > & { bundle_digest: string; verdict: string };
  return sentCard(
    text,
    {
      verdict: out.verdict,
      bundle_digest: out.bundle_digest,
      checks: Object.fromEntries(
        [
          "producer_signatures",
          "interval_coverage",
          "graph_closure",
          "per_record_membership",
          "checkpoint",
          "witnesses",
        ].map((k) => [k, out[k]!.status]),
      ),
    },
    { name: "Rowan" },
    `${name}.json`,
  );
}
