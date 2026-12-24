// SPDX-License-Identifier: BSD-3-Clause
// actionstate#2566: a static page counts the other side's signatures as the
// offline page does, so its stated result matches the page it wrote.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { buildPresentation } from "../src/presentation-builder.js";
import { readEnvelope } from "../src/record-page.js";
import { usePresentationHarness } from "./helpers/presentation-harness.js";

usePresentationHarness();

type MlDsaRecord = { signature: string; key_id: string };
const own = (
  JSON.parse(
    readFileSync("../tests/testdata/verifier/mldsa-record.json", "utf8"),
  ) as { bundle: { records: MlDsaRecord[] } }
).bundle;
const flip = (hex: string, i: number) =>
  hex.slice(0, i) + (hex[i] === "0" ? "1" : "0") + hex.slice(i + 1);
const half = (edit: (r: MlDsaRecord) => MlDsaRecord) => ({
  ...own,
  records: own.records.map((r) => (r.signature.length > 1000 ? edit(r) : r)),
});

describe("a static page over the other side's records", () => {
  it.each([
    [
      // an Ed25519 one: a page with no key cannot judge an ML-DSA signature
      "failed",
      {
        ...own,
        records: own.records.map((r) =>
          r.signature.length > 1000
            ? r
            : { ...r, signature: flip(r.signature, r.signature.length - 1) },
        ),
      },
    ],
    [
      "incomplete",
      half((r) => {
        const kid = readEnvelope(r.signature)!.kid!;
        return {
          ...r,
          signature: flip(r.signature, r.signature.indexOf(kid)),
          key_id: flip(kid, 0),
        };
      }),
    ],
  ])("is built and reads %s", async (state, bundle) => {
    const built = await buildPresentation(
      {
        ...own,
        extensions: { "x-deal-v1-counterparty-half": { bundle } },
      },
      { presentation: "auto", audience: "*", format: "static" },
    );
    if (built.format !== "static") throw new Error(built.format);
    expect(built.verification).toBe(state);
  });
});
