// SPDX-License-Identifier: Apache-2.0
// The other side's signed agreement an x-deal-v1 keep copy carries (#701):
// the page draws BOTH SIDES SIGNED checked only from its own check of that
// half. The fixtures are real keep copies (tests/testdata/deal-v1/).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  agree,
  agreeLines,
  checkCounterpartyHalf,
  checkCounterpartyHalfLines,
  checkOwnAgreement,
  signatureLine,
  type HalfAgreement,
} from "../src/counterparty-half.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const load = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;
const PAID = "buyer-paid/keep-copy.bundle.json";
const HALF = "x-deal-v1-counterparty-half";
const check = async (bundle: Obj) =>
  checkCounterpartyHalf(await buildVerifiedBundleContext(bundle));
const flip = (hex: string): string =>
  (hex[0] === "0" ? "1" : "0") + hex.slice(1);

// The holder's own agreement, the one signature a copy without the other side's half carries (#4284).
describe("checkOwnAgreement", () => {
  const own = async (edit: (bundle: Obj) => void) => {
    const b = load(PAID);
    delete b["extensions"][HALF];
    edit(b);
    return checkOwnAgreement(await buildVerifiedBundleContext(b));
  };
  const pair = (b: Obj): Obj =>
    b["extensions"]["x-deal-v1"]["book"]["agreement"];

  it("passes the agreement the copy carries, with no half beside it", async () => {
    expect(await own(() => {})).toBe("pass");
  });

  it("fails one whose payload is not the one the record signed", async () => {
    expect(
      await own((b) => {
        pair(b)["payload"]["body"]["role"] = "seller";
      }),
    ).toBe("fail");
  });

  it("is null where the copy does not carry it in full", async () => {
    expect(
      await own((b) => {
        delete pair(b)["header"];
      }),
    ).toBeNull();
  });
});

describe("checkCounterpartyHalf", () => {
  it("passes a copy whose half is signed by the key the deal names and seals the same terms", async () => {
    expect(await check(load(PAID))).toBe("pass");
  });

  it("is null for a copy that carries no half: nothing was checked", async () => {
    const b = load(PAID);
    delete b["extensions"][HALF];
    expect(await check(b)).toBeNull();
  });

  // #1407: nothing was found wrong, but the half's checkpoint was not checked.
  it("says an unsigned checkpoint on the half was not checked, not that the half failed", async () => {
    const b = load(PAID);
    delete b["extensions"][HALF]["bundle"]["checkpoint"]["cose"];
    expect(
      await checkCounterpartyHalfLines(await buildVerifiedBundleContext(b)),
    ).toEqual({
      finding: "checkpoint_not_checked",
      lines: { signature: null, keys: null, same: null },
    });
  });

  it("fails an unsigned half that also has a bad record signature", async () => {
    const b = load(PAID);
    const half = b["extensions"][HALF]["bundle"];
    delete half["checkpoint"]["cose"];
    half["records"][0]["signature"] = flip(half["records"][0]["signature"]);
    expect(await check(b)).toBe("fail");
  });

  // A half from another deal is wrong whether or not anyone checked its checkpoint (Codex on the batch).
  it("fails an unsigned half taken from another deal", async () => {
    const b = load(PAID);
    b["extensions"][HALF] = load("ruled-dispute.bundle.json")["extensions"][
      HALF
    ];
    delete b["extensions"][HALF]["bundle"]["checkpoint"]["cose"];
    expect(await check(b)).toBe("fail");
  });

  it("fails a half whose checkpoint signature does not verify", async () => {
    const b = load(PAID);
    const checkpoint = b["extensions"][HALF]["bundle"]["checkpoint"];
    const cose = checkpoint["cose"] as string;
    // The last character is padding or signature bytes: change one well inside the signature.
    const at = cose.length - 8;
    checkpoint["cose"] =
      cose.slice(0, at) + (cose[at] === "A" ? "B" : "A") + cose.slice(at + 1);
    expect(await check(b)).toBe("fail");
  });

  it("fails a half whose record signature was changed", async () => {
    const b = load(PAID);
    const rec = b["extensions"][HALF]["bundle"]["records"][0];
    rec["signature"] = flip(rec["signature"]);
    expect(await check(b)).toBe("fail");
  });

  it("fails a half whose sealed agreement payload was altered", async () => {
    const b = load(PAID);
    const payloads = b["extensions"][HALF]["bundle"]["extensions"][
      "evidencebook/payloads"
    ] as Record<string, string>;
    const [id] = Object.keys(payloads);
    const text = Buffer.from(payloads[id!]!, "base64url").toString("utf8");
    payloads[id!] = Buffer.from(
      text.replace('"role":"seller"', '"role":"buyer!"'),
    ).toString("base64url");
    expect(await check(b)).toBe("fail");
  });

  it("fails when the holder's embedded agreement payload is altered under its signed commitment", async () => {
    const b = load(PAID);
    b["extensions"]["x-deal-v1"]["book"]["agreement"]["payload"]["body"][
      "rows_digest"
    ] = flip(
      b["extensions"]["x-deal-v1"]["book"]["agreement"]["payload"]["body"][
        "rows_digest"
      ],
    );
    expect(await check(b)).toBe("fail");
  });

  it("fails when the holder's embedded agreement record is not the bundle's record", async () => {
    const b = load(PAID);
    b["extensions"]["x-deal-v1"]["book"]["agreement"]["record"]["operator"] =
      "someone-else";
    expect(await check(b)).toBe("fail");
  });

  it("fails a half taken from another deal: its key, terms and record are not the ones this copy saw", async () => {
    const b = load(PAID);
    const other = load("ruled-dispute.bundle.json");
    expect(other["extensions"][HALF]).toBeDefined();
    b["extensions"][HALF] = other["extensions"][HALF];
    expect(await check(b)).toBe("fail");
  });

  it("fails a half that is not a bundle", async () => {
    const b = load(PAID);
    b["extensions"][HALF] = { bundle: { bundle_kind: "nope" } };
    expect(await check(b)).toBe("fail");
  });
});

