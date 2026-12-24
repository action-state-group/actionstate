// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3110: one verified context drawn again with keys opens its
// nested case bundles again under them.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import * as aac from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const real = await original<typeof aac>();
  return {
    ...real,
    buildVerifiedBundleContext: vi.fn(real.buildVerifiedBundleContext),
  };
});

const fixture = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "test/testdata/ml-dsa-case-set.json"),
    "utf8",
  ),
) as { candidate_keys: string[]; bundle: unknown };

describe("a context drawn twice", () => {
  it("opens its case bundles under the keys of each draw", async () => {
    const context = await aac.buildVerifiedBundleContext(fixture.bundle);
    const keys = fixture.candidate_keys.map((hex) =>
      aac.parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
    );
    const built = vi.mocked(aac.buildVerifiedBundleContext);
    const draw = async (options: Record<string, unknown>) => {
      built.mockClear();
      await renderEvidenceGraph(
        context,
        document.createElement("main"),
        undefined,
        options,
      );
      return built.mock.calls.filter(([, o]) => o?.candidateKeys !== undefined)
        .length;
    };
    expect(await draw({})).toBe(0);
    expect(built).toHaveBeenCalled();
    expect(await draw({ candidateKeys: keys })).toBeGreaterThan(0);
  });
});
