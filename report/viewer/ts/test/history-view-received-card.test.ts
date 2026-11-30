// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A History card someone received opens in the viewer as a page of its own (capsule-viewer#707, Sherlock2's ruling): through
// the page host's registration and open path, headed "History card" with the key that signed it in the receipt's short form,
// "Copy made for you" and never "Your private copy"; only a check that returned PASS counts as passed. A name belongs to the
// reader's own record (the input path's holder.name), never to the sealed card.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import * as browser from "../src/browser.js";
import { renderHistoryView } from "../src/history-view.js";
import { setReaderWitnessPolicy } from "../src/reader-witnesses.js";
// @ts-expect-error a plain JS stand-in shared with the root js-tests
import { standInContext } from "../../js-tests/aacContext.js";

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const DATA = join(ROOT, "tests", "testdata", "standard-history");
const readJson = (path: string): Json =>
  JSON.parse(readFileSync(path, "utf8")) as Json;
const READER = readJson(join(DATA, "aac", "anchor-witness-v1.json")).policies
  .default;

/** Open a received card's context through the registry the page host uses, and draw its regions. */
async function openContext(context: any): Promise<{
  // eslint-disable-line @typescript-eslint/no-explicit-any
  text: string;
  root: HTMLElement;
  model: any; // eslint-disable-line @typescript-eslint/no-explicit-any
}> {
  const resolution = await browser.resolvePresentation(context);
  expect(resolution.kind).toBe("module");
  const mod = (resolution as unknown as { module: any }).module; // eslint-disable-line @typescript-eslint/no-explicit-any
  const model = await mod.buildModel(context);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  mod.render(model, host);
  const root = document.createElement("div");
  root.append(host.L0, host.L1, host.L2);
  return { text: (root.textContent ?? "").replace(/\s+/gu, " "), root, model };
}
/** The card as the page host would be given it with capsulectl's answer standing in (signature not checked here). */
const open = (dir: string, name: string) =>
  openContext(
    standInContext(readJson(join(dir, `${name}.bundle.json`)), {
      verify: readJson(join(dir, "verify", `${name}.json`)),
    }),
  );
/** The card verified by this page itself (strict): its signature check runs. */
const openStrict = async (name: string, edit?: (b: Json) => void) => {
  const bundle = readJson(join(DATA, `${name}.bundle.json`));
  edit?.(bundle);
  return openContext(await buildVerifiedBundleContext(bundle));
};

// The page host registers the module once, as a page does.
beforeAll(() => {
  expect(browser.registerPresentation(browser.historyViewModule).status).toBe(
    "registered",
  );
});
afterEach(() => setReaderWitnessPolicy(null));

describe("a received History card opens as a page (#707)", () => {
  it("is headed 'History card', made for the reader, and says 'Signed by key' only where this page's own signature check passed", async () => {
    const strict = await openStrict("person-shared");
    expect(strict.model.signature.value.status).toBe("PASS");
    expect(strict.root.querySelector("h1")?.textContent).toBe("History card");
    expect(
      strict.root.querySelector('[data-history="signer"]')?.textContent,
    ).toMatch(/^Signed by key \u2026[0-9a-f]{4}$/u);
    expect(strict.text).toContain("Copy made for you");
    expect(strict.text).not.toContain("Your private copy");
    // the sealed card names no one: no name is invented
    expect(strict.root.querySelector("h1")?.textContent).not.toMatch(/·/u);
  });

  it("claims no signer where the signature is not checked here or fails", async () => {
    const notChecked = await open(
      join(DATA, "witness"),
      "person-shared-witnessed",
    );
    expect(notChecked.model.signature.value.status).not.toBe("PASS");
    expect(
      notChecked.root.querySelector('[data-history="signer"]')?.textContent,
    ).toMatch(/^Names key \u2026[0-9a-f]{4} as its signer$/u);
    const failed = await openStrict("person-shared", (b) => {
      const sig: string = b.records[0].signature;
      b.records[0].signature = (sig[0] === "A" ? "B" : "A") + sig.slice(1);
    });
    expect(failed.model.signature.value.status).toBe("FAIL");
    expect(
      failed.root.querySelector('[data-history="signer"]')?.textContent,
    ).toMatch(/^Names key \u2026[0-9a-f]{4} as its signer$/u);
    expect(failed.text).not.toContain("Signed by key");
  });

  it("counts as passed only the checks that returned PASS: the card's own, not the witness without a trusted list", async () => {
    const { root, text, model } = await open(
      join(DATA, "witness"),
      "person-shared-witnessed",
    );
    const passed = [...root.querySelectorAll("li")]
      .map((li) => li.textContent ?? "")
      .filter((t) => t.startsWith("✓passed"));
    // exactly the properties the model holds as PASS, no more
    const modelPass = Object.values(
      model.properties.value as Record<string, string>,
    ).filter((v) => v === "PASS").length;
    expect(modelPass).toBeGreaterThanOrEqual(5);
    expect(passed.length).toBe(modelPass);
    expect(text).not.toContain("Snapshot recorded by");
    // a check this page did not run is not passed
    expect(text).toMatch(/not checked here: The counts recount/u);
  });

  it("draws the witness line only under the reader's trusted list", async () => {
    setReaderWitnessPolicy(READER);
    const { text } = await open(
      join(DATA, "witness"),
      "person-shared-witnessed",
    );
    expect(text).toContain(
      "Snapshot recorded by witness-a, a witness you accept",
    );
  });

  it("through the builder's input path the page names the holder from the reader's own record", () => {
    const cases = readJson(join(ROOT, "vectors", "history-view", "cases.json"))
      .cases as Json;
    const div = document.createElement("div");
    expect(renderHistoryView(cases["card-theirs"], div)).toBe(true);
    expect(div.querySelector("h1")?.textContent).toBe(
      "History · Alder Print Co.",
    );
    expect(div.textContent).toContain("Copy made for you");
    expect(div.textContent).not.toContain("Your private copy");
  });
});