// Each comparison on its own: the two agreements are otherwise a matching pair, and one value differs.
describe("agree", () => {
  const A = "a".repeat(64);
  const B = "b".repeat(64);
  // The holder (key A) is the offerer and saw the half's record (the acceptor's, key B).
  const pair = (): [HalfAgreement, HalfAgreement] => [
    {
      capsuleId: "1".repeat(64),
      keyId: A,
      body: {
        counterparty_key: B,
        offer: { digest: "o" },
        rows_digest: "r",
        side: "offerer",
      },
      block: { deal_id: "d", seen: "2".repeat(64) },
    },
    {
      capsuleId: "2".repeat(64),
      keyId: B,
      body: {
        counterparty_key: A,
        offer: { digest: "o" },
        rows_digest: "r",
        side: "acceptor",
      },
      block: { deal_id: "d", seen: null },
    },
  ];
  it("holds for a matching pair, the holder the offerer", () => {
    expect(agree(...pair())).toBe("pass");
  });
  it("holds for a matching pair, the holder the acceptor (the half is the offerer's)", () => {
    const [m, t] = pair();
    expect(agree(t, m)).toBe("pass");
  });
  const cases: [string, (m: HalfAgreement, t: HalfAgreement) => void][] = [
    [
      "the holder names another key than the half's signer",
      (m) => (m.body["counterparty_key"] = A),
    ],
    [
      "the half names another key than the holder's signer",
      (_m, t) => (t.body["counterparty_key"] = B),
    ],
    ["the deal differs", (_m, t) => (t.block["deal_id"] = "other")],
    [
      "the offer digest differs",
      (_m, t) => (t.body["offer"] = { digest: "x" }),
    ],
    ["the terms digest differs", (_m, t) => (t.body["rows_digest"] = "x")],
    [
      "the offerer saw another record",
      (m) => (m.block["seen"] = "3".repeat(64)),
    ],
    [
      "the terms are missing on both sides",
      (m, t) => {
        delete m.body["rows_digest"];
        delete t.body["rows_digest"];
      },
    ],
    ["both are offerers", (_m, t) => (t.body["side"] = "offerer")],
    ["both are acceptors", (m) => (m.body["side"] = "acceptor")],
  ];
  for (const [name, edit] of cases)
    it(`fails when ${name}`, () => {
      const [m, t] = pair();
      edit(m, t);
      expect(agree(m, t)).toBe("fail");
    });
  const unknown: [string, (m: HalfAgreement, t: HalfAgreement) => void][] = [
    ["the offerer's seen is not carried", (m) => (m.block["seen"] = null)],
    ["the sides are not named", (m) => delete m.body["side"]],
  ];
  for (const [name, edit] of unknown)
    it(`is unknown, not failed, when ${name}`, () => {
      const [m, t] = pair();
      edit(m, t);
      expect(agree(m, t)).toBe("unknown");
    });
});

describe("checkCounterpartyHalf, the holder's own side", () => {
  it("fails a copy whose holder agreement record is not validly signed", async () => {
    const b = load(PAID);
    const id =
      b["extensions"]["x-deal-v1"]["book"]["agreement"]["record"]["capsule_id"];
    const rec = b["records"].find((r: Obj) => r["capsule_id"] === id);
    rec["signature"] = flip(rec["signature"]);
    b["extensions"]["x-deal-v1"]["book"]["agreement"]["record"]["signature"] =
      rec["signature"];
    expect(await check(b)).toBe("fail");
  });
});

