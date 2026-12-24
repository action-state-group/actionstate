// SPDX-License-Identifier: BSD-3-Clause
// actionstate#2566: an ML-DSA record names its key only by thumbprint, so the
// checked line says the signatures match the keys given to the page.
import { describe, expect, it } from "vitest";
import { signedWith } from "../src/reader-keys.js";
import { checkedLine } from "../src/report-trust.js";

const NOT =
  "Not that the judgement was right, that items outside its scope were met, or who owns each key.";
const at = new Date("2026-12-24T07:41:00Z");
const TIME = "Dec 24, 2026, 07:41 UTC";

const lines = (signed: "ed25519" | "mldsa" | "mixed") => [
  checkedLine("passed", { signed, checkedAt: at, copy: "shared" }),
  checkedLine("passed", { signed, checkedAt: at, caseSet: true }),
  checkedLine("passed", { signed }),
  checkedLine("not-run", { signed }),
];

const expected = (matched: string) => [
  expect.stringContaining(
    `Checked by this page ${TIME}: the sealed results are unchanged${matched}. ${NOT}`,
  ),
  expect.stringMatching(/^This copy was checked by this page /),
  `This report's sealed results are unchanged${matched}. ${NOT}`,
  `This page has not checked the seals. A check shows only that the sealed results are unchanged${matched}, not that the judgement was right, that items outside its scope were met, or who owns each key.`,
];

describe("the checked line by signature algorithm", () => {
  it.each([
    [
      "mldsa",
      ", and their signatures match the public keys given to this page",
    ],
    [
      "mixed",
      ", and their signatures match the public keys named in this report or given to this page",
    ],
  ] as const)("%s", (signed, matched) => {
    const said = lines(signed);
    expect(said).toEqual(expected(matched));
    expect(said[1]).toContain(`unchanged${matched}. ${NOT}`);
  });

  it("leaves Ed25519 pages as they were", () => {
    expect(lines("ed25519")[2]).toBe(
      `This report's sealed results are unchanged and signed by the keys named in it. ${NOT}`,
    );
    expect(checkedLine("not-run")).toBe(
      checkedLine("not-run", { signed: "ed25519" }),
    );
  });

  it("reads the algorithms from the records' signatures", () => {
    // COSE_Sign1 with protected {1: alg}: -49 is ML-DSA-65, -8 EdDSA.
    const mldsa = { signature: "d28444a1013830a04040" };
    const ed = { signature: "d28443a10127a04040" };
    expect(signedWith({ records: [mldsa] })).toBe("mldsa");
    expect(signedWith({ records: [mldsa, ed] })).toBe("mixed");
    expect(signedWith({ records: [ed, {}, null] })).toBe("ed25519");
    expect(signedWith({})).toBe("ed25519");
  });
});
