// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1428 item 1: a presentation module that has no memberContext of its own verifies each carried copy through
// the runtime's EvidenceGraph global with the keys the parent bundle was verified with (EvidenceGraph.candidateKeysOf).
import { describe, expect, it } from "vitest";
import { caseInputs, loadScript, receiptGolden } from "./receiptScripts.js";

describe("the receipt module's default member verification (#1428)", () => {
  it("passes the parent bundle's candidate keys to the runtime's verifier, and none when it has none", async () => {
    const c = receiptGolden().cases.find((x) => x.name === "bilateral-keep" && x.audience === "keep");
    expect(c).toBeTruthy();
    const keys = [{ stub: "key" }];
    for (const given of [keys, undefined]) {
      const lib = loadScript("bilateral");
      const { context, env } = caseInputs(c, null);
      const asked = [];
      const members = [];
      lib.window.EvidenceGraph.candidateKeysOf = (bundle) => {
        expect(bundle).toBe(context.bundle);
        return given;
      };
      lib.window.EvidenceGraph.buildVerifiedBundleContext = (bundle, options) => {
        asked.push(options);
        members.push(bundle);
        return env.memberContext(bundle, `member-${members.length - 1}`);
      };
      const own = { ...env };
      delete own.memberContext;
      const module = lib.api.createModule("bilateral", own);
      await module.buildModel(context).catch(() => undefined);
      expect(asked.length).toBeGreaterThan(0);
      for (const options of asked) {
        if (given === undefined) expect(options).toBeUndefined();
        else expect(options.candidateKeys).toBe(keys);
      }
    }
  });
});
