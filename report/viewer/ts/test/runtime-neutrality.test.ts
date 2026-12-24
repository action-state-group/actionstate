// SPDX-License-Identifier: Apache-2.0
import { build } from "esbuild";
import { describe, expect, it } from "vitest";
import { VERIFY_INDEPENDENTLY_LINE } from "@action-state-group/agent-action-capsule";

// The page runtime is embedded by hosts that are not this project's own (capsule-cli's binary among them), so it
// names no company and carries no licence header: a page names a witness only from the directory it is given
// (capsule-viewer#782). This bundles both entry points as scripts/build-iife.mjs does and reads the text.
// One sentence is exempt, whole: agent-action-capsule's verify line says who runs the hosted verifier it points to,
// so that nobody takes it for an independent one (agent-action-capsule#1017).
const FORBIDDEN = ["Action State", "SPDX-License-Identifier"];

async function bundled(entry: string): Promise<string> {
  const out = await build({
    entryPoints: [entry],
    bundle: true,
    format: "iife",
    write: false,
    logLevel: "silent",
    define: {
      __CAPSULE_VIEWER_COMMIT__: JSON.stringify("0".repeat(40)),
      __CAPSULE_VIEWER_UNRELEASED__: "false",
    },
  });
  return out.outputFiles.map((f) => f.text).join("\n");
}

describe("the shipped page runtime is neutral", () => {
  for (const entry of ["src/browser.ts", "src/history-view.ts"]) {
    it(`${entry} carries no company name and no licence header`, async () => {
      const text = (await bundled(entry)).replace(
        VERIFY_INDEPENDENTLY_LINE,
        "",
      );
      expect(text.length).toBeGreaterThan(1000);
      for (const word of FORBIDDEN) expect(text).not.toContain(word);
    });
  }
});