describe("checkCounterpartyHalf, what the copy does not carry is not a failure", () => {
  const agreement = (b: Obj): Obj =>
    b["extensions"]["x-deal-v1"]["book"]["agreement"];
  it("is null when the holder's agreement payload is not carried", async () => {
    const b = load(PAID);
    delete agreement(b)["payload"];
    expect(await check(b)).toBeNull();
  });
  it("is null when the holder's agreement header is not carried", async () => {
    const b = load(PAID);
    delete agreement(b)["header"];
    expect(await check(b)).toBeNull();
  });
  it("is null when the half's sealed payload is not carried", async () => {
    const b = load(PAID);
    const payloads = b["extensions"][HALF]["bundle"]["extensions"][
      "evidencebook/payloads"
    ] as Record<string, string>;
    for (const k of Object.keys(payloads)) delete payloads[k];
    expect(await check(b)).toBeNull();
  });
});

describe("checkCounterpartyHalfLines: each condition on its own (#708)", () => {
  const lines = async (bundle: Obj) =>
    checkCounterpartyHalfLines(await buildVerifiedBundleContext(bundle));
  it("passes all three lines for the real copy, with the same finding as checkCounterpartyHalf", async () => {
    const r = await lines(load(PAID));
    expect(r).toEqual({
      finding: "pass",
      lines: { signature: "pass", keys: "pass", same: "pass" },
    });
  });
  it("fails the signature line, and leaves what it cannot compare unrun, for a half whose signature was changed", async () => {
    const b = load(PAID);
    const rec = b["extensions"][HALF].bundle.records[0];
    rec.signature = flip(rec.signature);
    const r = await lines(b);
    expect(r?.finding).toBe("fail");
    expect(r?.lines.signature).toBe("fail");
  });
  it("is null where the copy carries no half", async () => {
    const b = load(PAID);
    delete b["extensions"][HALF];
    expect(await lines(b)).toBeNull();
  });
  describe("agreeLines", () => {
    const A = "a".repeat(64);
    const B = "b".repeat(64);
    const pair = (): [HalfAgreement, HalfAgreement] => [
      {
        capsuleId: "1".repeat(64),
        keyId: A,
        body: {
          counterparty_key: B,
          offer: { digest: "o" },
          rows_digest: "r",
          side: "offerer",
        },
        block: { deal_id: "d", seen: "2".repeat(64) },
      },
      {
        capsuleId: "2".repeat(64),
        keyId: B,
        body: {
          counterparty_key: A,
          offer: { digest: "o" },
          rows_digest: "r",
          side: "acceptor",
        },
        block: { deal_id: "d", seen: null },
      },
    ];
    it("says each condition apart: a half for another deal fails only 'same'", () => {
      const [m, t0] = pair();
      const t = { ...t0, block: { deal_id: "other", seen: null } };
      expect(agreeLines(m, t)).toMatchObject({ keys: true, same: false });
      expect(agree(m, t)).toBe("fail");
    });
    it("a key the other does not name fails only 'keys'", () => {
      const [m, t0] = pair();
      const t = {
        ...t0,
        body: { ...t0.body, counterparty_key: "c".repeat(64) },
      };
      expect(agreeLines(m, t)).toMatchObject({ keys: false, same: true });
      expect(agree(m, t)).toBe("fail");
    });
    it("a matching pair holds all three, and an offerer that did not see the acceptor's record fails the relation", () => {
      const [m0, t] = pair();
      const m = m0;
      expect(agreeLines(m, t)).toEqual({
        keys: true,
        same: true,
        relation: "pass",
      });
      const unseen = { ...m, block: { deal_id: "d", seen: "9".repeat(64) } };
      expect(agreeLines(unseen, t).relation).toBe("fail");
    });
  });
});

describe("signatureLine (#708)", () => {
  const A = "a".repeat(64);
  const B = "b".repeat(64);
  const agreement = (keyId: string, counterparty: string): HalfAgreement => ({
    capsuleId: "1".repeat(64),
    keyId,
    body: { counterparty_key: counterparty },
    block: {},
  });
  it("passes only a half signed by the key the holder's agreement names", () => {
    expect(signatureLine(agreement(A, B), agreement(B, A))).toBe("pass");
  });
  it("fails a half that verifies but is signed by another key", () => {
    expect(signatureLine(agreement(A, B), agreement("c".repeat(64), A))).toBe(
      "fail",
    );
  });
  it("fails a half whose own agreement is not authentic, and runs nothing where a side is not carried", () => {
    expect(signatureLine(agreement(A, B), "bad")).toBe("fail");
    expect(signatureLine("absent", agreement(B, A))).toBeNull();
    expect(signatureLine(agreement(A, B), "absent")).toBeNull();
    expect(signatureLine(agreement(A, ""), agreement(B, A))).toBeNull();
  });
});
