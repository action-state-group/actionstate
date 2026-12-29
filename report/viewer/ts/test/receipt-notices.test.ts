// @vitest-environment jsdom
// What the holder was told beside the deal's records (actionstate#3640): an adjudicator's signed refusal and the other
// side's challenge, drawn on the holder's own page from the x-deal-notices/v0 bundle extension.

import {
  createHash,
  createPrivateKey,
  createPublicKey,
  sign,
} from "node:crypto";
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>;
const core = RECEIPT_CORE as unknown as Obj;
const NOTE =
  "refused; no ruling will be made on this dispute; a new dispute may be filed";
const REFUSED = "The adjudicator refused this dispute";
const CHALLENGED = "challenged the ruling on ";
const BY_SELLER = "The seller challenged the ruling on delivery";
// The producer's own test key: the Ed25519 seed of 32 bytes 07 (deal/go/internal/deal/REFUSAL-NOTICE.md).
const KEY = createPrivateKey({
  key: Buffer.concat([
    Buffer.from("302e020100300506032b657004220420", "hex"),
    Buffer.alloc(32, 7),
  ]),
  format: "der",
  type: "pkcs8",
});
const PUBLIC = createPublicKey(KEY)
  .export({ format: "der", type: "spki" })
  .subarray(-32)
  .toString("hex");
const digest = core["recordDigest"] as (v: unknown) => string;

const signed = (notice: Obj): Obj => ({
  ...notice,
  signature: sign(null, Buffer.from(core["refusalText"](notice)), KEY).toString(
    "hex",
  ),
});

const caseLog = (offer: string): string =>
  "case/" +
  createHash("sha256")
    .update(`x-deal-v1/case-log\0${offer}\0${PUBLIC}\0`)
    .digest("hex")
    .slice(0, 32);

/** The paid-short run with the agreement naming the test key as its adjudicator, its hashes redone. */
function run(): {
  bundle: Obj;
  holder: string;
  other: string;
  row: string;
  caseLog: string;
} {
  const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-paid-short")!;
  const bundle = f.bundle() as Obj;
  const pair = bundle["extensions"]["x-deal-v1"]["book"]["agreement"];
  pair["payload"]["body"]["adjudicator"]["key_id"] = PUBLIC;
  pair["header"]["payload_commitments"] = [digest(pair["payload"])];
  const record = (bundle["records"] as Obj[]).find(
    (r) => r["capsule_id"] === pair["record"]["capsule_id"],
  )!;
  record["model_attestation"]["compute_attestation"]["agent_input_digest"] =
    digest(pair["header"]);
  pair["record"] = record;
  return {
    bundle,
    holder: record["key_id"],
    other: pair["payload"]["body"]["counterparty_key"],
    row: "",
    caseLog: caseLog(pair["payload"]["body"]["offer"]["digest"]),
  };
}

