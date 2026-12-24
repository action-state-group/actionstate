// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A page over a copy read with capsulectl's report counts the other side's producer signatures in its banner, as every
// other page does (actionstate#3079, spec/verification-display-v0.md 6.2).
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  ARD_RUN,
  drawPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const HALF = "x-deal-v1-counterparty-half";

async function banner(edit: (records: Obj[]) => void): Promise<string> {
  const f = ARD_RUN.find((c) => c.name === "ard-run/kestrel-ruled")!;
  const bundle = f.bundle() as Obj;
  const half = (bundle["extensions"] as Obj)[HALF] as {
    bundle: { records: Obj[] };
  };
  edit(half.bundle.records);
  const digest = (await buildVerifiedBundleContext(bundle)).verification
    .bundleDigest;
  const root = await drawPage(
    { ...f, report: () => ({ ...f.report(), bundle_digest: digest }) },
    null,
    bundle,
  );
  return root.querySelector<HTMLElement>("[data-verify]")?.dataset.verdict ?? "";
}

describe("the other side's signatures on a report-read page", () => {
  it("leaves the banner as it was where the carried half is intact", async () => {
    expect(await banner(() => {})).toBe("valid");
  });

  it("is never verified or incomplete with a failed signature on the half", async () => {
    expect(
      await banner((records) => {
        const s = records[0]!["signature"] as string;
        records[0]!["signature"] = (s[0] === "0" ? "1" : "0") + s.slice(1);
      }),
    ).toBe("invalid");
  });

  it("is never verified with a record of the half the page did not check", async () => {
    expect(
      await banner((records) => {
        delete records[0]!["signature"];
      }),
    ).toBe("incomplete");
  });
});
