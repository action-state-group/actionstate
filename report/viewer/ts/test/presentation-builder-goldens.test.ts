// SPDX-License-Identifier: BSD-3-Clause
// Split from presentation-builder.test.ts so that scripts/regen-goldens.sh,
// which runs every file that names a golden switch, runs only these two of
// that file's cases (capsule-viewer#1368).
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  buildPresentation,
  offlineHtmlFromFragment,
} from "../src/presentation-builder.js";
import {
  FRAGMENT_TOKEN_MAX_LENGTH,
  type WordingPackInput,
} from "../src/presentation-fragment.js";
import {
  type Obj,
  testdata,
  fixture,
  hex,
  rootOnly,
  usePresentationHarness,
} from "./helpers/presentation-harness.js";

usePresentationHarness();

async function pack(entries: Obj, locale: string): Promise<WordingPackInput> {
  const text = JSON.stringify({
    entries,
    id: "org.example.view.wording/v0",
    locale,
    wording_pack_version: "aac.wording-pack/v0",
  });
  return { pack: text, sha256: hex(text) };
}

// ---------------------------------------------------------------------------
// Go parity: go/emitter reads the same two files
// ---------------------------------------------------------------------------

/**
 * The Go twin (go/emitter/presentation.go) is pinned to these two files:
 * TestBuildOfflineHTMLMatchesTypeScript and
 * TestOfflineHTMLFromFragmentMatchesTypeScript. To regenerate after an
 * intentional change, run this file with UPDATE_PRESENTATION_GOLDENS=1.
 */
describe("the Go twin's goldens", () => {
  const goTestdata = (name: string): string =>
    resolve(process.cwd(), "..", "go", "emitter", "testdata", name);

  it("the offline file and the fragment that rebuilds it", async () => {
    const bundle = fixture("result-root-bundle.sealed.json");
    const words = await pack(
      { "page.title": "Résumé </script> & co" },
      "fr-CA",
    );
    const options = {
      presentation: "auto",
      audience: "counterparty",
      runtime: { code: "/*IIFE_MARKER*/" },
      depth: "L1" as const,
      themeCss: ":root{--aac-accent:#7a1f5c}",
      wording: words,
      disclose: rootOnly(bundle),
    };
    const html = await buildPresentation(bundle, {
      ...options,
      format: "html",
    });
    const fragment = await buildPresentation(bundle, {
      ...options,
      format: "fragment",
    });
    if (html.format !== "html" || fragment.format !== "fragment")
      throw new Error("unexpected format");
    expect(
      await offlineHtmlFromFragment(fragment.fragment, {
        code: "/*IIFE_MARKER*/",
      }),
    ).toBe(html.html);
    if (process.env.UPDATE_PRESENTATION_GOLDENS === "1") {
      const { writeFileSync } = await import("node:fs");
      writeFileSync(goTestdata("expected-offline.html"), html.html);
      writeFileSync(
        goTestdata("offline-fragment.txt"),
        `${fragment.fragment}\n`,
      );
    }
    expect(html.html).toBe(
      readFileSync(goTestdata("expected-offline.html"), "utf8"),
    );
    expect(`${fragment.fragment}\n`).toBe(
      readFileSync(goTestdata("offline-fragment.txt"), "utf8"),
    );
  });

  it("the offline file and the fragment that rebuilds it, with a contract", async () => {
    const bundle = fixture("result-root-bundle.sealed.json");
    const text = readFileSync(
      testdata("contracts/example-support-outcomes.json"),
      "utf8",
    );
    const options = {
      presentation: "auto",
      audience: "counterparty",
      runtime: { code: "/*IIFE_MARKER*/" },
      depth: "L1" as const,
      contract: { text, sha256: hex(text) },
      disclose: rootOnly(bundle),
      maxFragmentLength: FRAGMENT_TOKEN_MAX_LENGTH,
    };
    const html = await buildPresentation(bundle, {
      ...options,
      format: "html",
    });
    const fragment = await buildPresentation(bundle, {
      ...options,
      format: "fragment",
    });
    if (html.format !== "html" || fragment.format !== "fragment")
      throw new Error("unexpected format");
    expect(fragment.payload.contract).toEqual(options.contract);
    // The page carries the contract's exact text in its render options.
    expect(html.html).toContain(`"contract":{"sha256":"${hex(text)}"`);
    expect(
      await offlineHtmlFromFragment(fragment.fragment, {
        code: "/*IIFE_MARKER*/",
      }),
    ).toBe(html.html);
    if (process.env.UPDATE_PRESENTATION_GOLDENS === "1") {
      const { writeFileSync } = await import("node:fs");
      writeFileSync(goTestdata("expected-offline-contract.html"), html.html);
      writeFileSync(
        goTestdata("offline-fragment-contract.txt"),
        `${fragment.fragment}\n`,
      );
    }
    expect(html.html).toBe(
      readFileSync(goTestdata("expected-offline-contract.html"), "utf8"),
    );
    expect(`${fragment.fragment}\n`).toBe(
      readFileSync(goTestdata("offline-fragment-contract.txt"), "utf8"),
    );
  });
});