async function drawn(bundle: Obj, edit?: (model: Obj) => void) {
  const mod = core["createModule"]("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const model = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  edit?.(model as Obj);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(model, host);
  const root = document.createElement("div");
  root.append(host.L0, host.L1, host.L2);
  return {
    model: model as Obj,
    notices: [...root.querySelectorAll('[data-surface="notice"]')]
      .map((e) => e.textContent)
      .join(" | "),
  };
}

async function refusal(
  change: (n: Obj) => Obj = (n) => n,
  edit?: (model: Obj) => void,
) {
  const r = run();
  const row = (await drawn(r.bundle)).model["rows"][0].id as string;
  const notice = {
    ruling: "refused",
    adjudicator: PUBLIC,
    case_log: r.caseLog,
    dispute: "a".repeat(64),
    row,
    keys: { buyer: r.holder, seller: r.other },
    reason: "not_a_case",
    refused_at: "2026-12-26T12:00:00Z",
    note: NOTE,
  };
  r.bundle["extensions"]["x-deal-notices/v0"] = {
    refusals: [change(signed(notice))],
  };
  return (await drawn(r.bundle, edit)).notices;
}

describe("a refusal and a received challenge on the receipt (#3640)", () => {
  it("signs over the same bytes as the producer's vector", async () => {
    const vector = JSON.parse(
      '{"ruling":"refused","adjudicator":"ea4a6c63e29c520abef5507b132ec5f9954776aebebe7b92421eea691446d22c","case_log":"case/00000000000000000000000000000000","dispute":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","row":"livraison <&> é","keys":{"buyer":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","seller":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"reason":"rules_unavailable","refused_at":"2026-12-26T12:00:00Z","note":"refused; no ruling will be made on this dispute; the rules the agreement names are not published","signature":"b42d13ba47011919dd065ddb82b941cc586736d352e59c661af9d77875a67ccd399886836cca4329bfeed901535dfc5de9d78555f66b09e7dc1ec828a0b7fb0a"}',
    ) as Obj;
    expect(vector["adjudicator"]).toBe(PUBLIC);
    expect(signed(vector)["signature"]).toBe(vector["signature"]);
  });

  it("says a verified refusal in the product owner's words", async () => {
    const text = await refusal();
    expect(text).toContain(REFUSED);
    expect(text).toContain("A new dispute may be filed.");
  });

  it("says the rules are not published, and that the deal keeps the refusal", async () => {
    const text = await refusal((n) =>
      signed({
        ...n,
        reason: "rules_unavailable",
        note: "refused; no ruling will be made on this dispute; the rules the agreement names are not published",
      }),
    );
    expect(text).toContain(
      "the rules your agreement names are no longer published",
    );
    expect(text).toContain(
      "A new dispute under this agreement will be refused the same way",
    );
    expect(text).toContain("is kept with this deal");
    expect(text).not.toContain("A new dispute may be filed.");
  });

  it("draws nothing for a refusal that does not verify or is not this deal's", async () => {
    for (const change of [
      (n: Obj) => ({ ...n, signature: "0".repeat(128) }),
      (n: Obj) => ({ ...n, refused_at: "2026-12-27T12:00:00Z" }),
      (n: Obj) => ({ ...n, extra: "member" }),
      (n: Obj) => signed({ ...n, row: "another" }),
      // Another deal of the same parties and adjudicator: another case book.
      (n: Obj) => signed({ ...n, case_log: caseLog("e".repeat(64)) }),
      // The parties' keys under each other's side.
      (n: Obj) =>
        signed({
          ...n,
          keys: { buyer: n["keys"].seller, seller: n["keys"].buyer },
        }),
      // Members the signature does not cover.
      (n: Obj) => ({ ...n, keys: { ...n["keys"], extra: "x" } }),
      // No JCS form: a lone surrogate. The receipt is still drawn.
      (n: Obj) => ({ ...n, refused_at: "\ud800" }),
      (n: Obj) =>
        signed({
          ...n,
          keys: { buyer: "1".repeat(64), seller: "2".repeat(64) },
        }),
      (n: Obj) => signed({ ...n, reason: "rules_unavailable" }), // with the other reason's note
      (n: Obj) => signed({ ...n, reason: "other" }),
    ])
      expect(await refusal(change)).toBe("");
  });

  it("takes a signature in either case of hex", async () => {
    const text = await refusal((n) => ({
      ...n,
      signature: n["signature"].toUpperCase(),
    }));
    expect(text).toContain(REFUSED);
  });

  it("says the other side's challenge only for a ruling in the copy, signed with the other side's key", async () => {
    const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled")!;
    const bundle = f.bundle() as Obj;
    const agreement = bundle["extensions"]["x-deal-v1"]["book"]["agreement"];
    const other = agreement["payload"]["body"]["counterparty_key"];
    const ruled = (await drawn(f.bundle() as Obj)).model["sealed_steps"].find(
      (s: Obj) => s["ruling"],
    )["payload_digest"];
    const deal = agreement["payload"]["x-deal-v1"]["deal_id"];
    const challenge = (
      ruling: string,
      key: string,
      block: Obj = { record_type: "dispute", deal_id: deal },
    ): Obj => {
      const payload: Obj = {
        body: { kind: "challenge", ruling: { digest: ruling } },
        "x-deal-v1": block,
      };
      const header = { payload_commitments: [digest(payload)] };
      const record = {
        key_id: key,
        model_attestation: {
          compute_attestation: { agent_input_digest: digest(header) },
        },
      };
      return { record, header, payload };
    };
    const shown = async (pair: Obj) => {
      const b = f.bundle() as Obj;
      b["extensions"]["x-deal-notices/v0"] = { challenges: [pair] };
      return (await drawn(b)).notices;
    };
    expect(await shown(challenge(ruled, other))).toBe(BY_SELLER);
    // On a seller's receipt the other side is the buyer.
    const sellers = f.bundle() as Obj;
    sellers["extensions"]["x-deal-notices/v0"] = {
      challenges: [challenge(ruled, other)],
    };
    const turned = await drawn(sellers, (model) => {
      model["role"] = "seller";
    });
    expect(turned.notices).toBe(BY_SELLER.replace("seller", "buyer"));
    expect(await shown(challenge("c".repeat(64), other))).toBe("");
    expect(await shown(challenge(ruled, "d".repeat(64)))).toBe("");
    for (const block of [
      { record_type: "statement", deal_id: deal },
      { record_type: "dispute", deal_id: "deal-another" },
    ])
      expect(await shown(challenge(ruled, other, block))).toBe("");
    const altered = challenge(ruled, other);
    altered["payload"]["body"]["extra"] = 1;
    expect(await shown(altered)).toBe("");
  });
});

// The page of a copy made for someone else (#3643). No shared copy of a disputed deal is among the fixtures yet, so the
// kept copy's model is read as the other side's.
describe("a refusal on a copy made for someone else (#3643)", () => {
  const shared = (model: Obj) => {
    model["audience"] = "counterparty";
  };

  it("draws nothing for a forged notice: a bad signature, or another deal's case", async () => {
    for (const change of [
      (n: Obj) => ({ ...n, signature: "0".repeat(128) }),
      (n: Obj) => signed({ ...n, case_log: caseLog("e".repeat(64)) }),
    ])
      expect(await refusal(change, shared)).toBe("");
  });

  // Turns red when the page carries the approved words: make it a plain test then.
  it.fails("reads a verified one as refused by the adjudicator", async () => {
    expect(await refusal((n) => n, shared)).toContain(
      "Refused by the adjudicator",
    );
  });
});
